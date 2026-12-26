package handlers

import (
	"context"
	"errors"
	"log"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"anahita-libs/servicecalls"
	"atproto/bsky"
	"atproto/data/repositories"
)

// Chats on Bluesky, read into Messages here (anahita-web roadmap row 123,
// phase 5).
//
// Each person here who connected their Bluesky account with an app
// password that allows its direct messages has their chats read from it,
// as that account: the first time, each chat with its last 50 messages,
// already read; from then on, what changed in them, from the account's log
// of its chats, whichever app it was done in. A message is sent to
// message-service, which keeps it sealed in a chat of its own network
// (internal_bluesky.go there); a delete for oneself, an accept and a leave
// are said to it too. Members of a group joining are not: they come in
// when they write.
//
// An account is read every 10 minutes, and every 15 seconds while its
// person has Messages open here, which message-service says
// (EditLooked); once more at once when they open it. A copy of this
// service takes an account for a round (Lease), so that two copies do not
// read it at the same time; and each message is claimed before it is
// sent (Claim), so that two people here in one chat do not bring it twice.

// MessageCaller is message-service, for chats on Bluesky.
type MessageCaller interface {
	AddBlueskyMessage(ctx context.Context, host string, message servicecalls.BlueskyMessage) (servicecalls.ReceivedMessage, error)
	EditBlueskyChatState(ctx context.Context, host string, state servicecalls.BlueskyChatState) error
	AddBlueskyRemoval(ctx context.Context, host string, removal servicecalls.BlueskyRemoval) error
	AddRemoteReaction(ctx context.Context, host string, reaction servicecalls.RemoteReaction) error
	DeleteRemoteReaction(ctx context.Context, host string, reaction servicecalls.RemoteReaction) error
}

// ChatReader reads an account's chats on Bluesky (bsky/chat.go).
type ChatReader interface {
	ChatLog(ctx context.Context, pds, accessJWT, cursor string) ([]bsky.LogEntry, string, error)
	Convos(ctx context.Context, pds, accessJWT, cursor string, limit int) ([]bsky.Convo, string, error)
	Convo(ctx context.Context, pds, accessJWT, convoID string) (*bsky.Convo, error)
	ConvoMembers(ctx context.Context, pds, accessJWT, convoID, cursor string) ([]bsky.ChatMember, string, error)
	ChatMessages(ctx context.Context, pds, accessJWT, convoID, cursor string, limit int) ([]bsky.ChatMessage, string, error)
}

const (
	// How many of a chat's latest messages come in the first time.
	chatsHistory = 50
	// How many chats are read in one page.
	chatsPage = 100
	// How many pages of the log are read in one round; the rest the next.
	chatsLogPages = 10
	// How often an account is read, while its person has Messages open,
	// and otherwise; and how long after they last did they count as
	// having it open.
	chatsOften   = 15 * time.Second
	chatsSeldom  = 10 * time.Minute
	chatsLooking = 2 * time.Minute
)

func (h *Handlers) readsChats() bool {
	return h.canWrite() && h.Chats != nil && h.Chat != nil && h.MessageCalls != nil
}

// RunChats reads, now and then, the chats of each account that is due,
// until `ctx` is done.
func (h *Handlers) RunChats(ctx context.Context, every time.Duration) {
	ticker := time.NewTicker(every)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			h.CheckChats()
		}
	}
}

// CheckChats reads the chats of each account that allows messages and is
// due.
func (h *Handlers) CheckChats() {
	if !h.readsChats() {
		return
	}
	accounts, err := h.Accounts.Working()
	if err != nil {
		log.Println("the connected Bluesky accounts could not be read:", err)
		return
	}
	for _, account := range accounts {
		if !account.Messages {
			continue
		}
		chatLog, err := h.Chats.Log(account.PersonID)
		if err != nil {
			log.Printf("how far the chats of %s were read: %v", account.Handle, err)
			continue
		}
		now := h.now()
		next := now.Add(chatsSeldom)
		if chatLog.LookedAt != nil && now.Sub(*chatLog.LookedAt) < chatsLooking {
			next = now.Add(chatsOften)
		}
		if leased, err := h.Chats.Lease(account.PersonID, now, next); err != nil || !leased {
			if err != nil {
				log.Printf("taking the chats of %s to read: %v", account.Handle, err)
			}
			continue
		}
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		if err := h.readChats(ctx, account, chatLog); err != nil {
			log.Printf("the chats of %s on Bluesky: %v", account.Handle, err)
		}
		cancel()
	}
}

