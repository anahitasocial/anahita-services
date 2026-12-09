package handlers

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"activitypub/remote"

	"anahita-libs/constants"
	"anahita-libs/data/entities"
	"anahita-libs/data/services"
	"anahita-libs/timelines"
)

const (
	alicesCollection = "https://mastodon.example/users/alice/collections/beans"
	alicesSecond     = "https://mastodon.example/users/alice/statuses/2"
	alicesList       = "https://mastodon.example/users/alice/collections"
)

// What the graph keeps of a collection's citations, put in and changed.
func (f *citationEdges) BatchAdd(edges []*entities.AnahitaEdge) ([]*entities.AnahitaEdge, error) {
	for _, edge := range edges {
		copied := *edge
		copied.ID = int64(2000 + len(f.edges) + len(f.deleted))
		f.edges = append(f.edges, &copied)
	}
	return edges, nil
}

func (f *citationEdges) BatchEdit(edges []*entities.AnahitaEdge) ([]*entities.AnahitaEdge, error) {
	for _, edited := range edges {
		for _, edge := range f.edges {
			if edge.ID == edited.ID {
				*edge = *edited
			}
		}
	}
	return edges, nil
}

// Browse as far as counting somebody's collections goes.
func (f *fakeNodes) Browse(req *services.GraphNodeBrowseRequest) ([]*entities.AnahitaNode, error) {
	out := []*entities.AnahitaNode{}
	for _, node := range f.people {
		for _, kind := range req.Types {
			for _, owner := range req.OwnerIDs {
				if node.Type == kind && node.OwnerID == owner {
					out = append(out, node)
				}
			}
		}
	}
	return out, nil
}

// inWorld is Ana following Alice, whose first note is kept here and whose
// second is on her server.
func inWorld(t *testing.T) (*inboxWorld, *citationEdges) {
	t.Helper()
	w, _ := settledWorld()
	w.fromAlice(received(alicesNote, "<p>hi</p>", ""))
	citations := &citationEdges{}
	w.h.Edges = citations
	w.fetcher.pages = map[string]string{
		alicesSecond: `{"id":"` + alicesSecond + `","type":"Note","attributedTo":"` + aliceID + `","content":"<p>second</p>","published":"2026-09-02T12:00:00Z","to":["https://www.w3.org/ns/activitystreams#Public"]}`,
	}
	return w, citations
}

func (w *inboxWorld) keptCollection() *entities.AnahitaNode {
	found, _ := w.nodes.find(func(n *entitiesNode) bool { return n.URI == alicesCollection })
	return found
}

// order is the posts of a kept collection, by their addresses, in order.
func (w *inboxWorld) order(citations *citationEdges, collection *entities.AnahitaNode) []string {
	edges, _ := citations.BatchReadByFilters(&services.GraphEdgeBatchReadByFiltersRequest{NodeAID: collection.ID})
	out := make([]string, len(edges))
	for _, edge := range edges {
		post, _ := w.nodes.Read(edge.NodeBID)
		if post == nil || edge.Ordering < 1 || int(edge.Ordering) > len(out) {
			continue
		}
		out[edge.Ordering-1] = post.URI
	}
	return out
}

func collectionSent(kind, items, extra string) string {
	return `{"id":"` + alicesCollection + `/` + strings.ToLower(kind) + `","type":"` + kind + `","actor":"` + aliceID + `","object":{"id":"` + alicesCollection +
		`","type":"OrderedCollection","attributedTo":"` + aliceID + `","name":"Beans","summary":"<p>What <strong>grew</strong></p>","published":"2026-09-03T12:00:00Z",` +
		`"to":["https://www.w3.org/ns/activitystreams#Public"],"orderedItems":[` + items + `]` + extra + `}}`
}

// objectOf is what an activity carries, as its author's server serves it.
func objectOf(activity string) string {
	return activity[strings.Index(activity, `"object":`)+len(`"object":`) : len(activity)-1]
}

