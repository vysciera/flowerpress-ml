package httpapi

import (
	"archive/zip"
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"neworigami/internal/store"
)

type projectAssetInput struct {
	ID              string `json:"id,omitempty"`
	ReplaceID       string `json:"replace_id,omitempty"`
	Title           string `json:"title,omitempty"`
	Date            string `json:"date,omitempty"`
	Description     string `json:"description,omitempty"`
	Creator         string `json:"creator,omitempty"`
	DisplayMode     string `json:"display_mode,omitempty"`
	DownloadEnabled bool   `json:"download_enabled"`
}

type reusedProjectAssetInput struct {
	ProjectID       int64  `json:"project_id"`
	AssetID         string `json:"asset_id"`
	Title           string `json:"title,omitempty"`
	Date            string `json:"date,omitempty"`
	Description     string `json:"description,omitempty"`
	Creator         string `json:"creator,omitempty"`
	DisplayMode     string `json:"display_mode,omitempty"`
	DownloadEnabled bool   `json:"download_enabled"`
}

func cleanAssetInput(input projectAssetInput) (store.ProjectAsset, error) {
	if len(input.Title) > 240 || len(input.Date) > 120 || len(input.Description) > 10000 || len(input.Creator) > 240 {
		return store.ProjectAsset{}, errors.New("an asset field is too long")
	}
	a := store.ProjectAsset{ID: strings.TrimSpace(input.ID), Title: strings.TrimSpace(input.Title), Date: strings.TrimSpace(input.Date), Description: strings.TrimSpace(input.Description), Creator: strings.TrimSpace(input.Creator), DisplayMode: strings.TrimSpace(input.DisplayMode), DownloadEnabled: input.DownloadEnabled}
	a.ReplacementFor = strings.TrimSpace(input.ReplaceID)
	a.Normalize()
	return a, nil
}

func retainedProjectAssets(form *multipart.Form, existing []store.ProjectAsset) ([]store.ProjectAsset, error) {
	values := form.Value["existing_assets"]
	if len(values) == 0 {
		return append([]store.ProjectAsset(nil), existing...), nil
	}
	var inputs []projectAssetInput
	if err := json.Unmarshal([]byte(values[len(values)-1]), &inputs); err != nil {
		return nil, errors.New("existing asset data is invalid")
	}
	available := map[string]store.ProjectAsset{}
	for _, a := range existing {
		available[a.ID] = a
	}
	out := make([]store.ProjectAsset, 0, len(inputs))
	seen := map[string]bool{}
	for _, input := range inputs {
		old, ok := available[input.ID]
		if !ok {
			return nil, errors.New("one or more retained files do not belong to this project")
		}
		if seen[old.ID] {
			continue
		}
		meta, err := cleanAssetInput(input)
		if err != nil {
			return nil, err
		}
		old.Title = meta.Title
		old.Date = meta.Date
		old.Description = meta.Description
		old.Creator = meta.Creator
		old.DisplayMode = meta.DisplayMode
		old.DownloadEnabled = meta.DownloadEnabled
		old.UpdatedAt = time.Now().UTC()
		old.Normalize()
		out = append(out, old)
		seen[old.ID] = true
	}
	return out, nil
}

