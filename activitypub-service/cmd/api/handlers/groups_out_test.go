package handlers

import (
	"testing"
	"time"

	"activitypub/data/repositories"

	"anahita-libs/constants"
	"anahita-libs/data/entities"
)

// A group of another server, Rust, that Ana follows, and Bob's post in it,
// on which Ana replies (roadmap row 73, phase 2). The group is kept as a
// node of its own, with its inbox.
const (
	groupNodeID  = 990
	bobNodeID    = 991
	bobPostID    = 992
	groupReplyID = 993
)

func groupWorldForPosts(t *testing.T) *inboxWorld {
	t.Helper()
	w := notesWorld()
	w.actors.kept[groupNodeID] = &repositories.RemoteActor{NodeID: groupNodeID, URI: rustID, Inbox: rustID + "/inbox", KeyID: rustID + "#main-key"}
	w.actors.kept[bobNodeID] = &repositories.RemoteActor{NodeID: bobNodeID, URI: bobID, Inbox: bobID + "/inbox", KeyID: bobID + "#main-key"}

	group := entities.NewAnahitaNode()
	group.ID, group.Type, group.URI, group.Alias, group.Access, group.Enabled = groupNodeID, constants.NodeActorActivityPubGroupEntityType, rustID, "rust@lemmy.example", "public", true
	group.OriginDomain = "lemmy.example"
	bobPost := entities.NewAnahitaNode()
	bobPost.ID, bobPost.Type, bobPost.URI, bobPost.Access, bobPost.Enabled = bobPostID, constants.NodeMediumNoteEntityType, postID, "public", true
	bobPost.OwnerID, bobPost.OwnerType, bobPost.CreatedBy = groupNodeID, constants.NodeActorActivityPubGroupEntityType, bobNodeID
	bobPost.RootID = bobPostID
	bobPost.Body = "Hello, the group."
	bobPost.CreatedAt = time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)
	bob := entities.NewAnahitaNode()
	bob.ID, bob.Type, bob.URI, bob.Alias, bob.Access, bob.Enabled = bobNodeID, constants.NodeActorActivityPubPersonEntityType, bobID, "bob@pixelfed.example", "public", true
	bob.OriginDomain = "pixelfed.example"
	w.nodes.people = append(w.nodes.people, group, bob, bobPost)
	return w
}

// A post Ana makes in the group goes to the group's inbox as well as to her
// followers, names the group as its audience, and is addressed to it.
func TestAPostInAGroupOfAnotherServerGoesToTheGroup(t *testing.T) {
	w := groupWorldForPosts(t)
	note := w.note()
	note.OwnerID, note.OwnerType = groupNodeID, constants.NodeActorActivityPubGroupEntityType

	if err := w.h.HandleEvent(made(noteID)); err != nil {
		t.Fatal(err)
	}

	var toGroup, toFollower bool
	for _, sent := range w.queue.sent {
		switch sent.target {
		case rustID + "/inbox":
			toGroup = true
		case "https://mastodon.example/inbox":
			toFollower = true
		}
	}
	if !toGroup || !toFollower {
		t.Fatalf("sent to %v, want the group and a follower's server", w.queue.sent)
	}

	object, _ := w.queue.sent[0].payload["object"].(map[string]any)
	if object["audience"] != rustID {
		t.Errorf("audience %v, want the group", object["audience"])
	}
	if cc, _ := object["cc"].([]any); !containsAny(cc, rustID) || !containsAny(cc, anaActor+"/followers") {
		t.Errorf("cc %v, want the group and her followers", object["cc"])
	}
}

// A reply under a group's post is answered to whoever wrote it, and sent to
// the group, which repeats it.
func TestAReplyInAGroupGoesToTheGroupAndAnswersItsAuthor(t *testing.T) {
	w := groupWorldForPosts(t)
	note := w.note()
	note.OwnerID, note.OwnerType = groupNodeID, constants.NodeActorActivityPubGroupEntityType
	note.ParentID, note.RootID = bobPostID, bobPostID

	if err := w.h.HandleEvent(made(noteID)); err != nil {
		t.Fatal(err)
	}

	var sentToGroup bool
	for _, sent := range w.queue.sent {
		if sent.target == rustID+"/inbox" {
			sentToGroup = true
		}
	}
	if !sentToGroup {
		t.Fatalf("the reply was not sent to the group: %v", w.queue.sent)
	}
	object, _ := w.queue.sent[0].payload["object"].(map[string]any)
	if object["inReplyTo"] != postID || object["audience"] != rustID {
		t.Errorf("inReplyTo %v, audience %v", object["inReplyTo"], object["audience"])
	}
	if cc, _ := object["cc"].([]any); !containsAny(cc, bobID) {
		t.Errorf("cc %v, want the author of what is answered", object["cc"])
	}
}

func containsAny(list []any, want string) bool {
	for _, each := range list {
		if each == want {
			return true
		}
	}
	return false
}
