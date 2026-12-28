package handlers

import (
	"context"
	"database/sql"
	"errors"
	"log"
	"net/http"
	"strings"
	"unicode"
	"unicode/utf8"

	an_entities "anahita-libs/data/entities"
	"anahita-libs/event"
	an_handlers "anahita-libs/handlers"
	"message/data/entities"
	"message/seal"

	"github.com/labstack/echo/v4"
)

// QuoteLength is the most of a message answered that comes with the
// answer: an app cuts it shorter, to a line or two.
const QuoteLength = 200

// replyOf is the message a body answers, by its id alone: decorate fills it
// in as the viewer may read it.
func replyOf(body entities.Body) *QuoteResponse {
	if body.ReplyTo == 0 {
		return nil
	}
	return &QuoteResponse{ID: body.ReplyTo}
}

// IsEmoji says whether what was sent is one emoji, as a keyboard or a
// picker gives it: pictographs and symbols, with the marks that join them
// (a zero-width joiner, a variation selector, skin tones, the tags of a
// flag's region), and a keycap's digit before its mark. No letters, no
// words, no spaces, and no more than one picture's worth.
func IsEmoji(s string) bool {
	if s == "" || len(s) > 32 || !utf8.ValidString(s) {
		return false
	}
	keycap := strings.ContainsRune(s, '\u20E3')
	pictures := 0
	for _, r := range s {
		switch {
		case unicode.Is(unicode.So, r):
			pictures++
		case unicode.Is(unicode.Sk, r), unicode.Is(unicode.Mn, r), unicode.Is(unicode.Me, r):
		case r == '\u200D', r >= 0xE0020 && r <= 0xE007F:
		case keycap && (r == '#' || r == '*' || (r >= '0' && r <= '9')):
			pictures++
		default:
			return false
		}
	}
	// A family or a flag is several joined: a few at most.
	return pictures >= 1 && pictures <= 8
}

// reactable is a message of the chat the viewer reads: written since they
// joined, and not by somebody they block. 404 otherwise.
func (env *Env) reactable(ctx context.Context, chat *entities.Chat, id int64, viewer *an_entities.Viewer) (*entities.Message, int) {
	m, err := env.Chats.Message(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, http.StatusNotFound
	}
	if err != nil {
		log.Println(err)
		return nil, http.StatusInternalServerError
	}
	if m.ChatID != chat.ID || m.CreatedAt.Before(since(chat, viewer)) || env.hidden(chat, viewer)[m.AuthorID] {
		return nil, http.StatusNotFound
	}
	return m, 0
}

// ReactionHandler answers the routes of reactions to messages.
type ReactionHandler struct {
	*Env
}

// Add puts the viewer's one reaction on a message, in place of the one
// they had. Nobody here is told; the others see it in the chat. In a chat
// with people elsewhere it goes to them too: to the fediverse by
// activitypub-service, which hears of it on the bus, and to Bluesky beside
// the answer, the one it replaces taken back there.
func (h *ReactionHandler) Add(c echo.Context) error {
	viewer := getViewer(c)
	req := &ReactionAddRequest{}
	if !an_handlers.Bound(c, req) {
		return c.NoContent(http.StatusBadRequest)
	}
	if !IsEmoji(req.Emoji) {
		return refuse(c, http.StatusUnprocessableEntity, RefusedEmoji)
	}
	ctx := c.Request().Context()
	chat, _, status := h.ours(ctx, req.ID, viewer)
	if status != 0 {
		return c.NoContent(status)
	}
	m, status := h.reactable(ctx, chat, req.MessageID, viewer)
	if status != 0 {
		return c.NoContent(status)
	}
	previous, err := h.react(ctx, chat, m.ID, viewer.ID, req.Emoji)
	if err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}
	if previous != req.Emoji {
		h.reacted(chat, m.ID, viewer.ID, req.Emoji, previous)
	}
	return c.NoContent(http.StatusNoContent)
}

// Delete takes the viewer's reaction off a message, and off the message
// on other servers and on Bluesky.
func (h *ReactionHandler) Delete(c echo.Context) error {
	viewer := getViewer(c)
	req := &MessageRequest{}
	if !an_handlers.Bound(c, req) {
		return c.NoContent(http.StatusBadRequest)
	}
	ctx := c.Request().Context()
	chat, _, status := h.ours(ctx, req.ID, viewer)
	if status != 0 {
		return c.NoContent(status)
	}
	if _, status := h.reactable(ctx, chat, req.MessageID, viewer); status != 0 {
		return c.NoContent(status)
	}
	previous, err := h.unreact(ctx, chat, req.MessageID, viewer.ID, "")
	if err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}
	if previous != "" {
		h.reacted(chat, req.MessageID, viewer.ID, "", previous)
	}
	return c.NoContent(http.StatusNoContent)
}

