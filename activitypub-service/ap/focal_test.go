package ap

import (
	"encoding/json"
	"strings"
	"testing"

	"anahita-libs/data/entities"
)

// Each photo goes with where its subject is, as Mastodon sends it, and the
// post says what focalPoint means (roadmap row 136 of anahita-web).
func TestPicturesSendTheirFocalPoint(t *testing.T) {
	post := entities.NewAnahitaNode()
	post.UUID = "a"
	note := (&Note{}).WithPictures(Addresses{}, post, []*entities.PhotoFile{
		{Mimetype: "image/jpeg", FocalPoint: "-0.5,0.25"},
		{Mimetype: "image/jpeg"},
	})
	if got := note.Attachment[0].FocalPoint; len(got) != 2 || got[0] != -0.5 || got[1] != 0.25 {
		t.Errorf("sent %v", got)
	}
	out, _ := json.Marshal(note.Attachment[1])
	if strings.Contains(string(out), "focalPoint") {
		t.Errorf("the middle is sent: %s", out)
	}
	words, _ := json.Marshal(noteContext)
	if !strings.Contains(string(words), `"focalPoint":{"@container":"@list","@id":"toot:focalPoint"}`) {
		t.Errorf("the context does not say what focalPoint is: %s", words)
	}
}

// As Mastodon and Pixelfed send it; anything else is the middle.
func TestAFocalPointFromElsewhere(t *testing.T) {
	cases := map[string]string{
		`[-0.42, 0.69]`:  "-0.42,0.69",
		`[0.0, 0.0]`:     "",
		``:               "",
		`[2, 0]`:         "",
		`"0.5,0.5"`:      "",
		`[0.5]`:          "",
		`{"x":0.5}`:      "",
		`[0.123,-0.987]`: "0.12,-0.99",
	}
	for sent, want := range cases {
		if got := FocalPointOf(json.RawMessage(sent)); got != want {
			t.Errorf("%s: %q, want %q", sent, got, want)
		}
	}
}
