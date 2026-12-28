package handlers

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"log"
	"net/http"
	"regexp"

	"anahita-libs/servicecalls"
	"message/constants"
	"message/data/entities"
	"message/seal"
)

// Photos in messages with the fediverse (plans/done/photos-in-messages.md,
// item 4). Going out, each photo is an Image of the Note, at an address of
// this server's with a token nobody could guess: Mastodon fetches pictures
// without signing, so the token is the only gate, and the address answers
// only while the message is. Coming in, activitypub-service fetches and
// checks the pictures, and they are made and sealed here as a photo sent
// here is.

// tokenShape is a photo's token: 32 random bytes, in hex.
var tokenShape = regexp.MustCompile(`^[0-9a-f]{64}$`)

func newToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// outgoingPhotos are a message's photos as they go to other servers, in
// its order, each with its token, made the first time it goes.
func (env *Env) outgoingPhotos(ctx context.Context, chat *entities.Chat, m *entities.Message, refs []PhotoResponse) ([]servicecalls.OutgoingPhoto, error) {
	if len(refs) == 0 {
		return nil, nil
	}
	rows, err := env.Photos.Of(ctx, chat.ID, []int64{m.ID})
	if err != nil {
		return nil, err
	}
	byID := map[int64]*entities.Photo{}
	for _, p := range rows {
		byID[p.ID] = p
	}
	out := []servicecalls.OutgoingPhoto{}
	for _, ref := range refs {
		p := byID[ref.ID]
		if p == nil {
			continue
		}
		if p.Token == "" {
			token, err := newToken()
			if err != nil {
				return nil, err
			}
			if err := env.Photos.EditToken(ctx, p.ID, token); err != nil {
				return nil, err
			}
			// Read again: another copy may have given it one first.
			if p, err = env.Photos.Read(ctx, p.ID); err != nil {
				return nil, err
			}
		}
		out = append(out, servicecalls.OutgoingPhoto{
			Token:       p.Token,
			Mimetype:    p.Mimetype,
			Width:       p.Width,
			Height:      p.Height,
			Description: ref.Description,
		})
	}
	return out, nil
}

// messagePhoto answers, opened, at its largest size, the photo a token
// names, for another server its message went to: only while the message
// is there, in a chat with people elsewhere. Who asks is not known, and is
// not asked: the token is the gate.
func (h *InternalHandler) messagePhoto(w http.ResponseWriter, r *http.Request) {
	token := r.URL.Query().Get("token")
	if !tokenShape.MatchString(token) {
		servicecalls.Answer(w, http.StatusNotFound, 0, "not_found")
		return
	}
	ctx := r.Context()
	p, err := h.Photos.ByToken(ctx, token)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && p.MessageID == 0) {
		servicecalls.Answer(w, http.StatusNotFound, 0, "not_found")
		return
	}
	if err != nil {
		log.Println(err)
		servicecalls.Answer(w, http.StatusInternalServerError, 0, "failed")
		return
	}
	m, err := h.Chats.Message(ctx, p.MessageID)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && m.ChatID != p.ChatID) {
		servicecalls.Answer(w, http.StatusNotFound, 0, "not_found")
		return
	}
	if err != nil {
		log.Println(err)
		servicecalls.Answer(w, http.StatusInternalServerError, 0, "failed")
		return
	}
	chat, err := h.Chats.Read(ctx, p.ChatID)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && !chat.Remote()) {
		servicecalls.Answer(w, http.StatusNotFound, 0, "not_found")
		return
	}
	if err != nil {
		log.Println(err)
		servicecalls.Answer(w, http.StatusInternalServerError, 0, "failed")
		return
	}
	content, err := h.openPhoto(chat, p, constants.PhotoLargest)
	if err != nil {
		log.Println(err)
		servicecalls.Answer(w, http.StatusNotFound, 0, "not_found")
		return
	}
	w.Header().Set("Content-Type", p.Mimetype)
	_, _ = w.Write(content)
}

// remotePhotos are the photos of a message from another server, made and
// sealed in its chat as a photo sent here is, not yet sent, with their
// descriptions, in their order. One that is not a photo is left out, as
// activitypub-service checked them already; if one cannot be stored,
// none is kept, and the status says so.
func (env *Env) remotePhotos(ctx context.Context, chat *entities.Chat, authorID int64, sent []servicecalls.RemotePhoto) ([]*entities.Photo, []entities.PhotoRef, int) {
	var kept []*entities.Photo
	var refs []entities.PhotoRef
	for _, each := range sent {
		if len(kept) == constants.MaxPhotos {
			break
		}
		made, status, refused := makePhoto(each.Content)
		if status != 0 {
			log.Printf("chat %d: a photo from elsewhere not taken: %d %s", chat.ID, status, refused)
			continue
		}
		p, status, refused := env.storePhoto(ctx, chat, authorID, made)
		if status == http.StatusRequestEntityTooLarge {
			log.Printf("chat %d: a photo from elsewhere not taken: %s", chat.ID, refused)
			continue
		}
		if status != 0 {
			env.forgetPhotos(kept)
			return nil, nil, status
		}
		kept = append(kept, p)
		refs = append(refs, entities.PhotoRef{ID: p.ID, Description: cutRunes(each.Description, constants.MaxPhotoDescription)})
	}
	return kept, refs, 0
}

