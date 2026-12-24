package handlers

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"activitypub/ap"
	"activitypub/data/repositories"
	"activitypub/remote"

	"anahita-libs/constants"
	"anahita-libs/data/entities"
)

// A group of another server, Rust's on a Lemmy, and the post of one of its
// members, Bob's, on a Pixelfed: the group repeats it, and it is kept on the
// group, written by Bob (roadmap row 73).
const (
	rustID   = "https://lemmy.example/c/rust"
	bobID    = "https://pixelfed.example/users/bob"
	postID   = "https://pixelfed.example/p/1"
	publicTo = "https://www.w3.org/ns/activitystreams#Public"
)

func groupFixtures(audience string) map[string]string {
	group, _ := json.Marshal(map[string]any{
		"id": rustID, "type": "Group", "preferredUsername": "rust", "name": "Rust",
		"inbox": rustID + "/inbox", "outbox": rustID + "/outbox",
		"publicKey": map[string]any{"id": rustID + "#main-key", "owner": rustID, "publicKeyPem": remoteKey.PublicPEM},
	})
	bob, _ := json.Marshal(map[string]any{
		"id": bobID, "type": "Person", "preferredUsername": "bob", "name": "Bob",
		"inbox":     bobID + "/inbox",
		"publicKey": map[string]any{"id": bobID + "#main-key", "owner": bobID, "publicKeyPem": remoteKey.PublicPEM},
	})
	post, _ := json.Marshal(map[string]any{
		"id": postID, "type": "Page", "attributedTo": bobID, "name": "Rust post",
		"content": "<p>Hello, the group.</p>", "to": []string{publicTo}, "audience": audience,
		"published": "2026-12-10T10:00:00Z",
	})
	return map[string]string{rustID: string(group), bobID: string(bob), postID: string(post)}
}

// Keeps the group as a followed one: followed here, and kept with its node.
func followedGroup(t *testing.T, iw *inboxWorld) *entities.AnahitaNode {
	t.Helper()
	group, err := remote.Fetch(context.Background(), iw.fetcher, rustID, iw.h.Site.IsOurs)
	if err != nil || !group.Group {
		t.Fatalf("reading the group: %+v (%v)", group, err)
	}
	node, err := iw.h.keep(group)
	if err != nil || node.Type != constants.NodeActorActivityPubGroupEntityType {
		t.Fatalf("keeping the group: %+v (%v)", node, err)
	}
	iw.follows.kept[followKey(anaID, node.ID, "out")] = &repositories.Follow{
		LocalID: anaID, RemoteID: node.ID, Direction: repositories.FollowOut, State: repositories.FollowAccepted,
	}
	return node
}

func announce(object string) *ap.Activity {
	var activity ap.Activity
	_ = json.Unmarshal([]byte(`{"id":"https://lemmy.example/activities/1","type":"Announce","actor":"`+rustID+`","object":`+object+`}`), &activity)
	return &activity
}

// The post a group repeats is kept on the group, and written by its author.
func TestAPostAGroupRepeatsIsKeptOnTheGroupWrittenByItsAuthor(t *testing.T) {
	iw := newInboxWorld()
	iw.fetcher.pages = groupFixtures(rustID)
	group := followedGroup(t, iw)

	from := &remote.Actor{ID: rustID}
	if err := iw.h.announced(context.Background(), from, announce(`"`+postID+`"`)); err != nil {
		t.Fatalf("announced: %v", err)
	}

	kept, _ := iw.nodes.ReadByURI(postID)
	if kept == nil {
		t.Fatal("the post was not kept")
	}
	bob, _ := iw.nodes.ReadByURI(bobID)
	if bob == nil || kept.OwnerID != group.ID || kept.CreatedBy != bob.ID {
		t.Errorf("kept as %+v; want owned by the group %d, written by bob %v", kept, group.ID, bob)
	}
	// A Page's title is its first line.
	if !strings.HasPrefix(kept.Body, "Rust post") || !strings.Contains(kept.Body, "Hello, the group.") {
		t.Errorf("body %q", kept.Body)
	}
}

