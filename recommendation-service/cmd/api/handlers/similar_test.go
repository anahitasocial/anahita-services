package handlers

import (
	"fmt"
	"net/http"
	"testing"

	"recommendation/constants"
	"recommendation/data/repositories"
	"recommendation/data/services"
	"recommendation/scoring"

	an_const "anahita-libs/constants"
	"anahita-libs/data/entities"
)

// Related posts and similar profiles, over finds held in memory. What the
// queries find, and whom they leave out, is tried against a database. Here:
// that nothing is sent the viewer may not see or kept from themselves, that
// weak finds alone are not sent, and that the work is done once.

type fakeSimilar struct {
	nodes map[int64]*repositories.Node
	found map[string][]scoring.Hit
	// Kept from the viewer by the viewer: muted, blocked.
	hidden map[int64]bool
	// Which of what is found are photo posts.
	photos map[int64]bool
	worked int
	// Whom the viewer follows, and who follows them.
	relations *fakeRelations
}

func (s *fakeSimilar) Node(id int64) (*repositories.Node, error) {
	if node, ok := s.nodes[id]; ok {
		return node, nil
	}
	return nil, repositories.ErrNotFound
}

func (s *fakeSimilar) RelatedPosts(postID int64) (map[string][]scoring.Hit, error) {
	s.worked++
	return s.found, nil
}

func (s *fakeSimilar) SimilarProfiles(actorID int64, kind string) (map[string][]scoring.Hit, error) {
	s.worked++
	return s.found, nil
}

func (s *fakeSimilar) TypesOf(ids []int64) (map[int64]string, error) {
	types := map[int64]string{}
	for _, id := range ids {
		types[id] = notedType
		if s.photos[id] {
			types[id] = an_const.NodeMediumPhotoEntityType
		}
	}
	return types, nil
}

func (s *fakeSimilar) Hidden(viewerID int64, ids []int64) (map[int64]bool, error) {
	return s.hidden, nil
}

const (
	aPost     = 500
	aPerson   = 600
	aPrivate  = 501
	aPhoto    = 502
	notOurs   = 999
	notedType = "node.medium.text-service.note.v1"
)

func newSimilarFixture(t *testing.T) (*fixture, *fakeSimilar) {
	f := newFixture(t)
	similar := &fakeSimilar{
		nodes: map[int64]*repositories.Node{
			aPost:    {Type: notedType, Open: true},
			aPrivate: {Type: notedType, Open: false},
			aPhoto:   {Type: an_const.NodeMediumPhotoEntityType, Open: true},
			aPerson:  {Type: constants.PersonType, Open: true},
		},
		found:  map[string][]scoring.Hit{},
		hidden: map[int64]bool{},
		photos: map[int64]bool{},
		// The viewer follows nobody, and nobody follows them, unless a
		// test says.
		relations: &fakeRelations{leads: map[int64]bool{}, follows: map[int64]bool{}},
	}
	f.handlers = NewHandlers(&Env{
		Repos: &repositories.Repositories{Signals: f.signals, Preferences: f.prefs, Dismissals: f.dismiss, Similar: similar},
		Srv:   &services.Services{GraphNodeGRPC: f.graph, ActorsGRPC: f.actors, SocialgraphGRPC: similar.relations},
	})
	return f, similar
}

func related(answer map[string]any, key string) string {
	ids := []int64{}
	for _, item := range answer["items"].([]any) {
		ids = append(ids, int64(item.(map[string]any)[key].(float64)))
	}
	return fmt.Sprint(ids)
}

func TestRelatedPostsLeaveOutWhatTheViewerMayNotSeeOrKeptFromThemselves(t *testing.T) {
	f, similar := newSimilarFixture(t)
	similar.found[constants.ReasonCollectedTogether] = []scoring.Hit{
		{ID: 11, Count: 3, IDs: []int64{70}},
		{ID: 12, Count: 2, IDs: []int64{70}},
		{ID: 13, Count: 1, IDs: []int64{71}},
	}
	f.graph.hidden[12] = true
	similar.hidden[13] = true

	code, answer := f.call(f.handlers.Similar.RelatedPosts, http.MethodGet, "/", person(1), "", "id", fmt.Sprint(aPost))
	if code != http.StatusOK {
		t.Fatalf("answered %d", code)
	}
	if got := related(answer, "post_id"); got != "[11]" {
		t.Errorf("related %s, want [11]", got)
	}
	if named := answer["related"].([]any); len(named) != 1 {
		t.Errorf("named %d, want the one collection the post is in", len(named))
	}
}

