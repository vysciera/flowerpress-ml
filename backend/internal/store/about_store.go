package store

import (
	"strings"
	"time"
)

func (s *Store) About() AboutPage {
	s.mu.RLock()
	defer s.mu.RUnlock()
	a := s.database.About
	a.ContactLinks = append([]ContactLink(nil), a.ContactLinks...)
	a.DraftLinks = append([]ContactLink(nil), a.DraftLinks...)
	return a
}
func (s *Store) SaveAbout(about AboutPage) (AboutPage, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.appendAboutRevisionLocked(s.database.About, "saved")
	about.Visibility = NormalizeAboutVisibility(about.Visibility)
	about.DraftVisibility = NormalizeAboutVisibility(about.DraftVisibility)
	about.ImageMetadata.Title = strings.TrimSpace(about.ImageMetadata.Title)
	if strings.TrimSpace(about.ImagePath) != "" && about.ImageMetadata.Title == "" {
		about.ImageMetadata.Title = "untitled"
	}
	about.ImageDisplaySize = NormalizeAboutImageDisplaySize(about.ImageDisplaySize)
	about.ImageMetadata.Date = strings.TrimSpace(about.ImageMetadata.Date)
	about.ImageMetadata.Description = strings.TrimSpace(about.ImageMetadata.Description)
	about.ImageMetadata.AltText = strings.TrimSpace(about.ImageMetadata.AltText)
	about.DraftImageMetadata.Title = strings.TrimSpace(about.DraftImageMetadata.Title)
	if strings.TrimSpace(about.DraftImagePath) != "" && about.DraftImageMetadata.Title == "" {
		about.DraftImageMetadata.Title = "untitled"
	}
	about.DraftImageDisplaySize = NormalizeAboutImageDisplaySize(about.DraftImageDisplaySize)
	about.DraftImageMetadata.Date = strings.TrimSpace(about.DraftImageMetadata.Date)
	about.DraftImageMetadata.Description = strings.TrimSpace(about.DraftImageMetadata.Description)
	about.DraftImageMetadata.AltText = strings.TrimSpace(about.DraftImageMetadata.AltText)
	if strings.TrimSpace(about.ImagePath) == "" {
		about.ImageMetadata = AboutImageMetadata{}
	}
	if strings.TrimSpace(about.DraftImagePath) == "" {
		about.DraftImageMetadata = AboutImageMetadata{}
	}
	about.UpdatedAt = time.Now().UTC()
	s.database.About = about
	if err := s.persistAboutLocked(); err != nil {
		return AboutPage{}, err
	}
	return about, nil
}
