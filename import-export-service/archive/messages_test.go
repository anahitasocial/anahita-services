package archive

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"anahita-libs/data/entities"
	"anahita-libs/servicecalls"
)

// fakeMessages is Ana's one chat with Amos: her own messages, two
// of his he keeps out of downloads, and a post shared she may not see.
type fakeMessages struct{}

func (fakeMessages) Chats(personID int64, offset uint64) ([]servicecalls.Chat, error) {
	if offset > 0 {
		return nil, nil
	}
	return []servicecalls.Chat{{ID: 1, Network: "activitypub", People: []int64{20}}}, nil
}

func (fakeMessages) ChatMessages(personID, chatID, afterID int64) ([]servicecalls.ExcerptMessage, error) {
	if afterID > 0 {
		return nil, nil
	}
	at := time.Date(2026, 12, 25, 9, 0, 0, 0, time.UTC)
	return []servicecalls.ExcerptMessage{
		{ID: 1, AuthorID: 5, Text: "Beans <b>today</b>?", CreatedAt: at, Photos: []servicecalls.ExcerptPhoto{
			{ID: 7, Description: "The galley on the Rocinante"}, {ID: 8}, {ID: 9},
		}},
		{ID: 2, AuthorID: 20, Withheld: true, CreatedAt: at},
		{ID: 3, AuthorID: 20, Withheld: true, CreatedAt: at},
		{ID: 4, AuthorID: 5, PostID: 99, CreatedAt: at},
	}, nil
}

// ChatPhoto: 7 a JPEG, 8 a PNG, 9 one message-service could not give.
func (fakeMessages) ChatPhoto(personID, chatID, photoID int64) ([]byte, string, error) {
	switch photoID {
	case 7:
		return []byte("\xff\xd8 the galley"), "image/jpeg", nil
	case 8:
		return []byte("\x89PNG a chart"), "image/png", nil
	}
	return nil, "", servicecalls.ErrNotFound
}

func (fakeMessages) Nodes(personID int64, ids []int64) (map[int64]*entities.AnahitaNode, error) {
	found := map[int64]*entities.AnahitaNode{}
	for _, id := range ids {
		switch id {
		case 5:
			found[5] = person(5, "Ana", "ana")
		case 20:
			found[20] = person(20, "Amos", "amos")
		}
	}
	return found, nil
}

// THE RULE THIS GUARDS: a download holds the person's chats, their
// own messages, and of those left out only that they were there, said once
// for each run, never their words.
func TestADownloadHoldsChatsWithOthersLeftOut(t *testing.T) {
	source, files := account()
	var buffer bytes.Buffer
	b := &Builder{Source: source, Files: files, Messages: fakeMessages{}, WebURL: "https://www.example.org"}
	summary, err := b.Write(context.Background(), &buffer, 5)
	if err != nil {
		t.Fatal(err)
	}
	reader, _ := zip.NewReader(bytes.NewReader(buffer.Bytes()), int64(buffer.Len()))
	entries := map[string]string{}
	for _, f := range reader.File {
		r, _ := f.Open()
		var out bytes.Buffer
		_, _ = out.ReadFrom(r)
		entries[f.Name] = out.String()
	}

	if summary.Messages != 4 {
		t.Errorf("%d messages", summary.Messages)
	}
	lines := strings.Split(strings.TrimSpace(entries["data/messages.ndjson"]), "\n")
	if len(lines) != 4 {
		t.Fatalf("messages.ndjson: %q", entries["data/messages.ndjson"])
	}
	var withheld Message
	_ = json.Unmarshal([]byte(lines[1]), &withheld)
	if !withheld.Withheld || withheld.Text != "" || withheld.Author.Name != "Amos" {
		t.Errorf("a message left out: %+v", withheld)
	}
	var shared Message
	_ = json.Unmarshal([]byte(lines[3]), &shared)
	if shared.Post != nil || !shared.SharedHidden {
		t.Errorf("a post she may not see: %+v", shared)
	}
	if !strings.Contains(entries["data/chats.json"], `"name": "Amos"`) {
		t.Errorf("chats.json: %s", entries["data/chats.json"])
	}

	page := entries["index.html"]
	for _, want := range []string{
		`<h3 dir="auto">Amos</h3>`,
		"Beans &lt;b&gt;today&lt;/b&gt;?",
		"Not included: 2 messages from Amos, who chose not to",
		"A post you can't see",
		`href="#messages"`,
	} {
		if !strings.Contains(page, want) {
			t.Errorf("the page does not say %q", want)
		}
	}
	if strings.Count(page, "Not included") != 1 {
		t.Error("a run left out is said more than once")
	}
	if !strings.Contains(entries["README.txt"], "data/messages.ndjson") {
		t.Error("README.txt does not name the messages")
	}

	// Her photos, as they are, beside the message that holds them; one
	// that could not be had left out, and counted.
	if entries["media/messages/1/1_1.jpg"] != "\xff\xd8 the galley" || entries["media/messages/1/1_2.png"] != "\x89PNG a chart" {
		t.Errorf("the photos: %q, %q", entries["media/messages/1/1_1.jpg"], entries["media/messages/1/1_2.png"])
	}
	if _, ok := entries["media/messages/1/1_3.jpg"]; ok || summary.Missing != 1 {
		t.Errorf("the photo not had: %d missing", summary.Missing)
	}
	var first Message
	_ = json.Unmarshal([]byte(lines[0]), &first)
	if len(first.Photos) != 2 || first.Photos[0].Path != "media/messages/1/1_1.jpg" ||
		first.Photos[0].Description != "The galley on the Rocinante" || first.Photos[1].Path != "media/messages/1/1_2.png" {
		t.Errorf("the message's photos: %+v", first.Photos)
	}
	if !strings.Contains(page, `<img src="media/messages/1/1_1.jpg" alt="The galley on the Rocinante"`) {
		t.Error("the page does not show the photo")
	}
	if !strings.Contains(entries["README.txt"], "media/messages/") {
		t.Error("README.txt does not name the photos")
	}
}

// Without messages, nothing of them: no files, no section.
func TestADownloadWithoutMessages(t *testing.T) {
	source, files := account()
	entries, _ := build(t, source, files)
	if _, ok := entries["data/messages.ndjson"]; ok {
		t.Error("messages.ndjson without messages")
	}
	if strings.Contains(entries["index.html"], `id="messages"`) || strings.Contains(entries["README.txt"], "chats.json") {
		t.Error("a messages section without messages")
	}
}
