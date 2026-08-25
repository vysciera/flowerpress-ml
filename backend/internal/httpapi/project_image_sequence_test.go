package httpapi

import (
	"encoding/json"
	"mime/multipart"
	"testing"

	"neworigami/internal/store"
)

func TestRetainedProjectImagesPreserveDistinctRecordsSharingMedia(t *testing.T) {
	existing := []store.ProjectImage{
		{ID: "image-a", Path: "media/shared.jpg", Title: "A", FocalX: 50, FocalY: 50},
		{ID: "image-b", Path: "media/shared.jpg", Title: "B", FocalX: 50, FocalY: 50},
	}
	payload, err := json.Marshal([]projectImageInput{
		{ID: "image-a", URL: publicUploadURL(existing[0].Path), Title: "A", FocalX: 50, FocalY: 50},
		{ID: "image-b", URL: publicUploadURL(existing[1].Path), Title: "B", FocalX: 50, FocalY: 50},
	})
	if err != nil {
		t.Fatal(err)
	}
	form := &multipart.Form{Value: map[string][]string{"existing_images": {string(payload)}}}
	retained, err := retainedProjectImages(form, existing)
	if err != nil {
		t.Fatalf("retain shared media records: %v", err)
	}
	if len(retained) != 2 || retained[0].ID != "image-a" || retained[1].ID != "image-b" {
		t.Fatalf("retained = %#v", retained)
	}

	sequence, _ := json.Marshal([]string{"existing:image-a", "existing:image-b"})
	form.Value["image_sequence"] = []string{string(sequence)}
	ordered, err := orderedProjectImages(form, retained, nil, nil)
	if err != nil {
		t.Fatalf("order shared media records: %v", err)
	}
	if len(ordered) != 2 || ordered[0].ID != "image-a" || ordered[1].ID != "image-b" {
		t.Fatalf("ordered = %#v", ordered)
	}
}
