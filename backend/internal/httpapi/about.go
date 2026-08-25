package httpapi

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"neworigami/internal/store"
)

const defaultAboutImageURL = "/flowerpress-default.jpg"

func defaultAboutImage() *store.PublicProjectImage {
	return &store.PublicProjectImage{
		ID: "about-default", URL: defaultAboutImageURL, Title: "untitled", AltText: "Flowerpress default image", FocalX: 50, FocalY: 50,
		DeepLink: "/about/#image-about",
	}
}

func (s *Server) aboutImage(path string, metadata store.AboutImageMetadata) *store.PublicProjectImage {
	path = strings.TrimPrefix(strings.TrimSpace(path), "/")
	url := publicUploadURL(path)
	if url == "" {
		return nil
	}
	alt := strings.TrimSpace(metadata.AltText)
	if alt == "" {
		alt = strings.TrimSpace(metadata.Title)
	}
	if alt == "" {
		alt = "About image"
	}
	title := strings.TrimSpace(metadata.Title)
	if title == "" {
		title = "untitled"
	}
	image := &store.PublicProjectImage{
		ID: "about", URL: url, Title: title, Date: strings.TrimSpace(metadata.Date),
		Description: strings.TrimSpace(metadata.Description), AltText: alt, FocalX: 50, FocalY: 50,
		DeepLink: "/about/#image-about",
	}
	if asset, err := s.store.MediaAssetByPath(path); err == nil {
		public := asset.Public()
		image.Width = public.Width
		image.Height = public.Height
		image.SizeBytes = public.SizeBytes
		image.ProcessingStatus = public.ProcessingStatus
		image.SHA256 = public.SHA256
		image.ColorProfile = public.ColorProfile
		image.Sources = public.Sources
		image.SrcSet = public.SrcSet
	}
	return image
}

func (s *Server) ownerAvatarPath() string {
	owner, err := s.store.FirstUser()
	if err != nil {
		return ""
	}
	return owner.AvatarPath
}

func (s *Server) publicAbout(a store.AboutPage) store.PublicAboutPage {
	public := a.Public()
	path := a.ImagePath
	metadata := a.ImageMetadata
	if strings.TrimSpace(path) == "" {
		public.Image = defaultAboutImage()
		public.ImageURL = defaultAboutImageURL
	} else {
		public.Image = s.aboutImage(path, metadata)
		if public.Image != nil {
			public.ImageURL = public.Image.URL
		}
	}
	return public
}

func (s *Server) getAbout(w http.ResponseWriter, r *http.Request) {
	a := s.store.About()
	visibility := store.NormalizeAboutVisibility(a.Visibility)
	if visibility == store.VisibilityPrivate {
		if _, owner := s.currentUser(r); !owner {
			writeError(w, http.StatusNotFound, "about unavailable")
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"about": s.publicAbout(a)})
}
func (s *Server) getAboutAdmin(w http.ResponseWriter, _ *http.Request, _ store.User) {
	a := s.store.About()
	draftPath := a.DraftImagePath
	draftMetadata := a.DraftImageMetadata
	if strings.TrimSpace(draftPath) == "" {
		draftPath = a.ImagePath
		draftMetadata = a.ImageMetadata
	}
	draftURL := publicUploadURL(draftPath)
	draftImage := s.aboutImage(draftPath, draftMetadata)
	if strings.TrimSpace(draftPath) == "" {
		draftURL = defaultAboutImageURL
		draftImage = defaultAboutImage()
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"about": a, "public": s.publicAbout(a), "draft_image_url": draftURL,
		"draft_image": draftImage, "using_user_photo": false, "using_default_image": strings.TrimSpace(draftPath) == "",
		"user_photo_url": publicUploadURL(s.ownerAvatarPath()),
	})
}
func (s *Server) updateAbout(w http.ResponseWriter, r *http.Request, _ store.User) {
	if !s.parseMultipart(w, r, s.config.MaxUploadRequestBytes, 16<<20, "invalid form") {
		return
	}
	defer r.MultipartForm.RemoveAll()
	a := s.store.About()
	text := strings.TrimSpace(r.FormValue("text"))
	if text == "" {
		writeError(w, http.StatusUnprocessableEntity, "about text is required")
		return
	}
	links := []store.ContactLink{}
	if raw := r.FormValue("contact_links"); raw != "" {
		if err := json.Unmarshal([]byte(raw), &links); err != nil {
			writeError(w, http.StatusUnprocessableEntity, "contact links are invalid")
			return
		}
	}
	imagePath := a.DraftImagePath
	if imagePath == "" {
		imagePath = a.ImagePath
	}
	removeImage := r.FormValue("remove_image") == "1" || r.FormValue("remove_image") == "true"
	if removeImage {
		if a.DraftImagePath != "" && a.DraftImagePath != a.ImagePath {
			s.removeUnusedUploads([]string{a.DraftImagePath})
		}
		imagePath = ""
	}
	newPath, err := s.saveOptionalImage(r.MultipartForm, "image", "about")
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	if newPath != "" {
		imagePath = newPath
	}
	metadata := store.AboutImageMetadata{
		Title:       strings.TrimSpace(r.FormValue("image_title")),
		Date:        strings.TrimSpace(r.FormValue("image_date")),
		Description: strings.TrimSpace(r.FormValue("image_description")),
		AltText:     strings.TrimSpace(r.FormValue("image_alt_text")),
	}
	imageDisplaySizeValue := strings.TrimSpace(r.FormValue("image_display_size"))
	if imageDisplaySizeValue == "" {
		imageDisplaySizeValue = a.DraftImageDisplaySize
		if imageDisplaySizeValue == "" {
			imageDisplaySizeValue = a.ImageDisplaySize
		}
	}
	imageDisplaySize := store.NormalizeAboutImageDisplaySize(imageDisplaySizeValue)
	visibilityValue := strings.TrimSpace(r.FormValue("visibility"))
	if visibilityValue == "" {
		visibilityValue = a.DraftVisibility
		if strings.TrimSpace(visibilityValue) == "" {
			visibilityValue = a.Visibility
		}
	}
	visibility := store.NormalizeAboutVisibility(visibilityValue)
	if imagePath == "" {
		metadata = store.AboutImageMetadata{}
	}
	a.DraftText = text
	a.DraftVisibility = visibility
	a.DraftLinks = links
	a.DraftImagePath = imagePath
	a.DraftImageMetadata = metadata
	a.DraftImageDisplaySize = imageDisplaySize
	action := r.FormValue("action")
	if action == "publish" {
		old := a.ImagePath
		a.Text = text
		a.Visibility = visibility
		a.ContactLinks = links
		a.ImagePath = imagePath
		a.ImageMetadata = metadata
		a.ImageDisplaySize = imageDisplaySize
		a.PublishedAt = time.Now().UTC()
		if old != "" && old != imagePath {
			s.removeUnusedUploads([]string{old})
		}
	}
	saved, err := s.store.SaveAbout(a)
	if err != nil {
		if newPath != "" {
			removeUpload(s.config.DataDir, newPath)
		}
		s.internalError(w, err)
		return
	}
	publicSaved := s.publicAbout(saved)
	writeJSON(w, http.StatusOK, map[string]any{
		"message": "about page saved", "about": saved, "public": publicSaved,
		"draft_image_url": publicSaved.ImageURL, "draft_image": publicSaved.Image, "using_user_photo": false, "using_default_image": saved.DraftImagePath == "" && saved.ImagePath == "",
		"user_photo_url": publicUploadURL(s.ownerAvatarPath()),
	})
}
