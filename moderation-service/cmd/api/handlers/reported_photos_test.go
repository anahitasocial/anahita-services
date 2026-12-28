package handlers

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"anahita-libs/crypt"
	libs_entities "anahita-libs/data/entities"
	libs_services "anahita-libs/data/services"
	"anahita-libs/event"
	"anahita-libs/servicecalls"
)

// storedFiles is the file service, kept in memory.
type storedFiles struct {
	libs_services.FilesGRPCInterface
	kept map[string][]byte
}

func (s *storedFiles) Read(req *libs_services.FileReadRequest) (*libs_entities.File, error) {
	content, ok := s.kept[req.Path]
	if !ok {
		return nil, sql.ErrNoRows
	}
	return &libs_entities.File{Path: req.Path, Content: content}, nil
}

func (s *storedFiles) Delete(req *libs_services.FileDeleteRequest) error {
	delete(s.kept, req.Path)
	return nil
}

// copyingMessages is message-service, which copies the photo of each
// message picked into the report, as it does: a new folder each time.
type copyingMessages struct {
	server crypt.Crypt
	files  *storedFiles
	author int64
	made   int
	// Whether the messages are voice notes, not photos.
	voice bool
}

func (m *copyingMessages) Messages(_ context.Context, _ string, asked servicecalls.MessagesAsked) (servicecalls.Excerpt, error) {
	m.made++
	sealedKey, key, err := crypt.NewDataKey(m.server)
	if err != nil {
		return servicecalls.Excerpt{}, err
	}
	if m.voice {
		path := fmt.Sprintf("%sfolder%d/2.m4a", servicecalls.ReportedPhotosPrefix, m.made)
		sealed, _ := key.Seal([]byte("....ftypM4A what Ada said"), servicecalls.ReportedPhotoBound(path))
		m.files.kept[path] = sealed
		return servicecalls.Excerpt{AuthorID: m.author, Messages: []servicecalls.ExcerptMessage{
			{ID: 1, AuthorID: graceID, CreatedAt: time.Now(), VoiceNote: &servicecalls.ExcerptVoiceNote{Duration: 3}},
			{ID: 2, AuthorID: adaID, Picked: true, CreatedAt: time.Now(),
				VoiceNote: &servicecalls.ExcerptVoiceNote{Duration: 41, Path: path, Key: sealedKey}},
		}}, nil
	}
	path := fmt.Sprintf("%sfolder%d/2_0.sealed", servicecalls.ReportedPhotosPrefix, m.made)
	sealed, _ := key.Seal([]byte("\xff\xd8 the photo Ada sent"), servicecalls.ReportedPhotoBound(path))
	m.files.kept[path] = sealed
	return servicecalls.Excerpt{AuthorID: m.author, Messages: []servicecalls.ExcerptMessage{
		{ID: 1, AuthorID: graceID, Text: "Who is this?", CreatedAt: time.Now(),
			Photos: []servicecalls.ExcerptPhoto{{Width: 640, Height: 480}}},
		{ID: 2, AuthorID: adaID, Picked: true, CreatedAt: time.Now(),
			Photos: []servicecalls.ExcerptPhoto{{Path: path, Key: sealedKey, Mimetype: "image/jpeg", Width: 1080, Height: 720, Description: "A threat"}}},
	}}, nil
}

func photosFixture(t *testing.T) (*fixture, *copyingMessages, *storedFiles) {
	f := newFixture(t)
	server, err := crypt.NewLocalCrypt("0123456789abcdef0123456789abcdef")
	if err != nil {
		t.Fatal(err)
	}
	files := &storedFiles{kept: map[string][]byte{}}
	messages := &copyingMessages{server: server, files: files, author: adaID}
	f.h.Reports.Messages, f.h.Reports.Seal = messages, server
	f.h.Reports.Srv.FilesGRPC = files
	f.h.Reports.API = "https://api.social.example"
	return f, messages, files
}

