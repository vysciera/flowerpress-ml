package httpapi

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"image/gif"
	"image/png"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"neworigami/internal/store"
)

type processedImage struct {
	Width        int
	Height       int
	SizeBytes    int64
	Status       string
	SHA256       string
	ColorProfile string
	Derivatives  []store.ImageDerivative
	CapturedAt   string
	Camera       string
	Lens         string
	Exposure     string
	ISO          string
	Animated     bool
	FrameCount   int
	DurationMS   int
	PosterPath   string
}

func fileSHA256(path string) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer file.Close()
	hash := sha256.New()
	if _, err := io.Copy(hash, file); err != nil {
		return "", err
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}

func inspectImageFile(path string) (int, int, int64) {
	info, err := os.Stat(path)
	if err != nil {
		return 0, 0, 0
	}
	file, err := os.Open(path)
	if err != nil {
		return 0, 0, info.Size()
	}
	defer file.Close()
	config, _, err := image.DecodeConfig(file)
	if err == nil {
		return config.Width, config.Height, info.Size()
	}
	binary := magickBinary()
	if binary == "" {
		return 0, 0, info.Size()
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	output, identifyErr := exec.CommandContext(ctx, binary, "identify", "-format", "%w %h", path).Output()
	if identifyErr != nil {
		return 0, 0, info.Size()
	}
	var width, height int
	if _, scanErr := fmt.Sscanf(strings.TrimSpace(string(output)), "%d %d", &width, &height); scanErr != nil {
		return 0, 0, info.Size()
	}
	return width, height, info.Size()
}

func magickBinary() string {
	candidates := []string{}
	if configured := strings.TrimSpace(os.Getenv("IMAGEMAGICK_BIN")); configured != "" {
		candidates = append(candidates, configured)
	}
	candidates = append(candidates,
		"magick",
		"/opt/homebrew/bin/magick",
		"/usr/local/bin/magick",
		"/usr/bin/magick",
		"/opt/imagemagick/bin/magick",
	)
	for _, candidate := range candidates {
		if path, err := exec.LookPath(candidate); err == nil {
			return path
		}
		if filepath.IsAbs(candidate) {
			if info, err := os.Stat(candidate); err == nil && !info.IsDir() && info.Mode()&0o111 != 0 {
				return candidate
			}
		}
	}
	return ""
}

func contactSheetFont(binary string) string {
	if binary == "" {
		return ""
	}
	candidates := make([]string, 0, 16)
	if configured := strings.TrimSpace(os.Getenv("CONTACT_SHEET_FONT")); configured != "" {
		candidates = append(candidates, configured)
	}
	candidates = append(candidates,
		"/System/Library/Fonts/Courier.ttc",
		"/Library/Fonts/Courier New.ttf",
		"/usr/share/fonts/liberation/LiberationMono-Regular.ttf",
		"/usr/share/fonts/truetype/liberation/LiberationMono-Regular.ttf",
		"/usr/share/fonts/dejavu/DejaVuSansMono.ttf",
		"/usr/share/fonts/truetype/dejavu/DejaVuSansMono.ttf",
	)
	if fcMatch, err := exec.LookPath("fc-match"); err == nil {
		for _, family := range []string{"Courier", "Liberation Mono", "DejaVu Sans Mono"} {
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			output, matchErr := exec.CommandContext(ctx, fcMatch, "-f", "%{file}\n", family).Output()
			cancel()
			if matchErr == nil {
				if resolved := strings.TrimSpace(strings.SplitN(string(output), "\n", 2)[0]); resolved != "" {
					candidates = append(candidates, resolved)
				}
			}
		}
	}
	candidates = append(candidates, "Courier", "Liberation-Mono", "DejaVu-Sans-Mono")
	seen := map[string]bool{}
	for _, candidate := range candidates {
		candidate = strings.TrimSpace(candidate)
		if candidate == "" || seen[candidate] {
			continue
		}
		seen[candidate] = true
		if filepath.IsAbs(candidate) {
			if info, err := os.Stat(candidate); err != nil || info.IsDir() {
				continue
			}
		}
		if imageMagickFontUsable(binary, candidate) {
			return candidate
		}
	}
	return ""
}

func imageMagickFontUsable(binary, font string) bool {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, binary,
		"-background", "white", "-fill", "black", "-font", font,
		"-pointsize", "12", "label:neworigami", "null:",
	)
	return command.Run() == nil
}

