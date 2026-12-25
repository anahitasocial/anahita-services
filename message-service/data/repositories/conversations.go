// Package repositories keeps conversations, their messages and who may
// message whom, in MySQL (migration-job/migrations/20261225000001_messages.sql).
package repositories

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"message/constants"
	"message/data/entities"
)

// ConversationsInterface keeps conversations, who is in them and their
// messages, each message sealed before it comes here.
type ConversationsInterface interface {
	// Add begins a conversation with its people and its first message, in
	// one go: the conversation's id and the message's. first makes the
	// message once the conversation has its id, which it is sealed for.
	Add(ctx context.Context, c *entities.Conversation, first func(conversationID int64) (*entities.Message, error)) (int64, int64, error)
	// Exact is the conversation on a network with exactly these people,
	// whatever their states; nil when there is none. The newest, should
	// there be several.
	Exact(ctx context.Context, network string, people []int64) (*entities.Conversation, error)
	// Read is one conversation, with everybody in it. sql.ErrNoRows when
	// there is none.
	Read(ctx context.Context, id int64) (*entities.Conversation, error)
	// Browse is a person's conversations in one of the states, newest
	// message first, each with everybody in it.
	Browse(ctx context.Context, personID int64, state string, limit, offset uint64) ([]*entities.Conversation, error)
	Count(ctx context.Context, personID int64, state string) (uint64, error)
	// Unread is how many of a person's conversations have a message from
	// somebody else they have not read, and how many requests wait.
	Unread(ctx context.Context, personID int64) (conversations, requests uint64, err error)

	// SetState puts a person in a state in a conversation.
	SetState(ctx context.Context, conversationID, personID int64, state string) error
	// MarkRead records the newest message a person read, never moving back.
	MarkRead(ctx context.Context, conversationID, personID, messageID int64) error
	// DeleteIfEmpty deletes a conversation nobody is in any more, its key
	// and its messages with it, and reports whether it did.
	DeleteIfEmpty(ctx context.Context, conversationID int64) (bool, error)

	// AddMessage adds a message to a conversation, which it makes the
	// newest.
	AddMessage(ctx context.Context, m *entities.Message) (int64, error)
	// Messages is a page of a conversation's messages, newest first, those
	// before beforeID when it is not 0.
	Messages(ctx context.Context, conversationID, beforeID int64, limit uint64) ([]*entities.Message, error)
	// Message is one message. sql.ErrNoRows when there is none.
	Message(ctx context.Context, id int64) (*entities.Message, error)
	// DeleteMessage deletes a message, and makes the one before it the
	// conversation's newest.
	DeleteMessage(ctx context.Context, m *entities.Message) error

	// MessagesAfter is a page of a conversation's messages, oldest first,
	// those after afterID: for a download.
	MessagesAfter(ctx context.Context, conversationID, afterID int64, limit uint64) ([]*entities.Message, error)
	// Purge takes a purged person out of every conversation and deletes
	// every message they wrote; the conversations they were in.
	Purge(ctx context.Context, personID int64) ([]int64, error)
}

type conversations struct {
	db *sql.DB
}

func NewConversations(db *sql.DB) ConversationsInterface {
	return &conversations{db: db}
}

const insertConversation = `
	INSERT INTO conversations
		(network, sealed_key, key_version, started_by, created_at)
	VALUES
		(?, ?, ?, ?, ?)`

const insertMember = `
	INSERT INTO conversation_members
		(conversation_id, person_id, state, last_read_id, joined_at)
	VALUES
		(?, ?, ?, 0, ?)`

func (r *conversations) Add(ctx context.Context, c *entities.Conversation, first func(int64) (*entities.Message, error)) (int64, int64, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, 0, err
	}
	defer tx.Rollback()

	now := time.Now().UTC()
	result, err := tx.ExecContext(ctx, insertConversation, c.Network, c.SealedKey, c.KeyVersion, c.StartedBy, now)
	if err != nil {
		return 0, 0, err
	}
	id, err := result.LastInsertId()
	if err != nil {
		return 0, 0, err
	}
	for _, m := range c.Members {
		if _, err := tx.ExecContext(ctx, insertMember, id, m.PersonID, m.State, now); err != nil {
			return 0, 0, err
		}
	}

	m, err := first(id)
	if err != nil {
		return 0, 0, err
	}
	m.ConversationID = id
	messageID, err := addMessage(ctx, tx, m)
	if err != nil {
		return 0, 0, err
	}
	return id, messageID, tx.Commit()
}

