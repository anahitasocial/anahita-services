package handlers

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"activitypub/remote"

	"anahita-libs/data/entities"
)

// Ana's note, posted in Rust, a group on a Lemmy that she follows (roadmap
// row 73): the group's, written by her.
func anasNoteInRust(t *testing.T) (*inboxWorld, *entities.AnahitaNode) {
	t.Helper()
	w := notesWorld()
	w.fetcher.pages = groupFixtures(rustID)
	group := followedGroup(t, w)
	w.note().OwnerID, w.note().OwnerType = group.ID, group.Type
	return w, group
}

func addressed(object map[string]any, key string) []string {
	var found []string
	list, _ := object[key].([]any)
	for _, each := range list {
		found = append(found, each.(string))
	}
	return found
}

// THE RULE THIS GUARDS: a post in a group of another server goes to the
// group, to repeat to its followers, and to its author's followers, with the
// group as its audience; its deletion reaches the group too.
func TestAPostInAGroupElsewhereGoesToTheGroup(t *testing.T) {
	w, _ := anasNoteInRust(t)

	if err := w.h.HandleEvent(made(noteID)); err != nil {
		t.Fatal(err)
	}
	if got := targets(w.queue.sent); got != "https://mastodon.example/inbox https://other.example/inbox "+rustID+"/inbox" {
		t.Fatalf("sent to %s", got)
	}
	object, _ := w.queue.sent[0].payload["object"].(map[string]any)
	if object["audience"] != rustID || !slices.Contains(addressed(object, "to"), rustID) ||
		!slices.Contains(addressed(object, "to"), publicTo) {
		t.Errorf("addressed as audience %v, to %v", object["audience"], object["to"])
	}
	if tags, _ := json.Marshal(object["tag"]); !strings.Contains(string(tags), `"href":"`+rustID+`","name":"@rust@lemmy.example","type":"Mention"`) {
		t.Errorf("the group is not named: %s", tags)
	}

	// Taken away: the group is told as well.
	w.queue.sent = nil
	w.note().Enabled = false
	_ = w.h.HandleEvent(deleted(noteID))
	if got := targets(w.queue.sent); !strings.Contains(got, rustID+"/inbox") || w.queue.sent[0].payload["type"] != "Delete" {
		t.Errorf("the deletion went to %s", got)
	}
}

// A post in a group whose server is refused goes nowhere.
func TestAPostInAGroupOnARefusedServerStaysHere(t *testing.T) {
	w, _ := anasNoteInRust(t)
	w.blocks.domains["lemmy.example"] = "suspend"

	_ = w.h.HandleEvent(made(noteID))
	if len(w.queue.sent) != 0 {
		t.Errorf("sent to %s", targets(w.queue.sent))
	}
}

// A reply under a post the group repeated answers whoever wrote it, and goes
// to the group, which repeats it as Lemmy and Pixelfed repeat comments.
func TestAReplyInAGroupsThreadGoesToTheGroup(t *testing.T) {
	w := notesWorld()
	w.follows.inboxes = []string{"https://other.example/inbox"}
	w.fetcher.pages = groupFixtures(rustID)
	followedGroup(t, w)
	if err := w.h.announced(context.Background(), &remote.Actor{ID: rustID}, announce(`"`+postID+`"`)); err != nil {
		t.Fatal(err)
	}
	bobs, _ := w.nodes.ReadByURI(postID)
	if bobs == nil {
		t.Fatal("bob's post was not kept")
	}

	w.nodes.people = append(w.nodes.people, anasReply(bobs.ID, bobs.ID))
	if err := w.h.HandleEvent(made(replyID)); err != nil {
		t.Fatal(err)
	}
	if got := targets(w.queue.sent); got != "https://other.example/inbox "+rustID+"/inbox" {
		t.Fatalf("sent to %s", got)
	}
	object, _ := w.queue.sent[0].payload["object"].(map[string]any)
	cc := addressed(object, "cc")
	if object["inReplyTo"] != postID || object["audience"] != rustID || !slices.Contains(cc, bobID) || !slices.Contains(cc, rustID) {
		t.Errorf("answering %v, audience %v, cc %v", object["inReplyTo"], object["audience"], cc)
	}
	if tags, _ := json.Marshal(object["tag"]); !strings.Contains(string(tags), `"href":"`+bobID+`"`) || strings.Contains(string(tags), `"href":"`+rustID+`"`) {
		t.Errorf("tags %s; want bob named, and not the group", tags)
	}

	// Ana's reply under her own reply, in the same thread, reaches the group
	// too.
	second := anasReply(replyID, bobs.ID)
	second.ID, second.UUID = replyID+1, "6e6d2f1f-3b64-4054-8c7d-1c2f7e4e0b22"
	w.nodes.people = append(w.nodes.people, second)
	w.queue.sent = nil
	_ = w.h.HandleEvent(made(second.ID))
	if got := targets(w.queue.sent); !strings.Contains(got, rustID+"/inbox") {
		t.Errorf("the reply under her reply went to %s", got)
	}
}
