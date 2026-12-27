package repositories

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"message/data/entities"
)

// ErrPhotoTaken is a photo that is not there to send any more: sent with
// another message, or swept, since it was looked at.
var ErrPhotoTaken = errors.New("the photo is no longer there to send")

// PhotosInterface keeps the photos in messages (anahita-web roadmap row
// 250): which there are, in which chat and message, and their size in
// pixels. Their files are sealed, and kept by the file service.
type PhotosInterface interface {
	// Add keeps a photo added to a chat, not yet sent, and gives its id.
	Add(ctx context.Context, p *entities.Photo) (int64, error)
	// Read is one photo; sql.ErrNoRows when there is none.
	Read(ctx context.Context, id int64) (*entities.Photo, error)
	// Unsent is, of these photos, those somebody added to a chat and has
	// not sent.
	Unsent(ctx context.Context, chatID, addedBy int64, ids []int64) ([]*entities.Photo, error)
	// Attach names a message as these photos', all or none:
	// ErrPhotoTaken when one is not there to send any more.
	Attach(ctx context.Context, chatID, addedBy, messageID int64, ids []int64) error
	// Of is the photos of some messages of a chat.
	Of(ctx context.Context, chatID int64, messageIDs []int64) ([]*entities.Photo, error)
	// Stale is what is nobody's any more, up to limit: photos never sent
	// and added before unsentBefore, and those whose message or chat is
	// gone. Their files are removed, then they are.
	Stale(ctx context.Context, unsentBefore time.Time, limit int) ([]*entities.Photo, error)
	// Delete forgets a photo, once its files are removed.
	Delete(ctx context.Context, id int64) error
	// EditToken gives a photo the token other servers fetch it by, if it
	// has none yet: two copies of activitypub-service asking at once keep
	// the first.
	EditToken(ctx context.Context, id int64, token string) error
	// ByToken is the photo a token names; sql.ErrNoRows when none does.
	ByToken(ctx context.Context, token string) (*entities.Photo, error)
}

type photos struct {
	db *sql.DB
}

func NewPhotos(db *sql.DB) PhotosInterface {
	return &photos{db: db}
}

const photoColumns = `
	p.id,
	p.chat_id,
	COALESCE(p.message_id, 0),
	p.added_by,
	p.name,
	p.mimetype,
	p.width,
	p.height,
	COALESCE(p.token, ''),
	p.created_at`

func scanPhoto(row scanner) (*entities.Photo, error) {
	p := &entities.Photo{}
	err := row.Scan(&p.ID, &p.ChatID, &p.MessageID, &p.AddedBy, &p.Name, &p.Mimetype,
		&p.Width, &p.Height, &p.Token, &p.CreatedAt)
	return p, err
}

func (r *photos) many(ctx context.Context, query string, args ...any) ([]*entities.Photo, error) {
	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []*entities.Photo{}
	for rows.Next() {
		p, err := scanPhoto(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, p)
	}
	return list, rows.Err()
}

// marks is a placeholder for each id, and the ids as arguments.
func marks(ids []int64) (string, []any) {
	args := make([]any, 0, len(ids))
	for _, id := range ids {
		args = append(args, id)
	}
	return strings.TrimSuffix(strings.Repeat("?, ", len(ids)), ", "), args
}

const insertPhoto = `
	INSERT INTO message_photos
		(chat_id, added_by, name, mimetype, width, height, created_at)
	VALUES
		(?, ?, ?, ?, ?, ?, ?)`

func (r *photos) Add(ctx context.Context, p *entities.Photo) (int64, error) {
	if p.CreatedAt.IsZero() {
		p.CreatedAt = time.Now().UTC()
	}
	result, err := r.db.ExecContext(ctx, insertPhoto, p.ChatID, p.AddedBy, p.Name, p.Mimetype,
		p.Width, p.Height, p.CreatedAt)
	if err != nil {
		return 0, err
	}
	id, err := result.LastInsertId()
	p.ID = id
	return id, err
}