func (s *Server) reusedProjectAssets(form *multipart.Form) ([]store.ProjectAsset, error) {
	values := form.Value["library_assets"]
	if len(values) == 0 || strings.TrimSpace(values[len(values)-1]) == "" {
		return nil, nil
	}
	var inputs []reusedProjectAssetInput
	if err := json.Unmarshal([]byte(values[len(values)-1]), &inputs); err != nil {
		return nil, errors.New("existing media file data is invalid")
	}
	out := make([]store.ProjectAsset, 0, len(inputs))
	seen := map[string]bool{}
	now := time.Now().UTC()
	for _, input := range inputs {
		key := strconv.FormatInt(input.ProjectID, 10) + ":" + strings.TrimSpace(input.AssetID)
		if input.ProjectID < 1 || strings.TrimSpace(input.AssetID) == "" || seen[key] {
			continue
		}
		source, err := s.store.ProjectAssetByID(input.ProjectID, strings.TrimSpace(input.AssetID))
		if err != nil {
			return nil, errors.New("one or more selected media files are unavailable")
		}
		meta, err := cleanAssetInput(projectAssetInput{Title: input.Title, Date: input.Date, Description: input.Description, Creator: input.Creator, DisplayMode: input.DisplayMode, DownloadEnabled: input.DownloadEnabled})
		if err != nil {
			return nil, err
		}
		asset := source
		asset.ID = strings.ToLower(randomFilename())
		asset.Title = meta.Title
		asset.Date = meta.Date
		asset.Description = meta.Description
		asset.Creator = meta.Creator
		asset.DisplayMode = meta.DisplayMode
		asset.DownloadEnabled = meta.DownloadEnabled
		asset.Versions = nil
		asset.ReplacementFor = ""
		asset.CreatedAt = now
		asset.UpdatedAt = now
		asset.Normalize()
		out = append(out, asset)
		seen[key] = true
	}
	return out, nil
}

func newProjectAssetMetadata(form *multipart.Form) ([]projectAssetInput, error) {
	files := form.File["assets"]
	values := form.Value["new_asset_metadata"]
	if len(values) == 0 || strings.TrimSpace(values[len(values)-1]) == "" {
		out := make([]projectAssetInput, len(files))
		for i := range out {
			out[i].DownloadEnabled = true
		}
		return out, nil
	}
	var out []projectAssetInput
	if json.Unmarshal([]byte(values[len(values)-1]), &out) != nil {
		return nil, errors.New("new asset metadata is invalid")
	}
	if len(out) != len(files) {
		return nil, errors.New("new asset metadata does not match uploaded files")
	}
	return out, nil
}

type detectedAsset struct {
	Kind, Format, MIME string
	PageCount          int
	TextPreview        string
}

func detectAsset(path, original string) (detectedAsset, error) {
	ext := strings.ToLower(filepath.Ext(original))
	file, err := os.Open(path)
	if err != nil {
		return detectedAsset{}, err
	}
	data, readErr := io.ReadAll(io.LimitReader(file, 8192))
	file.Close()
	if readErr != nil {
		return detectedAsset{}, readErr
	}
	switch ext {
	case ".zip":
		if _, err := zip.OpenReader(path); err != nil {
			return detectedAsset{}, errors.New("ZIP archive is invalid")
		}
		return detectedAsset{Kind: store.AssetKindArchive, Format: "zip", MIME: "application/zip"}, nil
	case ".odt":
		zr, err := zip.OpenReader(path)
		if err != nil {
			return detectedAsset{}, errors.New("ODT file is invalid")
		}
		defer zr.Close()
		valid := false
		for _, f := range zr.File {
			if f.Name == "mimetype" {
				rc, _ := f.Open()
				b, _ := io.ReadAll(io.LimitReader(rc, 128))
				rc.Close()
				valid = strings.TrimSpace(string(b)) == "application/vnd.oasis.opendocument.text"
				break
			}
		}
		if !valid {
			return detectedAsset{}, errors.New("ODT file is invalid")
		}
		return detectedAsset{Kind: store.AssetKindDocument, Format: "odt", MIME: "application/vnd.oasis.opendocument.text"}, nil
	case ".pdf":
		if !bytes.HasPrefix(data, []byte("%PDF-")) {
			return detectedAsset{}, errors.New("PDF file is invalid")
		}
		return detectedAsset{Kind: store.AssetKindDocument, Format: "pdf", MIME: "application/pdf", PageCount: pdfPageCount(path)}, nil
	case ".txt":
		preview, err := validateTextAsset(path, 12000)
		if err != nil {
			return detectedAsset{}, err
		}
		return detectedAsset{Kind: store.AssetKindText, Format: "txt", MIME: "text/plain; charset=utf-8", TextPreview: preview}, nil
	case ".wav":
		if len(data) < 12 || string(data[:4]) != "RIFF" || string(data[8:12]) != "WAVE" {
			return detectedAsset{}, errors.New("WAV file is invalid")
		}
		return detectedAsset{Kind: store.AssetKindAudio, Format: "wav", MIME: "audio/wav"}, nil
	case ".flac":
		if len(data) < 4 || string(data[:4]) != "fLaC" {
			return detectedAsset{}, errors.New("FLAC file is invalid")
		}
		return detectedAsset{Kind: store.AssetKindAudio, Format: "flac", MIME: "audio/flac"}, nil
	case ".mp3":
		valid := len(data) > 3 && (string(data[:3]) == "ID3" || (data[0] == 0xff && data[1]&0xe0 == 0xe0))
		if !valid {
			return detectedAsset{}, errors.New("MP3 file is invalid")
		}
		return detectedAsset{Kind: store.AssetKindAudio, Format: "mp3", MIME: "audio/mpeg"}, nil
	default:
		return detectedAsset{}, errors.New("file must be ZIP, MP3, WAV, FLAC, PDF, ODT, or TXT")
	}
}