// A topic NodeBB's category repeats is an Article, always with a title: kept
// on the group as a Page is, its title its first line. An Article its author
// sends alone, outside a group, is not kept, as a Page is not.
func TestAnArticleAGroupRepeatsIsKeptAsAPageIs(t *testing.T) {
	iw := newInboxWorld()
	iw.fetcher.pages = groupFixtures(rustID)
	iw.fetcher.pages[postID] = strings.Replace(iw.fetcher.pages[postID], `"type":"Page"`, `"type":"Article"`, 1)
	group := followedGroup(t, iw)

	if err := iw.h.announced(context.Background(), &remote.Actor{ID: rustID}, announce(`"`+postID+`"`)); err != nil {
		t.Fatalf("announced: %v", err)
	}
	kept, _ := iw.nodes.ReadByURI(postID)
	if kept == nil || kept.OwnerID != group.ID {
		t.Fatalf("an Article the group repeated was not kept on it: %+v", kept)
	}
	if !strings.HasPrefix(kept.Body, "Rust post") || !strings.Contains(kept.Body, "Hello, the group.") {
		t.Errorf("body %q", kept.Body)
	}

	// Its author's own, outside the group, though followed from here.
	bob, _ := iw.nodes.ReadByURI(bobID)
	bobKept, _ := iw.h.Actors.ReadByURI(bobID)
	if bob == nil || bobKept == nil {
		t.Fatal("bob was not kept")
	}
	iw.follows.kept[followKey(anaID, bob.ID, "out")] = &repositories.Follow{
		LocalID: anaID, RemoteID: bob.ID, Direction: repositories.FollowOut, State: repositories.FollowAccepted,
	}
	own := &ap.ReceivedNote{ID: "https://pixelfed.example/p/2", Type: "Article", Name: "Elsewhere",
		Content: "<p>Not in a group.</p>", To: json.RawMessage(`["` + publicTo + `"]`)}
	own.AttributedTo = json.RawMessage(`"` + bobID + `"`)
	if err := iw.h.keepNote(bobKept, own); err != nil {
		t.Fatalf("keepNote: %v", err)
	}
	if outside, _ := iw.nodes.ReadByURI(own.ID); outside != nil {
		t.Errorf("an Article outside a group was kept: %+v", outside)
	}
}

// What a group repeats that is not addressed to it, or is not public, is not
// kept: a group does not get to show a post of somebody's that is not in it.
func TestAPostNotAddressedToTheGroupIsNotKept(t *testing.T) {
	iw := newInboxWorld()
	iw.fetcher.pages = groupFixtures("https://lemmy.example/c/other")
	followedGroup(t, iw)

	if err := iw.h.announced(context.Background(), &remote.Actor{ID: rustID}, announce(`"`+postID+`"`)); err != nil {
		t.Fatalf("announced: %v", err)
	}
	if kept, _ := iw.nodes.ReadByURI(postID); kept != nil {
		t.Errorf("a post addressed to another group was kept on this one: %+v", kept)
	}
}

// Nothing is kept from a group nobody here follows.
func TestAGroupNobodyFollowsRepeatsNothingHere(t *testing.T) {
	iw := newInboxWorld()
	iw.fetcher.pages = groupFixtures(rustID)
	if _, err := iw.h.keep(&remote.Actor{ID: rustID, Domain: "lemmy.example", Handle: "rust@lemmy.example", Username: "rust", Group: true, Inbox: rustID + "/inbox", KeyID: rustID + "#main-key", PublicKeyPEM: remoteKey.PublicPEM}); err != nil {
		t.Fatalf("keeping the group: %v", err)
	}

	if err := iw.h.announced(context.Background(), &remote.Actor{ID: rustID}, announce(`"`+postID+`"`)); err != nil {
		t.Fatalf("announced: %v", err)
	}
	if kept, _ := iw.nodes.ReadByURI(postID); kept != nil {
		t.Errorf("kept for a group nobody follows: %+v", kept)
	}
}