func TestWeakFindsAloneAreNotSent(t *testing.T) {
	f, similar := newSimilarFixture(t)
	// One shared hashtag, and the same writer: neither enough.
	similar.found[constants.ReasonSharesHashtags] = []scoring.Hit{{ID: 11, Count: 1}}
	similar.found[constants.ReasonSameAuthor] = []scoring.Hit{{ID: 12, Count: 1}}

	_, answer := f.call(f.handlers.Similar.RelatedPosts, http.MethodGet, "/", nil, "", "id", fmt.Sprint(aPost))
	if got := related(answer, "post_id"); got != "[]" {
		t.Errorf("related %s, want none", got)
	}
}

func TestTheSameWriterOnlyFills(t *testing.T) {
	f, similar := newSimilarFixture(t)
	similar.found[constants.ReasonCitedTogether] = []scoring.Hit{{ID: 11, Count: 1}}
	similar.found[constants.ReasonSameAuthor] = []scoring.Hit{{ID: 12, Count: 1}, {ID: 13, Count: 1}}

	_, answer := f.call(f.handlers.Similar.RelatedPosts, http.MethodGet, "/", nil, "", "id", fmt.Sprint(aPost))
	if got := related(answer, "post_id"); got != "[11 12 13]" {
		t.Errorf("related %s, want the cited one first, then the writer's", got)
	}
}

func TestAtMostNineAreSentUnlessAsked(t *testing.T) {
	f, similar := newSimilarFixture(t)
	for id := int64(11); id <= 30; id++ {
		similar.found[constants.ReasonCollectedTogether] = append(similar.found[constants.ReasonCollectedTogether], scoring.Hit{ID: id, Count: 1})
	}

	_, answer := f.call(f.handlers.Similar.RelatedPosts, http.MethodGet, "/", nil, "", "id", fmt.Sprint(aPost))
	if n := len(answer["items"].([]any)); n != constants.RelatedLimit {
		t.Errorf("sent %d, want %d", n, constants.RelatedLimit)
	}
}

func TestWhatIsFoundIsWorkedOutOnceForEverybody(t *testing.T) {
	f, similar := newSimilarFixture(t)
	similar.found[constants.ReasonCollectedTogether] = []scoring.Hit{{ID: 11, Count: 1}}

	f.call(f.handlers.Similar.RelatedPosts, http.MethodGet, "/", person(1), "", "id", fmt.Sprint(aPost))
	f.call(f.handlers.Similar.RelatedPosts, http.MethodGet, "/", person(2), "", "id", fmt.Sprint(aPost))
	f.call(f.handlers.Similar.RelatedPosts, http.MethodGet, "/", nil, "", "id", fmt.Sprint(aPost))
	if similar.worked != 1 {
		t.Errorf("worked out %d times, want once", similar.worked)
	}
}

func TestNothingIsSaidOfWhatTheViewerMayNotSee(t *testing.T) {
	f, similar := newSimilarFixture(t)
	similar.found[constants.ReasonCollectedTogether] = []scoring.Hit{{ID: 11, Count: 3}}

	f.graph.hidden[aPost] = true
	if code, _ := f.call(f.handlers.Similar.RelatedPosts, http.MethodGet, "/", person(1), "", "id", fmt.Sprint(aPost)); code != http.StatusNotFound {
		t.Errorf("a post the viewer may not see: %d, want 404", code)
	}
	if code, _ := f.call(f.handlers.Similar.RelatedPosts, http.MethodGet, "/", person(1), "", "id", fmt.Sprint(notOurs)); code != http.StatusNotFound {
		t.Errorf("a post that is not there: %d, want 404", code)
	}
	// A profile is not a post, nor a post a profile.
	if code, _ := f.call(f.handlers.Similar.RelatedPosts, http.MethodGet, "/", person(1), "", "id", fmt.Sprint(aPerson)); code != http.StatusNotFound {
		t.Errorf("related posts of a profile: %d, want 404", code)
	}
	f.graph.hidden[aPost] = false
	if code, _ := f.call(f.handlers.Similar.SimilarProfiles, http.MethodGet, "/", person(1), "", "id", fmt.Sprint(aPost)); code != http.StatusNotFound {
		t.Errorf("similar profiles of a post: %d, want 404", code)
	}
	// Kept to a few, it says nothing of what it goes with.
	_, answer := f.call(f.handlers.Similar.RelatedPosts, http.MethodGet, "/", person(1), "", "id", fmt.Sprint(aPrivate))
	if got := related(answer, "post_id"); got != "[]" {
		t.Errorf("related to a post kept to a few: %s, want none", got)
	}
}

