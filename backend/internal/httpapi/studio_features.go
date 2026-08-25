package httpapi

import (
	"archive/zip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"neworigami/internal/store"
)

func (s *Server) studioRoutes() {
	s.mux.HandleFunc("GET /api/account/static-export", s.requireUser(s.staticExport))
	s.mux.HandleFunc("POST /api/account/restore-rehearsal", s.requireCSRF(s.requireUser(s.restoreRehearsal)))
	s.mux.HandleFunc("GET /api/account/manifest", s.requireUser(s.archiveManifest))
	s.mux.HandleFunc("GET /api/settings", s.publicSettings)
	s.mux.HandleFunc("GET /api/account/settings/site", s.requireUser(s.getSiteSettings))
	s.mux.HandleFunc("PUT /api/account/settings/site", s.requireCSRF(s.requireUser(s.updateSiteSettings)))
	s.mux.HandleFunc("PUT /api/account/settings/project-index-layout", s.requireCSRF(s.requireUser(s.updateProjectIndexLayout)))
	s.mux.HandleFunc("GET /api/account/contact-sheet-presets", s.requireUser(s.getContactSheetPresets))
	s.mux.HandleFunc("PUT /api/account/contact-sheet-presets", s.requireCSRF(s.requireUser(s.updateContactSheetPresets)))
	s.listeningRoutes()
}

func (s *Server) saveImageFromPath(source string, header *multipart.FileHeader, folder string) (string, error) {
	f, err := os.Open(source)
	if err != nil {
		return "", err
	}
	defer f.Close()
	head := make([]byte, 512)
	n, _ := io.ReadFull(f, head)
	head = head[:n]
	contentType := http.DetectContentType(head)
	exts := map[string]string{"image/jpeg": ".jpg", "image/png": ".png", "image/gif": ".gif", "image/webp": ".webp"}
	ext, ok := exts[contentType]
	if !ok {
		return "", errors.New("unsupported image")
	}
	relative := filepath.ToSlash(filepath.Join(folder, randomFilename()+ext))
	absolute := filepath.Join(s.config.DataDir, "uploads", filepath.FromSlash(relative))
	if err := os.MkdirAll(filepath.Dir(absolute), 0750); err != nil {
		return "", err
	}
	out, err := os.OpenFile(absolute, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0640)
	if err != nil {
		return "", err
	}
	if _, err := out.Write(head); err != nil {
		out.Close()
		os.Remove(absolute)
		return "", err
	}
	if _, err := io.Copy(out, io.LimitReader(f, s.config.MaxImageBytes-int64(len(head))+1)); err != nil {
		out.Close()
		os.Remove(absolute)
		return "", err
	}
	out.Close()
	w, h, _ := inspectImageFile(absolute)
	if w <= 0 || h <= 0 || int64(w)*int64(h) > s.config.MaxImagePixels {
		os.Remove(absolute)
		return "", errors.New("invalid image dimensions")
	}
	return relative, nil
}

func (s *Server) archiveManifest(w http.ResponseWriter, _ *http.Request, _ store.User) {
	manifest, err := s.buildManifest()
	if err != nil {
		s.internalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, manifest)
}
func (s *Server) buildManifest() (map[string]any, error) {
	files := map[string]string{}
	root := filepath.Join(s.config.DataDir, "uploads")
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.Type().IsRegular() {
			return nil
		}
		rel, _ := filepath.Rel(root, path)
		sum, err := fileSHA256(path)
		if err != nil {
			return err
		}
		files[filepath.ToSlash(rel)] = sum
		return nil
	})
	if errors.Is(err, os.ErrNotExist) {
		err = nil
	}
	if err != nil {
		return nil, err
	}
	projects := s.store.Projects(true)
	return map[string]any{"version": 1, "created_at": time.Now().UTC(), "application_version": s.config.Version, "project_count": len(projects), "media_count": len(s.store.MediaAssets()), "files": files}, nil
}

