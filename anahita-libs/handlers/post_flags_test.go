package handlers

import (
	"net/http/httptest"
	"testing"

	"anahita-libs/constants"
	"anahita-libs/data/entities"
	"anahita-libs/data/services"

	"github.com/labstack/echo/v4"
)

// fakeActors reads the one owner a list's posts are on.
type fakeActors struct {
	services.ActorsGRPCInterface
	owners map[int64]*entities.AnahitaNode
	reads  int
}

func (f *fakeActors) Read(id int64, viewer *entities.Viewer) (*entities.AnahitaNode, error) {
	f.reads++
	return f.owners[id], nil
}

// A profile's list of notes said nothing of what the viewer may do with
// each, and the web app read that as "no": Quote was off on the author's
// own public notes. The list answers as the note's own page does.
func TestSetListPostFlagsAnswersForEachPost(t *testing.T) {
	const person = "node.actor.person-service.person.v1"

	owner := relNode(5, person)
	owner.Access = constants.AnahitaAccessPublic

	note := func(id int64) *entities.AnahitaNode {
		n := entities.NewAnahitaNode()
		n.ID = id
		n.Type = "node.medium.text-service.note.v1"
		n.Access = constants.AnahitaAccessPublic
		n.OwnerID = 5
		n.CreatedBy = 5
		n.Authorized = nil // as a list reads them
		return n
	}
	posts := []*entities.AnahitaNode{note(10), note(11), nil}

	viewer := entities.NewViewer()
	viewer.ID = 5
	viewer.Authenticated = true
	viewer.Scopes = []string{constants.OAuthScopeMediaWrite}

	actors := &fakeActors{owners: map[int64]*entities.AnahitaNode{5: owner}}
	relations := &fakeRelations{rels: map[int64]*entities.ActorRelation{}}
	c := echo.New().NewContext(httptest.NewRequest("GET", "/notes/5/", nil), httptest.NewRecorder())

	SetListPostFlags(c, actors, relations, posts, viewer)

	for _, post := range posts[:2] {
		if post.Authorized == nil || post.Authorized.Quote == nil {
			t.Fatalf("post %d: no answer on quoting", post.ID)
		}
		if !*post.Authorized.Quote {
			t.Errorf("post %d: its author may not quote their own public note", post.ID)
		}
	}
	if len(relations.asked) != 1 || relations.asked[0] != 5 {
		t.Errorf("relationships asked for %v, want the one owner [5]", relations.asked)
	}
	if actors.reads != 1 {
		t.Errorf("owner read %d times, want once for the list", actors.reads)
	}
}

// THE RULE THIS GUARDS (the user, 2026-12-08): a list that reads no owners,
// search's, a hashtag's, a location's, the saved posts and Cited by, still
// says of each photo, video and sound whether the viewer may download it,
// so that Download is in its menu wherever it is shown: when its author
// allowed it, or to its author. A post holding no file, and a profile, are
// left as they were.
func TestSetDownloadFlagsSaysItOfEachPostWithAFile(t *testing.T) {
	viewer := entities.NewViewer()
	viewer.ID = 7
	viewer.Authenticated = true

	post := func(id int64, kind string, by int64, allowed bool) *entities.AnahitaNode {
		n := entities.NewAnahitaNode()
		n.ID = id
		n.Type = kind
		n.CreatedBy = by
		n.AllowDownload = allowed
		n.Authorized = nil
		return n
	}
	const (
		photo  = "node.medium.photo-service.photo.v1"
		video  = "node.medium.video-service.video.v1"
		note   = "node.medium.text-service.note.v1"
		person = "node.actor.person-service.person.v1"
	)
	allowed := post(1, photo, 9, true)
	notAllowed := post(2, photo, 9, false)
	own := post(3, video, 7, false)
	words := post(4, note, 9, true)
	somebody := post(5, person, 0, false)

	SetDownloadFlags([]*entities.AnahitaNode{allowed, notAllowed, own, words, somebody, nil}, viewer)

	for _, c := range []struct {
		name string
		post *entities.AnahitaNode
		want bool
	}{
		{"a photo its author allowed", allowed, true},
		{"a photo its author did not", notAllowed, false},
		{"the viewer's own video", own, true},
	} {
		if c.post.Authorized == nil || c.post.Authorized.Download == nil {
			t.Errorf("%s: not answered", c.name)
			continue
		}
		if *c.post.Authorized.Download != c.want {
			t.Errorf("%s: download %v; want %v", c.name, *c.post.Authorized.Download, c.want)
		}
	}
	if words.Authorized != nil || somebody.Authorized != nil {
		t.Errorf("a note or a profile was answered for: %+v %+v", words.Authorized, somebody.Authorized)
	}
}