func validateTextAsset(path string, previewLimit int) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer file.Close()
	reader := bufio.NewReaderSize(file, 64<<10)
	var preview strings.Builder
	for {
		r, size, err := reader.ReadRune()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil || r == utf8.RuneError && size == 1 || r == 0 {
			return "", errors.New("text file must be UTF-8 plain text")
		}
		if preview.Len() < previewLimit {
			remaining := previewLimit - preview.Len()
			encoded := string(r)
			if len(encoded) <= remaining {
				preview.WriteString(encoded)
			}
		}
	}
	return preview.String(), nil
}

func pdfInfoBinary() string {
	candidates := []string{
		strings.TrimSpace(os.Getenv("PDFINFO_BIN")),
		"pdfinfo",
		"/opt/homebrew/bin/pdfinfo",
		"/usr/local/bin/pdfinfo",
		"/usr/bin/pdfinfo",
	}
	for _, candidate := range candidates {
		if candidate == "" {
			continue
		}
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

func pdfPageCount(path string) int {
	binary := pdfInfoBinary()
	if binary == "" {
		return 0
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, binary, path).Output()
	if err != nil {
		return 0
	}
	scanner := bufio.NewScanner(bytes.NewReader(out))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if strings.HasPrefix(line, "Pages:") {
			n, _ := strconv.Atoi(strings.TrimSpace(strings.TrimPrefix(line, "Pages:")))
			return n
		}
	}
	return 0
}
func ffprobeDuration(path string) float64 {
	b, err := exec.LookPath("ffprobe")
	if err != nil {
		return 0
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, b, "-v", "error", "-show_entries", "format=duration", "-of", "default=noprint_wrappers=1:nokey=1", path).Output()
	if err != nil {
		return 0
	}
	v, _ := strconv.ParseFloat(strings.TrimSpace(string(out)), 64)
	return v
}
func makePlaybackCopy(source, target string) error {
	b, err := exec.LookPath("ffmpeg")
	if err != nil {
		return errors.New("audio processor unavailable")
	}
	if err := os.MkdirAll(filepath.Dir(target), 0750); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, b, "-nostdin", "-v", "error", "-i", source, "-map_metadata", "-1", "-vn", "-codec:a", "libmp3lame", "-q:a", "3", "-y", target)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("audio conversion failed: %s", strings.TrimSpace(string(out)))
	}
	return nil
}

