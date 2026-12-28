// Package repositories keeps chats, their followers, their messages and
// who may message whom, in MySQL (migration-job/migrations/
// 20261225000001_messages.sql and 20261225000005_chats.sql).
package repositories

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"message/constants"
	"message/data/entities"
)

// ChatsInterface keeps chats, who is in them and their
// messages, each message sealed before it comes here.
type ChatsInterface interface {
	// Add begins a chat with its people and its first message, in
	// one go: the chat's id and the message's. first makes the
	// message once the chat has its id, which it is sealed for.
	Add(ctx context.Context, c *entities.Chat, first func(chatID int64) (*entities.Message, error)) (int64, int64, error)
	// Direct is the chat of two on a network between these two people,
	// whatever their states; nil when there is none. The newest, should
	// there be several.
	Direct(ctx context.Context, network string, a, b int64) (*entities.Chat, error)
	// WithPeople is the newest chat of several on a network with exactly
	// these people in it, or asked; nil when there is none. A message
	// from another server that names no chat is in it (row 123, phase 2).
	WithPeople(ctx context.Context, network string, people []int64) (*entities.Chat, error)
	// ByInvite is the chat with this invite link's code; nil when there
	// is none.
	ByInvite(ctx context.Context, inviteCode string) (*entities.Chat, error)
	// Read is one chat, with everybody in it. sql.ErrNoRows when
	// there is none.
	Read(ctx context.Context, id int64) (*entities.Chat, error)
	// Browse is a person's chats in one of the states, newest
	// message first, each with everybody in it.
	Browse(ctx context.Context, personID int64, state string, limit, offset uint64) ([]*entities.Chat, error)
	Count(ctx context.Context, personID int64, state string) (uint64, error)
	// Unread is how many of a person's chats have a message from
	// somebody else they have not read, how many requests wait, and how
	// many people ask to join the chats they are an admin of.
	Unread(ctx context.Context, personID int64) (chats, requests, asking uint64, err error)

	// EditState puts a person in a state in a chat.
	EditState(ctx context.Context, chatID, personID int64, state string) error
	// Put puts a person in a chat in a state, as a follower, whether or
	// not they were in it before.
	Put(ctx context.Context, chatID, personID int64, state string, remote bool) error
	// EditRole makes a person in a chat an admin or a follower.
	EditRole(ctx context.Context, chatID, personID int64, role string) error
	// KeepAnAdmin makes the follower there longest an admin, when nobody
	// in the chat is one any more; the one made, or 0.
	KeepAnAdmin(ctx context.Context, chatID int64) (int64, error)
	// Rename gives a chat a name; "" for none.
	Rename(ctx context.Context, chatID int64, name string) error
	// EditAvatar names a chat's photo; "" for none.
	EditAvatar(ctx context.Context, chatID int64, filename string) error
	// AskGroup records that an admin asked to make a chat a group, and
	// whether its messages are kept; 0 stops it. Either way, nobody has
	// taken their messages out any more.
	AskGroup(ctx context.Context, chatID, by int64, keep bool) error
	// KeepOut takes a follower's messages out of what is kept, or puts
	// them back.
	KeepOut(ctx context.Context, chatID, personID int64, out bool) error
	// EditInvite gives a chat an invite link's code, made by an admin; ""
	// and 0 for none.
	EditInvite(ctx context.Context, chatID int64, inviteCode string, by int64) error
	// MarkRead records the newest message a person read, never moving back.
	MarkRead(ctx context.Context, chatID, personID, messageID int64) error
	// UnreadChats is the chats a person accepted with a message they have
	// not read, their followers left out.
	UnreadChats(ctx context.Context, personID int64) ([]*entities.Chat, error)
	// DeleteIfEmpty deletes a chat nobody is in any more, its key
	// and its messages with it, and reports whether it did.
	DeleteIfEmpty(ctx context.Context, chatID int64) (bool, error)
	// Delete deletes a chat that became a group, its key, its followers
	// and its messages with it.
	Delete(ctx context.Context, chatID int64) error

	// AddMessage adds a message to a chat, which it makes the
	// newest.
	AddMessage(ctx context.Context, m *entities.Message) (int64, error)
	// Messages is a page of a chat's messages, newest first, those
	// before beforeID when it is not 0, and none written before since:
	// what somebody who joined then reads.
	Messages(ctx context.Context, chatID, beforeID int64, since time.Time, limit uint64) ([]*entities.Message, error)
	// MessagesFor is Messages as one person reads them: without those
	// they removed from their own view.
	MessagesFor(ctx context.Context, personID, chatID, beforeID int64, since time.Time, limit uint64) ([]*entities.Message, error)
	// AddRemoval takes a message out of one person's view of its chat; the
	// others still see it.
	AddRemoval(ctx context.Context, personID int64, m *entities.Message) error
	// AddReaction keeps somebody's reaction to a message, in place of the
	// one they had; DeleteReaction takes it off.
	AddReaction(ctx context.Context, r *entities.Reaction) error
	DeleteReaction(ctx context.Context, messageID, personID int64) error
	// Reaction is somebody's reaction to a message; nil when they have
	// none.
	Reaction(ctx context.Context, messageID, personID int64) (*entities.Reaction, error)
	// BrowseReactions are those to these messages, of one chat.
	BrowseReactions(ctx context.Context, chatID int64, messageIDs []int64) ([]*entities.Reaction, error)
	// MessagesIn are these messages of one chat, those there are and
	// that the person did not remove from their view.
	MessagesIn(ctx context.Context, personID, chatID int64, ids []int64) ([]*entities.Message, error)
	// Message is one message. sql.ErrNoRows when there is none.
	Message(ctx context.Context, id int64) (*entities.Message, error)
	// DeleteMessage deletes a message, and makes the one before it the
	// chat's newest.
	DeleteMessage(ctx context.Context, m *entities.Message) error
	// EditVanish sets a chat's timer, in seconds (roadmap row 132 of
	// anahita-web); 0 turns it off. What was sent before keeps its time.
	EditVanish(ctx context.Context, chatID, seconds int64) error
	// Vanished are up to limit of the messages whose time has come by
	// then, the first to go first: for the sweep, which deletes them.
	Vanished(ctx context.Context, before time.Time, limit uint64) ([]*entities.Message, error)
	// EditBody seals a message again, as it now is: the first message of
	// a chat begun from another server, once its photos are in the chat.
	EditBody(ctx context.Context, messageID int64, body []byte) error

	// MessagesAfter is a page of a chat's messages, oldest first,
	// those after afterID, and none written before since: for a download.
	MessagesAfter(ctx context.Context, chatID, afterID int64, since time.Time, limit uint64) ([]*entities.Message, error)
	// MessagesAfterFor is MessagesAfter without what the person removed
	// from their own view.
	MessagesAfterFor(ctx context.Context, personID, chatID, afterID int64, since time.Time, limit uint64) ([]*entities.Message, error)
	// Purge takes a purged person out of every chat and deletes
	// every message they wrote; the chats they were in.
	Purge(ctx context.Context, personID int64) ([]int64, error)
}

