package repositories

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"
)

// Messages with the fediverse (anahita-web roadmap row 123, phase 2): each
// message's ActivityPub id, both ways, and the conversation a chat is known
// by on other servers. The messages themselves are message-service's.

// MessagesInterface keeps the ActivityPub ids of messages and chats.
type MessagesInterface interface {
	// Add keeps a message's ActivityPub id: the address here of one sent
	// from here, with who it was sent to, or the id one from elsewhere came
	// with, sent to nobody.
	Add(messageID, chatID int64, uri string, sentTo *SentTo) error
	// ByURI is the message with this id, and its chat; 0 and 0 when none.
	ByURI(uri string) (messageID, chatID int64, err error)
	// URI is a message's ActivityPub id; "" when none.
	URI(messageID int64) (string, error)
	// SentTo is who a message sent from here went to; nil when none.
	SentTo(messageID int64) (*SentTo, error)
	// Delete forgets a message.
	Delete(messageID int64) error
	// AddChat keeps the conversation a chat is known by, once.
	AddChat(chatID int64, context string) error
	// ChatContext is the conversation a chat is known by; "" when none.
	ChatContext(chatID int64) (string, error)
	// ChatByContext is the chat known by a conversation; 0 when none.
	ChatByContext(context string) (int64, error)
}

// SentTo is who a message went to: the profiles it was addressed to, and
// the inboxes it was delivered to.
type SentTo struct {
	To      []string `json:"to"`
	Inboxes []string `json:"inboxes"`
}

type Messages struct {
	db *sql.DB
}

func NewMessages(db *sql.DB) *Messages {
	return &Messages{db: db}
}

const insertMessage = `
	INSERT IGNORE INTO activitypub_messages
		(message_id, chat_id, uri, sent_to, created_at)
	VALUES
		(?, ?, ?, ?, ?)`

func (repo *Messages) Add(messageID, chatID int64, uri string, sentTo *SentTo) error {
	ctx, cancel := context.WithTimeout(context.Background(), dbTimeout)
	defer cancel()
	var to any
	if sentTo != nil {
		encoded, err := json.Marshal(sentTo)
		if err != nil {
			return err
		}
		to = string(encoded)
	}
	_, err := repo.db.ExecContext(ctx, insertMessage, messageID, chatID, uri, to, time.Now().UTC())
	return err
}

const selectMessageByURI = `
	SELECT
		message_id,
		chat_id
	FROM activitypub_messages
	WHERE uri = ?`

func (repo *Messages) ByURI(uri string) (int64, int64, error) {
	ctx, cancel := context.WithTimeout(context.Background(), dbTimeout)
	defer cancel()
	var messageID, chatID int64
	err := repo.db.QueryRowContext(ctx, selectMessageByURI, uri).Scan(&messageID, &chatID)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, 0, nil
	}
	return messageID, chatID, err
}

const selectMessageURI = `
	SELECT
		uri
	FROM activitypub_messages
	WHERE message_id = ?`

func (repo *Messages) URI(messageID int64) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), dbTimeout)
	defer cancel()
	var uri string
	err := repo.db.QueryRowContext(ctx, selectMessageURI, messageID).Scan(&uri)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return uri, err
}

const selectMessageSentTo = `
	SELECT
		sent_to
	FROM activitypub_messages
	WHERE message_id = ?`

func (repo *Messages) SentTo(messageID int64) (*SentTo, error) {
	ctx, cancel := context.WithTimeout(context.Background(), dbTimeout)
	defer cancel()
	var encoded sql.NullString
	err := repo.db.QueryRowContext(ctx, selectMessageSentTo, messageID).Scan(&encoded)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && !encoded.Valid) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	sentTo := &SentTo{}
	if err := json.Unmarshal([]byte(encoded.String), sentTo); err != nil {
		return nil, err
	}
	return sentTo, nil
}

const deleteMessage = `
	DELETE FROM activitypub_messages
	WHERE message_id = ?`

func (repo *Messages) Delete(messageID int64) error {
	ctx, cancel := context.WithTimeout(context.Background(), dbTimeout)
	defer cancel()
	_, err := repo.db.ExecContext(ctx, deleteMessage, messageID)
	return err
}

const insertChatContext = `
	INSERT IGNORE INTO activitypub_chats
		(chat_id, context, created_at)
	VALUES
		(?, ?, ?)`

func (repo *Messages) AddChat(chatID int64, context_ string) error {
	ctx, cancel := context.WithTimeout(context.Background(), dbTimeout)
	defer cancel()
	_, err := repo.db.ExecContext(ctx, insertChatContext, chatID, context_, time.Now().UTC())
	return err
}

const selectChatContext = `
	SELECT
		context
	FROM activitypub_chats
	WHERE chat_id = ?`

func (repo *Messages) ChatContext(chatID int64) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), dbTimeout)
	defer cancel()
	var found string
	err := repo.db.QueryRowContext(ctx, selectChatContext, chatID).Scan(&found)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return found, err
}

const selectChatByContext = `
	SELECT
		chat_id
	FROM activitypub_chats
	WHERE context = ?
	ORDER BY chat_id DESC
	LIMIT 1`

func (repo *Messages) ChatByContext(context_ string) (int64, error) {
	ctx, cancel := context.WithTimeout(context.Background(), dbTimeout)
	defer cancel()
	var chatID int64
	err := repo.db.QueryRowContext(ctx, selectChatByContext, context_).Scan(&chatID)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	return chatID, err
}
