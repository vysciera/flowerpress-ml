package media

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	_ "image/gif"  // GIF headers
	_ "image/jpeg" // JPEG headers
	_ "image/png"  // PNG headers
	"io"
	"math"
	"os"
	"regexp"
	"strings"
)

// Facts are what can be derived from a material's bytes.
type Facts struct {
	Width       int
	Height      int
	DurationMS  int64
	Frames      int
	Pages       int
	Orientation int
	EXIF        map[string]string
}

// Inspect reads facts from an original. Unknown details are left zero;
// inspection never fails an upload that sniffed as an accepted type.
func Inspect(path, mime string) Facts {
	f := Facts{Orientation: 1}
	file, err := os.Open(path)
	if err != nil {
		return f
	}
	defer file.Close()
	switch mime {
	case "image/jpeg", "image/png", "image/gif":
		if cfg, _, err := image.DecodeConfig(file); err == nil {
			f.Width, f.Height = cfg.Width, cfg.Height
		}
		if mime == "image/jpeg" {
			_, _ = file.Seek(0, io.SeekStart)
			f.EXIF, f.Orientation = readJPEGExif(file)
		}
		if mime == "image/gif" {
			_, _ = file.Seek(0, io.SeekStart)
			f.Frames, f.DurationMS = gifTiming(file)
		}
	case "image/webp":
		f.Width, f.Height = webpSize(file)
	case "audio/wav":
		f.DurationMS = wavDuration(file)
	case "audio/flac":
		f.DurationMS = flacDuration(file)
	case "application/pdf":
		f.Pages = pdfPages(file)
	}
	// Orientations 5-8 swap the displayed axes.
	if f.Orientation >= 5 && f.Orientation <= 8 {
		f.Width, f.Height = f.Height, f.Width
	}
	return f
}

// EXIF (JPEG APP1, TIFF structure): the handful of tags Flowerpress shows.

var exifTags = map[uint16]string{
	0x010f: "make", 0x0110: "camera", 0x9003: "captured_at", 0xa434: "lens",
	0x829a: "exposure", 0x829d: "aperture", 0x8827: "iso", 0x920a: "focal_length",
}

func readJPEGExif(r io.Reader) (map[string]string, int) {
	br := bufio.NewReader(r)
	if b, _ := br.Peek(2); !bytes.Equal(b, []byte{0xff, 0xd8}) {
		return nil, 1
	}
	_, _ = br.Discard(2)
	for i := 0; i < 64; i++ {
		var marker [2]byte
		if _, err := io.ReadFull(br, marker[:]); err != nil || marker[0] != 0xff {
			return nil, 1
		}
		if marker[1] == 0xda || marker[1] == 0xd9 { // start of scan / end
			return nil, 1
		}
		var size uint16
		if err := binary.Read(br, binary.BigEndian, &size); err != nil || size < 2 {
			return nil, 1
		}
		if marker[1] != 0xe1 {
			if _, err := br.Discard(int(size) - 2); err != nil {
				return nil, 1
			}
			continue
		}
		segment := make([]byte, int(size)-2)
		if _, err := io.ReadFull(br, segment); err != nil {
			return nil, 1
		}
		if bytes.HasPrefix(segment, []byte("Exif\x00\x00")) {
			return parseTIFF(segment[6:])
		}
	}
	return nil, 1
}

func parseTIFF(b []byte) (map[string]string, int) {
	if len(b) < 8 {
		return nil, 1
	}
	var order binary.ByteOrder
	switch string(b[:2]) {
	case "II":
		order = binary.LittleEndian
	case "MM":
		order = binary.BigEndian
	default:
		return nil, 1
	}
	out := map[string]string{}
	orientation := 1
	var walk func(offset uint32, depth int)
	walk = func(offset uint32, depth int) {
		if depth > 2 || int(offset)+2 > len(b) {
			return
		}
		count := int(order.Uint16(b[offset:]))
		for i := 0; i < count; i++ {
			e := int(offset) + 2 + i*12
			if e+12 > len(b) {
				return
			}
			tag, typ, n := order.Uint16(b[e:]), order.Uint16(b[e+2:]), order.Uint32(b[e+4:])
			value := b[e+8 : e+12]
			if tag == 0x8769 { // Exif sub-IFD
				walk(order.Uint32(value), depth+1)
				continue
			}
			if tag == 0x0112 && typ == 3 {
				orientation = int(order.Uint16(value))
				continue
			}
			name, ok := exifTags[tag]
			if !ok {
				continue
			}
			if v := tiffValue(b, order, typ, n, value); v != "" {
				out[name] = v
			}
		}
	}
	walk(order.Uint32(b[4:]), 0)
	if out["make"] != "" && out["camera"] != "" && !strings.HasPrefix(strings.ToLower(out["camera"]), strings.ToLower(out["make"])) {
		out["camera"] = out["make"] + " " + out["camera"]
	}
	delete(out, "make")
	if orientation < 1 || orientation > 8 {
		orientation = 1
	}
	if len(out) == 0 {
		out = nil
	}
	return out, orientation
}