type chats struct {
	db *sql.DB
}

func NewChats(db *sql.DB) ChatsInterface {
	return &chats{db: db}
}

const insertChat = `
	INSERT INTO chats
		(network, direct, name, sealed_key, key_version, started_by, created_at)
	VALUES
		(?, ?, ?, ?, ?, ?, ?)`

const insertFollower = `
	INSERT INTO chat_followers
		(chat_id, person_id, role, remote, state, last_read_id, joined_at)
	VALUES
		(?, ?, ?, ?, ?, 0, ?)`

func (r *chats) Add(ctx context.Context, c *entities.Chat, first func(int64) (*entities.Message, error)) (int64, int64, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, 0, err
	}
	defer tx.Rollback()

	now := time.Now().UTC()
	result, err := tx.ExecContext(ctx, insertChat, c.Network, c.Direct, c.Name, c.SealedKey, c.KeyVersion, c.StartedBy, now)
	if err != nil {
		return 0, 0, err
	}
	id, err := result.LastInsertId()
	if err != nil {
		return 0, 0, err
	}
	for _, m := range c.Followers {
		role := m.Role
		if role == "" {
			role = constants.RoleFollower
		}
		if _, err := tx.ExecContext(ctx, insertFollower, id, m.PersonID, role, m.Remote, m.State, now); err != nil {
			return 0, 0, err
		}
	}

	m, err := first(id)
	if err != nil {
		return 0, 0, err
	}
	m.ChatID = id
	messageID, err := addMessage(ctx, tx, m)
	if err != nil {
		return 0, 0, err
	}
	return id, messageID, tx.Commit()
}

// selectDirect is the chats of two on a network between two people.
const selectDirect = `
	SELECT
		c.id
	FROM chats c
	JOIN chat_followers a ON a.chat_id = c.id AND a.person_id = ?
	JOIN chat_followers b ON b.chat_id = c.id AND b.person_id = ?
	WHERE c.network = ?
		AND c.direct = 1
	ORDER BY c.id DESC
	LIMIT 1`

func (r *chats) Direct(ctx context.Context, network string, a, b int64) (*entities.Chat, error) {
	var id int64
	err := r.db.QueryRowContext(ctx, selectDirect, a, b, network).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return r.Read(ctx, id)
}

