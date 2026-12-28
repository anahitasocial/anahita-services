package handlers

import (
	"bytes"
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"time"

	an_entities "anahita-libs/data/entities"
	libs_services "anahita-libs/data/services"
	an_handlers "anahita-libs/handlers"
	"anahita-libs/ratelimit"
	"message/constants"
	"message/data/entities"
	"message/data/repositories"
	"message/seal"
	"message/voice"

	"github.com/labstack/echo/v4"
)

// Voice notes in messages (anahita-web roadmap row 256;
// plans/done/voice-notes.md). A recording is added to a chat first, made into
// one M4A, sealed with the chat's key and stored; the message that sends it
// names it after, and holds nothing else. As with photos, nothing of it is
// ever in the store in the clear, and message-service opens it for whoever
// may read its message.

type VoiceNoteHandler struct {
	*Env
}

const (
	// RefusedVoiceNote is a message whose voice note cannot be sent: not
	// the writer's in that chat, sent already, or with words, photos or a
	// post beside it; or a chat on Bluesky, which takes none.
	RefusedVoiceNote = "voice_note"
	// RefusedVoiceNoteUnreadable is a recording with no sound that can be
	// read.
	RefusedVoiceNoteUnreadable = "voice_note_unreadable"
	// RefusedVoiceNoteTooLong is a recording longer than five minutes.
	RefusedVoiceNoteTooLong = "voice_note_too_long"
)

func init() {
	refusedDescriptions[RefusedVoiceNote] = "a voice note is added to its chat by the writer, not yet sent, and sent alone, " +
		"with no words, photos or post; a chat on Bluesky takes none"
	refusedDescriptions[RefusedVoiceNoteUnreadable] = "the recording has no sound that can be read"
	refusedDescriptions[RefusedVoiceNoteTooLong] = "the recording is longer than five minutes"
}

// VoiceNoteAddRequest adds a recording to a chat, in the form's
// `voice_note` field.
type VoiceNoteAddRequest struct {
	ID int64 `param:"id" validate:"required,numeric,min=1"`
}

// VoiceNoteReadRequest is one voice note.
type VoiceNoteReadRequest struct {
	ID          int64 `param:"id" validate:"required,numeric,min=1"`
	VoiceNoteID int64 `param:"voice_note_id" validate:"required,numeric,min=1"`
}

// voiceNotePath is where a voice note is stored, sealed.
func voiceNotePath(chatID int64, name string) string {
	return fmt.Sprintf(constants.VoiceNoteFolder, chatID) + name + "." + constants.PhotoExtension
}

func (env *Env) voiceNoteResponse(v *entities.VoiceNote) *VoiceNoteResponse {
	return &VoiceNoteResponse{
		ID:       v.ID,
		Duration: float64(v.DurationMS) / 1000,
		Peaks:    v.Peaks,
		URL:      fmt.Sprintf("%s/messages/chats/%d/voice-notes/%d", env.API, v.ChatID, v.ID),
	}
}

// deleteVoiceNoteFile removes a voice note's file; one not there is no
// matter.
func (env *Env) deleteVoiceNoteFile(v *entities.VoiceNote) error {
	del := libs_services.NewFileRequest().Delete
	del.Path = voiceNotePath(v.ChatID, v.Name)
	return env.Srv.FilesGRPC.Delete(del)
}

// Add takes a recording into a chat, for a message the viewer is about to
// send: made into a voice note, sealed with the chat's key and stored. Not
// on Bluesky, which takes none in a chat.
func (h *VoiceNoteHandler) Add(c echo.Context) error {
	viewer := getViewer(c)
	req := &VoiceNoteAddRequest{}
	if !an_handlers.Bound(c, req) {
		return c.NoContent(http.StatusBadRequest)
	}
	ctx := c.Request().Context()
	chat, _, status := h.ours(ctx, req.ID, viewer)
	if status != 0 {
		return c.NoContent(status)
	}
	if onBluesky(chat) {
		return refuse(c, http.StatusConflict, RefusedVoiceNote)
	}
	if h.limited(constants.RateLimitVoiceNotes, viewer, ratelimit.Limit{
		Max: constants.VoiceNotesPerMinute, Window: constants.MessagesWindow}) {
		return c.NoContent(http.StatusTooManyRequests)
	}

	header, err := c.FormFile("voice_note")
	if err != nil || header == nil {
		return refuse(c, http.StatusBadRequest, RefusedFileRequired)
	}
	opened, err := header.Open()
	if err != nil {
		return refuse(c, http.StatusBadRequest, RefusedVoiceNoteUnreadable)
	}
	defer opened.Close()
	content, err := io.ReadAll(io.LimitReader(opened, constants.VoiceNoteMaxBytes+1))
	if err != nil {
		return refuse(c, http.StatusBadRequest, RefusedVoiceNoteUnreadable)
	}
	if len(content) > constants.VoiceNoteMaxBytes {
		return refuse(c, http.StatusRequestEntityTooLarge, RefusedFileTooLarge)
	}

	made, status, refused := makeVoiceNote(ctx, content)
	if status != 0 {
		return refuse(c, status, refused)
	}
	v, status, refused := h.storeVoiceNote(ctx, chat, viewer.ID, made)
	if status != 0 {
		return failed(c, status, refused)
	}
	return c.JSON(http.StatusCreated, h.voiceNoteResponse(v))
}

