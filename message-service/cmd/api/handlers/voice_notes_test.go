package handlers

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	an_entities "anahita-libs/data/entities"
	"anahita-libs/servicecalls"
	"message/constants"
	"message/data/entities"
	"message/data/repositories"
	"message/seal"
	"message/voice"
)

// voiceRows is message_voice_notes, kept in memory.
type voiceRows struct {
	repositories.VoiceNotesInterface
	rows map[int64]*entities.VoiceNote
	next int64
}

func (r *voiceRows) Add(_ context.Context, v *entities.VoiceNote) (int64, error) {
	r.next++
	v.ID = r.next
	v.CreatedAt = time.Now()
	r.rows[v.ID] = v
	return v.ID, nil
}

func (r *voiceRows) Read(_ context.Context, id int64) (*entities.VoiceNote, error) {
	if v, ok := r.rows[id]; ok {
		return v, nil
	}
	return nil, sql.ErrNoRows
}

func (r *voiceRows) Attach(_ context.Context, chatID, by, messageID, id int64) error {
	v, ok := r.rows[id]
	if !ok || v.ChatID != chatID || v.AddedBy != by || v.MessageID != 0 {
		return repositories.ErrVoiceNoteTaken
	}
	v.MessageID = messageID
	return nil
}

func (r *voiceRows) Of(_ context.Context, chatID int64, messageIDs []int64) ([]*entities.VoiceNote, error) {
	list := []*entities.VoiceNote{}
	for _, v := range r.rows {
		for _, id := range messageIDs {
			if v.ChatID == chatID && v.MessageID == id {
				list = append(list, v)
			}
		}
	}
	return list, nil
}

func (r *voiceRows) Stale(_ context.Context, before time.Time, limit int) ([]*entities.VoiceNote, error) {
	list := []*entities.VoiceNote{}
	for _, v := range r.rows {
		if v.MessageID == 0 && v.CreatedAt.Before(before) {
			list = append(list, v)
		}
	}
	return list, nil
}

func (r *voiceRows) Delete(_ context.Context, id int64) error {
	delete(r.rows, id)
	return nil
}

// m4a stands for a voice note made: the M4A label, then sound.
var m4a = append([]byte("\x00\x00\x00\x20ftypM4A \x00\x00\x02\x00"), bytes.Repeat([]byte{7}, 4000)...)

func newVoiceChat(t *testing.T, network string) (*photoChat, *voiceRows) {
	t.Helper()
	p := newPhotoChat(t, network)
	rows := &voiceRows{rows: map[int64]*entities.VoiceNote{}}
	p.env.VoiceNotes = rows
	return p, rows
}

// keep stores a voice note as Add does once ffmpeg has made it.
func keep(t *testing.T, p *photoChat, by int64) *entities.VoiceNote {
	t.Helper()
	made := &voice.Made{M4A: m4a, DurationMS: 4200, Peaks: []int{0, 128, 255}}
	v, status, refused := p.env.storeVoiceNote(context.Background(), p.chats.c, by, made)
	if status != 0 {
		t.Fatalf("%d %s", status, refused)
	}
	return v
}

func readVoiceNote(p *photoChat, by, id int64, header http.Header) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	for name, values := range header {
		req.Header[name] = values
	}
	return p.call(by, req, []string{"id", "voice_note_id"}, []string{"5", fmt.Sprint(id)},
		(&VoiceNoteHandler{Env: p.env}).Read)
}

func voiceNoteMessage(t *testing.T, p *photoChat, by, messageID int64, v *entities.VoiceNote) {
	t.Helper()
	body, err := seal.Seal(p.key, 5, by, entities.Body{VoiceNote: v.ID})
	if err != nil {
		t.Fatal(err)
	}
	p.chats.messages = append(p.chats.messages, &entities.Message{
		ID: messageID, ChatID: 5, AuthorID: by, Body: body, CreatedAt: time.Now()})
	v.MessageID = messageID
}