func makeWaveform(source, target string) error {
	b, err := exec.LookPath("ffmpeg")
	if err != nil {
		return errors.New("audio processor unavailable")
	}
	if err := os.MkdirAll(filepath.Dir(target), 0750); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	filter := "aformat=channel_layouts=mono,showwavespic=s=1400x160:colors=black"
	cmd := exec.CommandContext(ctx, b, "-nostdin", "-v", "error", "-i", source, "-filter_complex", filter, "-frames:v", "1", "-y", target)
	if out, err := cmd.CombinedOutput(); err != nil {
		_ = os.Remove(target)
		return fmt.Errorf("waveform generation failed: %s", strings.TrimSpace(string(out)))
	}
	return nil
}

func (s *Server) saveProjectAssets(form *multipart.Form, metadata []projectAssetInput) ([]store.ProjectAsset, error) {
	files := form.File["assets"]
	if len(files) != len(metadata) {
		return nil, errors.New("asset metadata does not match uploaded files")
	}
	out := make([]store.ProjectAsset, 0, len(files))
	for i, h := range files {
		a, err := s.saveProjectAsset(h, metadata[i])
		if err != nil {
			s.removeUnusedUploads(assetPaths(out))
			return nil, err
		}
		out = append(out, a)
	}
	return out, nil
}

func (s *Server) saveProjectAsset(header *multipart.FileHeader, input projectAssetInput) (store.ProjectAsset, error) {
	if header == nil || header.Size <= 0 {
		return store.ProjectAsset{}, errors.New("file is empty")
	}
	limit := s.config.MaxAssetBytes
	if limit <= 0 {
		limit = 500 << 20
	}
	if header.Size > limit {
		return store.ProjectAsset{}, fmt.Errorf("file exceeds the %s limit", humanByteLimit(limit))
	}
	if used, err := directorySize(filepath.Join(s.config.DataDir, "uploads")); err != nil || used+header.Size > s.config.MaxStorageBytes {
		return store.ProjectAsset{}, errors.New("archive storage limit would be exceeded")
	}
	ext := strings.ToLower(filepath.Ext(header.Filename))
	relative := filepath.ToSlash(filepath.Join("assets", randomFilename()+ext))
	absolute := filepath.Join(s.config.DataDir, "uploads", filepath.FromSlash(relative))
	if err := os.MkdirAll(filepath.Dir(absolute), 0750); err != nil {
		return store.ProjectAsset{}, err
	}
	src, err := header.Open()
	if err != nil {
		return store.ProjectAsset{}, err
	}
	defer src.Close()
	dst, err := os.OpenFile(absolute, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0640)
	if err != nil {
		return store.ProjectAsset{}, err
	}
	written, copyErr := io.Copy(dst, io.LimitReader(src, limit+1))
	closeErr := dst.Close()
	if copyErr != nil || closeErr != nil || written > limit {
		os.Remove(absolute)
		return store.ProjectAsset{}, errors.New("could not save file")
	}
	detected, err := detectAsset(absolute, header.Filename)
	if err != nil {
		os.Remove(absolute)
		return store.ProjectAsset{}, err
	}
	hash, err := fileSHA256(absolute)
	if err != nil {
		os.Remove(absolute)
		return store.ProjectAsset{}, err
	}
	if duplicate, ok := s.store.ProjectAssetByHash(hash); ok {
		os.Remove(absolute)
		relative = duplicate.Path
		absolute = filepath.Join(s.config.DataDir, "uploads", filepath.FromSlash(relative))
	}
	meta, err := cleanAssetInput(input)
	if err != nil {
		return store.ProjectAsset{}, err
	}
	now := time.Now().UTC()
	meta.ID = strings.ToLower(randomFilename())
	meta.ReplacementFor = strings.TrimSpace(input.ReplaceID)
	meta.Kind = detected.Kind
	meta.Format = detected.Format
	meta.OriginalName = filepath.Base(header.Filename)
	if strings.TrimSpace(input.Title) == "" {
		meta.Title = meta.OriginalName
	}
	meta.Path = relative
	meta.MIMEType = detected.MIME
	meta.SizeBytes = written
	meta.SHA256 = hash
	meta.PageCount = detected.PageCount
	meta.TextPreview = detected.TextPreview
	meta.CreatedAt = now
	meta.UpdatedAt = now
	meta.ProcessingState = "ready"
	if meta.Kind == store.AssetKindAudio {
		meta.DurationSeconds = ffprobeDuration(absolute)
		if detected.Format == "mp3" {
			meta.PlaybackPath = relative
			meta.PlaybackMIME = "audio/mpeg"
		} else {
			playRel := filepath.ToSlash(filepath.Join("audio", randomFilename()+".mp3"))
			playAbs := filepath.Join(s.config.DataDir, "uploads", filepath.FromSlash(playRel))
			if err := makePlaybackCopy(absolute, playAbs); err != nil {
				meta.ProcessingState = "original-only"
			} else {
				meta.PlaybackPath = playRel
				meta.PlaybackMIME = "audio/mpeg"
			}
		}
		waveRel := filepath.ToSlash(filepath.Join("audio", randomFilename()+"-waveform.png"))
		waveAbs := filepath.Join(s.config.DataDir, "uploads", filepath.FromSlash(waveRel))
		if err := makeWaveform(absolute, waveAbs); err == nil {
			meta.WaveformPath = waveRel
		}
	}
	meta.Normalize()
	return meta, nil
}