func (s *Server) staticExport(w http.ResponseWriter, r *http.Request, _ store.User) {
	tmp, err := os.CreateTemp("", "neworigami-static-export-*.zip")
	if err != nil {
		s.internalError(w, err)
		return
	}
	name := tmp.Name()
	defer os.Remove(name)

	zw := zip.NewWriter(tmp)
	manifestFiles := map[string]string{}
	writeText := func(path, contents string) error {
		entry, err := zw.Create(filepath.ToSlash(path))
		if err != nil {
			return err
		}
		data := []byte(contents)
		if _, err := entry.Write(data); err != nil {
			return err
		}
		manifestFiles[filepath.ToSlash(path)] = checksumBytes(data)
		return nil
	}
	copyFile := func(source, target string) error {
		file, err := os.Open(source)
		if err != nil {
			return err
		}
		defer file.Close()
		entry, err := zw.Create(filepath.ToSlash(target))
		if err != nil {
			return err
		}
		hash := sha256.New()
		if _, err := io.Copy(io.MultiWriter(entry, hash), file); err != nil {
			return err
		}
		manifestFiles[filepath.ToSlash(target)] = hex.EncodeToString(hash.Sum(nil))
		return nil
	}

	projects := s.store.Projects(false)
	publicProjects := make([]store.Project, 0, len(projects))
	for _, project := range projects {
		published := project.PublishedCopy()
		if strings.TrimSpace(published.PasswordHash) == "" {
			publicProjects = append(publicProjects, published)
		}
	}
	exhibitions := s.store.Exhibitions(false)
	about := s.store.About().Public()
	settings := s.store.Settings()
	aboutPublic := store.NormalizeAboutVisibility(about.Visibility) == store.VisibilityPublic

	rootNav := `<nav><a href="index.html">archive</a>`
	nestedNav := `<nav><a href="../index.html">archive</a>`
	if aboutPublic {
		rootNav += ` · <a href="about.html">about</a>`
		nestedNav += ` · <a href="../about.html">about</a>`
	}
	if len(exhibitions) > 0 {
		rootNav += ` · <a href="exhibitions/index.html">exhibitions</a>`
		nestedNav += ` · <a href="../exhibitions/index.html">exhibitions</a>`
	}
	rootNav += `</nav>`
	nestedNav += `</nav>`
	pageStart := func(title, nav string) string {
		return `<!doctype html><html><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><link rel="stylesheet" href="` + map[bool]string{true: "../style.css", false: "style.css"}[strings.Contains(nav, "../")] + `"><title>` + html.EscapeString(title) + `</title></head><body>` + nav
	}
	projectKey := func(project store.PublicProject) string {
		if strings.TrimSpace(project.Slug) != "" {
			return project.Slug
		}
		return project.ResourceName
	}
	publicImagePath := func(image *store.PublicProjectImage) string {
		if image == nil {
			return ""
		}
		return filepath.ToSlash(strings.TrimPrefix(image.URL, "/uploads/"))
	}

	var index strings.Builder
	index.WriteString(pageStart(settings.SiteTitle, rootNav))
	index.WriteString(`<header><h1>` + html.EscapeString(settings.SiteTitle) + `</h1></header>`)
	if settings.Intro != "" {
		index.WriteString("<p>" + html.EscapeString(settings.Intro) + "</p>")
	}
	for _, project := range publicProjects {
		pub := project.Public()
		index.WriteString(`<article><h2><a href="projects/` + html.EscapeString(projectKey(pub)) + `.html">` + html.EscapeString(pub.Title) + `</a></h2><p>` + html.EscapeString(pub.Description) + `</p></article>`)

		var page strings.Builder
		page.WriteString(pageStart(pub.Title+" — "+settings.SiteTitle, nestedNav))
		page.WriteString("<main><h1>" + html.EscapeString(pub.Title) + "</h1>")
		if pub.DateYear != "" {
			page.WriteString("<p><em>" + html.EscapeString(pub.DateYear) + "</em></p>")
		}
		if pub.Description != "" {
			page.WriteString("<p>" + html.EscapeString(pub.Description) + "</p>")
		}
		if pub.Text != "" {
			page.WriteString("<div class=project-text>" + html.EscapeString(pub.Text) + "</div>")
		}
		for imageIndex, image := range project.Images {
			source := filepath.Join(s.config.DataDir, "uploads", filepath.FromSlash(image.Path))
			target := fmt.Sprintf("media/projects/%s/%03d-%s", projectKey(pub), imageIndex+1, filepath.Base(image.Path))
			if err := copyFile(source, target); err != nil {
				zw.Close()
				tmp.Close()
				s.internalError(w, err)
				return
			}
			page.WriteString(`<figure><img src="../` + html.EscapeString(target) + `" alt="` + html.EscapeString(image.AltText) + `"><figcaption><strong>` + html.EscapeString(image.Title) + `</strong>`)
			if image.Date != "" {
				page.WriteString(" · " + html.EscapeString(image.Date))
			}
			if image.Description != "" {
				page.WriteString("<br>" + html.EscapeString(image.Description))
			}
			page.WriteString(`</figcaption></figure>`)
		}
		if len(project.Assets) > 0 {
			page.WriteString(`<section><h2>files &amp; audio</h2>`)
		}
		for assetIndex, asset := range project.Assets {
			asset.Normalize()
			originalTarget := fmt.Sprintf("files/projects/%s/%03d-%s", projectKey(pub), assetIndex+1, filepath.Base(asset.OriginalName))
			if err := copyFile(filepath.Join(s.config.DataDir, "uploads", filepath.FromSlash(asset.Path)), originalTarget); err != nil {
				zw.Close()
				tmp.Close()
				s.internalError(w, err)
				return
			}
			page.WriteString(`<article class=asset><h3>` + html.EscapeString(asset.Title) + `</h3>`)
			if asset.Description != "" {
				page.WriteString(`<p>` + html.EscapeString(asset.Description) + `</p>`)
			}
			if asset.Kind == store.AssetKindAudio {
				playTarget := originalTarget
				if asset.PlaybackPath != "" && asset.PlaybackPath != asset.Path {
					playTarget = fmt.Sprintf("files/projects/%s/%03d-playback.mp3", projectKey(pub), assetIndex+1)
					if err := copyFile(filepath.Join(s.config.DataDir, "uploads", filepath.FromSlash(asset.PlaybackPath)), playTarget); err != nil {
						zw.Close()
						tmp.Close()
						s.internalError(w, err)
						return
					}
				}
				page.WriteString(`<audio controls preload=metadata src="../` + html.EscapeString(playTarget) + `"></audio>`)
			}
			if asset.Kind == store.AssetKindText && asset.TextPreview != "" {
				page.WriteString(`<pre>` + html.EscapeString(asset.TextPreview) + `</pre>`)
			}
			if asset.DownloadEnabled {
				page.WriteString(`<p><a download href="../` + html.EscapeString(originalTarget) + `">download ` + html.EscapeString(asset.OriginalName) + `</a></p>`)
			}
			page.WriteString(`</article>`)
		}
		if len(project.Assets) > 0 {
			page.WriteString(`</section>`)
		}
		page.WriteString("</main></body></html>")
		if err := writeText("projects/"+projectKey(pub)+".html", page.String()); err != nil {
			s.internalError(w, err)
			return
		}
	}
	index.WriteString("</body></html>")
	if err := writeText("index.html", index.String()); err != nil {
		s.internalError(w, err)
		return
	}

	if aboutPublic {
		var aboutPage strings.Builder
		aboutPage.WriteString(pageStart("about — "+settings.SiteTitle, rootNav))
		aboutPage.WriteString("<main><h1>about</h1>")
		if about.Image != nil && publicImagePath(about.Image) != "" {
			target := "media/about/" + filepath.Base(publicImagePath(about.Image))
			if err := copyFile(filepath.Join(s.config.DataDir, "uploads", filepath.FromSlash(publicImagePath(about.Image))), target); err != nil {
				zw.Close()
				tmp.Close()
				s.internalError(w, err)
				return
			}
			aboutPage.WriteString(`<figure><img src="` + html.EscapeString(target) + `" alt="` + html.EscapeString(about.Image.AltText) + `"><figcaption>` + html.EscapeString(about.Image.Title) + `</figcaption></figure>`)
		}
		aboutPage.WriteString(`<div class=project-text>` + html.EscapeString(about.Text) + `</div></main></body></html>`)
		if err := writeText("about.html", aboutPage.String()); err != nil {
			s.internalError(w, err)
			return
		}
	}

	if len(exhibitions) > 0 {
		var exhibitionIndex strings.Builder
		exhibitionIndex.WriteString(pageStart("exhibitions — "+settings.SiteTitle, nestedNav))
		exhibitionIndex.WriteString(`<main><h1>exhibitions</h1>`)
		for _, exhibition := range exhibitions {
			exhibitionIndex.WriteString(`<article><h2><a href="` + html.EscapeString(exhibition.Slug) + `.html">` + html.EscapeString(exhibition.Title) + `</a></h2></article>`)
			var page strings.Builder
			page.WriteString(pageStart(exhibition.Title+" — "+settings.SiteTitle, nestedNav))
			page.WriteString(`<main><h1>` + html.EscapeString(exhibition.Title) + `</h1><div class=project-text>` + html.EscapeString(exhibition.Text) + `</div>`)
			for itemIndex, item := range exhibition.Items {
				image := item.Image
				if image == nil {
					image = item.Project.ThumbnailImage
				}
				page.WriteString(`<article><h2><a href="../projects/` + html.EscapeString(projectKey(item.Project)) + `.html">` + html.EscapeString(item.Project.Title) + `</a></h2>`)
				if image != nil && publicImagePath(image) != "" {
					target := fmt.Sprintf("media/exhibitions/%s/%03d-%s", exhibition.Slug, itemIndex+1, filepath.Base(publicImagePath(image)))
					if err := copyFile(filepath.Join(s.config.DataDir, "uploads", filepath.FromSlash(publicImagePath(image))), target); err != nil {
						zw.Close()
						tmp.Close()
						s.internalError(w, err)
						return
					}
					page.WriteString(`<figure><img src="../` + html.EscapeString(target) + `" alt="` + html.EscapeString(image.AltText) + `"></figure>`)
				}
				if item.Caption != "" {
					page.WriteString(`<p>` + html.EscapeString(item.Caption) + `</p>`)
				}
				page.WriteString(`</article>`)
			}
			page.WriteString(`</main></body></html>`)
			if err := writeText("exhibitions/"+exhibition.Slug+".html", page.String()); err != nil {
				s.internalError(w, err)
				return
			}
		}
		exhibitionIndex.WriteString(`</main></body></html>`)
		if err := writeText("exhibitions/index.html", exhibitionIndex.String()); err != nil {
			s.internalError(w, err)
			return
		}
	}

	var sitemap strings.Builder
	sitemap.WriteString(`<?xml version="1.0" encoding="UTF-8"?><urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9"><url><loc>./index.html</loc></url><url><loc>./about.html</loc></url>`)
	for _, project := range publicProjects {
		sitemap.WriteString(`<url><loc>./projects/` + html.EscapeString(projectKey(project.Public())) + `.html</loc></url>`)
	}
	for _, exhibition := range exhibitions {
		sitemap.WriteString(`<url><loc>./exhibitions/` + html.EscapeString(exhibition.Slug) + `.html</loc></url>`)
	}
	sitemap.WriteString(`</urlset>`)
	if err := writeText("sitemap.xml", sitemap.String()); err != nil {
		s.internalError(w, err)
		return
	}
	if err := writeText("robots.txt", "User-agent: *\nAllow: /\nSitemap: ./sitemap.xml\n"); err != nil {
		s.internalError(w, err)
		return
	}

	style := `body{max-width:980px;margin:40px auto;padding:0 30px;font:16px/1.55 monospace;color:#111}nav{border-top:1px dashed #777;border-bottom:1px dashed #777;padding:14px 0;margin-bottom:42px}a{color:inherit}article{margin:28px 0;padding-bottom:24px;border-bottom:1px dashed #aaa}figure{margin:36px 0}img{display:block;max-width:100%;max-height:90vh;margin:auto}figcaption{margin-top:10px}.project-text{white-space:pre-wrap}.asset{border:1px solid #aaa;padding:18px}audio{width:100%}pre{white-space:pre-wrap;overflow-wrap:anywhere}`
	if err := writeText("style.css", style); err != nil {
		s.internalError(w, err)
		return
	}

	manifest := map[string]any{
		"version":             1,
		"created_at":          time.Now().UTC(),
		"application_version": s.config.Version,
		"project_count":       len(publicProjects),
		"exhibition_count":    len(exhibitions),
		"files":               manifestFiles,
	}
	manifestData, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		s.internalError(w, err)
		return
	}
	entry, err := zw.Create("manifest.json")
	if err != nil {
		s.internalError(w, err)
		return
	}
	if _, err := entry.Write(manifestData); err != nil {
		s.internalError(w, err)
		return
	}
	if err := zw.Close(); err != nil {
		s.internalError(w, err)
		return
	}
	if err := tmp.Close(); err != nil {
		s.internalError(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", `attachment; filename="neworigami-static-export.zip"`)
	http.ServeFile(w, r, name)
}

func (s *Server) restoreRehearsal(w http.ResponseWriter, _ *http.Request, user store.User) {
	started := time.Now()
	tmpDir, err := os.MkdirTemp("", "neworigami-rehearsal-*")
	if err != nil {
		s.internalError(w, err)
		return
	}
	defer os.RemoveAll(tmpDir)
	dbPath := filepath.Join(tmpDir, "rehearsal.sqlite")
	filesRoot := filepath.Join(tmpDir, "uploads")
	result := store.RestoreRehearsal{RanAt: time.Now().UTC(), Status: "ok", Message: "database and referenced files restored into an isolated rehearsal workspace"}
	if err := s.store.Backup(dbPath); err != nil {
		result.Status = "failed"
		result.Message = err.Error()
	} else if rehearsal, err := store.Open(dbPath); err != nil {
		result.Status = "failed"
		result.Message = err.Error()
	} else {
		if err := rehearsal.IntegrityCheck(); err != nil {
			result.Status = "failed"
			result.Message = err.Error()
		} else {
			result.DatabaseOK = true
		}
		rehearsal.Close()
	}

	expected := map[string]string{}
	paths := map[string]struct{}{}
	for _, publicAsset := range s.store.MediaAssets() {
		asset, err := s.store.MediaAssetByID(publicAsset.ID)
		if err != nil {
			continue
		}
		if asset.Path != "" {
			paths[asset.Path] = struct{}{}
			if asset.SHA256 != "" {
				expected[asset.Path] = asset.SHA256
			}
		}
		if asset.PosterPath != "" {
			paths[asset.PosterPath] = struct{}{}
		}
		for _, derivative := range asset.Derivatives {
			if derivative.Path != "" {
				paths[derivative.Path] = struct{}{}
			}
		}
	}
	for _, project := range s.store.Projects(true) {
		for _, path := range project.AllStoredPaths() {
			if path != "" {
				paths[path] = struct{}{}
			}
		}
		copies := []store.Project{project}
		if project.PublishedVersion != nil {
			copies = append(copies, project.PublishedCopy())
		}
		for _, copyProject := range copies {
			for _, image := range copyProject.Images {
				if image.Path != "" {
					paths[image.Path] = struct{}{}
					if image.SHA256 != "" {
						expected[image.Path] = image.SHA256
					}
				}
				for _, derivative := range image.Derivatives {
					if derivative.Path != "" {
						paths[derivative.Path] = struct{}{}
					}
				}
			}
			for _, asset := range copyProject.Assets {
				if asset.Path != "" {
					paths[asset.Path] = struct{}{}
					if asset.SHA256 != "" {
						expected[asset.Path] = asset.SHA256
					}
				}
				if asset.PlaybackPath != "" {
					paths[asset.PlaybackPath] = struct{}{}
				}
				if asset.WaveformPath != "" {
					paths[asset.WaveformPath] = struct{}{}
				}
			}
			if copyProject.ThumbnailPath != "" {
				paths[copyProject.ThumbnailPath] = struct{}{}
			}
		}
	}
	about := s.store.About()
	if about.ImagePath != "" {
		paths[about.ImagePath] = struct{}{}
	}
	if user.AvatarPath != "" {
		paths[user.AvatarPath] = struct{}{}
	}

	if result.Status == "ok" {
		for path := range paths {
			source := filepath.Join(s.config.DataDir, "uploads", filepath.FromSlash(path))
			info, statErr := os.Stat(source)
			if statErr != nil || info.IsDir() {
				result.MissingFiles = append(result.MissingFiles, path)
				continue
			}
			target := filepath.Join(filesRoot, filepath.FromSlash(path))
			if err := os.MkdirAll(filepath.Dir(target), 0o750); err != nil {
				result.MissingFiles = append(result.MissingFiles, path)
				continue
			}
			input, err := os.Open(source)
			if err != nil {
				result.MissingFiles = append(result.MissingFiles, path)
				continue
			}
			output, err := os.OpenFile(target, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o640)
			if err != nil {
				input.Close()
				result.MissingFiles = append(result.MissingFiles, path)
				continue
			}
			hash := sha256.New()
			written, copyErr := io.Copy(io.MultiWriter(output, hash), input)
			closeErr := output.Close()
			input.Close()
			if copyErr != nil || closeErr != nil {
				result.MissingFiles = append(result.MissingFiles, path)
				continue
			}
			result.FilesChecked++
			result.BytesChecked += written
			if want := strings.TrimSpace(expected[path]); want != "" && !strings.EqualFold(want, hex.EncodeToString(hash.Sum(nil))) {
				result.ChecksumFailures = append(result.ChecksumFailures, path)
			}
		}
	}
	if len(result.MissingFiles) > 0 || len(result.ChecksumFailures) > 0 {
		result.Status = "failed"
		result.Message = fmt.Sprintf("restore rehearsal found %d missing files and %d checksum failures", len(result.MissingFiles), len(result.ChecksumFailures))
	}
	result.DurationMS = time.Since(started).Milliseconds()
	_ = s.store.SaveRehearsal(result)
	s.audit(user, "verify", "restore-rehearsal", "", map[string]any{"status": result.Status, "files": result.FilesChecked, "bytes": result.BytesChecked})
	status := http.StatusOK
	if result.Status != "ok" {
		status = http.StatusUnprocessableEntity
	}
	writeJSON(w, status, map[string]any{"rehearsal": result})
}

func assetPaths(items []store.ProjectAsset) []string {
	out := []string{}
	for _, a := range items {
		out = append(out, a.Path)
		if a.PlaybackPath != "" && a.PlaybackPath != a.Path {
			out = append(out, a.PlaybackPath)
		}
		if a.WaveformPath != "" {
			out = append(out, a.WaveformPath)
		}
	}
	return out
}

func (s *Server) publicSettings(w http.ResponseWriter, _ *http.Request) {
	settings := s.store.Settings()
	writeJSON(w, http.StatusOK, map[string]any{"settings": settings, "featured_projects": s.store.FeaturedProjects(), "featured_articles": s.store.FeaturedArticles()})
}
func (s *Server) getSiteSettings(w http.ResponseWriter, _ *http.Request, _ store.User) {
	writeJSON(w, http.StatusOK, map[string]any{"settings": s.store.Settings(), "projects": s.store.Projects(true), "exhibitions": s.store.Exhibitions(true), "rehearsal": s.store.LastRehearsal()})
}
func (s *Server) updateSiteSettings(w http.ResponseWriter, r *http.Request, user store.User) {
	var input store.SiteSettings
	if decodeJSON(r, &input) != nil {
		writeError(w, http.StatusBadRequest, "invalid settings")
		return
	}
	saved, err := s.store.SaveSettings(input)
	if err != nil {
		s.internalError(w, err)
		return
	}
	s.audit(user, "update", "site-settings", "", nil)
	writeJSON(w, http.StatusOK, map[string]any{"message": "site settings saved", "settings": saved})
}

func (s *Server) getContactSheetPresets(w http.ResponseWriter, _ *http.Request, _ store.User) {
	writeJSON(w, http.StatusOK, map[string]any{"presets": s.store.ContactSheetPresets()})
}

func (s *Server) updateContactSheetPresets(w http.ResponseWriter, r *http.Request, user store.User) {
	var input struct {
		Presets []store.ContactSheetPreset `json:"presets"`
	}
	if decodeJSON(r, &input) != nil {
		writeError(w, http.StatusBadRequest, "invalid contact sheet presets")
		return
	}
	saved, err := s.store.SaveContactSheetPresets(input.Presets)
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	s.audit(user, "update", "contact-sheet-presets", "", map[string]any{"count": len(saved)})
	writeJSON(w, http.StatusOK, map[string]any{"message": "contact sheet presets saved", "presets": saved})
}

func (s *Server) updateProjectIndexLayout(w http.ResponseWriter, r *http.Request, user store.User) {
	var input struct {
		Layout string `json:"layout"`
	}
	if decodeJSON(r, &input) != nil {
		writeError(w, http.StatusBadRequest, "invalid project index layout")
		return
	}
	allowed := map[string]bool{
		"visual": true, "classic": true, "contact-sheet": true, "ledger": true,
		"field": true, "catalogue": true, "shelves": true,
	}
	input.Layout = strings.ToLower(strings.TrimSpace(input.Layout))
	if !allowed[input.Layout] {
		writeError(w, http.StatusBadRequest, "invalid project index layout")
		return
	}
	saved, err := s.store.SaveProjectIndexLayout(input.Layout)
	if err != nil {
		s.internalError(w, err)
		return
	}
	s.audit(user, "update", "project-index-layout", "", map[string]any{"layout": saved.ProjectIndexLayout})
	writeJSON(w, http.StatusOK, map[string]any{"message": "project index layout saved", "layout": saved.ProjectIndexLayout})
}

func checksumBytes(value []byte) string {
	sum := sha256.Sum256(value)
	return hex.EncodeToString(sum[:])
}
func strconvInt(value int) string { return strconv.Itoa(value) }