// selectExact is the conversations on a network whose people are exactly
// these: as many of them as there are, and nobody else.
const selectExact = `
	SELECT
		m.conversation_id
	FROM conversation_members m
	JOIN conversations c ON c.id = m.conversation_id
	WHERE c.network = ?
	GROUP BY m.conversation_id
	HAVING COUNT(*) = ?
		AND SUM(m.person_id IN (%s)) = ?
	ORDER BY m.conversation_id DESC
	LIMIT 1`

func (r *conversations) Exact(ctx context.Context, network string, people []int64) (*entities.Conversation, error) {
	people = unique(people)
	if len(people) == 0 {
		return nil, nil
	}
	args := []any{network, len(people)}
	for _, id := range people {
		args = append(args, id)
	}
	args = append(args, len(people))

	var id int64
	err := r.db.QueryRowContext(ctx, strings.Replace(selectExact, "%s", placeholders(len(people)), 1), args...).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return r.Read(ctx, id)
}

const conversationColumns = `
	c.id,
	c.network,
	c.sealed_key,
	c.key_version,
	c.started_by,
	c.last_message_id,
	c.last_message_at,
	c.created_at`

const selectConversation = `
	SELECT` + conversationColumns + `
	FROM conversations c
	WHERE c.id = ?`

func (r *conversations) Read(ctx context.Context, id int64) (*entities.Conversation, error) {
	c, err := scanConversation(r.db.QueryRowContext(ctx, selectConversation, id))
	if err != nil {
		return nil, err
	}
	if err := r.withMembers(ctx, []*entities.Conversation{c}); err != nil {
		return nil, err
	}
	return c, nil
}

// selectBrowse is a person's conversations in a state, newest message
// first; those with no message yet, which there are not, last.
const selectBrowse = `
	SELECT` + conversationColumns + `
	FROM conversation_members m
	JOIN conversations c ON c.id = m.conversation_id
	WHERE m.person_id = ?
		AND m.state = ?
	ORDER BY c.last_message_at DESC, c.id DESC
	LIMIT ? OFFSET ?`