func mergeProjectAssets(existing, retained, uploaded []store.ProjectAsset) ([]store.ProjectAsset, error) {
	replacements := map[string]store.ProjectAsset{}
	newAssets := make([]store.ProjectAsset, 0, len(uploaded))
	for _, asset := range uploaded {
		if asset.ReplacementFor == "" {
			newAssets = append(newAssets, asset)
			continue
		}
		if _, duplicate := replacements[asset.ReplacementFor]; duplicate {
			return nil, errors.New("a file can only be replaced once per save")
		}
		replacements[asset.ReplacementFor] = asset
	}
	existingByID := make(map[string]store.ProjectAsset, len(existing))
	for _, asset := range existing {
		existingByID[asset.ID] = asset
	}
	out := make([]store.ProjectAsset, 0, len(retained)+len(newAssets))
	usedReplacement := map[string]bool{}
	for _, retainedAsset := range retained {
		replacement, replacing := replacements[retainedAsset.ID]
		if !replacing {
			out = append(out, retainedAsset)
			continue
		}
		old, ok := existingByID[retainedAsset.ID]
		if !ok {
			return nil, errors.New("replacement target does not belong to this project")
		}
		replacement.ID = old.ID
		replacement.CreatedAt = old.CreatedAt
		replacement.Title = retainedAsset.Title
		replacement.Date = retainedAsset.Date
		replacement.Description = retainedAsset.Description
		replacement.Creator = retainedAsset.Creator
		replacement.DisplayMode = retainedAsset.DisplayMode
		replacement.DownloadEnabled = retainedAsset.DownloadEnabled
		replacement.Versions = append(append([]store.ProjectAssetVersion(nil), old.Versions...), old.Version())
		replacement.ReplacementFor = ""
		replacement.Normalize()
		out = append(out, replacement)
		usedReplacement[old.ID] = true
	}
	for target := range replacements {
		if !usedReplacement[target] {
			return nil, errors.New("replacement target must be retained in the project")
		}
	}
	for _, asset := range newAssets {
		asset.ReplacementFor = ""
		asset.Normalize()
		out = append(out, asset)
	}
	return out, nil
}

func (s *Server) assetAccess(r *http.Request, p store.Project) bool {
	owner, review, readable := s.canReadProject(r, p)
	if !readable {
		return false
	}
	display := p
	if !owner && !review {
		display = p.PublishedCopy()
	}
	return strings.TrimSpace(display.PasswordHash) == "" || owner || review || s.sessions.HasProjectAccess(r, p.ID)
}

