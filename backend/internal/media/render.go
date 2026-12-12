package media

import (
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/gif"
	"image/jpeg"
	"image/png"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Widths of the sized image renditions. "full" keeps the original size.
var Widths = []int{640, 1280, 1920}

// Result is one rendition written to disk.
type Result struct {
	Name   string
	MIME   string
	Ext    string
	Width  int
	Height int
	Size   int64
	Status string // ready or unsupported
	Error  string
}

// Tools are optional external programs used for what Go can't decode.
type Tools struct {
	ImageMagick string // magick or convert
	FFmpeg      string
}

// FindTools looks for ImageMagick and ffmpeg (explicit paths win).
func FindTools(magick, ffmpeg string) Tools {
	look := func(explicit string, names ...string) string {
		if explicit != "" {
			if _, err := os.Stat(explicit); err == nil {
				return explicit
			}
		}
		for _, n := range names {
			if p, err := exec.LookPath(n); err == nil {
				return p
			}
		}
		return ""
	}
	return Tools{ImageMagick: look(magick, "magick", "convert"), FFmpeg: look(ffmpeg, "ffmpeg")}
}

// Render makes every rendition a material needs and returns what it made.
// It writes into the library's rendition directory for the material.
func (l *Library) Render(ctx context.Context, tools Tools, sha, mime string, orientation int, frames int) ([]Result, error) {
	src := l.objectPath(sha)
	dir := filepath.Join(l.Root, "renditions", sha)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	switch {
	case mime == "image/x-icon":
		return nil, nil // favicons are served as they are
	case mime == "image/gif" && frames > 1:
		return l.renderAnimated(src, sha)
	case mime == "image/jpeg" || mime == "image/png" || mime == "image/gif":
		img, err := decodeFile(src)
		if err != nil {
			return nil, describe(err, "decode")
		}
		return l.renderStill(sha, orient(img, orientation))
	case strings.HasPrefix(mime, "image/"):
		if tools.ImageMagick == "" {
			return unsupported(append(sizedNames(), "full"), "no decoder for "+mime+" (install ImageMagick)"), nil
		}
		return l.renderWithMagick(ctx, tools.ImageMagick, src, sha)
	case mime == "audio/wav" || mime == "audio/flac":
		if tools.FFmpeg == "" {
			return unsupported([]string{"playback"}, "no audio encoder (install ffmpeg)"), nil
		}
		return l.renderPlayback(ctx, tools.FFmpeg, src, sha)
	case mime == "audio/mpeg":
		r, err := l.copyAs(src, sha, "playback", "mp3", "audio/mpeg")
		return []Result{r}, err
	}
	return nil, nil
}

func sizedNames() []string {
	out := make([]string, 0, len(Widths))
	for _, w := range Widths {
		out = append(out, "w"+strconv.Itoa(w))
	}
	return out
}

func unsupported(names []string, why string) []Result {
	out := make([]Result, 0, len(names))
	for _, n := range names {
		out = append(out, Result{Name: n, Status: "unsupported", Error: why})
	}
	return out
}

func decodeFile(path string) (image.Image, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	img, _, err := image.Decode(f)
	return img, err
}

// renderStill writes the sized renditions (never upscaled) and "full" — a
// re-encode at the original size, which carries no EXIF.
func (l *Library) renderStill(sha string, img image.Image) ([]Result, error) {
	b := img.Bounds()
	alpha := hasAlpha(img)
	var out []Result
	for _, w := range append([]int{0}, Widths...) {
		name, target := "full", b.Dx()
		if w > 0 {
			name = "w" + strconv.Itoa(w)
			target = min(w, b.Dx())
		}
		h := max(1, int(float64(b.Dy())*float64(target)/float64(b.Dx())+0.5))
		scaled := img
		if target != b.Dx() {
			scaled = Resample(img, target, h)
		}
		r, err := l.encode(scaled, sha, name, alpha)
		if err != nil {
			return out, err
		}
		out = append(out, r)
	}
	return out, nil
}

func (l *Library) encode(img image.Image, sha, name string, alpha bool) (Result, error) {
	ext, mime := "jpg", "image/jpeg"
	if alpha {
		ext, mime = "png", "image/png"
	}
	path := l.RenditionPath(sha, name, ext)
	tmp := path + ".tmp"
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return Result{}, err
	}
	if alpha {
		err = (&png.Encoder{CompressionLevel: png.BestSpeed}).Encode(f, img)
	} else {
		err = jpeg.Encode(f, img, &jpeg.Options{Quality: 86})
	}
	if err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(tmp, path)
	}
	if err != nil {
		os.Remove(tmp)
		return Result{}, err
	}
	info, _ := os.Stat(path)
	b := img.Bounds()
	return Result{Name: name, MIME: mime, Ext: ext, Width: b.Dx(), Height: b.Dy(), Size: info.Size(), Status: "ready"}, nil
}

