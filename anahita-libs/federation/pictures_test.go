package federation

import (
	"testing"

	"anahita-libs/camera"
	"anahita-libs/constants"
	"anahita-libs/data/entities"
)

func TestAMastodonPlaceholderHeaderIsNoCover(t *testing.T) {
	for address, want := range map[string]bool{
		"https://mastodon.social/headers/original/missing.png":          true,
		"https://files.example/accounts/headers/000/1/original/abc.jpg": false,
		"https://cosocial.ca/headers/original/MISSING.png":              true,
		"https://activitypub.space/assets/images/cover-default.png":     true,
		"": false,
	} {
		if got := isPlaceholderCover(address); got != want {
			t.Errorf("%q: %v", address, got)
		}
	}
}

// A profile saved again to name its picture keeps what it had, its lock
// among it: a profile elsewhere that approves its followers is still asked,
// not followed (roadmap row 130).
func TestAPictureNamedKeepsTheProfileLocked(t *testing.T) {
	kept := entities.NewAnahitaNode()
	kept.Type = "node.actor.activitypub-service.person.v1"
	kept.URI, kept.OriginDomain = "https://beige.party/users/medea", "beige.party"
	kept.Name, kept.Alias, kept.Body, kept.WebsiteURL = "Medea", "medea@beige.party", "Words", "https://beige.party/@medea"
	kept.AllowFollowRequest = true
	kept.Discoverable = true

	update := profileAsKept(kept)
	if !update.AllowFollowRequest {
		t.Error("the lock was dropped")
	}
	if !update.Discoverable {
		t.Error("it was taken off Explore")
	}
	if update.URI != kept.URI || update.Alias != kept.Alias || update.Name != kept.Name || update.Body != kept.Body {
		t.Errorf("not as kept: %+v", update)
	}
}

// keptPhotos is the graph's list of a post's pictures, kept in memory.
type keptPhotos struct {
	files []*entities.PhotoFile
	sets  int
}

func (k *keptPhotos) BrowsePhotoFiles([]int64) ([]*entities.PhotoFile, error) {
	var out []*entities.PhotoFile
	for _, file := range k.files {
		copied := *file
		out = append(out, &copied)
	}
	return out, nil
}

func (k *keptPhotos) EditPhotoFiles(_ int64, files []*entities.PhotoFile, _ []int64) ([]*entities.PhotoFile, error) {
	k.files = files
	k.sets++
	return files, nil
}

// A post edited there is told of again: its pictures, kept already, are not
// fetched again, and how they were taken is taken as it now is (roadmap row
// 192 of anahita-web). Not where the pictures are not the same number.
func TestAnEditKeepsHowPicturesWereTaken(t *testing.T) {
	post := entities.NewAnahitaNode()
	post.ID, post.Type = 7, constants.NodeMediumPhotoEntityType
	fuji := &camera.CameraDetails{Make: "Fujifilm", Model: "X-T5"}

	kept := &keptPhotos{files: []*entities.PhotoFile{{NodeID: 7, Filename: "a.jpg"}, {NodeID: 7, Filename: "b.jpg", Camera: fuji}}}
	keeper := &Keeper{PhotoFiles: kept}

	keeper.CopyPostPictures(post, []Picture{{URL: "https://pixelfed.example/a.jpg", Camera: fuji}, {URL: "https://pixelfed.example/b.jpg"}})
	if kept.sets != 1 || kept.files[0].Camera.Name() != "Fujifilm X-T5" || kept.files[1].Camera != nil {
		t.Fatalf("after the edit: %d sets, %+v, %+v", kept.sets, kept.files[0].Camera, kept.files[1].Camera)
	}
	if kept.files[0].Filename != "a.jpg" || kept.files[1].Filename != "b.jpg" {
		t.Error("the pictures themselves changed")
	}

	keeper.CopyPostPictures(post, []Picture{{URL: "https://pixelfed.example/a.jpg", Camera: fuji}, {URL: "https://pixelfed.example/b.jpg"}})
	if kept.sets != 1 {
		t.Error("written again with nothing changed")
	}

	keeper.CopyPostPictures(post, []Picture{{URL: "https://pixelfed.example/a.jpg"}})
	if kept.sets != 1 || kept.files[0].Camera == nil {
		t.Error("matched against pictures that are not the same number")
	}
}

// Where a picture's subject is moves with an edit there too (roadmap row
// 136 of anahita-web).
func TestAnEditMovesWhereAPicturesSubjectIs(t *testing.T) {
	post := entities.NewAnahitaNode()
	post.ID, post.Type = 7, constants.NodeMediumPhotoEntityType

	kept := &keptPhotos{files: []*entities.PhotoFile{{NodeID: 7, Filename: "a.jpg", FocalPoint: "0.5,0.5"}}}
	keeper := &Keeper{PhotoFiles: kept}

	keeper.CopyPostPictures(post, []Picture{{URL: "https://mastodon.example/a.jpg", FocalPoint: "-0.2,0.4"}})
	if kept.sets != 1 || kept.files[0].FocalPoint != "-0.2,0.4" || kept.files[0].Filename != "a.jpg" {
		t.Fatalf("after the edit: %d sets, %+v", kept.sets, kept.files[0])
	}

	keeper.CopyPostPictures(post, []Picture{{URL: "https://mastodon.example/a.jpg", FocalPoint: "-0.2,0.4"}})
	if kept.sets != 1 {
		t.Error("written again with nothing changed")
	}
}