// THE RULE THIS GUARDS (roadmap row 66, item 6): a collection of somebody
// followed from here is kept as it is on their server, read from there:
// its name, its words, and its posts in its order, a post not here yet
// read from its own server.
func TestACollectionFromElsewhereIsKept(t *testing.T) {
	w, citations := inWorld(t)
	items := `"` + alicesSecond + `","` + alicesNote + `"`
	// What arrives is not believed: what her server says is.
	w.fetcher.pages[alicesCollection] = objectOf(collectionSent("Create", items, ""))

	if rec := w.fromAlice(collectionSent("Create", `"https://mastodon.example/elsewhere"`, "")); rec.Code != http.StatusAccepted {
		t.Fatalf("%d", rec.Code)
	}
	kept := w.keptCollection()
	if kept == nil {
		t.Fatal("not kept")
	}
	if kept.Type != constants.NodeMediumCollectionEntityType || kept.Name != "Beans" || kept.Body != "What **grew**" {
		t.Errorf("kept as %s %q %q", kept.Type, kept.Name, kept.Body)
	}
	if got := w.order(citations, kept); strings.Join(got, " ") != alicesSecond+" "+alicesNote {
		t.Errorf("in it: %v", got)
	}

	// Changed there: one taken out, which goes here too.
	w.fetcher.pages[alicesCollection] = strings.Replace(w.fetcher.pages[alicesCollection], items, `"`+alicesNote+`"`, 1)
	w.fromAlice(collectionSent("Update", `"`+alicesNote+`"`, ""))
	if got := w.order(citations, kept); strings.Join(got, " ") != alicesNote {
		t.Errorf("after the change: %v", got)
	}
}

// THE RULE THIS GUARDS: a collection is kept only of somebody followed from
// here, open to everybody, at an address on its author's own server, and
// said to be theirs.
func TestACollectionFromElsewhereIsKeptOnlyWhenItShouldBe(t *testing.T) {
	cases := map[string]func(w *inboxWorld){
		"not public": func(w *inboxWorld) {
			w.fetcher.pages[alicesCollection] = `{"id":"` + alicesCollection + `","type":"OrderedCollection","attributedTo":"` + aliceID + `","to":["` + aliceID + `/followers"],"orderedItems":[]}`
		},
		"not hers": func(w *inboxWorld) {
			w.fetcher.pages[alicesCollection] = `{"id":"` + alicesCollection + `","type":"OrderedCollection","attributedTo":"https://mastodon.example/users/bob","orderedItems":[]}`
		},
		"not followed": func(w *inboxWorld) {
			w.fetcher.pages[alicesCollection] = `{"id":"` + alicesCollection + `","type":"OrderedCollection","attributedTo":"` + aliceID + `","orderedItems":[]}`
			for key, follow := range w.follows.kept {
				if follow.LocalID == anaID {
					delete(w.follows.kept, key)
				}
			}
		},
		"followers": func(w *inboxWorld) {
			w.fetcher.pages[alicesCollection] = `{"id":"` + alicesCollection + `","type":"OrderedCollectionPage","attributedTo":"` + aliceID + `","orderedItems":[]}`
		},
	}
	for name, setUp := range cases {
		t.Run(name, func(t *testing.T) {
			w, _ := inWorld(t)
			setUp(w)
			w.fromAlice(collectionSent("Create", "", ""))
			if w.keptCollection() != nil {
				t.Error("kept")
			}
		})
	}

	// One at another server's address is not hers to send.
	w, _ := inWorld(t)
	other := strings.ReplaceAll(collectionSent("Create", "", ""), alicesCollection, "https://other.example/c/1")
	w.fromAlice(other)
	if found, _ := w.nodes.find(func(n *entitiesNode) bool { return n.URI == "https://other.example/c/1" }); found != nil {
		t.Error("kept from another server")
	}
}

// THE RULE THIS GUARDS: a timeline from another Anahita server is kept as a
// timeline, each post at its date there, with its caption.
func TestATimelineFromElsewhereKeepsItsDates(t *testing.T) {
	w, citations := inWorld(t)
	items := `{"type":"Object","object":"` + alicesNote + `","startTime":"2026-03-01T00:00:00Z","datePrecision":"month","summary":"Sown"},` +
		`{"type":"Object","object":"` + alicesSecond + `","startTime":"2026-09-02T10:30:00Z","datePrecision":"minute"}`
	sent := collectionSent("Create", items, "")
	w.fetcher.pages[alicesCollection] = objectOf(sent)
	w.fromAlice(sent)

	kept := w.keptCollection()
	if kept == nil || kept.Type != constants.NodeMediumTimelineEntityType {
		t.Fatalf("kept as %+v", kept)
	}
	if len(citations.edges) != 2 {
		t.Fatalf("%d in it", len(citations.edges))
	}
	first := timelines.Read(citations.edges[0].Meta)
	if first == nil || first.Date != "2026-03" || first.Precision != timelines.Month || first.Caption != "Sown" {
		t.Errorf("first at %+v", first)
	}
	if second := timelines.Read(citations.edges[1].Meta); second == nil || second.Date != "2026-09-02T10:30Z" {
		t.Errorf("second at %+v", second)
	}
}