// selectWithPeople is the chats of several on a network whose people,
// in them or asked, are exactly those given: as many, and all of them.
const selectWithPeople = `
	SELECT
		c.id
	FROM chats c
	JOIN chat_followers f ON f.chat_id = c.id
	WHERE c.network = ?
		AND c.direct = 0
		AND f.state IN (?, ?)
	GROUP BY c.id
	HAVING COUNT(*) = ?
		AND SUM(f.person_id IN (%s)) = ?
	ORDER BY c.id DESC
	LIMIT 1`

func (r *chats) WithPeople(ctx context.Context, network string, people []int64) (*entities.Chat, error) {
	people = unique(people)
	if len(people) < 2 {
		return nil, nil
	}
	args := []any{network, constants.StateAccepted, constants.StateRequest, len(people)}
	for _, id := range people {
		args = append(args, id)
	}
	args = append(args, len(people))
	var id int64
	query := strings.Replace(selectWithPeople, "%s", placeholders(len(people)), 1)
	err := r.db.QueryRowContext(ctx, query, args...).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return r.Read(ctx, id)
}

const selectByInvite = `
	SELECT
		c.id
	FROM chats c
	WHERE c.invite_code = ?`

func (r *chats) ByInvite(ctx context.Context, inviteCode string) (*entities.Chat, error) {
	var id int64
	err := r.db.QueryRowContext(ctx, selectByInvite, inviteCode).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return r.Read(ctx, id)
}

const chatColumns = `
	c.id,
	c.network,
	c.direct,
	c.name,
	c.avatar_filename,
	c.sealed_key,
	c.key_version,
	c.started_by,
	COALESCE(c.invite_code, ''),
	COALESCE(c.invite_by, 0),
	COALESCE(c.group_asked_by, 0),
	c.group_asked_at,
	c.group_keep,
	c.vanish_after,
	c.last_message_id,
	c.last_message_at,
	c.created_at`

const selectChat = `
	SELECT` + chatColumns + `
	FROM chats c
	WHERE c.id = ?`

func (r *chats) Read(ctx context.Context, id int64) (*entities.Chat, error) {
	c, err := scanChat(r.db.QueryRowContext(ctx, selectChat, id))
	if err != nil {
		return nil, err
	}
	if err := r.withFollowers(ctx, []*entities.Chat{c}); err != nil {
		return nil, err
	}
	return c, nil
}

// selectBrowse is a person's chats in a state, newest message
// first; those with no message yet, which there are not, last.
const selectBrowse = `
	SELECT` + chatColumns + `
	FROM chat_followers m
	JOIN chats c ON c.id = m.chat_id
	WHERE m.person_id = ?
		AND m.state = ?
	ORDER BY c.last_message_at DESC, c.id DESC
	LIMIT ? OFFSET ?`