// makeVoiceNote makes a recording into a voice note, or says why not.
func makeVoiceNote(ctx context.Context, content []byte) (*voice.Made, int, string) {
	made, err := voice.Make(ctx, content, constants.VoiceNoteMaxSeconds, constants.VoiceNotePeaks)
	switch {
	case err == nil:
		return made, 0, ""
	case errors.Is(err, voice.ErrTooLong):
		return nil, http.StatusUnprocessableEntity, RefusedVoiceNoteTooLong
	case errors.Is(err, voice.ErrNotASound):
		log.Println("voice note: ", err)
		return nil, http.StatusUnprocessableEntity, RefusedVoiceNoteUnreadable
	default:
		log.Println("voice note: ", err)
		return nil, http.StatusInternalServerError, ""
	}
}

// storeVoiceNote keeps a voice note made for a chat, not yet sent: its row,
// then its file, sealed with the chat's key. The row is taken away again if
// the file cannot be stored.
func (env *Env) storeVoiceNote(ctx context.Context, chat *entities.Chat, addedBy int64, made *voice.Made) (*entities.VoiceNote, int, string) {
	key, err := env.Keys.Key(chat)
	if err != nil {
		log.Println(err)
		return nil, http.StatusInternalServerError, ""
	}
	random := make([]byte, 16)
	if _, err := rand.Read(random); err != nil {
		log.Println(err)
		return nil, http.StatusInternalServerError, ""
	}
	name := hex.EncodeToString(random)
	v := &entities.VoiceNote{
		ChatID:     chat.ID,
		AddedBy:    addedBy,
		Name:       name,
		DurationMS: made.DurationMS,
		Peaks:      made.Peaks,
	}
	if _, err := env.VoiceNotes.Add(ctx, v); err != nil {
		log.Println(err)
		return nil, http.StatusInternalServerError, ""
	}
	undo := func() {
		_ = env.deleteVoiceNoteFile(v)
		_ = env.VoiceNotes.Delete(context.Background(), v.ID)
	}
	sealed, err := seal.SealVoiceNote(key, chat.ID, v.ID, made.M4A)
	if err != nil {
		log.Println(err)
		undo()
		return nil, http.StatusInternalServerError, ""
	}
	if len(sealed) > constants.PhotoMaxStored {
		undo()
		return nil, http.StatusRequestEntityTooLarge, RefusedFileTooLarge
	}
	add := libs_services.NewFileRequest().Add
	add.Path = voiceNotePath(chat.ID, name)
	add.Content = sealed
	add.Mimetype = "application/octet-stream"
	add.Size = int64(len(sealed))
	if _, err := env.Srv.FilesGRPC.Add(add); err != nil {
		log.Println(err)
		undo()
		return nil, http.StatusInternalServerError, ""
	}
	return v, 0, ""
}

// Read sends a voice note, opened, to somebody who may read its message,
// as a photo is sent; a part of it when the browser asks for one, as
// Safari does before it plays.
func (h *VoiceNoteHandler) Read(c echo.Context) error {
	viewer := getViewer(c)
	req := &VoiceNoteReadRequest{}
	if !an_handlers.Bound(c, req) {
		return c.NoContent(http.StatusBadRequest)
	}
	ctx := c.Request().Context()
	chat, _, status := h.ours(ctx, req.ID, viewer)
	if status != 0 {
		return c.NoContent(status)
	}
	v, err := h.VoiceNotes.Read(ctx, req.VoiceNoteID)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && v.ChatID != chat.ID) {
		return c.NoContent(http.StatusNotFound)
	}
	if err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}
	if !h.mayRead(ctx, chat, v.MessageID, v.AddedBy, viewer) {
		return c.NoContent(http.StatusNotFound)
	}
	plain, err := h.openVoiceNote(chat, v)
	if err != nil {
		log.Println(err)
		return c.NoContent(http.StatusNotFound)
	}
	w := c.Response()
	w.Header().Set("Content-Type", constants.VoiceNoteMimetype)
	w.Header().Set("Cache-Control", "private, max-age=86400")
	w.Header().Set("ETag", fmt.Sprintf(`"v%d"`, v.ID))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	http.ServeContent(w, c.Request(), "", v.CreatedAt, bytes.NewReader(plain))
	return nil
}