// The group taking back what it repeated takes the post away, from the group
// that owns it.
func TestAGroupsDeletionTakesItsPostAway(t *testing.T) {
	iw := newInboxWorld()
	iw.fetcher.pages = groupFixtures(rustID)
	followedGroup(t, iw)
	from := &remote.Actor{ID: rustID}
	if err := iw.h.announced(context.Background(), from, announce(`"`+postID+`"`)); err != nil {
		t.Fatalf("announced: %v", err)
	}

	deletion := announce(`{"id":"https://pixelfed.example/p/1/delete","type":"Delete","actor":"` + bobID + `","object":"` + postID + `"}`)
	if err := iw.h.announced(context.Background(), from, deletion); err != nil {
		t.Fatalf("announced delete: %v", err)
	}
	if kept, _ := iw.nodes.ReadByURI(postID); kept != nil {
		t.Errorf("the post is still kept after the group deleted it: %+v", kept)
	}
}

// fakeRemovals keeps what was deleted as a post made here is, and by whom.
type fakeRemovals struct {
	deleted map[int64]int64
	// Why, as the remover said it.
	reasons map[int64]string
}

func (f *fakeRemovals) Delete(id int64, viewer *entities.Viewer) error {
	f.deleted[id] = viewer.ID
	if f.reasons != nil {
		f.reasons[id] = viewer.Moderation.Reason
	}
	return nil
}

// THE RULE THIS GUARDS: a post made here in a group of another server, which
// the group's moderators removed, goes here too, in the group's name, so the
// group reads the same on both servers (the user, 2026-12-11). Only a post in
// that group: nothing else made here is removed from elsewhere.
func TestAGroupsRemovalOfAPostMadeHereTakesItAway(t *testing.T) {
	for _, inGroup := range []bool{true, false} {
		iw := newInboxWorld()
		iw.fetcher.pages = groupFixtures(rustID)
		group := followedGroup(t, iw)
		removals := &fakeRemovals{deleted: map[int64]int64{}}
		iw.h.Removals = removals

		note := anasNote()
		if inGroup {
			note.OwnerID, note.OwnerType = group.ID, constants.NodeActorActivityPubGroupEntityType
		}
		iw.nodes.people = append(iw.nodes.people, note)
		_, _ = iw.objects.Begin(&repositories.Object{NodeID: noteID, UUID: noteUUID, ActorID: anaID})

		ours := "https://api.example.org/ap/notes/" + noteUUID
		removal := announce(`{"id":"https://lemmy.example/activities/remove-1","type":"Delete","actor":"https://lemmy.example/u/mod",` +
			`"object":"` + ours + `","summary":"","audience":"` + rustID + `"}`)
		if err := iw.h.announced(context.Background(), &remote.Actor{ID: rustID}, removal); err != nil {
			t.Fatalf("announced: %v", err)
		}
		by, removed := removals.deleted[noteID]
		if removed != inGroup {
			t.Errorf("in the group %v: removed %v", inGroup, removed)
		}
		if removed && by != group.ID {
			t.Errorf("removed in the name of %d, not the group %d", by, group.ID)
		}
	}
}

