package repositories

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// Chats on Bluesky, as they are kept here (anahita-web roadmap row 123,
// phase 5): which chat in message-service each is, which message there
// each of their messages is, and how far each connected account's chats
// have been read. The messages themselves are message-service's.

// ChatLog is how far one account's chats have been read.
type ChatLog struct {
	PersonID int64
	// Where its log of what changed in its chats was left.
	Cursor string
	// Whether the recent past of its chats was brought in.
	Imported bool
	// When the person last had Messages open here: nil for never.
	LookedAt *time.Time
}

type ChatsInterface interface {
	// ChatOf is the chat here a chat on Bluesky is, or 0.
	ChatOf(convoID string) (int64, error)
	// ConvoOf is the chat on Bluesky a chat here is, or "".
	ConvoOf(chatID int64) (string, error)
	// AddChat keeps which chat on Bluesky a chat here is. A chat on
	// Bluesky that was kept already keeps its first.
	AddChat(chatID int64, convoID string) error
	// DeleteChat forgets a chat on Bluesky whose chat here is gone:
	// everybody here left it, and its next message begins a new one.
	DeleteChat(convoID string) error
	// Claim takes a message to bring here: false when it was taken
	// already, by somebody else here in the same chat or before.
	Claim(convoID, bskyID string) (bool, error)
	// Unclaim lets a message be taken again: it could not be brought.
	Unclaim(convoID, bskyID string) error
	// EditClaim keeps which message here it became.
	EditClaim(convoID, bskyID string, messageID int64) error
	// MessageOf is the message here a message on Bluesky became, or 0.
	MessageOf(convoID, bskyID string) (int64, error)
	// BlueskyIDOf is the message on Bluesky a message here is, or "":
	// what is removed, or read up to, here is said to Bluesky by it.
	BlueskyIDOf(messageID int64) (string, error)
	// Log is how far an account's chats have been read: made, due at
	// once, when it was not there.
	Log(personID int64) (*ChatLog, error)
	// Lease takes the account's chats to read now, if they are due, and
	// says when they are due next: false when they are not due, or
	// another copy of this service took them.
	Lease(personID int64, now, next time.Time) (bool, error)
	EditLog(personID int64, cursor string, imported bool) error
	// EditLooked says that the person has Messages open: their chats are
	// read at once, and often while they do.
	EditLooked(personID int64, at time.Time) error
	// DeleteLog forgets how far an account's chats were read, for an
	// account disconnected.
	DeleteLog(personID int64) error
}

type Chats struct {
	db *sql.DB
}

func NewChats(db *sql.DB) *Chats {
	return &Chats{db: db}
}

const chatOfConvo = `
SELECT chat_id
FROM atproto_chats
WHERE convo_id = ?`

func (repo *Chats) ChatOf(convoID string) (int64, error) {
	ctx, cancel := context.WithTimeout(context.Background(), dbTimeout)
	defer cancel()

	var chatID int64
	err := repo.db.QueryRowContext(ctx, chatOfConvo, convoID).Scan(&chatID)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	return chatID, err
}

const convoOfChat = `
SELECT convo_id
FROM atproto_chats
WHERE chat_id = ?`

func (repo *Chats) ConvoOf(chatID int64) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), dbTimeout)
	defer cancel()

	var convoID string
	err := repo.db.QueryRowContext(ctx, convoOfChat, chatID).Scan(&convoID)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return convoID, err
}

const addChat = `
INSERT IGNORE INTO atproto_chats (chat_id, convo_id, created_at)
VALUES (?, ?, NOW())`

func (repo *Chats) AddChat(chatID int64, convoID string) error {
	ctx, cancel := context.WithTimeout(context.Background(), dbTimeout)
	defer cancel()

	_, err := repo.db.ExecContext(ctx, addChat, chatID, convoID)
	return err
}

const deleteChat = `
DELETE FROM atproto_chats
WHERE convo_id = ?`

func (repo *Chats) DeleteChat(convoID string) error {
	ctx, cancel := context.WithTimeout(context.Background(), dbTimeout)
	defer cancel()

	_, err := repo.db.ExecContext(ctx, deleteChat, convoID)
	return err
}

const claimMessage = `
INSERT IGNORE INTO atproto_chat_messages (convo_id, bsky_id, message_id, created_at)
VALUES (?, ?, 0, NOW())`

func (repo *Chats) Claim(convoID, bskyID string) (bool, error) {
	ctx, cancel := context.WithTimeout(context.Background(), dbTimeout)
	defer cancel()

	result, err := repo.db.ExecContext(ctx, claimMessage, convoID, bskyID)
	if err != nil {
		return false, err
	}
	claimed, err := result.RowsAffected()
	return claimed == 1, err
}

