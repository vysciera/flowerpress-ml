package httpapi

import (
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"neworigami/internal/store"
)

func (s *Server) saveOptionalImage(form *multipart.Form, field, folder string) (string, error) {
	files := form.File[field]
	if len(files) == 0 || files[0].Size == 0 {
		return "", nil
	}
	path, err := s.saveImage(files[0], folder)
	if err != nil {
		return "", err
	}
	asset, _, err := s.registerProcessedMedia(path, files[0].Filename, "", "")
	if err != nil {
		removeUpload(s.config.DataDir, path)
		return "", err
	}
	return asset.Path, nil
}
func (s *Server) saveProjectImages(form *multipart.Form, metadata []store.ProjectImage) ([]store.ProjectImage, error) {
	files := append([]*multipart.FileHeader(nil), form.File["images"]...)
	files = append(files, form.File["image"]...)
	if len(metadata) != len(files) {
		return nil, errors.New("image metadata does not match the uploaded images")
	}
	images := make([]store.ProjectImage, 0, len(files))
	succeeded := false
	defer func() {
		if !succeeded {
			s.removeUnusedUploads(projectImagePaths(images))
		}
	}()
	for index, file := range files {
		if file.Size == 0 {
			continue
		}
		imagePath, err := s.saveImage(file, "projects")
		if err != nil {
			return nil, err
		}
		image := metadata[index]
		if image.ID == "" {
			image.ID = strings.ToLower(randomFilename())
		}
		asset, _, err := s.registerProcessedMedia(imagePath, file.Filename, image.Title, image.AltText)
		if err != nil {
			removeUpload(s.config.DataDir, imagePath)
			return nil, err
		}
		image.MediaID = asset.ID
		image.Path = asset.Path
		image.Width, image.Height, image.SizeBytes, image.ProcessingStatus = asset.Width, asset.Height, asset.SizeBytes, asset.ProcessingStatus
		image.SHA256, image.ColorProfile = asset.SHA256, asset.ColorProfile
		image.Animated, image.FrameCount, image.DurationMS, image.PosterPath = asset.Animated, asset.FrameCount, asset.DurationMS, asset.PosterPath
		absolute := filepath.Join(s.config.DataDir, "uploads", filepath.FromSlash(asset.Path))
		image.CapturedAt, image.Camera, image.Lens, image.Exposure, image.ISO = identifyEXIF(magickBinary(), absolute)
		useEXIFDate := strings.EqualFold(strings.TrimSpace(lastFormValue(form, "use_exif_dates")), "true") || strings.TrimSpace(lastFormValue(form, "use_exif_dates")) == "1"
		publishEXIF := strings.EqualFold(strings.TrimSpace(lastFormValue(form, "publish_exif")), "true") || strings.TrimSpace(lastFormValue(form, "publish_exif")) == "1"
		if useEXIFDate && image.Date == "" {
			image.Date = image.CapturedAt
		}
		if !publishEXIF {
			image.Camera = ""
			image.Lens = ""
			image.Exposure = ""
			image.ISO = ""
		}
		image.Derivatives = append([]store.ImageDerivative(nil), asset.Derivatives...)
		images = append(images, image)
	}
	succeeded = true
	return images, nil
}

