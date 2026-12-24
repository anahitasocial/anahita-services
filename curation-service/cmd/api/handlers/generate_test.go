package handlers

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"anahita-libs/data/entities"
	"anahita-libs/feeds"
	"anahita-libs/timelines"
	"curation/config"
	"curation/constants"
)

// fakeFeed is the graph's custom feed: posts, newest first, each page older
// than the cursor, as feed_custom.go reads them.
type fakeFeed struct {
	posts    []*entities.AnahitaNode
	reads    int
	gathered int
}

// Gather is how a timeline reads it (roadmap row 229 of anahita-web).
func (f *fakeFeed) Gather(def *feeds.Definition, ownerID int64, before feeds.Cursor, limit uint64,
	viewer *entities.Viewer) ([]*entities.AnahitaNode, error) {
	f.gathered++
	return f.Browse(def, ownerID, before, limit, viewer, "")
}

func (f *fakeFeed) Browse(def *feeds.Definition, ownerID int64, before feeds.Cursor, limit uint64,
	viewer *entities.Viewer, place string) ([]*entities.AnahitaNode, error) {
	f.reads++
	page := []*entities.AnahitaNode{}
	for _, post := range f.posts {
		older := post.CreatedAt.Before(before.CreatedAt) ||
			(post.CreatedAt.Equal(before.CreatedAt) && post.ID < before.ID)
		if before.IsZero() || older {
			page = append(page, post)
		}
		if uint64(len(page)) == limit {
			break
		}
	}
	return page, nil
}

// The conference, Ceres Station's, ran from 9 to 17, 10 July 2026.
var (
	opening = time.Date(2026, 7, 10, 9, 0, 0, 0, time.UTC)
	closing = time.Date(2026, 7, 10, 17, 0, 0, 0, time.UTC)
	later   = time.Date(2026, 8, 1, 0, 0, 0, 0, time.UTC)
)

// posted is a note posted at a time, newest first in the feed.
func posted(id int64, at time.Time) *entities.AnahitaNode {
	post := node(id, note, amos, amos)
	post.CreatedAt = at
	// On Amos's profile, open to anyone.
	post.Owner = node(amos, "node.actor.person-service.person.v1", amos, amos)
	return post
}

// generating is a timeline of Ceres Station's conference, as a request.
func generating(start, end time.Time) *GenerateRequest {
	return &GenerateRequest{
		Definition: json.RawMessage(`{"filters":{"hashtags_any":["ceres"]}}`),
		Start:      start.Format(time.RFC3339),
		End:        end.Format(time.RFC3339),
	}
}

func generateWorld(posts ...*entities.AnahitaNode) (*CollectionHandler, *fakeFeed) {
	h, _ := world()
	h.kind = constants.Timeline
	h.Config = &config.Config{RecordingEvery: []string{"hourly", "daily"}, RecordingDays: 10}
	feed := &fakeFeed{posts: posts}
	h.Srv.FeedCustomGRPC = feed
	return h, feed
}

// THE RULE THIS GUARDS: a generated timeline holds what the terms find between the
// start and the end, oldest first, and neither a reply nor a collection.
func TestAGeneratedTimelineIsWhatWasPostedBetweenTheTimes(t *testing.T) {
	reply := posted(5, opening.Add(3*time.Hour))
	reply.RootID = 4
	collection := posted(6, opening.Add(4*time.Hour))
	collection.Type = constants.NodeMediumCollectionType
	h, feed := generateWorld(
		posted(7, closing.Add(time.Minute)), // after the end
		collection,
		reply,
		posted(3, opening.Add(2*time.Hour)),
		posted(2, opening),                   // at the start, in
		posted(1, opening.Add(-time.Minute)), // before it
	)

	found := h.gather(generating(opening, closing), &entities.Viewer{ID: naomi}, naomi, later)
	if found.status != 0 || found.tooMany {
		t.Fatalf("refused: %+v", found)
	}
	ids := []int64{}
	for _, post := range found.posts {
		ids = append(ids, post.ID)
	}
	if len(ids) != 2 || ids[0] != 2 || ids[1] != 3 {
		t.Fatalf("gathered %v, want [2 3]", ids)
	}
	// Read as a gathering, so that what another server's author asked to
	// be left out of is (roadmap row 229 of anahita-web).
	if feed.gathered == 0 || feed.gathered != feed.reads {
		t.Errorf("read %d times, %d of them as a gathering", feed.reads, feed.gathered)
	}
}

// THE RULE THIS GUARDS: the feed is read a page at a time, to the start;
// past a timeline's 100 posts nothing is gathered, and the terms are to be
// narrowed.
func TestAGeneratedTimelineIsReadAPageAtATimeUpToATimelinesWorth(t *testing.T) {
	many := func(n int) []*entities.AnahitaNode {
		posts := []*entities.AnahitaNode{}
		for i := n; i > 0; i-- {
			posts = append(posts, posted(int64(i), opening.Add(time.Duration(i)*time.Minute)))
		}
		return posts
	}

	h, feed := generateWorld(many(constants.MaxItems)...)
	found := h.gather(generating(opening, closing), &entities.Viewer{ID: naomi}, naomi, later)
	if found.tooMany || len(found.posts) != constants.MaxItems || feed.reads != 3 {
		t.Fatalf("gathered %d in %d reads (too many: %v), want 100 in 3", len(found.posts), feed.reads, found.tooMany)
	}

	h, _ = generateWorld(many(constants.MaxItems + 1)...)
	if found := h.gather(generating(opening, closing), &entities.Viewer{ID: naomi}, naomi, later); !found.tooMany {
		t.Fatalf("101 posts gathered, want too many")
	}
}