// forgetPhotos removes photos kept for a message that was not written.
func (env *Env) forgetPhotos(list []*entities.Photo) {
	for _, p := range list {
		_ = env.deletePhotoFiles(p)
		_ = env.Photos.Delete(context.Background(), p.ID)
	}
}

// resealFirst seals again the first message of a chat begun from
// elsewhere, with its photos and voice note: the chat, and its key, were
// not there until it was written.
func (env *Env) resealFirst(ctx context.Context, chat *entities.Chat, authorID, messageID int64, body entities.Body) error {
	key, err := env.Keys.Key(chat)
	if err != nil {
		return err
	}
	sealed, err := seal.Seal(key, chat.ID, authorID, body)
	if err != nil {
		return err
	}
	return env.Chats.EditBody(ctx, messageID, sealed)
}

// attachRemotePhotos names a message from elsewhere as its photos'. The
// first message of a chat it began is sealed again, with them (reseal).
func (env *Env) attachRemotePhotos(ctx context.Context, chat *entities.Chat, authorID, messageID int64, kept []*entities.Photo, reseal *entities.Body) error {
	if len(kept) == 0 {
		return nil
	}
	if reseal != nil {
		if err := env.resealFirst(ctx, chat, authorID, messageID, *reseal); err != nil {
			return err
		}
	}
	ids := make([]int64, 0, len(kept))
	for _, p := range kept {
		ids = append(ids, p.ID)
	}
	return env.Photos.Attach(ctx, chat.ID, authorID, messageID, ids)
}

// outgoingVoiceNote is a message's voice note as it goes to other servers,
// with its token, made the first time it goes (anahita-web row 256).
func (env *Env) outgoingVoiceNote(ctx context.Context, chat *entities.Chat, m *entities.Message, ref *VoiceNoteResponse) (*servicecalls.OutgoingVoiceNote, error) {
	if ref == nil {
		return nil, nil
	}
	v, err := env.VoiceNotes.Read(ctx, ref.ID)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && (v.ChatID != chat.ID || v.MessageID != m.ID)) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if v.Token == "" {
		token, err := newToken()
		if err != nil {
			return nil, err
		}
		if err := env.VoiceNotes.EditToken(ctx, v.ID, token); err != nil {
			return nil, err
		}
		// Read again: another copy may have given it one first.
		if v, err = env.VoiceNotes.Read(ctx, v.ID); err != nil {
			return nil, err
		}
	}
	return &servicecalls.OutgoingVoiceNote{Token: v.Token, Duration: float64(v.DurationMS) / 1000}, nil
}

// messageVoiceNote answers, opened, the voice note a token names, for
// another server its message went to, as messagePhoto answers a photo.
func (h *InternalHandler) messageVoiceNote(w http.ResponseWriter, r *http.Request) {
	token := r.URL.Query().Get("token")
	if !tokenShape.MatchString(token) {
		servicecalls.Answer(w, http.StatusNotFound, 0, "not_found")
		return
	}
	ctx := r.Context()
	v, err := h.VoiceNotes.ByToken(ctx, token)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && v.MessageID == 0) {
		servicecalls.Answer(w, http.StatusNotFound, 0, "not_found")
		return
	}
	if err != nil {
		log.Println(err)
		servicecalls.Answer(w, http.StatusInternalServerError, 0, "failed")
		return
	}
	m, err := h.Chats.Message(ctx, v.MessageID)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && m.ChatID != v.ChatID) {
		servicecalls.Answer(w, http.StatusNotFound, 0, "not_found")
		return
	}
	if err != nil {
		log.Println(err)
		servicecalls.Answer(w, http.StatusInternalServerError, 0, "failed")
		return
	}
	chat, err := h.Chats.Read(ctx, v.ChatID)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && !chat.Remote()) {
		servicecalls.Answer(w, http.StatusNotFound, 0, "not_found")
		return
	}
	if err != nil {
		log.Println(err)
		servicecalls.Answer(w, http.StatusInternalServerError, 0, "failed")
		return
	}
	content, err := h.openVoiceNote(chat, v)
	if err != nil {
		log.Println(err)
		servicecalls.Answer(w, http.StatusNotFound, 0, "not_found")
		return
	}
	w.Header().Set("Content-Type", constants.VoiceNoteMimetype)
	_, _ = w.Write(content)
}

// remoteVoiceNote is the sound that came with a message from another
// server, made into a voice note and sealed in its chat, not yet sent; nil
// when there is none, or it cannot be made or kept, which leaves the
// message its words and photos.
func (env *Env) remoteVoiceNote(ctx context.Context, chat *entities.Chat, authorID int64, sound *servicecalls.RemoteVoiceNote) *entities.VoiceNote {
	if sound == nil || len(sound.Content) == 0 || env.VoiceNotes == nil {
		return nil
	}
	made, status, refused := makeVoiceNote(ctx, sound.Content)
	if status != 0 {
		log.Printf("chat %d: a sound from elsewhere not taken: %d %s", chat.ID, status, refused)
		return nil
	}
	v, status, refused := env.storeVoiceNote(ctx, chat, authorID, made)
	if status != 0 {
		log.Printf("chat %d: a sound from elsewhere not kept: %d %s", chat.ID, status, refused)
		return nil
	}
	return v
}

// forgetVoiceNote removes a voice note kept for a message that was not
// written.
func (env *Env) forgetVoiceNote(v *entities.VoiceNote) {
	if v == nil {
		return
	}
	_ = env.deleteVoiceNoteFile(v)
	_ = env.VoiceNotes.Delete(context.Background(), v.ID)
}