func (r *chats) Browse(ctx context.Context, personID int64, state string, limit, offset uint64) ([]*entities.Chat, error) {
	rows, err := r.db.QueryContext(ctx, selectBrowse, personID, state, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := []*entities.Chat{}
	for rows.Next() {
		c, err := scanChat(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, c)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return list, r.withFollowers(ctx, list)
}

const countBrowse = `
	SELECT
		COUNT(*)
	FROM chat_followers m
	WHERE m.person_id = ?
		AND m.state = ?`

func (r *chats) Count(ctx context.Context, personID int64, state string) (uint64, error) {
	var n uint64
	err := r.db.QueryRowContext(ctx, countBrowse, personID, state).Scan(&n)
	return n, err
}

// selectUnread counts, of a person's chats, those accepted whose
// newest message is somebody else's and newer than what they read, and
// the requests waiting.
const selectUnread = `
	SELECT
		COALESCE(SUM(m.state = ? AND c.last_message_id > m.last_read_id AND last.author_id <> m.person_id
			AND (last.vanish_at IS NULL OR last.vanish_at > UTC_TIMESTAMP())), 0),
		COALESCE(SUM(m.state = ?), 0)
	FROM chat_followers m
	JOIN chats c ON c.id = m.chat_id
	LEFT JOIN messages last ON last.id = c.last_message_id
	WHERE m.person_id = ?
		AND m.state IN (?, ?)`

// selectAsking counts the people asking to join, by its invite link, a
// chat the person is an admin of.
const selectAsking = `
	SELECT
		COUNT(*)
	FROM chat_followers admin
	JOIN chat_followers asking ON asking.chat_id = admin.chat_id
	WHERE admin.person_id = ?
		AND admin.role = ?
		AND admin.state = ?
		AND asking.state = ?`

func (r *chats) Unread(ctx context.Context, personID int64) (uint64, uint64, uint64, error) {
	var chats, requests, asking uint64
	err := r.db.QueryRowContext(ctx, selectUnread,
		constants.StateAccepted, constants.StateRequest, personID,
		constants.StateAccepted, constants.StateRequest,
	).Scan(&chats, &requests)
	if err != nil {
		return 0, 0, 0, err
	}
	err = r.db.QueryRowContext(ctx, selectAsking,
		personID, constants.RoleAdmin, constants.StateAccepted, constants.StateAsking,
	).Scan(&asking)
	return chats, requests, asking, err
}

const updateState = `
	UPDATE chat_followers
	SET state = ?
	WHERE chat_id = ?
		AND person_id = ?`

func (r *chats) EditState(ctx context.Context, chatID, personID int64, state string) error {
	_, err := r.db.ExecContext(ctx, updateState, state, chatID, personID)
	return err
}

// upsertFollower puts somebody in a chat, as a follower, from now: they
// read what is written after, so what came before is read as far as it
// goes, and nothing of it is new to them. Again, if they were in it
// before, from now too.
const upsertFollower = `
	INSERT INTO chat_followers
		(chat_id, person_id, role, remote, state, last_read_id, joined_at)
	SELECT
		?, ?, ?, ?, ?, c.last_message_id, ?
	FROM chats c
	WHERE c.id = ?
	ON DUPLICATE KEY UPDATE
		role = VALUES(role),
		state = VALUES(state),
		last_read_id = GREATEST(chat_followers.last_read_id, VALUES(last_read_id)),
		joined_at = VALUES(joined_at)`

func (r *chats) Put(ctx context.Context, chatID, personID int64, state string, remote bool) error {
	_, err := r.db.ExecContext(ctx, upsertFollower, chatID, personID, constants.RoleFollower, remote, state, time.Now().UTC(), chatID)
	return err
}

const updateRole = `
	UPDATE chat_followers
	SET role = ?
	WHERE chat_id = ?
		AND person_id = ?`

func (r *chats) EditRole(ctx context.Context, chatID, personID int64, role string) error {
	_, err := r.db.ExecContext(ctx, updateRole, role, chatID, personID)
	return err
}

// countAdmins is how many admins a chat has still in it.
const countAdmins = `
	SELECT
		COUNT(*)
	FROM chat_followers
	WHERE chat_id = ?
		AND role = ?
		AND state = ?
	FOR UPDATE`

// selectLongest is the follower in a chat longest, there still.
const selectLongest = `
	SELECT
		person_id
	FROM chat_followers
	WHERE chat_id = ?
		AND state = ?
	ORDER BY joined_at, person_id
	LIMIT 1`

func (r *chats) KeepAnAdmin(ctx context.Context, chatID int64) (int64, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()

	var admins int
	if err := tx.QueryRowContext(ctx, countAdmins, chatID, constants.RoleAdmin, constants.StateAccepted).Scan(&admins); err != nil {
		return 0, err
	}
	if admins > 0 {
		return 0, nil
	}
	var personID int64
	err = tx.QueryRowContext(ctx, selectLongest, chatID, constants.StateAccepted).Scan(&personID)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	if _, err := tx.ExecContext(ctx, updateRole, constants.RoleAdmin, chatID, personID); err != nil {
		return 0, err
	}
	return personID, tx.Commit()
}

const updateName = `
	UPDATE chats
	SET name = ?
	WHERE id = ?`

func (r *chats) Rename(ctx context.Context, chatID int64, name string) error {
	_, err := r.db.ExecContext(ctx, updateName, name, chatID)
	return err
}

const updateAvatar = `
	UPDATE chats
	SET avatar_filename = ?
	WHERE id = ?`

func (r *chats) EditAvatar(ctx context.Context, chatID int64, filename string) error {
	_, err := r.db.ExecContext(ctx, updateAvatar, filename, chatID)
	return err
}

const updateGroupAsked = `
	UPDATE chats
	SET group_asked_by = NULLIF(?, 0),
		group_asked_at = IF(? = 0, NULL, UTC_TIMESTAMP()),
		group_keep = ?
	WHERE id = ?`

const updateKeptOutAll = `
	UPDATE chat_followers
	SET kept_out = 0
	WHERE chat_id = ?`

func (r *chats) AskGroup(ctx context.Context, chatID, by int64, keep bool) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, updateGroupAsked, by, by, keep && by != 0, chatID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, updateKeptOutAll, chatID); err != nil {
		return err
	}
	return tx.Commit()
}

const updateKeptOut = `
	UPDATE chat_followers
	SET kept_out = ?
	WHERE chat_id = ?
		AND person_id = ?`