func tiffValue(b []byte, order binary.ByteOrder, typ uint16, n uint32, inline []byte) string {
	data := func(size uint32) []byte {
		if size <= 4 {
			return inline[:size]
		}
		off := order.Uint32(inline)
		if uint64(off)+uint64(size) > uint64(len(b)) {
			return nil
		}
		return b[off : off+size]
	}
	switch typ {
	case 2: // ASCII
		if n > 256 {
			return ""
		}
		return strings.TrimSpace(strings.TrimRight(string(data(n)), "\x00"))
	case 3: // SHORT
		if v := data(2); len(v) == 2 {
			return fmt.Sprint(order.Uint16(v))
		}
	case 4: // LONG
		if v := data(4); len(v) == 4 {
			return fmt.Sprint(order.Uint32(v))
		}
	case 5: // RATIONAL
		v := data(8)
		if len(v) != 8 {
			return ""
		}
		num, den := order.Uint32(v), order.Uint32(v[4:])
		if den == 0 {
			return ""
		}
		if num < den && num > 0 { // exposure-style fraction
			return fmt.Sprintf("%d/%d", 1, int(math.Round(float64(den)/float64(num))))
		}
		r := float64(num) / float64(den)
		if r == math.Trunc(r) {
			return fmt.Sprint(int64(r))
		}
		return fmt.Sprintf("%.1f", r)
	}
	return ""
}

// gifTiming counts frames and sums frame delays by walking GIF blocks,
// without decoding pixels.
func gifTiming(r io.Reader) (frames int, durationMS int64) {
	br := bufio.NewReader(r)
	header := make([]byte, 13)
	if _, err := io.ReadFull(br, header); err != nil {
		return 0, 0
	}
	skipColorTable := func(flags byte) bool {
		if flags&0x80 != 0 {
			_, err := br.Discard(3 << ((flags & 7) + 1))
			return err == nil
		}
		return true
	}
	skipSubBlocks := func() bool {
		for {
			n, err := br.ReadByte()
			if err != nil {
				return false
			}
			if n == 0 {
				return true
			}
			if _, err := br.Discard(int(n)); err != nil {
				return false
			}
		}
	}
	if !skipColorTable(header[10]) {
		return 0, 0
	}
	for i := 0; i < 1_000_000; i++ {
		b, err := br.ReadByte()
		if err != nil {
			return frames, durationMS
		}
		switch b {
		case 0x21: // extension
			label, err := br.ReadByte()
			if err != nil {
				return frames, durationMS
			}
			if label == 0xf9 { // graphic control: delay in centiseconds
				block := make([]byte, 6)
				if _, err := io.ReadFull(br, block); err != nil {
					return frames, durationMS
				}
				durationMS += int64(binary.LittleEndian.Uint16(block[2:4])) * 10
				if block[5] != 0 {
					skipSubBlocks()
				}
				continue
			}
			if !skipSubBlocks() {
				return frames, durationMS
			}
		case 0x2c: // image descriptor
			desc := make([]byte, 9)
			if _, err := io.ReadFull(br, desc); err != nil {
				return frames, durationMS
			}
			frames++
			if !skipColorTable(desc[8]) {
				return frames, durationMS
			}
			if _, err := br.ReadByte(); err != nil { // LZW minimum code size
				return frames, durationMS
			}
			if !skipSubBlocks() {
				return frames, durationMS
			}
		case 0x3b:
			return frames, durationMS
		default:
			return frames, durationMS
		}
	}
	return frames, durationMS
}

func webpSize(r io.Reader) (int, int) {
	head := make([]byte, 30)
	if _, err := io.ReadFull(r, head); err != nil {
		return 0, 0
	}
	switch string(head[12:16]) {
	case "VP8 ":
		return int(binary.LittleEndian.Uint16(head[26:]) & 0x3fff), int(binary.LittleEndian.Uint16(head[28:]) & 0x3fff)
	case "VP8L":
		bits := binary.LittleEndian.Uint32(head[21:])
		return int(bits&0x3fff) + 1, int((bits>>14)&0x3fff) + 1
	case "VP8X":
		w := int(head[24]) | int(head[25])<<8 | int(head[26])<<16
		h := int(head[27]) | int(head[28])<<8 | int(head[29])<<16
		return w + 1, h + 1
	}
	return 0, 0
}

func wavDuration(r io.Reader) int64 {
	br := bufio.NewReader(r)
	head := make([]byte, 12)
	if _, err := io.ReadFull(br, head); err != nil {
		return 0
	}
	var byteRate uint32
	for i := 0; i < 64; i++ {
		chunk := make([]byte, 8)
		if _, err := io.ReadFull(br, chunk); err != nil {
			return 0
		}
		size := binary.LittleEndian.Uint32(chunk[4:])
		switch string(chunk[:4]) {
		case "fmt ":
			body := make([]byte, size)
			if _, err := io.ReadFull(br, body); err != nil || len(body) < 12 {
				return 0
			}
			byteRate = binary.LittleEndian.Uint32(body[8:])
		case "data":
			if byteRate == 0 {
				return 0
			}
			return int64(size) * 1000 / int64(byteRate)
		default:
			if _, err := br.Discard(int(size + size&1)); err != nil {
				return 0
			}
		}
	}
	return 0
}

func flacDuration(r io.Reader) int64 {
	head := make([]byte, 4+4+34)
	if _, err := io.ReadFull(r, head); err != nil || string(head[:4]) != "fLaC" || head[4]&0x7f != 0 {
		return 0
	}
	info := head[8:]
	rate := uint64(info[10])<<12 | uint64(info[11])<<4 | uint64(info[12])>>4
	samples := uint64(info[13]&0x0f)<<32 | uint64(binary.BigEndian.Uint32(info[14:18]))
	if rate == 0 {
		return 0
	}
	return int64(samples * 1000 / rate)
}

var pdfPage = regexp.MustCompile(`/Type\s*/Page[^s]`)

func pdfPages(r io.Reader) int {
	data, err := io.ReadAll(io.LimitReader(r, 64<<20))
	if err != nil {
		return 0
	}
	return len(pdfPage.FindAllIndex(data, -1))
}