// THE RULE THIS GUARDS: a voice note is stored sealed with its chat's key,
// under its chat's own place: nothing of it in the clear in the store.
func TestAVoiceNoteIsStoredSealed(t *testing.T) {
	p, rows := newVoiceChat(t, constants.NetworkActivityPub)
	v := keep(t, p, bobbie)
	if len(p.files.kept) != 1 || rows.rows[v.ID].DurationMS != 4200 {
		t.Fatalf("stored %d files, row %+v", len(p.files.kept), rows.rows[v.ID])
	}
	for path, content := range p.files.kept {
		if !strings.HasPrefix(path, "assets/v1/message-service/voice-notes/5/") || !strings.HasSuffix(path, ".sealed") {
			t.Errorf("stored at %s", path)
		}
		if bytes.Contains(content, []byte("ftypM4A")) {
			t.Errorf("%s is in the clear", path)
		}
	}
	got := p.env.voiceNoteResponse(v)
	if got.URL != "https://api.social.example/messages/chats/5/voice-notes/1" || got.Duration != 4.2 || len(got.Peaks) != 3 {
		t.Errorf("answered %+v", got)
	}
}

// THE RULE THIS GUARDS: a voice note is heard by its sender alone until it
// is sent; then by whoever reads its message, and by nobody who removed
// it. A part of it is sent when asked, as Safari asks before it plays.
func TestAVoiceNoteIsHeardOnlyByWhoMayReadItsMessage(t *testing.T) {
	p, _ := newVoiceChat(t, constants.NetworkActivityPub)
	v := keep(t, p, bobbie)

	if rec := readVoiceNote(p, bobbie, v.ID, nil); rec.Code != http.StatusOK ||
		rec.Header().Get("Content-Type") != "audio/mp4" || !bytes.Equal(rec.Body.Bytes(), m4a) {
		t.Errorf("its sender, before it is sent: %d %q", rec.Code, rec.Header().Get("Content-Type"))
	}
	if rec := readVoiceNote(p, chrisj, v.ID, nil); rec.Code != http.StatusNotFound {
		t.Errorf("the other, before it is sent: %d", rec.Code)
	}
	if rec := readVoiceNote(p, moss, v.ID, nil); rec.Code != http.StatusNotFound {
		t.Errorf("somebody not in the chat: %d", rec.Code)
	}

	voiceNoteMessage(t, p, bobbie, 11, v)
	rec := readVoiceNote(p, chrisj, v.ID, http.Header{"Range": {"bytes=0-1"}})
	if rec.Code != http.StatusPartialContent || rec.Body.Len() != 2 || rec.Header().Get("Cache-Control") != "private, max-age=86400" {
		t.Errorf("the other, a part, once sent: %d, %d bytes", rec.Code, rec.Body.Len())
	}

	p.chats.removed[11] = true
	if rec := readVoiceNote(p, chrisj, v.ID, nil); rec.Code != http.StatusNotFound {
		t.Errorf("removed by the reader: %d", rec.Code)
	}
}

