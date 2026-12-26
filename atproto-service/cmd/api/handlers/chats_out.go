package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"anahita-libs/data/entities"
	"anahita-libs/permissions"
	"anahita-libs/servicecalls"
	"atproto/bsky"
	"atproto/data/repositories"
)

// Chats on Bluesky, written in here (anahita-web roadmap row 123, phase 5).
//
// A message written here in a chat on Bluesky is sent there at once, as
// its author's own account, when message-service has kept it: if Bluesky
// does not take it, message-service takes it back, and its author is told
// why. What else a person does in such a chat that Bluesky keeps for them
// too, accept it, leave it, read it, remove a message from their own view,
// is said to Bluesky beside it; nothing here waits for that.
//
// A message sent is claimed (Claim) as the message here it is before the
// account's log is read again, which would otherwise bring it back as a
// second one: claimsHeld keeps the two apart.

// ChatWriter writes in an account's chats on Bluesky (bsky/chat.go).
type ChatWriter interface {
	SendChat(ctx context.Context, pds, accessJWT, convoID, text, replyTo string) (*bsky.ChatMessage, error)
	DeleteChatForSelf(ctx context.Context, pds, accessJWT, convoID, messageID string) error
	AcceptConvo(ctx context.Context, pds, accessJWT, convoID string) error
	LeaveConvo(ctx context.Context, pds, accessJWT, convoID string) error
	ReadConvo(ctx context.Context, pds, accessJWT, convoID, messageID string) error
	AddReaction(ctx context.Context, pds, accessJWT, convoID, messageID, emoji string) error
	RemoveReaction(ctx context.Context, pds, accessJWT, convoID, messageID, emoji string) error
	ConvoAvailable(ctx context.Context, pds, accessJWT, did string) (bool, *bsky.Convo, error)
	ConvoFor(ctx context.Context, pds, accessJWT, did string) (*bsky.Convo, error)
}

// BlueskyChat reads and writes in an account's chats on Bluesky.
type BlueskyChat interface {
	ChatReader
	ChatWriter
}

// claimsHeld is held while a message is sent and claimed, and while one
// read from a log is claimed: a message this service sent is never brought
// back from Bluesky as somebody else's. This service runs as one copy;
// two, for the moments of an upgrade, could at worst bring one twice.
var claimsHeld sync.Mutex

// chatsSendTime is how long a message has to reach Bluesky.
const chatsSendTime = 20 * time.Second

// Why Bluesky refuses a message: each is the author's to know, and nothing
// that trying again would change.
var chatRefusals = []string{
	bsky.ChatBlockedActor, bsky.ChatBlockedSubject,
	bsky.ChatMessagesDisabled, bsky.ChatNotFollowedBySender,
	bsky.ChatRecipientNotFound, bsky.ChatAccountSuspended,
	"ConvoLocked", "InvalidConvo",
}

func chatRefused(err error) bool {
	for _, name := range chatRefusals {
		if bsky.RefusedAs(err, name) {
			return true
		}
	}
	return false
}

// chatAccount is the account a person here writes in their chats on
// Bluesky with: nil when they have none that allows direct messages.
func (h *Handlers) chatAccount(personID int64) (*repositories.Account, error) {
	account, err := h.Accounts.Read(personID)
	if err != nil || account == nil || account.BrokenAt != nil || !account.Messages {
		return nil, err
	}
	return account, nil
}

// internalSend sends a message written here to its chat on Bluesky, as
// its author's account, and answers whether it went, or why not.
func (h *Handlers) internalSend(w http.ResponseWriter, r *http.Request) {
	var message servicecalls.BlueskySend
	if err := json.NewDecoder(r.Body).Decode(&message); err != nil || message.MessageID <= 0 || message.AuthorID <= 0 {
		servicecalls.Answer(w, http.StatusBadRequest, 0, "malformed")
		return
	}
	if !h.readsChats() {
		servicecalls.AnswerJSON(w, servicecalls.BlueskySent{Refused: servicecalls.BlueskyNoAccount})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), chatsSendTime)
	defer cancel()

	refused, err := h.sendChat(ctx, message)
	if err != nil {
		log.Printf("sending message %d to Bluesky: %v", message.MessageID, err)
		servicecalls.Answer(w, http.StatusBadGateway, 0, "not_sent")
		return
	}
	servicecalls.AnswerJSON(w, servicecalls.BlueskySent{Refused: refused})
}

