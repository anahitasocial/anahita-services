package responses

import (
	"anahita-libs/camera"
	"anahita-libs/data/entities"
	"testing"
)

// How a picture was taken is answered only where it may be shown: its
// author shares it, or the server it came from sent it (roadmap row 192 of
// anahita-web).
func TestCameraOnlyWhereShown(t *testing.T) {
	details := &camera.CameraDetails{Make: "Fujifilm", Model: "X-T5", Aperture: 2.8}
	files := NewPhotoFiles([]*entities.PhotoFile{
		{Filename: "shared.jpg", Camera: details, CameraShown: true},
		{Filename: "kept.jpg", Camera: details, CameraShown: false},
		{Filename: "none.jpg", CameraShown: true},
	})
	if files[0].Camera == nil || files[0].Camera.Name() != "Fujifilm X-T5" {
		t.Errorf("shared: %+v", files[0].Camera)
	}
	if files[1].Camera != nil {
		t.Errorf("not shared, and answered: %+v", files[1].Camera)
	}
	if files[2].Camera != nil {
		t.Errorf("nothing to say, and answered: %+v", files[2].Camera)
	}
}