// THE RULE THIS GUARDS: an administrator sees the photo a report copied,
// opened, at an address of this service's; a photo around it only
// counted.
func TestAnAdministratorSeesTheReportedPhoto(t *testing.T) {
	f, _, _ := photosFixture(t)
	if status := f.reportMessages(adaID, 5, 2); status != http.StatusCreated {
		t.Fatalf("status %d", status)
	}
	rec := f.call(http.MethodGet, "/abuse-reports/cases/1", "", admin(), map[string]string{"id": "1"}, f.h.Cases.Read)
	wantStatus(t, rec, http.StatusOK)
	var detail struct {
		Reports []struct {
			Messages []struct {
				Photos []struct {
					Copied      bool   `json:"copied"`
					URL         string `json:"url"`
					Description string `json:"description"`
				} `json:"photos"`
			} `json:"messages"`
		} `json:"reports"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &detail)
	got := detail.Reports[0].Messages
	if got[0].Photos[0].Copied || got[0].Photos[0].URL != "" {
		t.Errorf("the photo around it: %+v", got[0].Photos[0])
	}
	if want := "https://api.social.example/abuse-reports/cases/1/reports/1/messages/2/photos/0"; got[1].Photos[0].URL != want {
		t.Errorf("at %q, want %q", got[1].Photos[0].URL, want)
	}

	params := map[string]string{"id": "1", "report_id": "1", "message_id": "2", "n": "0"}
	rec = f.call(http.MethodGet, photoPath(params), "", admin(), params, f.h.Cases.PhotoRead)
	wantStatus(t, rec, http.StatusOK)
	if !strings.HasPrefix(rec.Body.String(), "\xff\xd8 the photo") || rec.Header().Get("Cache-Control") != "private, no-store" {
		t.Errorf("sent %q, %q", rec.Body.String(), rec.Header().Get("Cache-Control"))
	}
	if rec := f.call(http.MethodGet, photoPath(params), "", member(graceID), params, f.h.Cases.PhotoRead); rec.Code != http.StatusForbidden {
		t.Errorf("the reporter: %d", rec.Code)
	}
	for _, other := range []map[string]string{
		{"id": "1", "report_id": "1", "message_id": "1", "n": "0"},
		{"id": "1", "report_id": "1", "message_id": "2", "n": "1"},
		{"id": "1", "report_id": "2", "message_id": "2", "n": "0"},
	} {
		if rec := f.call(http.MethodGet, photoPath(other), "", admin(), other, f.h.Cases.PhotoRead); rec.Code != http.StatusNotFound {
			t.Errorf("%v: %d", other, rec.Code)
		}
	}
}

// THE RULE THIS GUARDS: a report's copies are kept as long as it keeps
// them, and no longer: one it replaces, one made for a report that was
// refused, and all of a purged reporter's are removed.
func TestReportedPhotosGoWithTheirReport(t *testing.T) {
	f, messages, files := photosFixture(t)
	if status := f.reportMessages(adaID, 5, 2); status != http.StatusCreated {
		t.Fatalf("status %d", status)
	}
	first := servicecalls.ReportedPhotosPrefix + "folder1/2_0.sealed"

	// Reported again, the copy kept before is replaced.
	if status := f.reportMessages(adaID, 5, 2); status != http.StatusOK {
		t.Fatalf("again: %d", status)
	}
	if _, ok := files.kept[first]; ok || len(files.kept) != 1 {
		t.Errorf("kept %v", files.kept)
	}

	// Messages that are not the target's: what was copied goes.
	messages.author = moderatorID
	if status := f.reportMessages(adaID, 5, 2); status != http.StatusBadRequest {
		t.Fatalf("not the target's: %d", status)
	}
	if len(files.kept) != 1 {
		t.Errorf("after a refusal, kept %v", files.kept)
	}

	// Grace purged: her reports go, and their photos.
	payload := &event.EventPayload{Name: "node.actor.person-service.person.purged.v1", ObjectID: graceID}
	if err := f.h.Events.Handle(payload); err != nil {
		t.Fatal(err)
	}
	if len(files.kept) != 0 {
		t.Errorf("after the purge, kept %v", files.kept)
	}
}

func photoPath(p map[string]string) string {
	return fmt.Sprintf("/abuse-reports/cases/%s/reports/%s/messages/%s/photos/%s", p["id"], p["report_id"], p["message_id"], p["n"])
}

// THE RULE THIS GUARDS: an administrator hears the voice note a report
// copied, opened, at an address of this service's, as a photo is seen;
// one around it only said to be there; and the copy goes with its report.
func TestAnAdministratorHearsTheReportedVoiceNote(t *testing.T) {
	f, messages, files := photosFixture(t)
	messages.voice = true
	if status := f.reportMessages(adaID, 5, 2); status != http.StatusCreated {
		t.Fatalf("status %d", status)
	}
	rec := f.call(http.MethodGet, "/abuse-reports/cases/1", "", admin(), map[string]string{"id": "1"}, f.h.Cases.Read)
	wantStatus(t, rec, http.StatusOK)
	var detail struct {
		Reports []struct {
			Messages []struct {
				VoiceNote *struct {
					Duration int    `json:"duration"`
					Copied   bool   `json:"copied"`
					URL      string `json:"url"`
				} `json:"voice_note"`
			} `json:"messages"`
		} `json:"reports"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &detail)
	got := detail.Reports[0].Messages
	if v := got[0].VoiceNote; v == nil || v.Copied || v.URL != "" || v.Duration != 3 {
		t.Errorf("the voice note around it: %+v", v)
	}
	want := "https://api.social.example/abuse-reports/cases/1/reports/1/messages/2/voice-note"
	if v := got[1].VoiceNote; v == nil || !v.Copied || v.URL != want || v.Duration != 41 {
		t.Errorf("the one picked: %+v", v)
	}

	params := map[string]string{"id": "1", "report_id": "1", "message_id": "2"}
	path := "/abuse-reports/cases/1/reports/1/messages/2/voice-note"
	rec = f.call(http.MethodGet, path, "", admin(), params, f.h.Cases.VoiceNoteRead)
	wantStatus(t, rec, http.StatusOK)
	if rec.Body.String() != "....ftypM4A what Ada said" || rec.Header().Get("Content-Type") != "audio/mp4" ||
		rec.Header().Get("Cache-Control") != "private, no-store" {
		t.Errorf("sent %q, %q", rec.Body.String(), rec.Header().Get("Content-Type"))
	}
	if rec := f.call(http.MethodGet, path, "", member(graceID), params, f.h.Cases.VoiceNoteRead); rec.Code != http.StatusForbidden {
		t.Errorf("the reporter: %d", rec.Code)
	}
	other := map[string]string{"id": "1", "report_id": "1", "message_id": "1"}
	if rec := f.call(http.MethodGet, path, "", admin(), other, f.h.Cases.VoiceNoteRead); rec.Code != http.StatusNotFound {
		t.Errorf("the one not copied: %d", rec.Code)
	}

	payload := &event.EventPayload{Name: "node.actor.person-service.person.purged.v1", ObjectID: graceID}
	if err := f.h.Events.Handle(payload); err != nil {
		t.Fatal(err)
	}
	if len(files.kept) != 0 {
		t.Errorf("after the purge, kept %v", files.kept)
	}
}