// sendChat sends one message, and says why it was not taken, if it was
// not: "" and an error for anything that went wrong on the way.
func (h *Handlers) sendChat(ctx context.Context, message servicecalls.BlueskySend) (string, error) {
	convoID, err := h.Chats.ConvoOf(message.ChatID)
	if err != nil {
		return "", err
	}
	// A chat begun here, with its first message: kept as the chat on
	// Bluesky once the message is there.
	begun := convoID == "" && message.ConvoID != ""
	if begun {
		convoID = message.ConvoID
	}
	if convoID == "" {
		return servicecalls.BlueskyRefused, nil
	}
	account, err := h.chatAccount(message.AuthorID)
	if err != nil {
		return "", err
	}
	if account == nil {
		return servicecalls.BlueskyNoAccount, nil
	}

	text := strings.TrimSpace(message.Text)
	if link := h.sharedLink(message.PostID); link != "" {
		text = strings.TrimSpace(text + "\n\n" + link)
	}
	if text == "" {
		return servicecalls.BlueskyRefused, nil
	}
	// Letters, which are never fewer than what Bluesky counts.
	if utf8.RuneCountInString(text) > bsky.ChatMaxGraphemes {
		return servicecalls.BlueskyTooLong, nil
	}
	replyTo, err := h.Chats.BlueskyIDOf(message.ReplyTo)
	if err != nil {
		return "", err
	}

	claimsHeld.Lock()
	defer claimsHeld.Unlock()
	var sent *bsky.ChatMessage
	err = h.asAccount(ctx, account, func(token string) (err error) {
		sent, err = h.Chat.SendChat(ctx, account.PDS, token, convoID, text, replyTo)
		return err
	})
	switch {
	case errors.Is(err, bsky.ErrNoMessages):
		return servicecalls.BlueskyNoAccount, nil
	case chatRefused(err):
		log.Printf("Bluesky did not take message %d from %s: %v", message.MessageID, account.Handle, err)
		return servicecalls.BlueskyRefused, nil
	case err != nil:
		return "", err
	case sent == nil || sent.ID == "":
		return "", errors.New("Bluesky said nothing of the message it took")
	}
	if _, err := h.Chats.Claim(convoID, sent.ID); err != nil {
		return "", err
	}
	if err := h.Chats.EditClaim(convoID, sent.ID, message.MessageID); err != nil {
		return "", err
	}
	if begun {
		// In place of a chat here that is gone: everybody here left it.
		if err := h.Chats.DeleteChat(convoID); err != nil {
			return "", err
		}
		return "", h.Chats.AddChat(message.ChatID, convoID)
	}
	return "", nil
}

// sharedLink is where a post shared in a message is read, when anybody may
// read it: its page on Bluesky for a post from there. "" otherwise, and
// then only the words go.
func (h *Handlers) sharedLink(postID int64) string {
	if postID <= 0 || h.Nodes == nil || !permissions.CanReadByID(h.Nodes, postID, entities.NewViewer()) {
		return ""
	}
	post, err := h.Nodes.Read(postID)
	if err != nil || post == nil || post.ID == 0 {
		return ""
	}
	if post.IsRemote() {
		if did, rkey, ok := bsky.ParsePostURI(post.URI); ok {
			return bsky.PostPage(did, rkey)
		}
		return post.URI
	}
	return h.Site.Web(webPathOf(post))
}

// internalChatAction says to Bluesky what a person here did in a chat on
// Bluesky. Nothing for somebody whose account does not allow messages, or
// a chat or message Bluesky does not know.
func (h *Handlers) internalChatAction(w http.ResponseWriter, r *http.Request) {
	var action servicecalls.BlueskyChatAction
	if err := json.NewDecoder(r.Body).Decode(&action); err != nil || action.ChatID <= 0 || action.PersonID <= 0 {
		servicecalls.Answer(w, http.StatusBadRequest, 0, "malformed")
		return
	}
	if !h.readsChats() {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), chatsSendTime)
	defer cancel()
	if err := h.chatAction(ctx, action); err != nil {
		log.Printf("telling Bluesky that %d did %q in chat %d: %v", action.PersonID, action.Action, action.ChatID, err)
		servicecalls.Answer(w, http.StatusBadGateway, 0, "not_sent")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handlers) chatAction(ctx context.Context, action servicecalls.BlueskyChatAction) error {
	convoID, err := h.Chats.ConvoOf(action.ChatID)
	if err != nil || convoID == "" {
		return err
	}
	account, err := h.chatAccount(action.PersonID)
	if err != nil || account == nil {
		return err
	}
	var bskyID string
	if action.Action != servicecalls.BlueskyAccept && action.Action != servicecalls.BlueskyLeave {
		if bskyID, err = h.Chats.BlueskyIDOf(action.MessageID); err != nil {
			return err
		}
		// A message Bluesky does not have is not removed there, nor
		// reacted to; read, the chat is read to its end.
		if bskyID == "" && action.Action != servicecalls.BlueskyRead {
			return nil
		}
	}
	err = h.asAccount(ctx, account, func(token string) error {
		switch action.Action {
		case servicecalls.BlueskyAccept:
			return h.Chat.AcceptConvo(ctx, account.PDS, token, convoID)
		case servicecalls.BlueskyLeave:
			return h.Chat.LeaveConvo(ctx, account.PDS, token, convoID)
		case servicecalls.BlueskyRead:
			return h.Chat.ReadConvo(ctx, account.PDS, token, convoID, bskyID)
		case servicecalls.BlueskyRemove:
			return h.Chat.DeleteChatForSelf(ctx, account.PDS, token, convoID, bskyID)
		case servicecalls.BlueskyReact:
			// The one it replaces first: Bluesky would keep both.
			if action.Previous != "" {
				if err := h.Chat.RemoveReaction(ctx, account.PDS, token, convoID, bskyID, action.Previous); err != nil {
					return err
				}
			}
			if action.Emoji != "" {
				return h.Chat.AddReaction(ctx, account.PDS, token, convoID, bskyID, action.Emoji)
			}
		}
		return nil
	})
	// What Bluesky refuses (a chat it does not know, the owner of a group
	// who may not leave it, a message that may not be removed) is not
	// asked again.
	var refused *bsky.Refused
	if errors.Is(err, bsky.ErrNoMessages) || (errors.As(err, &refused) && refused.Status < 500) {
		log.Printf("Bluesky did not take %q in %s from %s: %v", action.Action, convoID, account.Handle, err)
		return nil
	}
	return err
}