func identifyColorProfile(binary, absolute string) string {
	if binary == "" {
		return "embedded profile preserved in original"
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	output, err := exec.CommandContext(ctx, binary, "identify", "-format", "%[colorspace]|%[profiles]", absolute).Output()
	if err != nil {
		return "embedded profile preserved in original"
	}
	value := strings.TrimSpace(string(output))
	if value == "|" || value == "" {
		return "unreported"
	}
	return value
}

func identifyEXIF(binary, absolute string) (capturedAt, camera, lens, exposure, iso string) {
	if binary == "" {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	format := "%[EXIF:DateTimeOriginal]|%[EXIF:Model]|%[EXIF:LensModel]|%[EXIF:ExposureTime]|%[EXIF:ISOSpeedRatings]"
	output, err := exec.CommandContext(ctx, binary, "identify", "-format", format, absolute).Output()
	if err != nil {
		return
	}
	parts := strings.SplitN(strings.TrimSpace(string(output)), "|", 5)
	for len(parts) < 5 {
		parts = append(parts, "")
	}
	return strings.TrimSpace(parts[0]), strings.TrimSpace(parts[1]), strings.TrimSpace(parts[2]), strings.TrimSpace(parts[3]), strings.TrimSpace(parts[4])
}

func (s *Server) gifPosterPath(relative string) string {
	base := strings.TrimSuffix(filepath.Base(relative), filepath.Ext(relative))
	return filepath.ToSlash(filepath.Join("derivatives", base+"-poster.png"))
}

func (s *Server) inspectGIF(relative, absolute string) (animated bool, frameCount, durationMS int, posterPath string) {
	file, err := os.Open(absolute)
	if err != nil {
		return false, 0, 0, ""
	}
	decoded, err := gif.DecodeAll(file)
	_ = file.Close()
	if err != nil || len(decoded.Image) == 0 {
		return false, 0, 0, ""
	}
	frameCount = len(decoded.Image)
	for _, delay := range decoded.Delay {
		durationMS += delay * 10
	}
	animated = frameCount > 1
	posterPath = s.gifPosterPath(relative)
	absolutePoster := filepath.Join(s.config.DataDir, "uploads", filepath.FromSlash(posterPath))
	if err := os.MkdirAll(filepath.Dir(absolutePoster), 0o755); err != nil {
		return animated, frameCount, durationMS, ""
	}
	canvas := image.NewRGBA(image.Rect(0, 0, decoded.Config.Width, decoded.Config.Height))
	draw.Draw(canvas, decoded.Image[0].Bounds(), decoded.Image[0], decoded.Image[0].Bounds().Min, draw.Src)
	poster, err := os.Create(absolutePoster)
	if err != nil {
		return animated, frameCount, durationMS, ""
	}
	if err := png.Encode(poster, canvas); err != nil {
		_ = poster.Close()
		_ = os.Remove(absolutePoster)
		return animated, frameCount, durationMS, ""
	}
	if err := poster.Close(); err != nil {
		_ = os.Remove(absolutePoster)
		return animated, frameCount, durationMS, ""
	}
	return animated, frameCount, durationMS, posterPath
}

func (s *Server) derivativePaths(relative string) []string {
	base := strings.TrimSuffix(filepath.Base(relative), filepath.Ext(relative))
	ext := strings.ToLower(filepath.Ext(relative))
	paths := make([]string, 0, 3)
	for _, width := range []int{640, 1280, 1920} {
		paths = append(paths, filepath.ToSlash(filepath.Join("derivatives", fmt.Sprintf("%s-%dw%s", base, width, ext))))
	}
	return paths
}

func (s *Server) removeDerivatives(items []store.ImageDerivative) {
	for _, item := range items {
		removeUpload(s.config.DataDir, item.Path)
	}
}

func (s *Server) removeProcessedImage(items []store.ImageDerivative, posterPath string) {
	s.removeDerivatives(items)
	removeUpload(s.config.DataDir, posterPath)
}

func (s *Server) processSavedImage(relative string) processedImage {
	s.imageQueue <- struct{}{}
	defer func() { <-s.imageQueue }()
	absolute := filepath.Join(s.config.DataDir, "uploads", filepath.FromSlash(relative))
	width, height, size := inspectImageFile(absolute)
	hash, _ := fileSHA256(absolute)
	binary := magickBinary()
	profile := identifyColorProfile(binary, absolute)
	capturedAt, camera, lens, exposure, iso := identifyEXIF(binary, absolute)
	result := processedImage{Width: width, Height: height, SizeBytes: size, Status: "ready", SHA256: hash, ColorProfile: profile, CapturedAt: capturedAt, Camera: camera, Lens: lens, Exposure: exposure, ISO: iso}
	isGIF := strings.EqualFold(filepath.Ext(relative), ".gif")
	if isGIF {
		result.Animated, result.FrameCount, result.DurationMS, result.PosterPath = s.inspectGIF(relative, absolute)
		if result.Animated {
			result.Status = "ready-animated"
		}
	}
	if binary == "" || width <= 0 || height <= 0 {
		if binary == "" {
			if result.Animated {
				result.Status = "ready-original-only-animated"
			} else {
				result.Status = "ready-original-only"
			}
		}
		return result
	}
	paths := s.derivativePaths(relative)
	for index, targetWidth := range []int{640, 1280, 1920} {
		if width <= targetWidth {
			continue
		}
		relativeTarget := paths[index]
		absoluteTarget := filepath.Join(s.config.DataDir, "uploads", filepath.FromSlash(relativeTarget))
		if err := os.MkdirAll(filepath.Dir(absoluteTarget), 0o755); err != nil {
			result.Status = "derivative-error"
			continue
		}
		// Originals are never rewritten. Animated GIF derivatives are coalesced and optimized so every frame is retained.
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		arguments := []string{absolute}
		if isGIF {
			arguments = append(arguments, "-coalesce")
		}
		arguments = append(arguments, "-auto-orient", "-resize", strconv.Itoa(targetWidth)+"x"+strconv.Itoa(targetWidth)+">", "+profile", "exif")
		if isGIF {
			arguments = append(arguments, "-layers", "Optimize")
		}
		arguments = append(arguments, absoluteTarget)
		command := exec.CommandContext(ctx, binary, arguments...)
		output, err := command.CombinedOutput()
		cancel()
		if err != nil {
			_ = output
			_ = os.Remove(absoluteTarget)
			result.Status = "derivative-error"
			continue
		}
		derivativeWidth, derivativeHeight, derivativeSize := inspectImageFile(absoluteTarget)
		if derivativeWidth <= 0 {
			derivativeWidth = targetWidth
		}
		result.Derivatives = append(result.Derivatives, store.ImageDerivative{Width: derivativeWidth, Height: derivativeHeight, Path: relativeTarget, SizeBytes: derivativeSize})
	}
	sort.Slice(result.Derivatives, func(i, j int) bool { return result.Derivatives[i].Width < result.Derivatives[j].Width })
	return result
}

func (s *Server) publicMediaAsset(asset store.MediaAsset) store.PublicMediaAsset {
	sources := make([]store.ImageDerivative, 0, len(asset.Derivatives))
	parts := make([]string, 0, len(asset.Derivatives))
	for _, source := range asset.Derivatives {
		source.URL = publicUploadURL(source.Path)
		sources = append(sources, source)
		parts = append(parts, fmt.Sprintf("%s %dw", source.URL, source.Width))
	}
	return store.PublicMediaAsset{
		ID: asset.ID, Path: asset.Path, URL: publicUploadURL(asset.Path), OriginalName: asset.OriginalName,
		Title: asset.Title, AltText: asset.AltText, Width: asset.Width, Height: asset.Height, SizeBytes: asset.SizeBytes,
		ProcessingStatus: asset.ProcessingStatus, SHA256: asset.SHA256, ColorProfile: asset.ColorProfile,
		Sources: sources, SrcSet: strings.Join(parts, ", "), Animated: asset.Animated, FrameCount: asset.FrameCount,
		DurationMS: asset.DurationMS, PosterURL: publicUploadURL(asset.PosterPath), CreatedAt: asset.CreatedAt, UpdatedAt: asset.UpdatedAt,
	}
}

func (s *Server) registerProcessedMedia(path, originalName, title, altText string) (store.MediaAsset, bool, error) {
	processed := s.processSavedImage(path)
	if processed.SHA256 != "" {
		if existing, err := s.store.MediaAssetByHash(processed.SHA256); err == nil && existing.Path != path {
			removeUpload(s.config.DataDir, path)
			s.removeProcessedImage(processed.Derivatives, processed.PosterPath)
			return existing, true, nil
		}
	}
	asset, err := s.store.UpsertMediaAsset(store.MediaAsset{
		Path: path, OriginalName: originalName, Title: title, AltText: altText, Width: processed.Width, Height: processed.Height,
		SizeBytes: processed.SizeBytes, ProcessingStatus: processed.Status, SHA256: processed.SHA256,
		ColorProfile: processed.ColorProfile, Derivatives: processed.Derivatives, Animated: processed.Animated,
		FrameCount: processed.FrameCount, DurationMS: processed.DurationMS, PosterPath: processed.PosterPath,
	})
	if err != nil {
		// The database is authoritative. A failed registration must not leave an
		// untracked original, responsive derivatives, or GIF poster behind.
		removeUpload(s.config.DataDir, path)
		s.removeProcessedImage(processed.Derivatives, processed.PosterPath)
		return store.MediaAsset{}, false, err
	}
	return asset, false, nil
}

func (s *Server) refreshMediaAsset(asset store.MediaAsset) (store.MediaAsset, error) {
	processed := s.processSavedImage(asset.Path)
	if processed.SizeBytes == 0 {
		return store.MediaAsset{}, errors.New("media file is missing")
	}
	return s.store.ReplaceMediaAssetFile(asset.ID, asset.OriginalName, processed.Width, processed.Height, processed.SizeBytes, processed.Status, processed.SHA256, processed.ColorProfile, processed.Derivatives, processed.Animated, processed.FrameCount, processed.DurationMS, processed.PosterPath)
}