// THE RULE THIS GUARDS: the times are a start and a later end, the start
// already past; the terms are a feed's, refused for a feed's reasons, and
// an area around wherever the reader is has no place in a timeline.
func TestAGeneratedTimelinesTermsAndTimesAreChecked(t *testing.T) {
	h, _ := generateWorld()
	viewer := &entities.Viewer{ID: naomi}

	for name, req := range map[string]*GenerateRequest{
		ErrTimesInvalid + ": end first":     generating(closing, opening),
		ErrTimesInvalid + ": still to come": generating(later.Add(time.Hour), later.Add(2*time.Hour)),
		string(feeds.RefusedTooBroad) + ": nothing narrows": {
			Definition: json.RawMessage(`{}`), Start: opening.Format(time.RFC3339), End: closing.Format(time.RFC3339),
		},
		ErrNearLive + ": near the reader": {
			Definition: json.RawMessage(`{"filters":{"near":{"live":true,"radius_km":5}}}`),
			Start:      opening.Format(time.RFC3339), End: closing.Format(time.RFC3339),
		},
	} {
		found := h.gather(req, viewer, naomi, later)
		if found.refusal == nil || found.status != http.StatusUnprocessableEntity {
			t.Errorf("%s: not refused", name)
			continue
		}
		if want := name[:len(found.refusal.Error)]; found.refusal.Error != want {
			t.Errorf("%s: refused %q", name, found.refusal.Error)
		}
	}
}

// THE RULE THIS GUARDS: an end still to come gathers what was posted up to
// now.
func TestAGeneratedTimelineNowIsWhatWasPostedSoFar(t *testing.T) {
	h, _ := generateWorld(posted(3, opening.Add(2*time.Hour)), posted(2, opening.Add(time.Hour)))
	found := h.gather(generating(opening, closing), &entities.Viewer{ID: naomi}, naomi, opening.Add(90*time.Minute))
	if len(found.posts) != 1 || found.posts[0].ID != 2 {
		t.Fatalf("gathered %d, want the one posted before now", len(found.posts))
	}
}

// THE RULE THIS GUARDS: the preview counts what a timeline would gather.
func TestAGeneratedTimelineIsCountedBeforeItIsMade(t *testing.T) {
	h, _ := generateWorld(posted(3, opening.Add(2*time.Hour)), posted(2, opening.Add(time.Hour)))
	rec := ask(h.PreviewGenerate, naomi, nil, "", GeneratePreviewRequest{Generate: *generating(opening, closing)})
	got := GeneratePreviewResponse{}
	_ = json.Unmarshal(rec.Body.Bytes(), &got)
	if rec.Code != http.StatusOK || got.Count != 2 || got.TooMany {
		t.Fatalf("answered %d %+v, want 200 and 2", rec.Code, got)
	}

	h.kind = constants.Collection
	if rec := ask(h.PreviewGenerate, naomi, nil, "", GeneratePreviewRequest{Generate: *generating(opening, closing)}); rec.Code != http.StatusNotFound {
		t.Fatalf("a collection answered %d, want 404", rec.Code)
	}
}

// THE RULE THIS GUARDS: what is gathered goes in at the minute each was
// posted, put in by whoever made the timeline.
func TestAGeneratedTimelineGoesInAtItsDates(t *testing.T) {
	h, edges := world()
	h.kind = constants.Timeline
	timeline := node(walks, constants.NodeMediumTimelineType, naomi, naomi)
	if err := h.putGathered(timeline, []*entities.AnahitaNode{
		posted(2, opening.Add(time.Hour)), posted(3, opening.Add(2*time.Hour)),
	}, &entities.Viewer{ID: naomi}); err != nil {
		t.Fatal(err)
	}
	if len(edges.held) != 2 {
		t.Fatalf("%d put in, want 2", len(edges.held))
	}
	for _, edge := range edges.held {
		dated := timelines.Read(edge.Meta)
		if edge.CreatedBy != naomi || dated == nil || dated.Precision != timelines.Minute {
			t.Fatalf("put in %+v, dated %+v", edge, dated)
		}
	}
}

// THE RULE THIS GUARDS (the user, 2026-12-16): terms put in a timeline any
// post on the timeline's own profile, whoever may see it, so a private
// group's timeline holds its own private posts; anything else only when
// it is public information, the post and its profile both public. That its
// maker may see a post is not enough.
func TestTermsGatherOnlyTheProfilesOwnOrWhatIsPublic(t *testing.T) {
	const person = "node.actor.person-service.person.v1"
	on := func(owner int64, access, ownerAccess string) *entities.AnahitaNode {
		post := node(1, note, owner, amos)
		post.Access = access
		post.Owner = node(owner, person, owner, owner)
		post.Owner.Access = ownerAccess
		return post
	}
	unknownOwner := on(amos, "public", "public")
	unknownOwner.Owner = nil
	cases := []struct {
		name string
		post *entities.AnahitaNode
		want bool
	}{
		{"the profile's own, followers only", on(rocinante, "followers", "followers"), true},
		{"the profile's own, its maker's alone", on(rocinante, "myself", "myself"), true},
		{"another's, public", on(amos, "public", "public"), true},
		{"another's, public, a profile of no access of its own", on(amos, "public", ""), true},
		{"another's, followers only", on(amos, "followers", "public"), false},
		{"another's, signed in only", on(amos, "registered", "public"), false},
		{"public, on a profile for its followers", on(amos, "public", "followers"), false},
		{"public, its profile not known", unknownOwner, false},
	}
	for _, each := range cases {
		if got := mayGather(each.post, rocinante); got != each.want {
			t.Errorf("%s: %v, want %v", each.name, got, each.want)
		}
	}
}