func (r *chats) KeepOut(ctx context.Context, chatID, personID int64, out bool) error {
	_, err := r.db.ExecContext(ctx, updateKeptOut, out, chatID, personID)
	return err
}

const updateInvite = `
	UPDATE chats
	SET invite_code = NULLIF(?, ''),
		invite_by = NULLIF(?, 0)
	WHERE id = ?`

func (r *chats) EditInvite(ctx context.Context, chatID int64, inviteCode string, by int64) error {
	_, err := r.db.ExecContext(ctx, updateInvite, inviteCode, by, chatID)
	return err
}

const updateRead = `
	UPDATE chat_followers
	SET last_read_id = ?
	WHERE chat_id = ?
		AND person_id = ?
		AND last_read_id < ?`

func (r *chats) MarkRead(ctx context.Context, chatID, personID, messageID int64) error {
	_, err := r.db.ExecContext(ctx, updateRead, messageID, chatID, personID, messageID)
	return err
}

// selectUnreadChats is a person's accepted chats with a message newer
// than the one they read last.
const selectUnreadChats = `
	SELECT` + chatColumns + `
	FROM chat_followers m
	JOIN chats c ON c.id = m.chat_id
	WHERE m.person_id = ?
		AND m.state = ?
		AND c.last_message_id > m.last_read_id`

func (r *chats) UnreadChats(ctx context.Context, personID int64) ([]*entities.Chat, error) {
	rows, err := r.db.QueryContext(ctx, selectUnreadChats, personID, constants.StateAccepted)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []*entities.Chat
	for rows.Next() {
		c, err := scanChat(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, c)
	}
	return list, rows.Err()
}

// countPresent is how many of this server's people are still in a chat:
// in it, or asked. Those asking to join by its invite link do not keep it,
// nor do people on other servers, alone in it.
const countPresent = `
	SELECT
		COUNT(*)
	FROM chat_followers
	WHERE chat_id = ?
		AND remote = 0
		AND state IN (?, ?)
	FOR UPDATE`

const deleteMessages = `
	DELETE FROM messages
	WHERE chat_id = ?`

const deleteFollowers = `
	DELETE FROM chat_followers
	WHERE chat_id = ?`

const deleteChat = `
	DELETE FROM chats
	WHERE id = ?`

func (r *chats) DeleteIfEmpty(ctx context.Context, chatID int64) (bool, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()

	var present int
	if err := tx.QueryRowContext(ctx, countPresent, chatID, constants.StateAccepted, constants.StateRequest).Scan(&present); err != nil {
		return false, err
	}
	if present > 0 {
		return false, nil
	}
	for _, query := range []string{deleteRemovalsOfChat, deleteReactionsOfChat, deleteMessages, deleteFollowers, deleteChat} {
		if _, err := tx.ExecContext(ctx, query, chatID); err != nil {
			return false, err
		}
	}
	return true, tx.Commit()
}

func (r *chats) Delete(ctx context.Context, chatID int64) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, query := range []string{deleteRemovalsOfChat, deleteReactionsOfChat, deleteMessages, deleteFollowers, deleteChat} {
		if _, err := tx.ExecContext(ctx, query, chatID); err != nil {
			return err
		}
	}
	return tx.Commit()
}

const insertMessage = `
	INSERT INTO messages
		(chat_id, author_id, seal, body, created_at, vanish_at)
	VALUES
		(?, ?, ?, ?, ?, ?)`

// selectVanishAfter is a chat's timer, read as a message is added to it.
const selectVanishAfter = `
	SELECT
		vanish_after
	FROM chats
	WHERE id = ?`