// reactionOf is somebody's reaction to a message, opened: "" when they
// have none.
func (env *Env) reactionOf(ctx context.Context, chat *entities.Chat, messageID, personID int64) (string, error) {
	kept, err := env.Chats.Reaction(ctx, messageID, personID)
	if err != nil || kept == nil {
		return "", err
	}
	key, err := env.Keys.Key(chat)
	if err != nil {
		return "", err
	}
	return seal.OpenReaction(key, kept)
}

// react keeps somebody's reaction to a message, sealed, in place of the
// one they had, which it answers.
func (env *Env) react(ctx context.Context, chat *entities.Chat, messageID, personID int64, emoji string) (string, error) {
	previous, err := env.reactionOf(ctx, chat, messageID, personID)
	if err != nil {
		log.Println(err)
		previous = ""
	}
	if previous == emoji {
		return previous, nil
	}
	key, err := env.Keys.Key(chat)
	if err != nil {
		return "", err
	}
	sealed, err := seal.SealReaction(key, chat.ID, messageID, personID, emoji)
	if err != nil {
		return "", err
	}
	r := &entities.Reaction{MessageID: messageID, PersonID: personID, ChatID: chat.ID, Body: sealed}
	return previous, env.Chats.AddReaction(ctx, r)
}

// unreact takes somebody's reaction off a message, and answers what it
// was: "" when they had none. With only, it is taken off only while it is
// still that one.
func (env *Env) unreact(ctx context.Context, chat *entities.Chat, messageID, personID int64, only string) (string, error) {
	previous, err := env.reactionOf(ctx, chat, messageID, personID)
	if err != nil {
		return "", err
	}
	if previous == "" || (only != "" && previous != only) {
		return "", nil
	}
	return previous, env.Chats.DeleteReaction(ctx, messageID, personID)
}

// reacted says a reaction changed where the chat's others elsewhere are:
// to Bluesky, as the person's own account, beside the answer; else on the
// bus, for activitypub-service, in a chat with people on other servers.
func (env *Env) reacted(chat *entities.Chat, messageID, personID int64, emoji, previous string) {
	if onBluesky(chat) {
		env.tellBlueskyReaction(chat, personID, messageID, emoji, previous)
		return
	}
	env.sent(event.EventChatReacted, chat, messageID, personID)
}

// decorate fills in what the messages answer, as the viewer may still read
// them, and the reactions to them, but those of anybody they block.
func (env *Env) decorate(ctx context.Context, chat *entities.Chat, viewer *an_entities.Viewer, data []*MessageResponse) {
	if len(data) == 0 {
		return
	}
	env.withPhotos(ctx, chat, data)
	env.withVoiceNotes(ctx, chat, data)
	key, err := env.Keys.Key(chat)
	if err != nil {
		log.Println(err)
		return
	}
	hidden := env.hidden(chat, viewer)
	from := since(chat, viewer)

	byID := map[int64]*MessageResponse{}
	ids := []int64{}
	for _, r := range data {
		byID[r.ID] = r
		ids = append(ids, r.ID)
	}

	reactions, err := env.Chats.BrowseReactions(ctx, chat.ID, ids)
	if err != nil {
		log.Println(err)
	}
	for _, reaction := range reactions {
		if hidden[reaction.PersonID] {
			continue
		}
		emoji, err := seal.OpenReaction(key, reaction)
		if err != nil {
			log.Println(err)
			continue
		}
		r := byID[reaction.MessageID]
		r.Reactions = append(r.Reactions, ReactionResponse{PersonID: reaction.PersonID, Emoji: emoji})
	}

	// Those answered: read again, for one may be older than the page, or
	// gone since.
	wanted := []int64{}
	for _, r := range data {
		if r.ReplyTo != nil {
			wanted = append(wanted, r.ReplyTo.ID)
		}
	}
	if len(wanted) == 0 {
		return
	}
	quoted, err := env.Chats.MessagesIn(ctx, viewer.ID, chat.ID, wanted)
	if err != nil {
		log.Println(err)
	}
	found := map[int64]*QuoteResponse{}
	for _, m := range quoted {
		if hidden[m.AuthorID] || m.CreatedAt.Before(from) {
			continue
		}
		body, err := seal.Open(key, m)
		if err != nil {
			log.Println(err)
			continue
		}
		text := body.Text
		if utf8.RuneCountInString(text) > QuoteLength {
			text = string([]rune(text)[:QuoteLength])
		}
		found[m.ID] = &QuoteResponse{ID: m.ID, AuthorID: m.AuthorID, Text: text, Post: body.Post != nil, Photos: len(body.Photos), VoiceNote: body.VoiceNote > 0}
	}
	for _, r := range data {
		if r.ReplyTo == nil {
			continue
		}
		if q, ok := found[r.ReplyTo.ID]; ok {
			r.ReplyTo = q
		} else {
			r.ReplyTo = &QuoteResponse{ID: r.ReplyTo.ID, Gone: true}
		}
	}
}
