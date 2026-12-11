package permissions

import (
	"fmt"
	"testing"

	"anahita-libs/constants"
	"anahita-libs/data/entities"
	"anahita-libs/policy"
)

// THE RULE THIS GUARDS: a group of another server is posted in by its
// followers here, as its followers there post in it (roadmap row 73): only
// what goes to other servers, only public, and nobody at all when its server
// says only its moderators post. An administrator here is no exception.
func TestAGroupElsewhereIsPostedInByItsFollowers(t *testing.T) {
	rust := entities.NewAnahitaNode()
	rust.ID = 70
	rust.Type = constants.NodeActorActivityPubGroupEntityType
	rust.URI = "https://lemmy.example/c/rust"
	rust.Access, rust.Enabled = "public", true

	reader := entities.NewViewer()
	reader.ID, reader.Authenticated = 7, true
	reader.Scopes = []string{constants.OAuthScopeMediaWrite}
	following := &entities.ActorRelation{IsLeading: true}

	for _, kind := range []string{"note", "photo", "video", "audio", "article"} {
		if ok, err := CanPostTo(reader, rust, following, "text-service", kind); !ok {
			t.Errorf("a follower may not post a %s in it: %v", kind, err)
		}
	}
	for _, kind := range []string{"topic", "collection", "timeline"} {
		if ok, _ := CanPostTo(reader, rust, following, "text-service", kind); ok {
			t.Errorf("a %s, which stays here, may be made in it", kind)
		}
	}
	if ok, _ := CanPostTo(reader, rust, &entities.ActorRelation{}, "text-service", "note"); ok {
		t.Error("somebody who does not follow it may post in it")
	}
	if ok, _ := CanPostTo(entities.NewViewer(), rust, following, "text-service", "note"); ok {
		t.Error("somebody not signed in may post in it")
	}
	admin := entities.NewViewer()
	admin.ID, admin.Authenticated, admin.PersonType = 1, true, constants.PersonTypeSuperAdmin
	if ok, _ := CanPostTo(admin, rust, &entities.ActorRelation{}, "text-service", "note"); ok {
		t.Error("an administrator here who does not follow it may post in it")
	}

	// Public alone.
	if got := fmt.Sprint(PostAudiences(reader, rust, following)); got != "[public]" {
		t.Errorf("audiences %s, want public alone", got)
	}

	// Its moderators alone, as its server says.
	rust.Meta = entities.RemoteGroupMeta(true)
	if ok, _ := CanPostTo(reader, rust, following, "text-service", "note"); ok {
		t.Error("a follower may post in a group only its moderators post in")
	}
	rust.Meta = nil

	// A server that allows no public posts has none to send there.
	restore := policy.SetForTest("registered")
	defer restore()
	if ok, _ := CanPostTo(reader, rust, following, "text-service", "note"); ok {
		t.Error("a follower may post in it where public posts are not allowed")
	}
	if got := PostAudiences(reader, rust, following); len(got) != 0 {
		t.Errorf("audiences %v where public posts are not allowed", got)
	}
}