const updateLastMessage = `
	UPDATE chats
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
	// Its time to vanish, from the chat's timer now: one set or changed
	// later changes nothing sent before. A notice lasts.
	var vanishAt any
	if !m.Lasting {
		var after int64
		err := db.QueryRowContext(ctx, selectVanishAfter, m.ChatID).Scan(&after)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return 0, err
		}
		if after > 0 {
			m.VanishAt = m.CreatedAt.UTC().Add(time.Duration(after) * time.Second)
			vanishAt = m.VanishAt
		}
	}
	result, err := db.ExecContext(ctx, insertMessage, m.ChatID, m.AuthorID, m.Seal, m.Body, m.CreatedAt, vanishAt)
	if err != nil {
		return 0, err
	}
	id, err := result.LastInsertId()
	if err != nil {
		return 0, err
	}
	m.ID = id
	_, err = db.ExecContext(ctx, updateLastMessage, id, m.CreatedAt, m.ChatID)
	return id, err
}

func (r *chats) AddMessage(ctx context.Context, m *entities.Message) (int64, error) {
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

const updateBody = `
	UPDATE messages
	SET body = ?
	WHERE id = ?`

func (r *chats) EditBody(ctx context.Context, messageID int64, body []byte) error {
	_, err := r.db.ExecContext(ctx, updateBody, body, messageID)
	return err
}

const messageColumns = `
	id,
	chat_id,
	author_id,
	seal,
	body,
	created_at,
	vanish_at`

// shown leaves out the messages past their time (roadmap row 132 of
// anahita-web): shown to nobody from then, whether or not the sweep has
// deleted them yet.
const shown = `
		AND (vanish_at IS NULL OR vanish_at > UTC_TIMESTAMP())`

// from is since as the database compares it: the zero time, a chat's
// beginning, as the first moment it can hold.
func from(since time.Time) time.Time {
	if since.IsZero() {
		return time.Unix(0, 0).UTC()
	}
	return since.UTC()
}

const selectMessages = `
	SELECT` + messageColumns + `
	FROM messages
	WHERE chat_id = ?
		AND (? = 0 OR id < ?)
		AND created_at >= ?` + shown + `
		AND NOT EXISTS (
			SELECT 1
			FROM message_removals r
			WHERE r.person_id = ?
				AND r.message_id = messages.id
		)
	ORDER BY id DESC
	LIMIT ?`

func (r *chats) Messages(ctx context.Context, chatID, beforeID int64, since time.Time, limit uint64) ([]*entities.Message, error) {
	return r.MessagesFor(ctx, 0, chatID, beforeID, since, limit)
}

func (r *chats) MessagesFor(ctx context.Context, personID, chatID, beforeID int64, since time.Time, limit uint64) ([]*entities.Message, error) {
	rows, err := r.db.QueryContext(ctx, selectMessages, chatID, beforeID, beforeID, from(since), personID, limit)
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
	WHERE id = ?` + shown

func (r *chats) Message(ctx context.Context, id int64) (*entities.Message, error) {
	return scanMessage(r.db.QueryRowContext(ctx, selectMessage, id))
}

const deleteMessage = `
	DELETE FROM messages
	WHERE id = ?`

const insertRemoval = `
	INSERT IGNORE INTO message_removals
		(person_id, message_id, chat_id, created_at)
	VALUES
		(?, ?, ?, ?)`

func (r *chats) AddRemoval(ctx context.Context, personID int64, m *entities.Message) error {
	_, err := r.db.ExecContext(ctx, insertRemoval, personID, m.ID, m.ChatID, time.Now().UTC())
	return err
}

// Removals go with the message, the chat or the person.
const deleteRemovalsOfMessage = `
	DELETE FROM message_removals
	WHERE message_id = ?`

const deleteRemovalsOfChat = `
	DELETE FROM message_removals
	WHERE chat_id = ?`

const deleteRemovalsGone = `
	DELETE r
	FROM message_removals r
	LEFT JOIN messages m ON m.id = r.message_id
	WHERE r.chat_id = ?
		AND m.id IS NULL`

const deleteRemovalsBy = `
	DELETE FROM message_removals
	WHERE person_id = ?`

const upsertReaction = `
	INSERT INTO message_reactions
		(message_id, person_id, chat_id, body, created_at)
	VALUES
		(?, ?, ?, ?, ?)
	ON DUPLICATE KEY UPDATE
		body = VALUES(body),
		created_at = VALUES(created_at)`

func (r *chats) AddReaction(ctx context.Context, reaction *entities.Reaction) error {
	_, err := r.db.ExecContext(ctx, upsertReaction,
		reaction.MessageID, reaction.PersonID, reaction.ChatID, reaction.Body, time.Now().UTC())
	return err
}

const deleteReaction = `
	DELETE FROM message_reactions
	WHERE message_id = ?
		AND person_id = ?`

func (r *chats) DeleteReaction(ctx context.Context, messageID, personID int64) error {
	_, err := r.db.ExecContext(ctx, deleteReaction, messageID, personID)
	return err
}

const selectReaction = `
	SELECT
		message_id,
		person_id,
		chat_id,
		body,
		created_at
	FROM message_reactions
	WHERE message_id = ?
		AND person_id = ?`

