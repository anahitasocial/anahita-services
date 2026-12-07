package photos

import (
	"anahita-libs/camera"
	"anahita-libs/constants"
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

// Where each image's subject is (roadmap row 136 of anahita-web): set with
// the image, kept through an edit that says nothing of it, set back to the
// middle by [0, 0], and refused beyond the picture's edges.
func TestFocalPointsGoWithTheirImages(t *testing.T) {
	existing := []*entities.PhotoFile{
		{Filename: "kept.jpg", FocalPoint: "0.5,0.5"},
		{Filename: "reset.jpg", FocalPoint: "-0.2,0.1"},
	}
	uploads := []*entities.PhotoUpload{{ID: 9, OwnerID: 2, CreatedBy: 1, Filename: "new.jpg"}}

	plan, refused := PlanFiles(existing, uploads, []FileRef{
		{UploadID: 9, FocalPoint: []float64{-0.333, 0.75}},
		{ID: "kept.jpg"},
		{ID: "reset.jpg", FocalPoint: []float64{0, 0}},
	}, 1, 2)
	if refused != "" {
		t.Fatal(refused)
	}
	for i, want := range []string{"-0.33,0.75", "0.5,0.5", ""} {
		if got := plan.Files[i].FocalPoint; got != want {
			t.Errorf("image %d: %q, want %q", i, got, want)
		}
	}

	_, refused = PlanFiles(nil, uploads, []FileRef{{UploadID: 9, FocalPoint: []float64{1.5, 0}}}, 1, 2)
	if refused != ErrFocalPoint {
		t.Errorf("a point beyond the edge: %q", refused)
	}
}

// A published post's images are final (the user, 2026-12-07): what each
// shows and its focal point change, but not which there are nor their
// order.
func TestPublishedImagesAreFinal(t *testing.T) {
	existing := []*entities.PhotoFile{
		{Filename: "ops.jpg", AltText: "Ops", FocalPoint: "0.5,0.5"},
		{Filename: "promenade.jpg", AltText: ""},
	}

	files, refused := DescribeFiles(existing, []FileRef{
		{ID: "ops.jpg", AltText: "Ops at shift change"},
		{ID: "promenade.jpg", AltText: "The Promenade at night", FocalPoint: []float64{0, 0.25}},
	})
	if refused != "" {
		t.Fatal(refused)
	}
	if files[0].AltText != "Ops at shift change" || files[0].FocalPoint != "0.5,0.5" {
		t.Errorf("the first: %+v", files[0])
	}
	if files[1].AltText != "The Promenade at night" || files[1].FocalPoint == "" {
		t.Errorf("the second: %+v", files[1])
	}

	for name, wanted := range map[string][]FileRef{
		"one left out":  {{ID: "ops.jpg"}},
		"reordered":     {{ID: "promenade.jpg"}, {ID: "ops.jpg"}},
		"one added":     {{ID: "ops.jpg"}, {ID: "promenade.jpg"}, {UploadID: 9}},
		"one swapped":   {{ID: "ops.jpg"}, {UploadID: 9}},
		"one not there": {{ID: "ops.jpg"}, {ID: "quark.jpg"}},
	} {
		if _, refused := DescribeFiles(existing, wanted); refused != ErrFilesFixed {
			t.Errorf("%s: %q", name, refused)
		}
	}

	long := make([]rune, constants.PhotoAltTextMaxLength+1)
	for i := range long {
		long[i] = 'a'
	}
	if _, refused := DescribeFiles(existing, []FileRef{{ID: "ops.jpg", AltText: string(long)}, {ID: "promenade.jpg"}}); refused != ErrAltTextTooLong {
		t.Errorf("a description too long: %q", refused)
	}
}
