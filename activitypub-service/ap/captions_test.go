package ap

import (
	"encoding/json"
	"strings"
	"testing"

	"anahita-libs/data/entities"
	"anahita-libs/site"
	"anahita-libs/videos"
)

// A video goes with its tracks as PeerTube sends them, each named and at
// its own address, by the file it is kept in (roadmap row 231 of
// anahita-web); a track with no language is left out.
func TestAVideoGoesWithItsCaptions(t *testing.T) {
	a := Addresses{Site: site.Addresses{Domain: "example.org", WebURL: "https://example.org", APIURL: "https://api.example.org"}}
	post := &entities.AnahitaNode{UUID: "5f0c"}
	video := &videos.Video{Captions: []videos.Caption{
		{Lang: "fr", Key: "videos/1/captions-3.vtt"},
		{Lang: "", Key: "videos/1/captions-1.vtt"},
		{Lang: "pt-BR", Key: "videos/1/captions-2.vtt"},
	}}
	note := (&Note{}).WithCaptions(a, post, video)
	raw, err := json.Marshal(note)
	if err != nil {
		t.Fatal(err)
	}
	var sent struct {
		SubtitleLanguage []SentCaption `json:"subtitleLanguage"`
	}
	_ = json.Unmarshal(raw, &sent)
	if len(sent.SubtitleLanguage) != 2 {
		t.Fatalf("tracks: %s", raw)
	}
	fr := sent.SubtitleLanguage[0]
	if fr.Identifier != "fr" || fr.Name != "French" || len(fr.URL) != 1 ||
		fr.URL[0] != (Link{Type: "Link", MediaType: "text/vtt", Href: "https://api.example.org/ap/notes/5f0c/captions/3.vtt"}) {
		t.Errorf("french: %+v", fr)
	}
	if pt := sent.SubtitleLanguage[1]; pt.Identifier != "pt-BR" || !strings.HasSuffix(pt.URL[0].Href, "/captions/2.vtt") {
		t.Errorf("portuguese: %+v", pt)
	}

	plain, _ := json.Marshal((&Note{}).WithCaptions(a, post, &videos.Video{}))
	if strings.Contains(string(plain), "subtitleLanguage") {
		t.Errorf("a video with no tracks: %s", plain)
	}
}

// The tracks of a video from elsewhere are read in each form PeerTube
// has sent them: a Link of text/vtt among others, a plain address, a
// Link that says no type.
func TestAVideosCaptionsAreRead(t *testing.T) {
	var note ReceivedNote
	raw := `{"subtitleLanguage":[
		{"identifier":"en","name":"English","url":[
			{"type":"Link","mediaType":"application/x-mpegURL","href":"https://tube.example/en.m3u8"},
			{"type":"Link","mediaType":"text/vtt","href":"https://tube.example/en.vtt"}]},
		{"identifier":"fr","name":"French","url":"https://tube.example/fr.vtt"},
		{"identifier":"de","url":{"type":"Link","href":"https://tube.example/de.vtt"}},
		{"identifier":"es","url":[{"type":"Link","mediaType":"application/x-mpegURL","href":"https://tube.example/es.m3u8"}]},
		{"url":"https://tube.example/none.vtt"}]}`
	if err := json.Unmarshal([]byte(raw), &note); err != nil {
		t.Fatal(err)
	}
	got := note.Captions()
	want := []videos.ElsewhereCaption{
		{Lang: "en", Source: "https://tube.example/en.vtt"},
		{Lang: "fr", Source: "https://tube.example/fr.vtt"},
		{Lang: "de", Source: "https://tube.example/de.vtt"},
	}
	if len(got) != len(want) {
		t.Fatalf("tracks: %+v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("track %d: %+v", i, got[i])
		}
	}

	_ = json.Unmarshal([]byte(`{"subtitleLanguage":"not a list"}`), &note)
	if note.Captions() != nil {
		t.Error("tracks read from what is not a list")
	}
}