// THE RULE THIS GUARDS: a message sends a voice note of its writer's in
// that chat, not yet sent, and nothing beside it; and none in a chat on
// Bluesky.
func TestAMessageSendsOnlyItsWritersUnsentVoiceNoteAlone(t *testing.T) {
	p, _ := newVoiceChat(t, constants.NetworkActivityPub)
	hers := keep(t, p, bobbie)
	his := keep(t, p, chrisj)
	sent := keep(t, p, bobbie)
	voiceNoteMessage(t, p, bobbie, 11, sent)
	viewer := an_entities.NewViewer()
	viewer.ID = bobbie
	ctx := context.Background()

	id, refused, err := p.env.voiceNoteFor(ctx, p.chats.c, viewer, MessageFields{VoiceNote: &VoiceNoteField{ID: hers.ID}})
	if err != nil || refused != "" || id != hers.ID {
		t.Errorf("hers: %d %q %v", id, refused, err)
	}
	for name, fields := range map[string]MessageFields{
		"with words":       {Text: "Ceres", VoiceNote: &VoiceNoteField{ID: hers.ID}},
		"with photos":      {Photos: []PhotoField{{ID: 1}}, VoiceNote: &VoiceNoteField{ID: hers.ID}},
		"with a post":      {Post: &PostRef{ID: 9}, VoiceNote: &VoiceNoteField{ID: hers.ID}},
		"somebody else's":  {VoiceNote: &VoiceNoteField{ID: his.ID}},
		"sent already":     {VoiceNote: &VoiceNoteField{ID: sent.ID}},
		"one there is not": {VoiceNote: &VoiceNoteField{ID: 99}},
	} {
		if _, refused, err := p.env.voiceNoteFor(ctx, p.chats.c, viewer, fields); err != nil || refused != RefusedVoiceNote {
			t.Errorf("%s: %q %v", name, refused, err)
		}
	}

	p.chats.c.Network = constants.NetworkATProto
	if _, refused, _ := p.env.voiceNoteFor(ctx, p.chats.c, viewer, MessageFields{VoiceNote: &VoiceNoteField{ID: hers.ID}}); refused != RefusedVoiceNote {
		t.Errorf("on Bluesky: %q", refused)
	}
}

// THE RULE THIS GUARDS: Bluesky takes no voice notes in a chat, so none is
// added to one there, before anything is read or made.
func TestAChatOnBlueskyTakesNoVoiceNotes(t *testing.T) {
	p, rows := newVoiceChat(t, constants.NetworkATProto)
	var form bytes.Buffer
	w := multipart.NewWriter(&form)
	part, _ := w.CreateFormFile("voice_note", "voice.webm")
	_, _ = part.Write(m4a)
	_ = w.Close()
	req := httptest.NewRequest(http.MethodPost, "/", &form)
	req.Header.Set("Content-Type", w.FormDataContentType())
	rec := p.call(bobbie, req, []string{"id"}, []string{"5"}, (&VoiceNoteHandler{Env: p.env}).Add)
	var refusal struct{ Error string }
	_ = json.Unmarshal(rec.Body.Bytes(), &refusal)
	if rec.Code != http.StatusConflict || refusal.Error != RefusedVoiceNote || len(rows.rows) != 0 {
		t.Errorf("%d %s", rec.Code, rec.Body.String())
	}
}

// THE RULE THIS GUARDS: a page of messages says, of each voice note, its
// length, waveform and address, and leaves out one no longer there.
func TestAPageOfMessagesHasItsVoiceNotes(t *testing.T) {
	p, rows := newVoiceChat(t, constants.NetworkActivityPub)
	v := keep(t, p, bobbie)
	voiceNoteMessage(t, p, bobbie, 11, v)
	data := []*MessageResponse{
		{ID: 11, VoiceNote: &VoiceNoteResponse{ID: v.ID}},
		{ID: 12, VoiceNote: &VoiceNoteResponse{ID: 77}},
		{ID: 13, Text: "Ceres"},
	}
	p.env.withVoiceNotes(context.Background(), p.chats.c, data)
	if data[0].VoiceNote == nil || data[0].VoiceNote.Duration != 4.2 || data[0].VoiceNote.URL == "" {
		t.Errorf("kept: %+v", data[0].VoiceNote)
	}
	if data[1].VoiceNote != nil || data[2].VoiceNote != nil {
		t.Errorf("gone: %+v, none: %+v", data[1].VoiceNote, data[2].VoiceNote)
	}
	delete(rows.rows, v.ID)
}