// asAccount does something as the account, with a fresh token once if its
// short one ran out. An app password that does not allow messages any more
// is kept so, and nothing more is read with it.
func (h *Handlers) asAccount(ctx context.Context, account *repositories.Account, do func(token string) error) error {
	token, err := h.token(ctx, account, false)
	if err != nil {
		return err
	}
	err = do(token)
	if errors.Is(err, bsky.ErrExpired) || errors.Is(err, bsky.ErrDenied) {
		if token, err = h.token(ctx, account, true); err != nil {
			return err
		}
		err = do(token)
	}
	if errors.Is(err, bsky.ErrNoMessages) {
		if err := h.Accounts.EditMessages(account.PersonID, false); err != nil {
			log.Println("keeping that the account does not allow messages:", err)
		}
	}
	return err
}

// readChats reads one account's chats: their recent past the first time,
// then what changed.
func (h *Handlers) readChats(ctx context.Context, account *repositories.Account, chatLog *repositories.ChatLog) error {
	if !chatLog.Imported {
		return h.importChats(ctx, account)
	}
	cursor := chatLog.Cursor
	for page := 0; page < chatsLogPages; page++ {
		var entries []bsky.LogEntry
		var next string
		err := h.asAccount(ctx, account, func(token string) (err error) {
			entries, next, err = h.Chat.ChatLog(ctx, account.PDS, token, cursor)
			return err
		})
		if err != nil {
			return err
		}
		if len(entries) == 0 {
			break
		}
		for i := range entries {
			if err := h.chatLogEntry(ctx, account, &entries[i]); err != nil {
				// Left where it is, to be tried again next round, with
				// what came after it.
				return err
			}
			if entries[i].Rev != "" {
				cursor = entries[i].Rev
				if err := h.Chats.EditLog(account.PersonID, cursor, true); err != nil {
					return err
				}
			}
		}
		if next == "" || next == cursor {
			break
		}
		cursor = next
		if err := h.Chats.EditLog(account.PersonID, cursor, true); err != nil {
			return err
		}
	}
	return nil
}

// importChats brings in each of the account's chats with its last
// messages, already read, and keeps where its log is now: what changes
// from then on is read from it. Stopped halfway, it is begun again, and
// what came already is not brought twice.
func (h *Handlers) importChats(ctx context.Context, account *repositories.Account) error {
	var start string
	err := h.asAccount(ctx, account, func(token string) (err error) {
		_, start, err = h.Chat.ChatLog(ctx, account.PDS, token, "")
		return err
	})
	if err != nil {
		return err
	}

	cursor := ""
	for {
		var convos []bsky.Convo
		var next string
		err := h.asAccount(ctx, account, func(token string) (err error) {
			convos, next, err = h.Chat.Convos(ctx, account.PDS, token, cursor, chatsPage)
			return err
		})
		if err != nil {
			return err
		}
		for i := range convos {
			if err := h.importConvo(ctx, account, &convos[i]); err != nil {
				return err
			}
		}
		if next == "" || len(convos) == 0 {
			break
		}
		cursor = next
	}
	return h.Chats.EditLog(account.PersonID, start, true)
}

func (h *Handlers) importConvo(ctx context.Context, account *repositories.Account, convo *bsky.Convo) error {
	var messages []bsky.ChatMessage
	err := h.asAccount(ctx, account, func(token string) (err error) {
		messages, _, err = h.Chat.ChatMessages(ctx, account.PDS, token, convo.ID, "", chatsHistory)
		return err
	})
	if err != nil {
		return err
	}
	// The oldest first, as they were written.
	sort.SliceStable(messages, func(i, j int) bool { return messages[i].SentAt < messages[j].SentAt })
	for i := range messages {
		if err := h.bringChatMessage(ctx, account, convo.ID, convo, &messages[i], true, nil); err != nil {
			return err
		}
	}
	return nil
}