// openVoiceNote reads a voice note from the store, and opens it with its
// chat's key.
func (env *Env) openVoiceNote(chat *entities.Chat, v *entities.VoiceNote) ([]byte, error) {
	read := libs_services.NewFileRequest().Read
	read.Path = voiceNotePath(chat.ID, v.Name)
	file, err := env.Srv.FilesGRPC.Read(read)
	if err != nil {
		return nil, fmt.Errorf("voice note %d: %w", v.ID, err)
	}
	key, err := env.Keys.Key(chat)
	if err != nil {
		return nil, err
	}
	return seal.OpenVoiceNote(key, chat.ID, v.ID, file.Content)
}

// voiceNoteFor checks the voice note a message is to send: the writer's,
// in the chat, not yet sent, and alone. 0 and "" when there is none.
func (env *Env) voiceNoteFor(ctx context.Context, chat *entities.Chat, viewer *an_entities.Viewer, fields MessageFields) (int64, string, error) {
	if fields.VoiceNote == nil {
		return 0, "", nil
	}
	if onBluesky(chat) || fields.Text != "" || fields.Post != nil || len(fields.Photos) > 0 || fields.VoiceNote.ID <= 0 {
		return 0, RefusedVoiceNote, nil
	}
	v, err := env.VoiceNotes.Read(ctx, fields.VoiceNote.ID)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, RefusedVoiceNote, nil
	}
	if err != nil {
		return 0, "", err
	}
	if v.ChatID != chat.ID || v.AddedBy != viewer.ID || v.MessageID != 0 {
		return 0, RefusedVoiceNote, nil
	}
	return v.ID, "", nil
}

// withVoiceNotes puts in what a page of messages' voice notes are: their
// length, waveform and address. One no longer there is left out.
func (env *Env) withVoiceNotes(ctx context.Context, chat *entities.Chat, data []*MessageResponse) {
	ids := []int64{}
	for _, r := range data {
		if r.VoiceNote != nil {
			ids = append(ids, r.ID)
		}
	}
	if len(ids) == 0 {
		return
	}
	list, err := env.VoiceNotes.Of(ctx, chat.ID, ids)
	if err != nil {
		log.Println(err)
	}
	byID := map[int64]*entities.VoiceNote{}
	for _, v := range list {
		byID[v.ID] = v
	}
	for _, r := range data {
		if r.VoiceNote == nil {
			continue
		}
		if v, ok := byID[r.VoiceNote.ID]; ok && v.MessageID == r.ID {
			r.VoiceNote = env.voiceNoteResponse(v)
		} else {
			r.VoiceNote = nil
		}
	}
}

// voiceNoteRef is what a message's body says of its voice note, before
// withVoiceNotes puts in the rest.
func voiceNoteRef(body entities.Body) *VoiceNoteResponse {
	if body.VoiceNote == 0 {
		return nil
	}
	return &VoiceNoteResponse{ID: body.VoiceNote}
}

// sweepVoiceNotes removes the voice notes that are nobody's any more, as
// the photos are swept, and with them.
func sweepVoiceNotes(ctx context.Context, notes repositories.VoiceNotesInterface, deleteFile func(*entities.VoiceNote) error) {
	for {
		stale, err := notes.Stale(ctx, time.Now().UTC().Add(-constants.PhotoUnsentFor), 200)
		if err != nil {
			log.Println("voice notes: ", err)
			return
		}
		removed := 0
		for _, v := range stale {
			if err := deleteFile(v); err != nil {
				log.Printf("voice note %d: %v", v.ID, err)
				continue
			}
			if err := notes.Delete(ctx, v.ID); err != nil {
				log.Printf("voice note %d: %v", v.ID, err)
				continue
			}
			removed++
		}
		if len(stale) < 200 || removed == 0 {
			return
		}
	}
}