func (s *Server) projectAsset(w http.ResponseWriter, r *http.Request) (store.Project, store.ProjectAsset, bool) {
	p, _, ok := s.projectFromPath(w, r)
	if !ok {
		return store.Project{}, store.ProjectAsset{}, false
	}
	owner, review, _ := s.canReadProject(r, p)
	if !s.assetAccess(r, p) {
		writeError(w, http.StatusNotFound, "file not found")
		return store.Project{}, store.ProjectAsset{}, false
	}
	display := p
	if !owner && !review {
		display = p.PublishedCopy()
	}
	assetID := strings.TrimSpace(r.PathValue("asset"))
	for _, a := range display.Assets {
		if a.ID == assetID {
			a.Normalize()
			return display, a, true
		}
	}
	{
		writeError(w, http.StatusNotFound, "file not found")
		return store.Project{}, store.ProjectAsset{}, false
	}
}
func (s *Server) serveProjectAsset(w http.ResponseWriter, r *http.Request) {
	_, a, ok := s.projectAsset(w, r)
	if !ok {
		return
	}
	if (a.Format == "zip" || a.Format == "odt") && strings.HasSuffix(r.URL.Path, "/content") {
		writeError(w, http.StatusBadRequest, "this file is download only")
		return
	}
	s.serveAssetPath(w, r, a, a.Path, false)
}
func (s *Server) downloadProjectAsset(w http.ResponseWriter, r *http.Request) {
	_, a, ok := s.projectAsset(w, r)
	if !ok {
		return
	}
	if !a.DownloadEnabled {
		writeError(w, http.StatusForbidden, "download is disabled")
		return
	}
	s.serveAssetPath(w, r, a, a.Path, true)
}
func (s *Server) playProjectAsset(w http.ResponseWriter, r *http.Request) {
	_, a, ok := s.projectAsset(w, r)
	if !ok {
		return
	}
	if a.Kind != store.AssetKindAudio || a.PlaybackPath == "" {
		writeError(w, http.StatusNotFound, "playback unavailable")
		return
	}
	copy := a
	copy.MIMEType = a.PlaybackMIME
	s.serveAssetPath(w, r, copy, a.PlaybackPath, false)
}
func (s *Server) waveformProjectAsset(w http.ResponseWriter, r *http.Request) {
	_, a, ok := s.projectAsset(w, r)
	if !ok {
		return
	}
	if a.Kind != store.AssetKindAudio || a.WaveformPath == "" {
		writeError(w, http.StatusNotFound, "waveform unavailable")
		return
	}
	copy := a
	copy.MIMEType = "image/png"
	s.serveAssetPath(w, r, copy, a.WaveformPath, false)
}

func (s *Server) serveAssetPath(w http.ResponseWriter, r *http.Request, a store.ProjectAsset, relative string, download bool) {
	absolute := filepath.Join(s.config.DataDir, "uploads", filepath.FromSlash(relative))
	f, err := os.Open(absolute)
	if err != nil {
		writeError(w, http.StatusNotFound, "file not found")
		return
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		writeError(w, http.StatusNotFound, "file not found")
		return
	}
	w.Header().Set("Content-Type", a.MIMEType)
	w.Header().Set("Accept-Ranges", "bytes")
	w.Header().Set("Cache-Control", "private, no-store")
	if a.Format == "pdf" {
		w.Header().Set("X-Frame-Options", "SAMEORIGIN")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'self'; sandbox")
	}
	if download {
		w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", safeDownloadName(a.OriginalName)))
	} else if a.Format == "pdf" {
		w.Header().Set("Content-Disposition", fmt.Sprintf("inline; filename=%q", safeDownloadName(a.OriginalName)))
	}
	http.ServeContent(w, r, a.OriginalName, info.ModTime(), f)
}
func safeDownloadName(value string) string {
	value = filepath.Base(strings.ReplaceAll(value, "\x00", ""))
	if value == "." || value == "" {
		return "download"
	}
	return value
}

func hashBytes(data []byte) string { sum := sha256.Sum256(data); return hex.EncodeToString(sum[:]) }
