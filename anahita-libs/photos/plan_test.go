package photos

import (
	"anahita-libs/camera"
	"anahita-libs/data/entities"
	"testing"
)

// How each image was taken goes with it (roadmap row 192 of anahita-web):
// an upload's into the post, and an image the post has kept through an
// edit, whether or not its author shares them now, so that turning the
// setting on later shows them.
func TestCameraDetailsGoWithTheirImages(t *testing.T) {
	fuji := &camera.CameraDetails{Make: "Fujifilm", Model: "X-T5"}
	nikon := &camera.CameraDetails{Make: "Nikon", Model: "Z 6"}
	existing := []*entities.PhotoFile{{Filename: "kept.jpg", Camera: fuji, CameraShown: false}}
	uploads := []*entities.PhotoUpload{{ID: 9, OwnerID: 2, CreatedBy: 1, Filename: "new.jpg", Camera: nikon}}

	plan, refused := PlanFiles(existing, uploads, []FileRef{
		{UploadID: 9, AltText: "A new one"},
		{ID: "kept.jpg", AltText: "Changed"},
	}, 1, 2)
	if refused != "" {
		t.Fatal(refused)
	}
	if plan.Files[0].Camera != nikon {
		t.Errorf("the upload's: %+v", plan.Files[0].Camera)
	}
	if plan.Files[1].Camera != fuji || plan.Files[1].AltText != "Changed" {
		t.Errorf("the kept one's: %+v", plan.Files[1])
	}
}