// THE RULE THIS GUARDS: the reason a group's moderator gave for removing a
// post made here, the Delete's summary, goes with the removal, as text, so
// that its author is told why (roadmap row 158 of anahita-web, item 9).
func TestAGroupsRemovalCarriesItsReason(t *testing.T) {
	iw := newInboxWorld()
	iw.fetcher.pages = groupFixtures(rustID)
	group := followedGroup(t, iw)
	removals := &fakeRemovals{deleted: map[int64]int64{}, reasons: map[int64]string{}}
	iw.h.Removals = removals

	note := anasNote()
	note.OwnerID, note.OwnerType = group.ID, constants.NodeActorActivityPubGroupEntityType
	iw.nodes.people = append(iw.nodes.people, note)
	_, _ = iw.objects.Begin(&repositories.Object{NodeID: noteID, UUID: noteUUID, ActorID: anaID})

	ours := "https://api.example.org/ap/notes/" + noteUUID
	removal := announce(`{"id":"https://lemmy.example/activities/remove-2","type":"Delete","actor":"https://lemmy.example/u/mod",` +
		`"object":"` + ours + `","summary":"<p><strong>Off   topic</strong>: &amp; repeated</p><p>Again</p>","audience":"` + rustID + `"}`)
	if err := iw.h.announced(context.Background(), &remote.Actor{ID: rustID}, removal); err != nil {
		t.Fatalf("announced: %v", err)
	}
	if got := removals.reasons[noteID]; got != "Off topic: & repeated Again" {
		t.Errorf("reason %q", got)
	}
}

// A group elsewhere repeating a post made here in it shares it with its
// followers, as Lemmy sends to the post's own server too: not a repost by
// the group. Its repeat of a post here that is not in it is one.
func TestAGroupsRepeatOfAPostMadeHereInItIsNotARepost(t *testing.T) {
	for _, inGroup := range []bool{true, false} {
		iw := newInboxWorld()
		iw.fetcher.pages = groupFixtures(rustID)
		group := followedGroup(t, iw)
		reposts := iw.withReposts()

		note := anasNote()
		if inGroup {
			note.OwnerID, note.OwnerType = group.ID, constants.NodeActorActivityPubGroupEntityType
		}
		iw.nodes.people = append(iw.nodes.people, note)
		_, _ = iw.objects.Begin(&repositories.Object{NodeID: noteID, UUID: noteUUID, ActorID: anaID})

		ours := "https://api.example.org/ap/notes/" + noteUUID
		if err := iw.h.announced(context.Background(), &remote.Actor{ID: rustID}, announce(`"`+ours+`"`)); err != nil {
			t.Fatalf("announced: %v", err)
		}
		if reposted := len(reposts.kept) == 1; reposted == inGroup {
			t.Errorf("in the group %v: reposts %v", inGroup, reposts.kept)
		}
	}
}

// A group elsewhere taking back its repeat of a post kept on it takes the
// post away, as Friendica's groups say its author's deletion; its repeat may
// quote the author's Create. A post made here goes too, in the group's name,
// as Friendica's groups say its moderators' removal, but only when it is in
// the group (the user, 2026-12-11).
func TestAGroupTakingBackItsRepeatTakesThePostAway(t *testing.T) {
	for name, quoted := range map[string]string{
		"the post":     `"` + postID + `"`,
		"their Create": `{"id":"` + postID + `/Create","type":"Create","actor":"` + bobID + `","object":"` + postID + `"}`,
	} {
		iw := newInboxWorld()
		iw.fetcher.pages = groupFixtures(rustID)
		followedGroup(t, iw)
		if err := iw.h.announced(context.Background(), &remote.Actor{ID: rustID}, announce(`"`+postID+`"`)); err != nil {
			t.Fatalf("%s: announced: %v", name, err)
		}
		if kept, _ := iw.nodes.ReadByURI(postID); kept == nil {
			t.Fatalf("%s: the post was not kept", name)
		}

		if err := iw.h.unannounced(&remote.Actor{ID: rustID}, announce(quoted)); err != nil {
			t.Fatalf("%s: unannounced: %v", name, err)
		}
		if kept, _ := iw.nodes.ReadByURI(postID); kept != nil {
			t.Errorf("%s: still kept: %+v", name, kept)
		}
	}

	for _, inGroup := range []bool{true, false} {
		iw := newInboxWorld()
		iw.fetcher.pages = groupFixtures(rustID)
		group := followedGroup(t, iw)
		removals := &fakeRemovals{deleted: map[int64]int64{}}
		iw.h.Removals = removals

		note := anasNote()
		if inGroup {
			note.OwnerID, note.OwnerType = group.ID, constants.NodeActorActivityPubGroupEntityType
		}
		iw.nodes.people = append(iw.nodes.people, note)
		_, _ = iw.objects.Begin(&repositories.Object{NodeID: noteID, UUID: noteUUID, ActorID: anaID})
		ours := "https://api.example.org/ap/notes/" + noteUUID
		if err := iw.h.unannounced(&remote.Actor{ID: rustID}, announce(`"`+ours+`"`)); err != nil {
			t.Fatalf("unannounced: %v", err)
		}
		by, removed := removals.deleted[noteID]
		if removed != inGroup {
			t.Errorf("a post made here, in the group %v: removed %v", inGroup, removed)
		}
		if removed && by != group.ID {
			t.Errorf("removed in the name of %d, not the group %d", by, group.ID)
		}
	}
}