// THE RULE THIS GUARDS: a voice note never sent is swept after a day, its
// file first; one sent stays.
func TestStaleVoiceNotesAreSweptFileFirst(t *testing.T) {
	p, rows := newVoiceChat(t, constants.NetworkActivityPub)
	old := keep(t, p, bobbie)
	old.CreatedAt = time.Now().Add(-25 * time.Hour)
	sent := keep(t, p, bobbie)
	sent.CreatedAt = old.CreatedAt
	voiceNoteMessage(t, p, bobbie, 11, sent)

	failing := errors.New("the store is away")
	sweepVoiceNotes(context.Background(), rows, func(*entities.VoiceNote) error { return failing })
	if len(rows.rows) != 2 {
		t.Fatalf("a row went before its file: %d left", len(rows.rows))
	}
	sweepVoiceNotes(context.Background(), rows, p.env.deleteVoiceNoteFile)
	if _, ok := rows.rows[old.ID]; ok || len(rows.rows) != 1 || len(p.files.kept) != 1 {
		t.Errorf("%d rows, %d files left", len(rows.rows), len(p.files.kept))
	}
}

func (r *voiceRows) EditToken(_ context.Context, id int64, token string) error {
	if v, ok := r.rows[id]; ok && v.Token == "" {
		v.Token = token
	}
	return nil
}

func (r *voiceRows) ByToken(_ context.Context, token string) (*entities.VoiceNote, error) {
	for _, v := range r.rows {
		if v.Token == token {
			return v, nil
		}
	}
	return nil, sql.ErrNoRows
}

// THE RULES THIS GUARDS: a voice note of a message going to other servers
// is named there by a token made once; that token answers the voice note,
// opened, while its message is, and nothing after.
func TestAMessageGoingOutNamesItsVoiceNoteByAToken(t *testing.T) {
	p, _ := newVoiceChat(t, constants.NetworkActivityPub)
	p.withSomebodyElsewhere()
	v := keep(t, p, bobbie)
	voiceNoteMessage(t, p, bobbie, 10, v)
	h := &InternalHandler{Env: p.env}

	outgoing := func() servicecalls.OutgoingMessage {
		rec := httptest.NewRecorder()
		h.outgoing(rec, httptest.NewRequest(http.MethodGet, servicecalls.OutgoingMessagesPath+"?message=10", nil))
		var m servicecalls.OutgoingMessage
		if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &m) != nil {
			t.Fatalf("%d %s", rec.Code, rec.Body)
		}
		return m
	}
	first := outgoing()
	if first.VoiceNote == nil || len(first.VoiceNote.Token) != 64 || first.VoiceNote.Duration != 4.2 {
		t.Fatalf("voice note %+v", first.VoiceNote)
	}
	if again := outgoing(); again.VoiceNote.Token != first.VoiceNote.Token {
		t.Error("a new token each time")
	}

	ask := func(token string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		h.messageVoiceNote(rec, httptest.NewRequest(http.MethodGet, servicecalls.MessageVoiceNotePath+"?token="+token, nil))
		return rec
	}
	token := first.VoiceNote.Token
	if rec := ask(token); rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "audio/mp4" ||
		!bytes.Equal(rec.Body.Bytes(), m4a) {
		t.Errorf("by its token: %d %q", rec.Code, rec.Header().Get("Content-Type"))
	}
	if rec := ask(strings.Repeat("a", 64)); rec.Code != http.StatusNotFound {
		t.Errorf("another token: %d", rec.Code)
	}
	p.chats.messages = nil
	if rec := ask(token); rec.Code != http.StatusNotFound {
		t.Errorf("its message gone: %d", rec.Code)
	}
}

