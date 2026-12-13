package services

import (
	"strings"
	"testing"

	"anahita-libs/constants"
	"anahita-libs/data/entities"
)

// What anybody may see is signed for the hour, the rest for fifteen
// minutes, and each address goes back where its path came from.

type hourlyPresigner struct {
	fakePresigner
	hourly []string
}

func (f *hourlyPresigner) BatchPresignPublic(paths []string) ([]string, error) {
	f.hourly = append(f.hourly, paths...)
	out := make([]string, len(paths))
	for i, path := range paths {
		out[i] = "https://media.example/hour/" + path
	}
	return out, nil
}

func node(id int64, kind, access string, owner *entities.AnahitaNode) *entities.AnahitaNode {
	return &entities.AnahitaNode{ID: id, Type: kind, Access: access, Owner: owner}
}

func TestPublicPicturesAreSignedForTheHour(t *testing.T) {
	person := constants.NodeActorPersonEntityType
	photo := constants.NodeMediumPhotoEntityType

	public := node(1, person, constants.AnahitaAccessPublic, nil)
	closed := node(2, person, constants.AnahitaAccessFollowers, nil)
	unread := node(3, person, "", nil)

	cases := []struct {
		name string
		item *entities.AnahitaNode
		want bool
	}{
		{"a public profile", public, true},
		{"a profile for its followers", closed, false},
		{"a profile whose access was not read", unread, false},
		{"a public post on a public profile", node(10, photo, constants.AnahitaAccessPublic, public), true},
		{"a public post on a closed profile", node(11, photo, constants.AnahitaAccessPublic, closed), false},
		{"a post for followers on a public profile", node(12, photo, constants.AnahitaAccessFollowers, public), false},
		{"a public post with no owner read", node(13, photo, constants.AnahitaAccessPublic, nil), true},
	}
	for _, c := range cases {
		if got := pictureSeenByAnybody(c.item); got != c.want {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
	if pictureSeenByAnybody("not a node") {
		t.Error("something that is not a node counts as public")
	}
}

func TestPresignInOrderKeepsEachAddressInItsPlace(t *testing.T) {
	files := &hourlyPresigner{}
	paths := []string{"a", "b", "c", "d"}
	urls, err := presignInOrder(files, paths, []bool{true, false, true, false})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"hour/a", "b", "hour/c", "d"}
	for i, url := range urls {
		if !strings.HasSuffix(url, "example/"+want[i]) {
			t.Errorf("%d: %s, want …%s", i, url, want[i])
		}
	}
	if strings.Join(files.hourly, ",") != "a,c" || strings.Join(files.asked, ",") != "b,d" {
		t.Errorf("hourly %v, fifteen minutes %v", files.hourly, files.asked)
	}

	// A service that cannot sign for the hour signs everything as before.
	plain := &fakePresigner{}
	urls, _ = presignInOrder(plain, paths, []bool{true, false, true, false})
	if len(plain.asked) != 4 || strings.Contains(strings.Join(urls, ""), "hour/") {
		t.Errorf("asked %v, got %v", plain.asked, urls)
	}
}

func TestOnePrivateOwnerMakesASharedPathPrivate(t *testing.T) {
	public := node(1, constants.NodeActorPersonEntityType, constants.AnahitaAccessPublic, nil)
	closed := node(2, constants.NodeActorPersonEntityType, constants.AnahitaAccessFollowers, nil)
	flags := publicFlags([]string{"x", "x", "y"}, []any{public, closed, public})
	if flags[0] || flags[1] || !flags[2] {
		t.Errorf("flags %v, want x private twice and y public", flags)
	}
}