func TestSimilarProfilesNeverTheViewer(t *testing.T) {
	f, similar := newSimilarFixture(t)
	similar.found[constants.ReasonCollectedWith] = []scoring.Hit{{ID: 1, Count: 3}, {ID: 7, Count: 2}}

	_, answer := f.call(f.handlers.Similar.SimilarProfiles, http.MethodGet, "/", person(1), "", "id", fmt.Sprint(aPerson))
	if got := related(answer, "actor_id"); got != "[7]" {
		t.Errorf("similar %s, want [7]", got)
	}
}

func TestSimilarProfilesSayWhoFollowsTheViewer(t *testing.T) {
	f, similar := newSimilarFixture(t)
	similar.found[constants.ReasonCollectedWith] = []scoring.Hit{{ID: 7, Count: 2}}
	similar.relations.follows[7] = true

	follows := func(answer map[string]any) any {
		items := answer["items"].([]any)
		if len(items) != 1 {
			t.Fatalf("items %v, want one", items)
		}
		return items[0].(map[string]any)["actor"].(map[string]any)["is_following_viewer"]
	}
	// Signed in: 7 follows the viewer, for + Follow back.
	_, answer := f.call(f.handlers.Similar.SimilarProfiles, http.MethodGet, "/", person(1), "", "id", fmt.Sprint(aPerson))
	if got := follows(answer); got != true {
		t.Errorf("is_following_viewer %v, want true", got)
	}
	// Nothing is asked for a visitor.
	_, answer = f.call(f.handlers.Similar.SimilarProfiles, http.MethodGet, "/", nil, "", "id", fmt.Sprint(aPerson))
	if got := follows(answer); got != nil {
		t.Errorf("is_following_viewer %v for a visitor, want none", got)
	}
}

func TestSimilarProfilesLeaveOutWhomTheViewerFollows(t *testing.T) {
	f, similar := newSimilarFixture(t)
	similar.found[constants.ReasonCollectedWith] = []scoring.Hit{{ID: 7, Count: 3}, {ID: 8, Count: 2}}
	similar.relations.leads[7] = true

	_, answer := f.call(f.handlers.Similar.SimilarProfiles, http.MethodGet, "/", person(1), "", "id", fmt.Sprint(aPerson))
	if got := related(answer, "actor_id"); got != "[8]" {
		t.Errorf("similar %s, want 8 alone", got)
	}
	if total := answer["total"].(float64); total != 1 {
		t.Errorf("total %v, want 1", total)
	}
	// A visitor follows nobody.
	_, answer = f.call(f.handlers.Similar.SimilarProfiles, http.MethodGet, "/", nil, "", "id", fmt.Sprint(aPerson))
	if got := related(answer, "actor_id"); got != "[7 8]" {
		t.Errorf("similar %s for a visitor, want both", got)
	}
}

func TestSimilarProfilesComeThreeAtATime(t *testing.T) {
	f, similar := newSimilarFixture(t)
	for id := int64(11); id <= 20; id++ {
		similar.found[constants.ReasonCollectedWith] = append(similar.found[constants.ReasonCollectedWith], scoring.Hit{ID: id, Count: 3})
	}

	// Three on the card, and how many there are in all.
	_, answer := f.call(f.handlers.Similar.SimilarProfiles, http.MethodGet, "/", nil, "", "id", fmt.Sprint(aPerson))
	if got := related(answer, "actor_id"); got != "[11 12 13]" {
		t.Errorf("similar %s, want the best three", got)
	}
	if total := answer["total"].(float64); total != 10 {
		t.Errorf("total %v, want 10", total)
	}
	// The rest a page at a time, for the dialog.
	_, answer = f.call(f.handlers.Similar.SimilarProfiles, http.MethodGet, "/?start=8&limit=5", nil, "", "id", fmt.Sprint(aPerson))
	if got := related(answer, "actor_id"); got != "[19 20]" {
		t.Errorf("similar %s, want the last two", got)
	}
}