// THE RULE THIS GUARDS: a download holds the voice notes of one's own
// messages, and of somebody else's only by their choice, as their words;
// never of a message one removed. The page of messages it reads names
// each by id, with how long it plays.
func TestADownloadHoldsVoiceNotesByTheMessagesRules(t *testing.T) {
	p, _ := newVoiceChat(t, constants.NetworkActivityPub)
	hers, his := keep(t, p, bobbie), keep(t, p, chrisj)
	voiceNoteMessage(t, p, bobbie, 10, hers)
	voiceNoteMessage(t, p, chrisj, 11, his)
	settings := &choices{in: map[int64]bool{}}
	p.env.Settings = settings
	h := &InternalHandler{Env: p.env}
	ask := func(person, id int64) int {
		rec := httptest.NewRecorder()
		h.chatVoiceNote(rec, httptest.NewRequest(http.MethodGet,
			fmt.Sprintf("%s?person_id=%d&chat_id=5&voice_note_id=%d", servicecalls.ChatVoiceNotePath, person, id), nil))
		if rec.Code == http.StatusOK && !bytes.Equal(rec.Body.Bytes(), m4a) {
			t.Errorf("voice note %d for %d: not the voice note", id, person)
		}
		return rec.Code
	}

	if code := ask(bobbie, hers.ID); code != http.StatusOK {
		t.Errorf("her own: %d", code)
	}
	if code := ask(bobbie, his.ID); code != http.StatusNotFound {
		t.Errorf("Chrisjen's, who did not say so: %d", code)
	}
	settings.in[chrisj] = true
	if code := ask(bobbie, his.ID); code != http.StatusOK {
		t.Errorf("Chrisjen's, who lets them go: %d", code)
	}
	p.chats.removed[11] = true
	if code := ask(bobbie, his.ID); code != http.StatusNotFound {
		t.Errorf("one she removed: %d", code)
	}
	if code := ask(moss, hers.ID); code != http.StatusNotFound {
		t.Errorf("somebody not in the chat: %d", code)
	}

	rec := httptest.NewRecorder()
	h.chatMessages(rec, httptest.NewRequest(http.MethodGet,
		fmt.Sprintf("%s?person_id=%d&chat_id=5", servicecalls.ChatMessagesPath, bobbie), nil))
	var page []servicecalls.ExcerptMessage
	if err := json.Unmarshal(rec.Body.Bytes(), &page); err != nil {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	if len(page) == 0 || page[0].VoiceNote == nil || page[0].VoiceNote.ID != hers.ID || page[0].VoiceNote.Duration != 4 {
		t.Errorf("the page: %+v", page)
	}
}

// THE RULE THIS GUARDS: a sound from elsewhere that cannot be made into a
// voice note is never lost without a word: its message keeps the 📎 line
// its server gave, with the note's address, whether it began the chat or
// not.
func TestASoundFromElsewhereNotMadeLeavesItsLine(t *testing.T) {
	p, _ := newVoiceChat(t, constants.NetworkActivityPub)
	p.withSomebodyElsewhere()
	h := &InternalHandler{Env: p.env}
	sound := &servicecalls.RemoteVoiceNote{Content: []byte("not a sound"), Unmade: "📎 https://social.example/@chrisjen/1"}
	body, _ := json.Marshal(servicecalls.RemoteMessage{AuthorID: chrisj, ChatID: 5, VoiceNote: sound})
	rec := httptest.NewRecorder()
	h.remoteAdd(rec, httptest.NewRequest(http.MethodPost, servicecalls.RemoteMessagesPath, bytes.NewReader(body)))
	var received servicecalls.ReceivedMessage
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &received) != nil {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	m, _ := p.chats.Message(context.Background(), received.ID)
	opened, err := seal.Open(p.key, m)
	if err != nil || opened.Text != sound.Unmade || opened.VoiceNote != 0 {
		t.Fatalf("the message: %+v %v", opened, err)
	}

	id, err := h.write(context.Background(), p.chats.stored.c, chrisj, entities.Body{Text: "From Tycho"})
	if err != nil {
		t.Fatal(err)
	}
	h.photosOfFirst(context.Background(), servicecalls.ReceivedMessage{ID: id, ChatID: 5}, chrisj, "From Tycho", nil, sound)
	m, _ = p.chats.Message(context.Background(), id)
	if opened, err = seal.Open(p.key, m); err != nil || opened.Text != "From Tycho\n\n"+sound.Unmade {
		t.Errorf("the first message: %+v %v", opened, err)
	}
}