// chatLogEntry deals with one thing that changed in the account's chats.
func (h *Handlers) chatLogEntry(ctx context.Context, account *repositories.Account, entry *bsky.LogEntry) error {
	switch entry.Type {
	case bsky.LogCreateMessage:
		return h.bringChatMessage(ctx, account, entry.ConvoID, nil, entry.Message, false, entry.RelatedProfiles)

	case bsky.LogDeleteMessage:
		// Bluesky deletes a message for the account that asks alone.
		if entry.Message == nil || entry.Message.ID == "" {
			return nil
		}
		messageID, err := h.Chats.MessageOf(entry.ConvoID, entry.Message.ID)
		if err != nil || messageID == 0 {
			return err
		}
		err = h.MessageCalls.AddBlueskyRemoval(ctx, h.MessagesHost, servicecalls.BlueskyRemoval{
			MessageID: messageID, PersonID: account.PersonID,
		})
		return passOver(err)

	case bsky.LogAddReaction, bsky.LogRemoveReaction:
		return h.chatReaction(ctx, entry)

	case bsky.LogAcceptConvo, bsky.LogLeaveConvo:
		chatID, err := h.Chats.ChatOf(entry.ConvoID)
		if err != nil || chatID == 0 {
			return err
		}
		state := "accepted"
		if entry.Type == bsky.LogLeaveConvo {
			state = "left"
		}
		err = h.MessageCalls.EditBlueskyChatState(ctx, h.MessagesHost, servicecalls.BlueskyChatState{
			ChatID: chatID, PersonID: account.PersonID, State: state,
		})
		return passOver(err)
	}
	return nil
}

// chatReaction keeps a reaction to a message, anybody's, as the log of
// any one person here in the chat tells it, or takes it back: the same
// reaction told twice is kept once. Taken back, it goes only while it is
// still the one kept, for Bluesky keeps several of one person's and
// Anahita the newest: one replaced here is taken back there after.
func (h *Handlers) chatReaction(ctx context.Context, entry *bsky.LogEntry) error {
	if entry.Message == nil || entry.Message.ID == "" || entry.Reaction == nil || entry.Reaction.Value == "" {
		return nil
	}
	messageID, err := h.Chats.MessageOf(entry.ConvoID, entry.Message.ID)
	if err != nil || messageID == 0 {
		return err
	}
	profiles := map[string]bsky.ChatMember{}
	for _, each := range entry.RelatedProfiles {
		profiles[each.DID] = each
	}
	personID, err := h.chatPerson(ctx, entry.Reaction.Sender.DID, profiles)
	if err != nil || personID == 0 {
		return err
	}
	reaction := servicecalls.RemoteReaction{MessageID: messageID, PersonID: personID, Emoji: entry.Reaction.Value}
	if entry.Type == bsky.LogAddReaction {
		return passOver(h.MessageCalls.AddRemoteReaction(ctx, h.MessagesHost, reaction))
	}
	return passOver(h.MessageCalls.DeleteRemoteReaction(ctx, h.MessagesHost, reaction))
}

// passOver is an answer from message-service that is no reason to stop:
// what it was about is gone there, or not taken.
func passOver(err error) error {
	if errors.Is(err, servicecalls.ErrNotFound) || errors.Is(err, servicecalls.ErrRefused) {
		return nil
	}
	return err
}