func TestThePhotosOrTheRestWhenAsked(t *testing.T) {
	f, similar := newSimilarFixture(t)
	similar.found[constants.ReasonCollectedTogether] = []scoring.Hit{
		{ID: 11, Count: 3}, {ID: 12, Count: 2}, {ID: 13, Count: 1},
	}
	similar.photos[13] = true

	_, answer := f.call(f.handlers.Similar.RelatedPosts, http.MethodGet, "/?kind=photo", nil, "", "id", fmt.Sprint(aPhoto))
	if got := related(answer, "post_id"); got != "[13]" {
		t.Errorf("related %s, want the photo alone", got)
	}
	// The total is of every kind, for the whole list.
	if total := answer["total"].(float64); total != 3 {
		t.Errorf("total %v, want 3", total)
	}
	// Or every other kind, for the rows under the photos.
	_, answer = f.call(f.handlers.Similar.RelatedPosts, http.MethodGet, "/?kind=other", nil, "", "id", fmt.Sprint(aPhoto))
	if got := related(answer, "post_id"); got != "[11 12]" {
		t.Errorf("related %s, want every kind but photos", got)
	}
	// Otherwise by how related they are, whatever their kind.
	_, answer = f.call(f.handlers.Similar.RelatedPosts, http.MethodGet, "/", nil, "", "id", fmt.Sprint(aPhoto))
	if got := related(answer, "post_id"); got != "[11 12 13]" {
		t.Errorf("related %s, want the best first", got)
	}
}

func TestRelatedPostsComeAPageAtATime(t *testing.T) {
	f, similar := newSimilarFixture(t)
	for id := int64(11); id <= 40; id++ {
		similar.found[constants.ReasonCollectedTogether] = append(similar.found[constants.ReasonCollectedTogether], scoring.Hit{ID: id, Count: 1})
	}
	f.graph.hidden[11] = true

	_, answer := f.call(f.handlers.Similar.RelatedPosts, http.MethodGet, "/?start=24&limit=10", nil, "", "id", fmt.Sprint(aPost))
	if total := answer["total"].(float64); total != 29 {
		t.Errorf("total %v, want the 29 the viewer may see", total)
	}
	if got := related(answer, "post_id"); got != "[36 37 38 39 40]" {
		t.Errorf("the last page: %s", got)
	}
}

// Each person ranks their related posts by their own weights (roadmap row
// 216 of anahita-web); everybody else, and a visitor, by the service's,
// and what is found is still worked out once.
func TestRelatedPostsByTheViewersOwnWeights(t *testing.T) {
	f, similar := newSimilarFixture(t)
	similar.found[constants.ReasonCollectedTogether] = []scoring.Hit{{ID: 11, Count: 1}}
	similar.found[constants.ReasonSharesHashtags] = []scoring.Hit{{ID: 12, Count: 3}}

	_, answer := f.call(f.handlers.Similar.RelatedPosts, http.MethodGet, "/", person(1), "", "id", fmt.Sprint(aPost))
	if got := related(answer, "post_id"); got != "[11 12]" {
		t.Fatalf("related %s by the service's weights", got)
	}

	status, _ := f.call(f.handlers.Preferences.Edit, http.MethodPut, "/", person(1),
		`{"related_weights":{"collected_together":0,"shares_hashtags":10}}`)
	if status != http.StatusOK {
		t.Fatalf("saving the weights answered %d", status)
	}
	_, answer = f.call(f.handlers.Similar.RelatedPosts, http.MethodGet, "/", person(1), "", "id", fmt.Sprint(aPost))
	if got := related(answer, "post_id"); got != "[12]" {
		t.Errorf("related %s by the viewer's weights, want the hashtags alone", got)
	}
	for _, viewer := range []*entities.Viewer{person(2), nil} {
		_, answer = f.call(f.handlers.Similar.RelatedPosts, http.MethodGet, "/", viewer, "", "id", fmt.Sprint(aPost))
		if got := related(answer, "post_id"); got != "[11 12]" {
			t.Errorf("somebody else had %s", got)
		}
	}
	if similar.worked != 1 {
		t.Errorf("worked out %d times, want once", similar.worked)
	}
}