func (r *chats) Reaction(ctx context.Context, messageID, personID int64) (*entities.Reaction, error) {
	reaction := &entities.Reaction{}
	err := r.db.QueryRowContext(ctx, selectReaction, messageID, personID).Scan(&reaction.MessageID,
		&reaction.PersonID, &reaction.ChatID, &reaction.Body, &reaction.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return reaction, nil
}

const selectReactions = `
	SELECT
		message_id,
		person_id,
		chat_id,
		body,
		created_at
	FROM message_reactions
	WHERE chat_id = ?
		AND message_id IN (%s)
	ORDER BY created_at, person_id`

func (r *chats) BrowseReactions(ctx context.Context, chatID int64, messageIDs []int64) ([]*entities.Reaction, error) {
	list := []*entities.Reaction{}
	if len(messageIDs) == 0 {
		return list, nil
	}
	query, args := in(selectReactions, chatID, messageIDs)
	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		reaction := &entities.Reaction{}
		if err := rows.Scan(&reaction.MessageID, &reaction.PersonID, &reaction.ChatID,
			&reaction.Body, &reaction.CreatedAt); err != nil {
			return nil, err
		}
		list = append(list, reaction)
	}
	return list, rows.Err()
}

const selectMessagesIn = `
	SELECT` + messageColumns + `
	FROM messages
	WHERE NOT EXISTS (
			SELECT 1
			FROM message_removals r
			WHERE r.person_id = ?
				AND r.message_id = messages.id
		)
		AND chat_id = ?` + shown + `
		AND id IN (%s)`

func (r *chats) MessagesIn(ctx context.Context, personID, chatID int64, ids []int64) ([]*entities.Message, error) {
	list := []*entities.Message{}
	if len(ids) == 0 {
		return list, nil
	}
	query, args := in(selectMessagesIn, chatID, ids)
	args = append([]any{personID}, args...)
	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		m, err := scanMessage(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, m)
	}
	return list, rows.Err()
}

// in fills a query's IN (%s) with a placeholder for each id, after the
// chat's.
func in(query string, chatID int64, ids []int64) (string, []any) {
	marks := strings.TrimSuffix(strings.Repeat("?, ", len(ids)), ", ")
	args := []any{chatID}
	for _, id := range ids {
		args = append(args, id)
	}
	return fmt.Sprintf(query, marks), args
}

// Reactions go with the message, the chat or the person.
const deleteReactionsOfMessage = `
	DELETE FROM message_reactions
	WHERE message_id = ?`

const deleteReactionsOfChat = `
	DELETE FROM message_reactions
	WHERE chat_id = ?`

const deleteReactionsGone = `
	DELETE r
	FROM message_reactions r
	LEFT JOIN messages m ON m.id = r.message_id
	WHERE r.chat_id = ?
		AND m.id IS NULL`

const deleteReactionsBy = `
	DELETE FROM message_reactions
	WHERE person_id = ?`

// selectNewest is a chat's newest message, after one is deleted.
const selectNewest = `
	SELECT
		id,
		created_at
	FROM messages
	WHERE chat_id = ?
	ORDER BY id DESC
	LIMIT 1`

const updateLastMessageNone = `
	UPDATE chats
	SET last_message_id = 0,
		last_message_at = NULL
	WHERE id = ?`

func (r *chats) DeleteMessage(ctx context.Context, m *entities.Message) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if _, err := tx.ExecContext(ctx, deleteRemovalsOfMessage, m.ID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, deleteReactionsOfMessage, m.ID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, deleteMessage, m.ID); err != nil {
		return err
	}
	if err := newest(ctx, tx, m.ChatID); err != nil {
		return err
	}
	return tx.Commit()
}

// newest makes a chat's newest message the one it says, after
// messages were deleted.
func newest(ctx context.Context, tx *sql.Tx, chatID int64) error {
	var newestID int64
	var newestAt time.Time
	err := tx.QueryRowContext(ctx, selectNewest, chatID).Scan(&newestID, &newestAt)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		_, err = tx.ExecContext(ctx, updateLastMessageNone, chatID)
	case err == nil:
		_, err = tx.ExecContext(ctx, updateLastMessage, newestID, newestAt, chatID)
	}
	return err
}

const selectMessagesAfter = `
	SELECT` + messageColumns + `
	FROM messages
	WHERE chat_id = ?
		AND id > ?
		AND created_at >= ?` + shown + `
		AND NOT EXISTS (
			SELECT 1
			FROM message_removals r
			WHERE r.person_id = ?
				AND r.message_id = messages.id
		)
	ORDER BY id
	LIMIT ?`

func (r *chats) MessagesAfter(ctx context.Context, chatID, afterID int64, since time.Time, limit uint64) ([]*entities.Message, error) {
	return r.MessagesAfterFor(ctx, 0, chatID, afterID, since, limit)
}