// THE RULE THIS GUARDS: Pixelfed's collections, listed on the profile and
// read a page at a time, are kept as an Anahita server's are; an Add or a
// Remove whose target is one of them has it read again.
func TestPixelfedsCollectionsAreReadFromTheProfile(t *testing.T) {
	w, citations := inWorld(t)
	w.fetcher.postCollections = alicesList
	w.fetcher.pages[alicesList] = `{"id":"` + alicesList + `","type":"OrderedCollection","first":"` + alicesList + `?page=1"}`
	w.fetcher.pages[alicesList+"?page=1"] = `{"type":"OrderedCollectionPage","orderedItems":["` + alicesCollection + `"]}`
	w.fetcher.pages[alicesCollection] = `{"id":"` + alicesCollection + `","type":"PostCollection","attributedTo":"` + aliceID + `","name":"Beans","first":"` + alicesCollection + `?page=1"}`
	w.fetcher.pages[alicesCollection+"?page=1"] = `{"type":"OrderedCollectionPage","orderedItems":["` + alicesNote + `"],"next":"` + alicesCollection + `?page=2"}`
	w.fetcher.pages[alicesCollection+"?page=2"] = `{"type":"OrderedCollectionPage","orderedItems":["` + alicesSecond + `"]}`

	alice, _ := w.actors.ReadByURI(aliceID)
	actor, err := remote.Fetch(context.Background(), w.fetcher, aliceID, w.h.Site.IsOurs)
	if err != nil || actor.PostCollections != alicesList {
		t.Fatalf("%v %+v", err, actor)
	}
	w.h.pullCollections(alice, actor)

	kept := w.keptCollection()
	if kept == nil {
		t.Fatal("not kept")
	}
	if got := w.order(citations, kept); strings.Join(got, " ") != alicesNote+" "+alicesSecond {
		t.Errorf("in it: %v", got)
	}

	// Her second post taken out there.
	w.fetcher.pages[alicesCollection+"?page=1"] = `{"type":"OrderedCollectionPage","orderedItems":["` + alicesNote + `"]}`
	w.fromAlice(`{"id":"` + alicesCollection + `#remove/2","type":"Remove","actor":"` + aliceID + `","object":"` + alicesSecond + `","target":"` + alicesCollection + `"}`)
	if got := w.order(citations, kept); strings.Join(got, " ") != alicesNote {
		t.Errorf("after the Remove: %v", got)
	}
	// And put back.
	w.fetcher.pages[alicesCollection+"?page=1"] = `{"type":"OrderedCollectionPage","orderedItems":["` + alicesSecond + `","` + alicesNote + `"]}`
	w.fromAlice(`{"id":"` + alicesCollection + `#add/2","type":"Add","actor":"` + aliceID + `","object":"` + alicesSecond + `","target":"` + alicesCollection + `"}`)
	if got := w.order(citations, kept); strings.Join(got, " ") != alicesSecond+" "+alicesNote {
		t.Errorf("after the Add: %v", got)
	}
}

// THE RULE THIS GUARDS: the post another Anahita server sends to tell
// timelines of a collection is not kept as a post of its own; a reply to it
// is a reply to the collection kept here.
func TestACollectionsAnnouncementIsTheCollection(t *testing.T) {
	w, _ := inWorld(t)
	announcement := alicesCollection + "/announcement"
	w.fromAlice(received(announcement, "<p>Beans</p>", `,"tag":[{"type":"Link","mediaType":"application/ld+json; profile=\"https://www.w3.org/ns/activitystreams\"","href":"`+alicesCollection+`"}]`))
	if found, _ := w.nodes.find(func(n *entitiesNode) bool { return n.URI == announcement }); found != nil {
		t.Error("kept as a post")
	}

	sent := collectionSent("Create", `"`+alicesNote+`"`, "")
	w.fetcher.pages[alicesCollection] = objectOf(sent)
	w.fromAlice(sent)
	kept := w.keptCollection()
	if kept == nil {
		t.Fatal("not kept")
	}
	if answered := w.h.answeredHere(announcement); answered == nil || answered.ID != kept.ID {
		t.Errorf("answered %+v", answered)
	}
}