// renderAnimated keeps animation: every sized rendition and "full" are the
// original GIF (GIFs carry no EXIF), and "poster" is the first frame for
// reduced motion.
func (l *Library) renderAnimated(src, sha string) ([]Result, error) {
	f, err := os.Open(src)
	if err != nil {
		return nil, err
	}
	first, err := gif.Decode(f)
	f.Close()
	if err != nil {
		return nil, describe(err, "decode")
	}
	var out []Result
	for _, name := range append(sizedNames(), "full") {
		r, err := l.copyAs(src, sha, name, "gif", "image/gif")
		if err != nil {
			return out, err
		}
		r.Width, r.Height = first.Bounds().Dx(), first.Bounds().Dy()
		out = append(out, r)
	}
	poster, err := l.encode(first, sha, "poster", hasAlpha(first))
	return append(out, poster), err
}

func (l *Library) copyAs(src, sha, name, ext, mime string) (Result, error) {
	path := l.RenditionPath(sha, name, ext)
	in, err := os.Open(src)
	if err != nil {
		return Result{}, err
	}
	defer in.Close()
	tmp := path + ".tmp"
	out, err := os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return Result{}, err
	}
	size, err := io.Copy(out, in)
	if err == nil {
		err = out.Sync()
	}
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(tmp, path)
	}
	if err != nil {
		os.Remove(tmp)
		return Result{}, err
	}
	return Result{Name: name, MIME: mime, Ext: ext, Size: size, Status: "ready"}, nil
}

func (l *Library) renderWithMagick(ctx context.Context, magick, src, sha string) ([]Result, error) {
	var out []Result
	for _, w := range append([]int{0}, Widths...) {
		name := "full"
		args := []string{src + "[0]", "-auto-orient", "-strip"}
		if w > 0 {
			name = "w" + strconv.Itoa(w)
			args = append(args, "-resize", fmt.Sprintf("%dx>", w))
		}
		path := l.RenditionPath(sha, name, "jpg")
		args = append(args, "-quality", "86", "jpg:"+path+".tmp")
		cctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
		cmd := exec.CommandContext(cctx, magick, args...)
		output, err := cmd.CombinedOutput()
		cancel()
		if err != nil {
			os.Remove(path + ".tmp")
			return out, fmt.Errorf("imagemagick: %v: %s", err, strings.TrimSpace(string(output)))
		}
		if err := os.Rename(path+".tmp", path); err != nil {
			return out, err
		}
		img, err := decodeFile(path)
		if err != nil {
			return out, err
		}
		info, _ := os.Stat(path)
		out = append(out, Result{Name: name, MIME: "image/jpeg", Ext: "jpg", Width: img.Bounds().Dx(), Height: img.Bounds().Dy(), Size: info.Size(), Status: "ready"})
	}
	return out, nil
}

func (l *Library) renderPlayback(ctx context.Context, ffmpeg, src, sha string) ([]Result, error) {
	path := l.RenditionPath(sha, "playback", "mp3")
	cctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(cctx, ffmpeg, "-nostdin", "-y", "-loglevel", "error", "-i", src,
		"-vn", "-map_metadata", "-1", "-codec:a", "libmp3lame", "-q:a", "2", "-f", "mp3", path+".tmp")
	if output, err := cmd.CombinedOutput(); err != nil {
		os.Remove(path + ".tmp")
		return nil, fmt.Errorf("ffmpeg: %v: %s", err, strings.TrimSpace(string(output)))
	}
	if err := os.Rename(path+".tmp", path); err != nil {
		return nil, err
	}
	info, _ := os.Stat(path)
	return []Result{{Name: "playback", MIME: "audio/mpeg", Ext: "mp3", Size: info.Size(), Status: "ready"}}, nil
}

// orient applies an EXIF orientation (1-8) so renditions are upright.
func orient(img image.Image, o int) image.Image {
	if o <= 1 || o > 8 {
		return img
	}
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	dw, dh := w, h
	if o >= 5 {
		dw, dh = h, w
	}
	src := toNRGBA(img)
	dst := image.NewNRGBA(image.Rect(0, 0, dw, dh))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			var dx, dy int
			switch o {
			case 2:
				dx, dy = w-1-x, y
			case 3:
				dx, dy = w-1-x, h-1-y
			case 4:
				dx, dy = x, h-1-y
			case 5:
				dx, dy = y, x
			case 6:
				dx, dy = h-1-y, x
			case 7:
				dx, dy = h-1-y, w-1-x
			case 8:
				dx, dy = y, w-1-x
			}
			si := y*src.Stride + x*4
			di := dy*dst.Stride + dx*4
			copy(dst.Pix[di:di+4], src.Pix[si:si+4])
		}
	}
	return dst
}

