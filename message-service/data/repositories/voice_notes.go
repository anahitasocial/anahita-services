package repositories

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"message/data/entities"
)

// ErrVoiceNoteTaken is a voice note that is not there to send any more:
// sent with another message, or swept, since it was looked at.
var ErrVoiceNoteTaken = errors.New("the voice note is no longer there to send")

// VoiceNotesInterface keeps the voice notes in messages (anahita-web
// roadmap row 256): which there are, in which chat and message, their
// length and their waveform. Their files are sealed, and kept by the file
// service.
type VoiceNotesInterface interface {
	// Add keeps a voice note added to a chat, not yet sent, and gives its
	// id.
	Add(ctx context.Context, v *entities.VoiceNote) (int64, error)
	// Read is one voice note; sql.ErrNoRows when there is none.
	Read(ctx context.Context, id int64) (*entities.VoiceNote, error)
	// Attach names a message as the voice note's, if somebody added it to
	// the chat and has not sent it: ErrVoiceNoteTaken when it is not
	// there to send.
	Attach(ctx context.Context, chatID, addedBy, messageID, id int64) error
	// Of is the voice notes of some messages of a chat.
	Of(ctx context.Context, chatID int64, messageIDs []int64) ([]*entities.VoiceNote, error)
	// Stale is what is nobody's any more, up to limit: voice notes never
	// sent and added before unsentBefore, and those whose message or chat
	// is gone. Their files are removed, then they are.
	Stale(ctx context.Context, unsentBefore time.Time, limit int) ([]*entities.VoiceNote, error)
	// Delete forgets a voice note, once its file is removed.
	Delete(ctx context.Context, id int64) error
	// EditToken gives a voice note the token other servers fetch it by,
	// if it has none yet.
	EditToken(ctx context.Context, id int64, token string) error
	// ByToken is the voice note a token names; sql.ErrNoRows when none
	// does.
	ByToken(ctx context.Context, token string) (*entities.VoiceNote, error)
}

type voiceNotes struct {
	db *sql.DB
}

func NewVoiceNotes(db *sql.DB) VoiceNotesInterface {
	return &voiceNotes{db: db}
}

const voiceNoteColumns = `
	v.id,
	v.chat_id,
	COALESCE(v.message_id, 0),
	v.added_by,
	v.name,
	v.duration_ms,
	v.peaks,
	COALESCE(v.token, ''),
	v.created_at`

func scanVoiceNote(row scanner) (*entities.VoiceNote, error) {
	v := &entities.VoiceNote{}
	var peaks string
	err := row.Scan(&v.ID, &v.ChatID, &v.MessageID, &v.AddedBy, &v.Name, &v.DurationMS,
		&peaks, &v.Token, &v.CreatedAt)
	if err != nil {
		return v, err
	}
	// A waveform that cannot be read is drawn flat.
	_ = json.Unmarshal([]byte(peaks), &v.Peaks)
	return v, nil
}

func (r *voiceNotes) many(ctx context.Context, query string, args ...any) ([]*entities.VoiceNote, error) {
	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []*entities.VoiceNote{}
	for rows.Next() {
		v, err := scanVoiceNote(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, v)
	}
	return list, rows.Err()
}

const insertVoiceNote = `
	INSERT INTO message_voice_notes
		(chat_id, added_by, name, duration_ms, peaks, created_at)
	VALUES
		(?, ?, ?, ?, ?, ?)`

func (r *voiceNotes) Add(ctx context.Context, v *entities.VoiceNote) (int64, error) {
	if v.CreatedAt.IsZero() {
		v.CreatedAt = time.Now().UTC()
	}
	peaks, err := json.Marshal(v.Peaks)
	if err != nil {
		return 0, err
	}
	result, err := r.db.ExecContext(ctx, insertVoiceNote, v.ChatID, v.AddedBy, v.Name, v.DurationMS,
		string(peaks), v.CreatedAt)
	if err != nil {
		return 0, err
	}
	id, err := result.LastInsertId()
	v.ID = id
	return id, err
}

const selectVoiceNote = `
	SELECT` + voiceNoteColumns + `
	FROM message_voice_notes v
	WHERE v.id = ?`

func (r *voiceNotes) Read(ctx context.Context, id int64) (*entities.VoiceNote, error) {
	return scanVoiceNote(r.db.QueryRowContext(ctx, selectVoiceNote, id))
}

const updateAttachVoiceNote = `
	UPDATE message_voice_notes
	SET message_id = ?
	WHERE id = ?
		AND chat_id = ?
		AND added_by = ?
		AND message_id IS NULL`

func (r *voiceNotes) Attach(ctx context.Context, chatID, addedBy, messageID, id int64) error {
	result, err := r.db.ExecContext(ctx, updateAttachVoiceNote, messageID, id, chatID, addedBy)
	if err != nil {
		return err
	}
	if n, err := result.RowsAffected(); err != nil || n != 1 {
		return ErrVoiceNoteTaken
	}
	return nil
}

const selectVoiceNotesOf = `
	SELECT` + voiceNoteColumns + `
	FROM message_voice_notes v
	WHERE v.chat_id = ?
		AND v.message_id IN (%s)`

func (r *voiceNotes) Of(ctx context.Context, chatID int64, messageIDs []int64) ([]*entities.VoiceNote, error) {
	if len(messageIDs) == 0 {
		return []*entities.VoiceNote{}, nil
	}
	placeholders, args := marks(messageIDs)
	return r.many(ctx, fmt.Sprintf(selectVoiceNotesOf, placeholders), append([]any{chatID}, args...)...)
}

// selectStaleVoiceNotes is, in three parts each with its own index, what
// is nobody's any more: never sent and old, sent with a message since
// gone, or in a chat since gone.
const selectStaleVoiceNotes = `
	SELECT` + voiceNoteColumns + `
	FROM message_voice_notes v
	WHERE v.message_id IS NULL
		AND v.created_at < ?
	UNION
	SELECT` + voiceNoteColumns + `
	FROM message_voice_notes v
	LEFT JOIN messages m ON m.id = v.message_id
	WHERE v.message_id IS NOT NULL
		AND m.id IS NULL
	UNION
	SELECT` + voiceNoteColumns + `
	FROM message_voice_notes v
	LEFT JOIN chats c ON c.id = v.chat_id
	WHERE c.id IS NULL
	LIMIT ?`

func (r *voiceNotes) Stale(ctx context.Context, unsentBefore time.Time, limit int) ([]*entities.VoiceNote, error) {
	return r.many(ctx, selectStaleVoiceNotes, unsentBefore, limit)
}

const deleteVoiceNote = `
	DELETE FROM message_voice_notes
	WHERE id = ?`

func (r *voiceNotes) Delete(ctx context.Context, id int64) error {
	_, err := r.db.ExecContext(ctx, deleteVoiceNote, id)
	return err
}

const updateVoiceNoteToken = `
	UPDATE message_voice_notes
	SET token = ?
	WHERE id = ?
		AND token IS NULL`

func (r *voiceNotes) EditToken(ctx context.Context, id int64, token string) error {
	_, err := r.db.ExecContext(ctx, updateVoiceNoteToken, token, id)
	return err
}

const selectVoiceNoteByToken = `
	SELECT` + voiceNoteColumns + `
	FROM message_voice_notes v
	WHERE v.token = ?`

func (r *voiceNotes) ByToken(ctx context.Context, token string) (*entities.VoiceNote, error) {
	return scanVoiceNote(r.db.QueryRowContext(ctx, selectVoiceNoteByToken, token))
}