func (s *Server) saveImage(header *multipart.FileHeader, folder string) (string, error) {
	if header == nil || header.Size <= 0 {
		return "", errors.New("image is empty")
	}
	if header.Size > s.config.MaxImageBytes {
		return "", fmt.Errorf("image exceeds the %s per-file limit", humanByteLimit(s.config.MaxImageBytes))
	}
	if s.config.MaxStorageBytes > 0 {
		used, err := directorySize(filepath.Join(s.config.DataDir, "uploads"))
		if err != nil {
			return "", errors.New("could not inspect available storage")
		}
		if used+header.Size > s.config.MaxStorageBytes {
			return "", errors.New("archive storage limit would be exceeded")
		}
	}
	file, err := header.Open()
	if err != nil {
		return "", errors.New("could not read image")
	}
	defer file.Close()
	head := make([]byte, 512)
	n, err := io.ReadFull(file, head)
	if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) {
		return "", errors.New("could not inspect image")
	}
	head = head[:n]
	contentType := http.DetectContentType(head)
	extensions := map[string]string{"image/jpeg": ".jpg", "image/png": ".png", "image/gif": ".gif", "image/webp": ".webp"}
	ext, ok := extensions[contentType]
	if !ok {
		return "", errors.New("image must be JPEG, PNG, GIF, or WebP")
	}
	name := randomFilename() + ext
	relative := filepath.ToSlash(filepath.Join(folder, name))
	absolute := filepath.Join(s.config.DataDir, "uploads", filepath.FromSlash(relative))
	if err := os.MkdirAll(filepath.Dir(absolute), 0o750); err != nil {
		return "", errors.New("could not create upload directory")
	}
	out, err := os.OpenFile(absolute, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o640)
	if err != nil {
		return "", errors.New("could not save image")
	}
	written := int64(0)
	cleanup := func() { _ = out.Close(); _ = os.Remove(absolute) }
	if count, err := out.Write(head); err != nil {
		cleanup()
		return "", errors.New("could not save image")
	} else {
		written += int64(count)
	}
	remaining := s.config.MaxImageBytes - written
	count, err := io.Copy(out, io.LimitReader(file, remaining+1))
	written += count
	if err != nil || written > s.config.MaxImageBytes {
		cleanup()
		if written > s.config.MaxImageBytes {
			return "", fmt.Errorf("image exceeds the %s per-file limit", humanByteLimit(s.config.MaxImageBytes))
		}
		return "", errors.New("could not save image")
	}
	if err := out.Close(); err != nil {
		_ = os.Remove(absolute)
		return "", errors.New("could not save image")
	}
	width, height, _ := inspectImageFile(absolute)
	if width <= 0 || height <= 0 {
		_ = os.Remove(absolute)
		return "", errors.New("uploaded file could not be decoded as an image")
	}
	pixels := int64(width) * int64(height)
	if pixels <= 0 || pixels > s.config.MaxImagePixels {
		_ = os.Remove(absolute)
		return "", fmt.Errorf("image dimensions exceed the %d megapixel limit", s.config.MaxImagePixels/1_000_000)
	}
	return relative, nil
}

func (s *Server) parseMultipart(w http.ResponseWriter, r *http.Request, maximum, memory int64, message string) bool {
	if maximum <= 0 {
		maximum = s.config.MaxUploadRequestBytes
	}
	r.Body = http.MaxBytesReader(w, r.Body, maximum)
	if err := r.ParseMultipartForm(memory); err != nil {
		var maxError *http.MaxBytesError
		if errors.As(err, &maxError) {
			writeError(w, http.StatusRequestEntityTooLarge, fmt.Sprintf("request exceeds the %s upload limit", humanByteLimit(maximum)))
		} else {
			writeError(w, http.StatusBadRequest, message)
		}
		return false
	}
	return true
}

func directorySize(root string) (int64, error) {
	var total int64
	err := filepath.WalkDir(root, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			if errors.Is(walkErr, os.ErrNotExist) {
				return nil
			}
			return walkErr
		}
		if entry.Type().IsRegular() {
			info, err := entry.Info()
			if err != nil {
				return err
			}
			total += info.Size()
		}
		return nil
	})
	if errors.Is(err, os.ErrNotExist) {
		return 0, nil
	}
	return total, err
}

func humanByteLimit(value int64) string {
	const megabyte = int64(1024 * 1024)
	if value%megabyte == 0 {
		return fmt.Sprintf("%d MB", value/megabyte)
	}
	return fmt.Sprintf("%d bytes", value)
}

func randomFilename() string {
	buf := make([]byte, 18)
	if _, err := rand.Read(buf); err != nil {
		panic(err)
	}
	return base64.RawURLEncoding.EncodeToString(buf)
}
func removeUpload(dataDir, relative string) {
	if relative == "" {
		return
	}
	_ = os.Remove(filepath.Join(dataDir, "uploads", filepath.FromSlash(relative)))
}
func (s *Server) removeUnusedUploads(paths []string) {
	for _, path := range paths {
		if s.store.IsMediaPathUsed(path) || s.store.IsProjectAssetPathUsed(path) {
			continue
		}
		asset, _ := s.store.MediaAssetByPath(path)
		removeUpload(s.config.DataDir, path)
		if deleted, err := s.store.DeleteMediaAsset(path); err == nil {
			s.removeDerivatives(deleted.Derivatives)
		} else {
			s.removeDerivatives(asset.Derivatives)
		}
	}
}

func removeUploads(dataDir string, paths []string) {
	for _, p := range paths {
		removeUpload(dataDir, p)
	}
}
func publicUploadURL(relative string) string {
	relative = filepath.ToSlash(strings.TrimSpace(relative))
	relative = strings.TrimPrefix(relative, "/")
	if relative == "" {
		return ""
	}
	return "/uploads/" + relative
}