func toNRGBA(img image.Image) *image.NRGBA {
	if n, ok := img.(*image.NRGBA); ok && n.Rect.Min == (image.Point{}) {
		return n
	}
	b := img.Bounds()
	dst := image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(dst, dst.Bounds(), img, b.Min, draw.Src)
	return dst
}

func hasAlpha(img image.Image) bool {
	switch m := img.(type) {
	case *image.YCbCr, *image.Gray, *image.CMYK:
		return false
	case *image.Paletted:
		for _, c := range m.Palette {
			if _, _, _, a := c.RGBA(); a != 0xffff {
				return true
			}
		}
		return false
	case *image.NRGBA:
		for i := 3; i < len(m.Pix); i += 4 {
			if m.Pix[i] != 0xff {
				return true
			}
		}
		return false
	case *image.RGBA:
		for i := 3; i < len(m.Pix); i += 4 {
			if m.Pix[i] != 0xff {
				return true
			}
		}
		return false
	}
	return img.ColorModel() != color.YCbCrModel && img.ColorModel() != color.GrayModel
}

// Resample scales img to w×h with an area-averaging (box) filter in
// premultiplied linear-ish 8-bit space — the right filter for downscaling,
// and adequate for the rare upscale.
func Resample(img image.Image, w, h int) image.Image {
	src := toNRGBA(img)
	sw, sh := src.Rect.Dx(), src.Rect.Dy()
	if w <= 0 || h <= 0 || sw == 0 || sh == 0 {
		return image.NewNRGBA(image.Rect(0, 0, max(w, 1), max(h, 1)))
	}
	// Horizontal pass into a float buffer (premultiplied), then vertical.
	tmp := make([]float32, w*sh*4)
	xw := spans(sw, w)
	for y := 0; y < sh; y++ {
		row := src.Pix[y*src.Stride:]
		for x, sp := range xw {
			var r, g, b, a float32
			for _, c := range sp {
				p := row[c.i*4:]
				al := float32(p[3]) * c.w
				r += float32(p[0]) * al
				g += float32(p[1]) * al
				b += float32(p[2]) * al
				a += al
			}
			o := (y*w + x) * 4
			tmp[o], tmp[o+1], tmp[o+2], tmp[o+3] = r, g, b, a
		}
	}
	dst := image.NewNRGBA(image.Rect(0, 0, w, h))
	yw := spans(sh, h)
	for y, sp := range yw {
		for x := 0; x < w; x++ {
			var r, g, b, a float32
			for _, c := range sp {
				o := (c.i*w + x) * 4
				r += tmp[o] * c.w
				g += tmp[o+1] * c.w
				b += tmp[o+2] * c.w
				a += tmp[o+3] * c.w
			}
			d := dst.Pix[y*dst.Stride+x*4:]
			if a > 0 {
				d[0], d[1], d[2] = clamp8(r/a), clamp8(g/a), clamp8(b/a)
			}
			d[3] = clamp8(a)
		}
	}
	return dst
}

type contribution struct {
	i int
	w float32
}

// spans gives, for each destination index, the source indices it covers and
// their weights (summing to 1).
func spans(src, dst int) [][]contribution {
	out := make([][]contribution, dst)
	scale := float64(src) / float64(dst)
	for d := 0; d < dst; d++ {
		lo, hi := float64(d)*scale, float64(d+1)*scale
		if scale < 1 { // upscale: sample the nearest source pixel
			c := min(int((float64(d)+0.5)*scale), src-1)
			out[d] = []contribution{{c, 1}}
			continue
		}
		for s := int(lo); s < int(hi+0.999999) && s < src; s++ {
			cover := min(hi, float64(s+1)) - max(lo, float64(s))
			if cover > 0 {
				out[d] = append(out[d], contribution{s, float32(cover / scale)})
			}
		}
	}
	return out
}

func clamp8(v float32) uint8 {
	switch {
	case v <= 0:
		return 0
	case v >= 255:
		return 255
	}
	return uint8(v + 0.5)
}

// ErrNoRendition means a material has no such rendition.
var ErrNoRendition = errors.New("no such rendition")