const unclaimMessage = `
DELETE FROM atproto_chat_messages
WHERE convo_id = ?
  AND bsky_id = ?
  AND message_id = 0`

func (repo *Chats) Unclaim(convoID, bskyID string) error {
	ctx, cancel := context.WithTimeout(context.Background(), dbTimeout)
	defer cancel()

	_, err := repo.db.ExecContext(ctx, unclaimMessage, convoID, bskyID)
	return err
}

const editClaim = `
UPDATE atproto_chat_messages
SET message_id = ?
WHERE convo_id = ?
  AND bsky_id = ?`

func (repo *Chats) EditClaim(convoID, bskyID string, messageID int64) error {
	ctx, cancel := context.WithTimeout(context.Background(), dbTimeout)
	defer cancel()

	_, err := repo.db.ExecContext(ctx, editClaim, messageID, convoID, bskyID)
	return err
}

const messageOfBsky = `
SELECT message_id
FROM atproto_chat_messages
WHERE convo_id = ?
  AND bsky_id = ?`

func (repo *Chats) MessageOf(convoID, bskyID string) (int64, error) {
	ctx, cancel := context.WithTimeout(context.Background(), dbTimeout)
	defer cancel()

	var messageID int64
	err := repo.db.QueryRowContext(ctx, messageOfBsky, convoID, bskyID).Scan(&messageID)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	return messageID, err
}

const bskyOfMessage = `
SELECT bsky_id
FROM atproto_chat_messages
WHERE message_id = ?
LIMIT 1`

func (repo *Chats) BlueskyIDOf(messageID int64) (string, error) {
	// 0 is every message claimed and not brought yet.
	if messageID <= 0 {
		return "", nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), dbTimeout)
	defer cancel()

	var bskyID string
	err := repo.db.QueryRowContext(ctx, bskyOfMessage, messageID).Scan(&bskyID)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return bskyID, err
}

const addChatLog = `
INSERT IGNORE INTO atproto_chat_logs (person_id, log_cursor, imported, next_at)
VALUES (?, '', 0, '1970-01-01 00:00:00')`

const readChatLog = `
SELECT person_id, log_cursor, imported, looked_at
FROM atproto_chat_logs
WHERE person_id = ?`

func (repo *Chats) Log(personID int64) (*ChatLog, error) {
	ctx, cancel := context.WithTimeout(context.Background(), dbTimeout)
	defer cancel()

	if _, err := repo.db.ExecContext(ctx, addChatLog, personID); err != nil {
		return nil, err
	}
	var log ChatLog
	var looked sql.NullTime
	err := repo.db.QueryRowContext(ctx, readChatLog, personID).Scan(&log.PersonID, &log.Cursor, &log.Imported, &looked)
	if err != nil {
		return nil, err
	}
	if looked.Valid {
		log.LookedAt = &looked.Time
	}
	return &log, nil
}

const leaseChatLog = `
UPDATE atproto_chat_logs
SET next_at = ?
WHERE person_id = ?
  AND next_at <= ?`

func (repo *Chats) Lease(personID int64, now, next time.Time) (bool, error) {
	ctx, cancel := context.WithTimeout(context.Background(), dbTimeout)
	defer cancel()

	result, err := repo.db.ExecContext(ctx, leaseChatLog, next.UTC(), personID, now.UTC())
	if err != nil {
		return false, err
	}
	leased, err := result.RowsAffected()
	return leased == 1, err
}

const editChatLog = `
UPDATE atproto_chat_logs
SET log_cursor = ?,
    imported = ?
WHERE person_id = ?`

func (repo *Chats) EditLog(personID int64, cursor string, imported bool) error {
	ctx, cancel := context.WithTimeout(context.Background(), dbTimeout)
	defer cancel()

	_, err := repo.db.ExecContext(ctx, editChatLog, cursor, imported, personID)
	return err
}

// Read at once: the next round finds them due.
const editChatLooked = `
UPDATE atproto_chat_logs
SET looked_at = ?,
    next_at = LEAST(next_at, ?)
WHERE person_id = ?`

func (repo *Chats) EditLooked(personID int64, at time.Time) error {
	ctx, cancel := context.WithTimeout(context.Background(), dbTimeout)
	defer cancel()

	_, err := repo.db.ExecContext(ctx, editChatLooked, at.UTC(), at.UTC(), personID)
	return err
}

const deleteChatLog = `
DELETE FROM atproto_chat_logs
WHERE person_id = ?`

func (repo *Chats) DeleteLog(personID int64) error {
	ctx, cancel := context.WithTimeout(context.Background(), dbTimeout)
	defer cancel()

	_, err := repo.db.ExecContext(ctx, deleteChatLog, personID)
	return err
}
