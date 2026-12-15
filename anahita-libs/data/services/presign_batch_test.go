package services

import (
	"strings"
	"testing"

	"anahita-libs/constants"
	"anahita-libs/data/entities"
)

// countingPresigner counts the calls a page makes to file-grpc-service.
type countingPresigner struct {
	FilesGRPCInterface
	calls, publicCalls int
}

func (f *countingPresigner) BatchPresign(paths []string) ([]string, error) {
	f.calls++
	out := make([]string, len(paths))
	for i, path := range paths {
		out[i] = "https://media.example/quarter/" + path
	}
	return out, nil
}

func (f *countingPresigner) BatchPresignPublic(paths []string) ([]string, error) {
	f.publicCalls++
	out := make([]string, len(paths))
	for i, path := range paths {
		out[i] = "https://media.example/hour/" + path
	}
	return out, nil
}

func person(id int64, access string) *entities.AnahitaNode {
	n := entities.NewAnahitaNode()
	n.ID = id
	n.Type = constants.NodeActorPersonEntityType
	n.Access = access
	n.AvatarFilename = "face.jpg"
	return n
}

// THE RULE THIS GUARDS (banu.io's speed plan, item 9): the pictures of a
// whole page are signed in one call for those anybody may see and one for
// the rest, however many kinds they are of; and each kind still decides
// alone which of its pictures are public.
func TestAPageIsSignedInOneCallForEachWay(t *testing.T) {
	// Amos's profile is public. As the author of his posts, the same
	// profile is read without its access, so his photo is not public there.
	owner := person(7, constants.AnahitaAccessPublic)
	author := person(7, "")

	photo := photoNode(10, 7)
	photo.Access = constants.AnahitaAccessPublic
	photo.Owner = owner
	photo.Files = []*entities.PhotoFile{{Filename: "a.jpg"}, {Filename: "b.jpg"}}
	photo.SetFilePortraits()

	files := &countingPresigner{}
	var s Signing
	s.PhotoFiles([]*entities.AnahitaNode{photo})
	s.Avatars([]entities.AnahitaNodeAvatarInterface{author})
	s.Avatars([]entities.AnahitaNodeAvatarInterface{owner, owner})
	s.Sign(files)

	if files.calls != 1 || files.publicCalls != 1 {
		t.Fatalf("%d calls for the hour and %d for fifteen minutes, want one each", files.publicCalls, files.calls)
	}
	for size, image := range owner.Avatar {
		if !strings.Contains(image.Url, "/hour/") {
			t.Errorf("owner's %s avatar %s, want it for the hour", size, image.Url)
		}
	}
	for size, image := range author.Avatar {
		if !strings.Contains(image.Url, "/quarter/") {
			t.Errorf("author's %s avatar %s, want it for fifteen minutes", size, image.Url)
		}
	}
	for _, file := range photo.Files {
		for size, image := range file.Portrait {
			if !strings.Contains(image.Url, "/hour/") || !strings.Contains(image.Url, strings.TrimSuffix(file.Filename, ".jpg")) {
				t.Errorf("%s %s: %s", file.Filename, size, image.Url)
			}
		}
	}

	// Nothing to sign asks nothing.
	var none Signing
	none.Sign(files)
	if files.calls+files.publicCalls != 2 {
		t.Errorf("an empty page asked the files service")
	}
}