// bringChatMessage sends one message of a chat on Bluesky to
// message-service, as the account read it: into the chat it is kept as
// here, or, when there is none, a new one with its people. `convo`, when
// known, saves asking for it; `related` are profiles the log named.
func (h *Handlers) bringChatMessage(ctx context.Context, account *repositories.Account, convoID string, convo *bsky.Convo,
	m *bsky.ChatMessage, history bool, related []bsky.ChatMember) error {
	if !m.Written() || convoID == "" {
		return nil
	}
	text := chatText(m)
	if text == "" {
		return nil
	}
	if known, err := h.Chats.MessageOf(convoID, m.ID); err != nil || known != 0 {
		return err
	}

	chatID, err := h.Chats.ChatOf(convoID)
	if err != nil {
		return err
	}
	profiles := map[string]bsky.ChatMember{}
	for _, each := range related {
		profiles[each.DID] = each
	}
	if convo != nil {
		for _, each := range convo.Members {
			profiles[each.DID] = each
		}
	}

	message := servicecalls.BlueskyMessage{ChatID: chatID, Reader: account.PersonID, Text: text, History: history}
	// A chat begun here: its people first, whose profiles tell who wrote
	// it, for a group's chat lists only some of them.
	if chatID == 0 {
		if err := h.withPeople(ctx, account, convoID, convo, profiles, &message); err != nil {
			return err
		}
	}
	if message.AuthorID, err = h.chatPerson(ctx, m.Sender.DID, profiles); err != nil || message.AuthorID == 0 {
		return err
	}
	if at, err := time.Parse(time.RFC3339Nano, m.SentAt); err == nil {
		message.SentAt = at
	}
	if m.ReplyTo != nil && m.ReplyTo.ID != "" {
		if message.ReplyTo, err = h.Chats.MessageOf(convoID, m.ReplyTo.ID); err != nil {
			return err
		}
	}

	// Not while a message written here is being sent: it may be this one.
	claimsHeld.Lock()
	claimed, err := h.Chats.Claim(convoID, m.ID)
	claimsHeld.Unlock()
	if err != nil || !claimed {
		return err
	}
	received, err := h.MessageCalls.AddBlueskyMessage(ctx, h.MessagesHost, message)
	if errors.Is(err, servicecalls.ErrNotFound) && message.ChatID > 0 {
		// Its chat here is gone: everybody here left it. A new one, with
		// its people, as Bluesky shows a chat again when somebody writes.
		if err := h.Chats.DeleteChat(convoID); err != nil {
			return err
		}
		message.ChatID, message.ReplyTo = 0, 0
		if err := h.withPeople(ctx, account, convoID, convo, profiles, &message); err != nil {
			_ = h.Chats.Unclaim(convoID, m.ID)
			return err
		}
		received, err = h.MessageCalls.AddBlueskyMessage(ctx, h.MessagesHost, message)
	}
	switch {
	case errors.Is(err, servicecalls.ErrRefused), errors.Is(err, servicecalls.ErrNotFound), malformed(err):
		// Not taken: the reader takes no messages from its author here,
		// or the chat has nobody left to be with. Kept claimed, so that
		// it is not asked again.
		log.Printf("a message on Bluesky, %s in %s, for %d not taken: %v", m.ID, convoID, account.PersonID, err)
		return nil
	case err != nil:
		_ = h.Chats.Unclaim(convoID, m.ID)
		return err
	}
	if message.ChatID == 0 {
		if err := h.Chats.AddChat(received.ChatID, convoID); err != nil {
			return err
		}
	}
	return h.Chats.EditClaim(convoID, m.ID, received.ID)
}

// malformed is message-service answering that what was sent cannot be a
// message: a chat of two with nobody to be with, for one.
func malformed(err error) bool {
	return errors.Is(err, servicecalls.ErrFailed) && strings.Contains(err.Error(), "400")
}

// withPeople fills in, for a message that begins a chat here, who is in
// it on Bluesky, whether it is a group and its name, and whether the
// account has not accepted it yet.
func (h *Handlers) withPeople(ctx context.Context, account *repositories.Account, convoID string, convo *bsky.Convo,
	profiles map[string]bsky.ChatMember, message *servicecalls.BlueskyMessage) error {
	if convo == nil {
		err := h.asAccount(ctx, account, func(token string) (err error) {
			convo, err = h.Chat.Convo(ctx, account.PDS, token, convoID)
			return err
		})
		if err != nil {
			return err
		}
	}
	members := convo.Members
	// A group's chat shows only some of its people: all of them, page by
	// page.
	if convo.IsGroup() {
		members = nil
		cursor := ""
		for {
			var page []bsky.ChatMember
			var next string
			err := h.asAccount(ctx, account, func(token string) (err error) {
				page, next, err = h.Chat.ConvoMembers(ctx, account.PDS, token, convoID, cursor)
				return err
			})
			if err != nil {
				return err
			}
			members = append(members, page...)
			if next == "" || len(page) == 0 {
				break
			}
			cursor = next
		}
	}
	message.People = nil
	for _, member := range members {
		profiles[member.DID] = member
		if member.DID == account.DID {
			message.People = append(message.People, account.PersonID)
			continue
		}
		id, err := h.chatPerson(ctx, member.DID, profiles)
		if err != nil {
			return err
		}
		if id > 0 {
			message.People = append(message.People, id)
		}
	}
	message.Group, message.Name, message.Requested = convo.IsGroup(), convo.Name(), convo.Requested()
	return nil
}

