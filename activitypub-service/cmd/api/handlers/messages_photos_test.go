package handlers

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"

	"anahita-libs/event"
	"anahita-libs/servicecalls"
)

// Photos in messages with the fediverse (anahita-web roadmap row 250).

const aToken = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

// THE RULE THIS GUARDS: a message's photos go with it, each an Image at an
// address of this server's that names it by its token alone, with its
// description as its name.
func TestAMessageGoesOutWithItsPhotos(t *testing.T) {
	w := newMessagesWorld()
	w.fromAlice(aliceWrites("Create", aliceMessage1, toAna, "", "", helloAna))
	w.queue.sent = nil
	w.calls.outgoing[78] = servicecalls.OutgoingMessage{
		ID: 78, ChatID: 40, AuthorID: anaID, People: []int64{w.alice()},
		Photos: []servicecalls.OutgoingPhoto{{Token: aToken, Mimetype: "image/jpeg", Width: 2048, Height: 1365, Description: "The docks on Tycho"}},
	}
	if err := w.h.HandleEvent(&event.EventPayload{Name: event.EventChatSent, SubjectID: anaID, ObjectID: 40, TargetID: 78}); err != nil {
		t.Fatal(err)
	}
	if len(w.queue.sent) != 1 {
		t.Fatalf("sent %d", len(w.queue.sent))
	}
	note := w.queue.sent[0].payload["object"].(map[string]any)
	attached, _ := json.Marshal(note["attachment"])
	want := `[{"height":1365,"mediaType":"image/jpeg","name":"The docks on Tycho","type":"Image","url":"https://api.example.org/ap/message-photos/` + aToken + `","width":2048}]`
	if string(attached) != want {
		t.Errorf("attachment %s", attached)
	}
	if note["content"] != "" {
		t.Errorf("content %v", note["content"])
	}
}

// The address answers while message-service has the photo, never kept by
// caches between; anything else is not there.
func TestAMessagePhotoIsAnsweredByItsTokenAlone(t *testing.T) {
	w := newMessagesWorld()
	w.calls.photos = map[string][]byte{aToken: {0xff, 0xd8, 0xff}}

	rec := w.call(w.h.MessagePhoto, http.MethodGet, "/", "", 0, "token", aToken)
	if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "image/jpeg" ||
		rec.Header().Get("Cache-Control") != "no-store" || rec.Body.Len() != 3 {
		t.Errorf("%d %q %q %d", rec.Code, rec.Header().Get("Content-Type"), rec.Header().Get("Cache-Control"), rec.Body.Len())
	}
	for _, token := range []string{strings.Replace(aToken, "0", "1", 1), "../etc", strings.ToUpper(aToken)} {
		if rec := w.call(w.h.MessagePhoto, http.MethodGet, "/", "", 0, "token", token); rec.Code != http.StatusNotFound {
			t.Errorf("%q: %d", token, rec.Code)
		}
	}
}

// aliceSends is a message from Alice with these attachments.
func aliceSends(id, attachments string) string {
	return strings.Replace(aliceWrites("Create", id, toAna, "", "", helloAna), `"content":`, `"attachment":`+attachments+`,"content":`, 1)
}

func picture(name string) string {
	return `{"type":"Document","mediaType":"image/jpeg","url":"https://files.mastodon.example/` + name + `.jpg","name":"` + name + `"}`
}

// THE RULES THIS GUARDS: the pictures of a message from elsewhere come in
// as its photos, up to four, fetched and checked here, with their
// descriptions; and the 📎 line stays only for what was not kept.
func TestAMessagesPicturesComeInAsItsPhotos(t *testing.T) {
	w := newMessagesWorld()
	pictures := &fakePictures{content: aPicture(t)}
	w.h.Pictures = pictures

	w.fromAlice(aliceSends(aliceMessage1, "["+picture("ceres")+","+picture("eros")+"]"))
	if len(w.calls.added) != 1 {
		t.Fatalf("added %d", len(w.calls.added))
	}
	got := w.calls.added[0]
	if len(got.Photos) != 2 || got.Photos[0].Description != "ceres" || got.Photos[1].Description != "eros" || len(got.Photos[0].Content) == 0 {
		t.Errorf("photos %d: %+v", len(got.Photos), got.Photos)
	}
	if strings.Contains(got.Text, "📎") {
		t.Errorf("all kept, and still %q", got.Text)
	}

	// Five pictures and a video: four kept, and the line for the rest.
	many := []string{picture("a"), picture("b"), picture("c"), picture("d"), picture("e"),
		`{"type":"Video","mediaType":"video/mp4","url":"https://files.mastodon.example/v.mp4"}`}
	w.fromAlice(aliceSends("https://mastodon.example/users/alice/statuses/2", "["+strings.Join(many, ",")+"]"))
	got = w.calls.added[1]
	if len(got.Photos) != 4 || !strings.Contains(got.Text, "📎") || len(pictures.asked) != 6 {
		t.Errorf("photos %d, text %q, fetched %d", len(got.Photos), got.Text, len(pictures.asked))
	}

	// One that cannot be had is left out, and said.
	pictures.err = errors.New("gone")
	w.fromAlice(aliceSends("https://mastodon.example/users/alice/statuses/3", "["+picture("titan")+"]"))
	got = w.calls.added[2]
	if len(got.Photos) != 0 || !strings.Contains(got.Text, "📎") {
		t.Errorf("photos %d, text %q", len(got.Photos), got.Text)
	}
}