func (r *chats) MessagesAfterFor(ctx context.Context, personID, chatID, afterID int64, since time.Time, limit uint64) ([]*entities.Message, error) {
	rows, err := r.db.QueryContext(ctx, selectMessagesAfter, chatID, afterID, from(since), personID, limit)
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

// selectChatsOf is every chat somebody is in, whatever
// their state.
const selectChatsOf = `
	SELECT
		chat_id
	FROM chat_followers
	WHERE person_id = ?`

// deleteMessagesBy deletes a few thousand of somebody's messages at a
// time, so that no lock is held long.
const deleteMessagesBy = `
	DELETE FROM messages
	WHERE author_id = ?
	LIMIT 5000`

const deleteFollowerships = `
	DELETE FROM chat_followers
	WHERE person_id = ?`

func (r *chats) Purge(ctx context.Context, personID int64) ([]int64, error) {
	rows, err := r.db.QueryContext(ctx, selectChatsOf, personID)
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
	if _, err := r.db.ExecContext(ctx, deleteRemovalsBy, personID); err != nil {
		return nil, err
	}
	if _, err := r.db.ExecContext(ctx, deleteReactionsBy, personID); err != nil {
		return nil, err
	}
	// Others' removals of, and reactions to, the messages just deleted go
	// with them.
	for _, id := range ids {
		if _, err := r.db.ExecContext(ctx, deleteRemovalsGone, id); err != nil {
			return nil, err
		}
		if _, err := r.db.ExecContext(ctx, deleteReactionsGone, id); err != nil {
			return nil, err
		}
	}
	if _, err := r.db.ExecContext(ctx, deleteFollowerships, personID); err != nil {
		return nil, err
	}

	// What each chat shows as its newest, now theirs are gone.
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

const selectFollowers = `
	SELECT
		chat_id,
		person_id,
		role,
		remote,
		state,
		kept_out,
		last_read_id,
		joined_at
	FROM chat_followers
	WHERE chat_id IN (%s)
	ORDER BY joined_at, person_id`

// withFollowers reads everybody in each of the chats.
func (r *chats) withFollowers(ctx context.Context, list []*entities.Chat) error {
	if len(list) == 0 {
		return nil
	}
	byID := map[int64]*entities.Chat{}
	args := make([]any, 0, len(list))
	for _, c := range list {
		byID[c.ID] = c
		args = append(args, c.ID)
	}
	rows, err := r.db.QueryContext(ctx, strings.Replace(selectFollowers, "%s", placeholders(len(list)), 1), args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		m := &entities.Follower{}
		if err := rows.Scan(&m.ChatID, &m.PersonID, &m.Role, &m.Remote, &m.State, &m.KeptOut, &m.LastReadID, &m.JoinedAt); err != nil {
			return err
		}
		if c := byID[m.ChatID]; c != nil {
			c.Followers = append(c.Followers, m)
		}
	}
	return rows.Err()
}

type scanner interface {
	Scan(dest ...any) error
}

func scanChat(row scanner) (*entities.Chat, error) {
	c := &entities.Chat{}
	var lastAt, askedAt sql.NullTime
	err := row.Scan(&c.ID, &c.Network, &c.Direct, &c.Name, &c.AvatarFilename, &c.SealedKey, &c.KeyVersion, &c.StartedBy,
		&c.InviteCode, &c.InviteBy, &c.GroupAskedBy, &askedAt, &c.GroupKeep, &c.VanishAfter,
		&c.LastMessageID, &lastAt, &c.CreatedAt)
	if err != nil {
		return nil, err
	}
	c.LastMessageAt = lastAt.Time
	c.GroupAskedAt = askedAt.Time
	return c, nil
}

func scanMessage(row scanner) (*entities.Message, error) {
	m := &entities.Message{}
	var vanishAt sql.NullTime
	err := row.Scan(&m.ID, &m.ChatID, &m.AuthorID, &m.Seal, &m.Body, &m.CreatedAt, &vanishAt)
	if err != nil {
		return nil, err
	}
	m.VanishAt = vanishAt.Time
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

const updateVanish = `
	UPDATE chats
	SET vanish_after = ?
	WHERE id = ?`

// EditVanish sets a chat's timer, in seconds; 0 turns it off. The
// messages sent before keep the time they had.
func (r *chats) EditVanish(ctx context.Context, chatID, seconds int64) error {
	_, err := r.db.ExecContext(ctx, updateVanish, seconds, chatID)
	return err
}

// selectVanished are the messages past their time, the first to go first.
const selectVanished = `
	SELECT` + messageColumns + `
	FROM messages
	WHERE vanish_at <= ?
	ORDER BY vanish_at, id
	LIMIT ?`

// Vanished are up to limit of the messages whose time has come by then.
func (r *chats) Vanished(ctx context.Context, before time.Time, limit uint64) ([]*entities.Message, error) {
	rows, err := r.db.QueryContext(ctx, selectVanished, before.UTC(), limit)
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