// chatPerson is who somebody in a chat on Bluesky is here: the person who
// connected that account, or somebody of another server, kept here as
// anybody on Bluesky is. 0 for an account this installation refuses.
func (h *Handlers) chatPerson(ctx context.Context, did string, profiles map[string]bsky.ChatMember) (int64, error) {
	if !bsky.ValidDID(did) || h.refusedAccount(did) {
		return 0, nil
	}
	if personID, err := h.Accounts.WhoConnected(did); err != nil || personID > 0 {
		return personID, err
	}
	if kept, err := h.Actors.ReadByDID(did); err == nil && kept != nil && kept.NodeID > 0 {
		if h.refused(strings.ToLower(kept.Handle)) {
			return 0, nil
		}
		return kept.NodeID, nil
	}

	profile := &bsky.Profile{DID: did}
	if member, ok := profiles[did]; ok {
		profile.Handle, profile.DisplayName, profile.Avatar = member.Handle, member.DisplayName, member.Avatar
	} else {
		read, err := h.Bluesky.Profile(ctx, did)
		if err != nil {
			return 0, err
		}
		profile = read
	}
	if h.refused(strings.ToLower(profile.Handle)) {
		return 0, nil
	}
	node, err := h.keep(profile)
	if errors.Is(err, errConnectedHere) {
		return h.Accounts.WhoConnected(did)
	}
	if err != nil {
		return 0, err
	}
	return node.ID, nil
}

// chatText is what a message on Bluesky says, as it is kept here: its
// links whole, where Bluesky's app shows them cut short, and the address
// of a post it shares after its words.
func chatText(m *bsky.ChatMessage) string {
	text := wholeLinks(m.Text, m.Facets)
	if post := m.SharedPost(); post != "" {
		if did, rkey, ok := bsky.ParsePostURI(post); ok {
			text = strings.TrimSpace(text + "\n\n" + bsky.PostPage(did, rkey))
		}
	}
	return strings.TrimSpace(text)
}

// wholeLinks puts each link's whole address in place of the words it is
// shown as, when they are not it: "example.com/a-long-pa…".
func wholeLinks(text string, facets []bsky.Facet) string {
	type link struct {
		start, end int
		uri        string
	}
	var links []link
	for _, facet := range facets {
		start, end := facet.Index.ByteStart, facet.Index.ByteEnd
		if start < 0 || end <= start || end > len(text) {
			continue
		}
		for _, feature := range facet.Features {
			if feature.Type == "app.bsky.richtext.facet#link" && feature.URI != "" &&
				(strings.HasPrefix(feature.URI, "https://") || strings.HasPrefix(feature.URI, "http://")) {
				links = append(links, link{start, end, feature.URI})
				break
			}
		}
	}
	// From the end, so that each stretch is where it was.
	sort.Slice(links, func(i, j int) bool { return links[i].start > links[j].start })
	at := len(text) + 1
	for _, each := range links {
		if each.end > at {
			continue
		}
		shown := text[each.start:each.end]
		if shown != each.uri && !strings.HasSuffix(each.uri, "://"+shown) {
			text = text[:each.start] + each.uri + text[each.end:]
		}
		at = each.start
	}
	return text
}

// internalLooking is message-service saying that a person here has
// Messages open: their chats on Bluesky are read at once, and often while
// they do. Nothing for somebody whose account does not allow messages.
func (h *Handlers) internalLooking(w http.ResponseWriter, r *http.Request) {
	personID, _ := strconv.ParseInt(r.URL.Query().Get("person_id"), 10, 64)
	if personID <= 0 || !h.readsChats() {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	account, err := h.Accounts.Read(personID)
	if err != nil {
		log.Printf("whether %d reads chats on Bluesky: %v", personID, err)
		http.Error(w, "", http.StatusInternalServerError)
		return
	}
	if account == nil || account.BrokenAt != nil || !account.Messages {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if _, err := h.Chats.Log(personID); err != nil {
		log.Println(err)
		http.Error(w, "", http.StatusInternalServerError)
		return
	}
	if err := h.Chats.EditLooked(personID, h.now()); err != nil {
		log.Println(err)
		http.Error(w, "", http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