// internalConvo answers whether a person here may write to somebody on
// Bluesky, as their account, by Bluesky's rules: the other's choice of who
// may message them, and blocks; and, when asked to begin, the chat of two
// between them there, begun if there is none, with the chat here it is
// kept as.
func (h *Handlers) internalConvo(w http.ResponseWriter, r *http.Request) {
	var asked servicecalls.BlueskyConvoAsked
	if err := json.NewDecoder(r.Body).Decode(&asked); err != nil || asked.PersonID <= 0 || asked.WithID <= 0 {
		servicecalls.Answer(w, http.StatusBadRequest, 0, "malformed")
		return
	}
	if !h.readsChats() {
		servicecalls.AnswerJSON(w, servicecalls.BlueskyConvo{Refused: servicecalls.BlueskyNoAccount})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), chatsSendTime)
	defer cancel()
	convo, err := h.convoWith(ctx, asked)
	if err != nil {
		log.Printf("whether %d may write to %d on Bluesky: %v", asked.PersonID, asked.WithID, err)
		servicecalls.Answer(w, http.StatusBadGateway, 0, "not_asked")
		return
	}
	servicecalls.AnswerJSON(w, convo)
}

func (h *Handlers) convoWith(ctx context.Context, asked servicecalls.BlueskyConvoAsked) (servicecalls.BlueskyConvo, error) {
	refused := func(why string) (servicecalls.BlueskyConvo, error) {
		return servicecalls.BlueskyConvo{Refused: why}, nil
	}
	account, err := h.chatAccount(asked.PersonID)
	if err != nil {
		return servicecalls.BlueskyConvo{}, err
	}
	if account == nil {
		return refused(servicecalls.BlueskyNoAccount)
	}
	other, err := h.Actors.ReadByNode(asked.WithID)
	if err != nil {
		return servicecalls.BlueskyConvo{}, err
	}
	if other == nil || !bsky.ValidDID(other.DID) || other.DID == account.DID || h.refusedAccount(other.DID) {
		return refused(servicecalls.BlueskyRefused)
	}

	var can bool
	var convo *bsky.Convo
	err = h.asAccount(ctx, account, func(token string) (err error) {
		can, convo, err = h.Chat.ConvoAvailable(ctx, account.PDS, token, other.DID)
		return err
	})
	if !asked.Begin || err != nil || !can {
		return convoRefused(err, can)
	}
	if convo == nil {
		err = h.asAccount(ctx, account, func(token string) (err error) {
			convo, err = h.Chat.ConvoFor(ctx, account.PDS, token, other.DID)
			return err
		})
		if err != nil {
			return convoRefused(err, false)
		}
	}
	chatID, err := h.Chats.ChatOf(convo.ID)
	if err != nil {
		return servicecalls.BlueskyConvo{}, err
	}
	return servicecalls.BlueskyConvo{ConvoID: convo.ID, ChatID: chatID}, nil
}

// convoRefused is what Bluesky's answer about a chat says: nothing when
// it may be, why not, or an error for anything that went wrong.
func convoRefused(err error, can bool) (servicecalls.BlueskyConvo, error) {
	switch {
	case errors.Is(err, bsky.ErrNoMessages):
		return servicecalls.BlueskyConvo{Refused: servicecalls.BlueskyNoAccount}, nil
	case chatRefused(err):
		return servicecalls.BlueskyConvo{Refused: servicecalls.BlueskyRefused}, nil
	case err != nil:
		return servicecalls.BlueskyConvo{}, err
	case !can:
		return servicecalls.BlueskyConvo{Refused: servicecalls.BlueskyRefused}, nil
	}
	return servicecalls.BlueskyConvo{}, nil
}