func (r *conversations) Browse(ctx context.Context, personID int64, state string, limit, offset uint64) ([]*entities.Conversation, error) {
	rows, err := r.db.QueryContext(ctx, selectBrowse, personID, state, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := []*entities.Conversation{}
	for rows.Next() {
		c, err := scanConversation(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, c)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return list, r.withMembers(ctx, list)
}

const countBrowse = `
	SELECT
		COUNT(*)
	FROM conversation_members m
	WHERE m.person_id = ?
		AND m.state = ?`

func (r *conversations) Count(ctx context.Context, personID int64, state string) (uint64, error) {
	var n uint64
	err := r.db.QueryRowContext(ctx, countBrowse, personID, state).Scan(&n)
	return n, err
}

// selectUnread counts, of a person's conversations, those accepted whose
// newest message is somebody else's and newer than what they read, and
// the requests waiting.
const selectUnread = `
	SELECT
		COALESCE(SUM(m.state = ? AND c.last_message_id > m.last_read_id AND last.author_id <> m.person_id), 0),
		COALESCE(SUM(m.state = ?), 0)
	FROM conversation_members m
	JOIN conversations c ON c.id = m.conversation_id
	LEFT JOIN messages last ON last.id = c.last_message_id
	WHERE m.person_id = ?
		AND m.state IN (?, ?)`

func (r *conversations) Unread(ctx context.Context, personID int64) (uint64, uint64, error) {
	var conversations, requests uint64
	err := r.db.QueryRowContext(ctx, selectUnread,
		constants.StateAccepted, constants.StateRequest, personID,
		constants.StateAccepted, constants.StateRequest,
	).Scan(&conversations, &requests)
	return conversations, requests, err
}

const updateState = `
	UPDATE conversation_members
	SET state = ?
	WHERE conversation_id = ?
		AND person_id = ?`

func (r *conversations) SetState(ctx context.Context, conversationID, personID int64, state string) error {
	_, err := r.db.ExecContext(ctx, updateState, state, conversationID, personID)
	return err
}

const updateRead = `
	UPDATE conversation_members
	SET last_read_id = ?
	WHERE conversation_id = ?
		AND person_id = ?
		AND last_read_id < ?`

func (r *conversations) MarkRead(ctx context.Context, conversationID, personID, messageID int64) error {
	_, err := r.db.ExecContext(ctx, updateRead, messageID, conversationID, personID, messageID)
	return err
}

// countPresent is how many are still in a conversation: in it, or asked.
const countPresent = `
	SELECT
		COUNT(*)
	FROM conversation_members
	WHERE conversation_id = ?
		AND state IN (?, ?)
	FOR UPDATE`

const deleteMessages = `
	DELETE FROM messages
	WHERE conversation_id = ?`

const deleteMembers = `
	DELETE FROM conversation_members
	WHERE conversation_id = ?`

const deleteConversation = `
	DELETE FROM conversations
	WHERE id = ?`

func (r *conversations) DeleteIfEmpty(ctx context.Context, conversationID int64) (bool, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()

	var present int
	if err := tx.QueryRowContext(ctx, countPresent, conversationID, constants.StateAccepted, constants.StateRequest).Scan(&present); err != nil {
		return false, err
	}
	if present > 0 {
		return false, nil
	}
	for _, query := range []string{deleteMessages, deleteMembers, deleteConversation} {
		if _, err := tx.ExecContext(ctx, query, conversationID); err != nil {
			return false, err
		}
	}
	return true, tx.Commit()
}

const insertMessage = `
	INSERT INTO messages
		(conversation_id, author_id, seal, body, created_at)
	VALUES
		(?, ?, ?, ?, ?)`

const updateLastMessage = `
	UPDATE conversations
	SET last_message_id = ?,
		last_message_at = ?
	WHERE id = ?`

// execer is a database or a transaction.
type execer interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

func addMessage(ctx context.Context, db execer, m *entities.Message) (int64, error) {
	if m.CreatedAt.IsZero() {
		m.CreatedAt = time.Now().UTC()
	}
	result, err := db.ExecContext(ctx, insertMessage, m.ConversationID, m.AuthorID, m.Seal, m.Body, m.CreatedAt)
	if err != nil {
		return 0, err
	}
	id, err := result.LastInsertId()
	if err != nil {
		return 0, err
	}
	m.ID = id
	_, err = db.ExecContext(ctx, updateLastMessage, id, m.CreatedAt, m.ConversationID)
	return id, err
}

func (r *conversations) AddMessage(ctx context.Context, m *entities.Message) (int64, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	id, err := addMessage(ctx, tx, m)
	if err != nil {
		return 0, err
	}
	return id, tx.Commit()
}

const messageColumns = `
	id,
	conversation_id,
	author_id,
	seal,
	body,
	created_at`

const selectMessages = `
	SELECT` + messageColumns + `
	FROM messages
	WHERE conversation_id = ?
		AND (? = 0 OR id < ?)
	ORDER BY id DESC
	LIMIT ?`

func (r *conversations) Messages(ctx context.Context, conversationID, beforeID int64, limit uint64) ([]*entities.Message, error) {
	rows, err := r.db.QueryContext(ctx, selectMessages, conversationID, beforeID, beforeID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := []*entities.Message{}
	for rows.Next() {
		m, err := scanMessage(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, m)
	}
	return list, rows.Err()
}

const selectMessage = `
	SELECT` + messageColumns + `
	FROM messages
	WHERE id = ?`

func (r *conversations) Message(ctx context.Context, id int64) (*entities.Message, error) {
	return scanMessage(r.db.QueryRowContext(ctx, selectMessage, id))
}

const deleteMessage = `
	DELETE FROM messages
	WHERE id = ?`

// selectNewest is a conversation's newest message, after one is deleted.
const selectNewest = `
	SELECT
		id,
		created_at
	FROM messages
	WHERE conversation_id = ?
	ORDER BY id DESC
	LIMIT 1`

const updateLastMessageNone = `
	UPDATE conversations
	SET last_message_id = 0,
		last_message_at = NULL
	WHERE id = ?`

func (r *conversations) DeleteMessage(ctx context.Context, m *entities.Message) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if _, err := tx.ExecContext(ctx, deleteMessage, m.ID); err != nil {
		return err
	}
	if err := newest(ctx, tx, m.ConversationID); err != nil {
		return err
	}
	return tx.Commit()
}

// newest makes a conversation's newest message the one it says, after
// messages were deleted.
func newest(ctx context.Context, tx *sql.Tx, conversationID int64) error {
	var newestID int64
	var newestAt time.Time
	err := tx.QueryRowContext(ctx, selectNewest, conversationID).Scan(&newestID, &newestAt)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		_, err = tx.ExecContext(ctx, updateLastMessageNone, conversationID)
	case err == nil:
		_, err = tx.ExecContext(ctx, updateLastMessage, newestID, newestAt, conversationID)
	}
	return err
}

const selectMessagesAfter = `
	SELECT` + messageColumns + `
	FROM messages
	WHERE conversation_id = ?
		AND id > ?
	ORDER BY id
	LIMIT ?`

func (r *conversations) MessagesAfter(ctx context.Context, conversationID, afterID int64, limit uint64) ([]*entities.Message, error) {
	rows, err := r.db.QueryContext(ctx, selectMessagesAfter, conversationID, afterID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := []*entities.Message{}
	for rows.Next() {
		m, err := scanMessage(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, m)
	}
	return list, rows.Err()
}

// selectConversationsOf is every conversation somebody is in, whatever
// their state.
const selectConversationsOf = `
	SELECT
		conversation_id
	FROM conversation_members
	WHERE person_id = ?`

// deleteMessagesBy deletes a few thousand of somebody's messages at a
// time, so that no lock is held long.
const deleteMessagesBy = `
	DELETE FROM messages
	WHERE author_id = ?
	LIMIT 5000`

const deleteMemberships = `
	DELETE FROM conversation_members
	WHERE person_id = ?`

func (r *conversations) Purge(ctx context.Context, personID int64) ([]int64, error) {
	rows, err := r.db.QueryContext(ctx, selectConversationsOf, personID)
	if err != nil {
		return nil, err
	}
	ids := []int64{}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return nil, err
		}
		ids = append(ids, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	for {
		result, err := r.db.ExecContext(ctx, deleteMessagesBy, personID)
		if err != nil {
			return nil, err
		}
		if n, _ := result.RowsAffected(); n == 0 {
			break
		}
	}
	if _, err := r.db.ExecContext(ctx, deleteMemberships, personID); err != nil {
		return nil, err
	}

	// What each conversation shows as its newest, now theirs are gone.
	for _, id := range ids {
		tx, err := r.db.BeginTx(ctx, nil)
		if err != nil {
			return nil, err
		}
		if err := newest(ctx, tx, id); err != nil {
			_ = tx.Rollback()
			return nil, err
		}
		if err := tx.Commit(); err != nil {
			return nil, err
		}
	}
	return ids, nil
}

const selectMembers = `
	SELECT
		conversation_id,
		person_id,
		state,
		last_read_id,
		joined_at
	FROM conversation_members
	WHERE conversation_id IN (%s)
	ORDER BY joined_at, person_id`

// withMembers reads everybody in each of the conversations.
func (r *conversations) withMembers(ctx context.Context, list []*entities.Conversation) error {
	if len(list) == 0 {
		return nil
	}
	byID := map[int64]*entities.Conversation{}
	args := make([]any, 0, len(list))
	for _, c := range list {
		byID[c.ID] = c
		args = append(args, c.ID)
	}
	rows, err := r.db.QueryContext(ctx, strings.Replace(selectMembers, "%s", placeholders(len(list)), 1), args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		m := &entities.Member{}
		if err := rows.Scan(&m.ConversationID, &m.PersonID, &m.State, &m.LastReadID, &m.JoinedAt); err != nil {
			return err
		}
		if c := byID[m.ConversationID]; c != nil {
			c.Members = append(c.Members, m)
		}
	}
	return rows.Err()
}

type scanner interface {
	Scan(dest ...any) error
}

func scanConversation(row scanner) (*entities.Conversation, error) {
	c := &entities.Conversation{}
	var lastAt sql.NullTime
	err := row.Scan(&c.ID, &c.Network, &c.SealedKey, &c.KeyVersion, &c.StartedBy,
		&c.LastMessageID, &lastAt, &c.CreatedAt)
	if err != nil {
		return nil, err
	}
	c.LastMessageAt = lastAt.Time
	return c, nil
}

func scanMessage(row scanner) (*entities.Message, error) {
	m := &entities.Message{}
	err := row.Scan(&m.ID, &m.ConversationID, &m.AuthorID, &m.Seal, &m.Body, &m.CreatedAt)
	if err != nil {
		return nil, err
	}
	return m, nil
}

func placeholders(n int) string {
	return strings.TrimSuffix(strings.Repeat("?, ", n), ", ")
}

func unique(ids []int64) []int64 {
	seen := map[int64]bool{}
	out := []int64{}
	for _, id := range ids {
		if id > 0 && !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	return out
}