// A Page's title is kept as its first line, unless its words say it already,
// and Pixelfed's "Photo" or "Photos" titles, said of pictures alone, are not.
func TestAPagesTitleIsItsFirstLine(t *testing.T) {
	cases := map[string]struct {
		note ap.ReceivedNote
		want string
	}{
		"a title and words":        {ap.ReceivedNote{Type: "Page", Name: "Rust <b>news</b>", Content: "<p>Hello</p>"}, "<p>Rust &lt;b&gt;news&lt;/b&gt;</p><p>Hello</p>"},
		"words that begin with it": {ap.ReceivedNote{Type: "Page", Name: "Hello", Content: "<p>Hello, all</p>"}, "<p>Hello, all</p>"},
		"a picture's Photo":        {ap.ReceivedNote{Type: "Page", Name: "Photo", Content: "<p>Pictures</p>"}, "<p>Pictures</p>"},
		"a picture's Photos":       {ap.ReceivedNote{Type: "Page", Name: "Photos", Content: ""}, ""},
		"a note with a name":       {ap.ReceivedNote{Type: "Note", Name: "Not a title", Content: "<p>Words</p>"}, "<p>Words</p>"},
		"an article's title":       {ap.ReceivedNote{Type: "Article", Name: "Docking", Content: "<p>Open</p>"}, "<p>Docking</p><p>Open</p>"},
	}
	for name, c := range cases {
		if got := pageContent(&c.note); got != c.want {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
}

// The group's post, kept on it, as its author sends it: changed, or taken
// back.
func authorsOwn(kind, body string) *ap.Activity {
	var activity ap.Activity
	_ = json.Unmarshal([]byte(`{"id":"https://pixelfed.example/activities/`+kind+`","type":"`+kind+`","actor":"`+bobID+`","object":`+body+`}`), &activity)
	return &activity
}

const changedPost = `{"id":"` + postID + `","type":"Page","attributedTo":"` + bobID + `","name":"Rust post","content":"<p>Changed.</p>","to":["` + publicTo + `"],"audience":"` + rustID + `"}`

// Its author changing a post the group repeated changes it on the group,
// though nobody here follows them.
func TestAnAuthorsChangeOfAGroupPostChangesItOnTheGroup(t *testing.T) {
	iw := newInboxWorld()
	iw.fetcher.pages = groupFixtures(rustID)
	group := followedGroup(t, iw)
	if err := iw.h.announced(context.Background(), &remote.Actor{ID: rustID}, announce(`"`+postID+`"`)); err != nil {
		t.Fatalf("announced: %v", err)
	}

	if err := iw.h.received(context.Background(), &remote.Actor{ID: bobID}, authorsOwn("Update", changedPost)); err != nil {
		t.Fatalf("received: %v", err)
	}
	kept, _ := iw.nodes.ReadByURI(postID)
	if kept == nil || kept.OwnerID != group.ID || !strings.Contains(kept.Body, "Changed.") {
		t.Errorf("kept as %+v; want changed, on the group %d", kept, group.ID)
	}
}

// Naming a group puts nothing in it: a post the group did not repeat, from
// somebody nobody here follows, is not kept.
func TestNamingAGroupPutsNothingInIt(t *testing.T) {
	iw := newInboxWorld()
	iw.fetcher.pages = groupFixtures(rustID)
	followedGroup(t, iw)
	bob, err := remote.Fetch(context.Background(), iw.fetcher, bobID, iw.h.Site.IsOurs)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := iw.h.keep(bob); err != nil {
		t.Fatal(err)
	}

	if err := iw.h.received(context.Background(), &remote.Actor{ID: bobID}, authorsOwn("Create", changedPost)); err != nil {
		t.Fatalf("received: %v", err)
	}
	if kept, _ := iw.nodes.ReadByURI(postID); kept != nil {
		t.Errorf("kept for naming the group: %+v", kept)
	}
}

// A post kept already on its author is not moved to the group that repeats
// it, and the group's server is not asked to send it again.
func TestAPostKeptOnItsAuthorStaysThere(t *testing.T) {
	iw := newInboxWorld()
	iw.fetcher.pages = groupFixtures(rustID)
	followedGroup(t, iw)
	bob, err := remote.Fetch(context.Background(), iw.fetcher, bobID, iw.h.Site.IsOurs)
	if err != nil {
		t.Fatal(err)
	}
	author, err := iw.h.keep(bob)
	if err != nil {
		t.Fatal(err)
	}
	theirs := entities.NewAnahitaNode()
	theirs.Type, theirs.URI, theirs.OriginDomain = constants.NodeMediumNoteEntityType, postID, "pixelfed.example"
	theirs.OwnerID, theirs.CreatedBy, theirs.Body = author.ID, author.ID, "Hello"
	if _, _, err := iw.nodes.UpsertRemote(theirs); err != nil {
		t.Fatal(err)
	}

	if err := iw.h.announced(context.Background(), &remote.Actor{ID: rustID}, announce(`"`+postID+`"`)); err != nil {
		t.Errorf("announced: %v; want taken as done", err)
	}
	if kept, _ := iw.nodes.ReadByURI(postID); kept == nil || kept.OwnerID != author.ID {
		t.Errorf("kept as %+v; want still on its author %d", kept, author.ID)
	}
}

// Its author taking back a post the group repeated takes it away from the
// group, as the group's server may not say so.
func TestAnAuthorsDeletionOfAGroupPostTakesItAway(t *testing.T) {
	iw := newInboxWorld()
	iw.fetcher.pages = groupFixtures(rustID)
	followedGroup(t, iw)
	if err := iw.h.announced(context.Background(), &remote.Actor{ID: rustID}, announce(`"`+postID+`"`)); err != nil {
		t.Fatalf("announced: %v", err)
	}

	if err := iw.h.withdrawn(&remote.Actor{ID: bobID}, authorsOwn("Delete", `"`+postID+`"`)); err != nil {
		t.Fatalf("withdrawn: %v", err)
	}
	if kept, _ := iw.nodes.ReadByURI(postID); kept != nil {
		t.Errorf("still kept after its author took it back: %+v", kept)
	}
}

// Carol, on the same Pixelfed as Bob, comments under his post in the group.
const (
	carolID   = "https://pixelfed.example/users/carol"
	commentID = "https://pixelfed.example/c/1"
)

func withComment(pages map[string]string, answers string) map[string]string {
	carol, _ := json.Marshal(map[string]any{
		"id": carolID, "type": "Person", "preferredUsername": "carol", "name": "Carol",
		"inbox":     carolID + "/inbox",
		"publicKey": map[string]any{"id": carolID + "#main-key", "owner": carolID, "publicKeyPem": remoteKey.PublicPEM},
	})
	comment, _ := json.Marshal(map[string]any{
		"id": commentID, "type": "Note", "attributedTo": carolID, "inReplyTo": answers,
		"content": "<p>Nice one.</p>", "to": []string{publicTo}, "cc": []string{bobID},
		"published": "2026-12-10T11:00:00Z",
	})
	pages[carolID], pages[commentID] = string(carol), string(comment)
	return pages
}

// Bob's post kept on the group, with Carol's comment to be read.
func groupThread(t *testing.T, answers string) (*inboxWorld, *entities.AnahitaNode, *entities.AnahitaNode) {
	t.Helper()
	iw := newInboxWorld()
	iw.fetcher.pages = withComment(groupFixtures(rustID), answers)
	group := followedGroup(t, iw)
	if err := iw.h.announced(context.Background(), &remote.Actor{ID: rustID}, announce(`"`+postID+`"`)); err != nil {
		t.Fatalf("announced: %v", err)
	}
	bobs, _ := iw.nodes.ReadByURI(postID)
	if bobs == nil {
		t.Fatal("bob's post was not kept")
	}
	return iw, group, bobs
}

// THE RULE THIS GUARDS: a comment in the thread of a group somebody here
// follows is kept under what it answers, its writer's own, whether the group
// repeats it or its writer's server sends it here; and the group's repeated
// deletion of it, as its moderators remove a comment, takes it away.
func TestACommentInAGroupsThreadIsKept(t *testing.T) {
	iw, _, bobs := groupThread(t, postID)

	if err := iw.h.announced(context.Background(), &remote.Actor{ID: rustID}, announce(`"`+commentID+`"`)); err != nil {
		t.Fatalf("announced: %v", err)
	}
	kept, _ := iw.nodes.ReadByURI(commentID)
	carol, _ := iw.nodes.ReadByURI(carolID)
	if kept == nil || carol == nil || kept.ParentID != bobs.ID || kept.OwnerID != carol.ID || kept.CreatedBy != carol.ID {
		t.Fatalf("kept as %+v; want under bob's post %d, carol's own %v", kept, bobs.ID, carol)
	}

	deletion := announce(`{"id":"https://lemmy.example/activities/delete-1","type":"Delete","actor":"` + rustID + `","object":"` + commentID + `"}`)
	if err := iw.h.announced(context.Background(), &remote.Actor{ID: rustID}, deletion); err != nil {
		t.Fatalf("announced delete: %v", err)
	}
	if kept, _ := iw.nodes.ReadByURI(commentID); kept != nil {
		t.Errorf("the comment is still kept after the group took it down: %+v", kept)
	}
}

// Sent here by its writer's server, as Pixelfed and Lemmy send a comment to
// whoever it answers, it is kept too, though nobody here follows Carol.
func TestACommentSentHereInAGroupsThreadIsKept(t *testing.T) {
	iw, _, bobs := groupThread(t, postID)

	var note ap.ReceivedNote
	_ = json.Unmarshal([]byte(iw.fetcher.pages[commentID]), &note)
	if err := iw.h.receivedReply(context.Background(), &remote.Actor{ID: carolID}, &note, &ap.Activity{}); err != nil {
		t.Fatalf("received: %v", err)
	}
	if kept, _ := iw.nodes.ReadByURI(commentID); kept == nil || kept.ParentID != bobs.ID {
		t.Errorf("kept as %+v; want under bob's post %d", kept, bobs.ID)
	}
}

// A comment the group repeats that is not in its thread is not kept: a
// group does not put replies under somebody else's posts here.
func TestACommentOutsideTheGroupsThreadIsNotKept(t *testing.T) {
	iw, _, _ := groupThread(t, "https://mastodon.example/users/alice/statuses/1")

	if err := iw.h.announced(context.Background(), &remote.Actor{ID: rustID}, announce(`"`+commentID+`"`)); err != nil {
		t.Fatalf("announced: %v", err)
	}
	if kept, _ := iw.nodes.ReadByURI(commentID); kept != nil {
		t.Errorf("kept outside the group's thread: %+v", kept)
	}
}