const selectPhoto = `
	SELECT` + photoColumns + `
	FROM message_photos p
	WHERE p.id = ?`

func (r *photos) Read(ctx context.Context, id int64) (*entities.Photo, error) {
	return scanPhoto(r.db.QueryRowContext(ctx, selectPhoto, id))
}

const selectUnsent = `
	SELECT` + photoColumns + `
	FROM message_photos p
	WHERE p.chat_id = ?
		AND p.added_by = ?
		AND p.message_id IS NULL
		AND p.id IN (%s)`

func (r *photos) Unsent(ctx context.Context, chatID, addedBy int64, ids []int64) ([]*entities.Photo, error) {
	if len(ids) == 0 {
		return []*entities.Photo{}, nil
	}
	placeholders, args := marks(ids)
	return r.many(ctx, fmt.Sprintf(selectUnsent, placeholders), append([]any{chatID, addedBy}, args...)...)
}

const updateAttach = `
	UPDATE message_photos
	SET message_id = ?
	WHERE chat_id = ?
		AND added_by = ?
		AND message_id IS NULL
		AND id IN (%s)`

func (r *photos) Attach(ctx context.Context, chatID, addedBy, messageID int64, ids []int64) error {
	if len(ids) == 0 {
		return nil
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	placeholders, args := marks(ids)
	result, err := tx.ExecContext(ctx, fmt.Sprintf(updateAttach, placeholders),
		append([]any{messageID, chatID, addedBy}, args...)...)
	if err != nil {
		return err
	}
	if n, err := result.RowsAffected(); err != nil || n != int64(len(ids)) {
		return ErrPhotoTaken
	}
	return tx.Commit()
}

const selectPhotosOf = `
	SELECT` + photoColumns + `
	FROM message_photos p
	WHERE p.chat_id = ?
		AND p.message_id IN (%s)`

func (r *photos) Of(ctx context.Context, chatID int64, messageIDs []int64) ([]*entities.Photo, error) {
	if len(messageIDs) == 0 {
		return []*entities.Photo{}, nil
	}
	placeholders, args := marks(messageIDs)
	return r.many(ctx, fmt.Sprintf(selectPhotosOf, placeholders), append([]any{chatID}, args...)...)
}

// selectStale is, in three parts each with its own index, what is
// nobody's any more: never sent and old, sent with a message since gone,
// or in a chat since gone.
const selectStale = `
	SELECT` + photoColumns + `
	FROM message_photos p
	WHERE p.message_id IS NULL
		AND p.created_at < ?
	UNION
	SELECT` + photoColumns + `
	FROM message_photos p
	LEFT JOIN messages m ON m.id = p.message_id
	WHERE p.message_id IS NOT NULL
		AND m.id IS NULL
	UNION
	SELECT` + photoColumns + `
	FROM message_photos p
	LEFT JOIN chats c ON c.id = p.chat_id
	WHERE c.id IS NULL
	LIMIT ?`

func (r *photos) Stale(ctx context.Context, unsentBefore time.Time, limit int) ([]*entities.Photo, error) {
	return r.many(ctx, selectStale, unsentBefore, limit)
}

const deletePhoto = `
	DELETE FROM message_photos
	WHERE id = ?`

func (r *photos) Delete(ctx context.Context, id int64) error {
	_, err := r.db.ExecContext(ctx, deletePhoto, id)
	return err
}

const updateToken = `
	UPDATE message_photos
	SET token = ?
	WHERE id = ?
		AND token IS NULL`

func (r *photos) EditToken(ctx context.Context, id int64, token string) error {
	_, err := r.db.ExecContext(ctx, updateToken, token, id)
	return err
}

const selectByToken = `
	SELECT` + photoColumns + `
	FROM message_photos p
	WHERE p.token = ?`

func (r *photos) ByToken(ctx context.Context, token string) (*entities.Photo, error) {
	return scanPhoto(r.db.QueryRowContext(ctx, selectByToken, token))
}
