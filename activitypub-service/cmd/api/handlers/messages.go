package handlers

import (
	"context"
	"errors"
	"html"
	"log"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"activitypub/ap"
	"activitypub/data/repositories"
	"activitypub/remote"

	"github.com/labstack/echo/v4"

	"anahita-libs/data/entities"
	"anahita-libs/data/services"
	"anahita-libs/federation"
	"anahita-libs/permissions"
	"anahita-libs/servicecalls"
)

// Messages with the fediverse (anahita-web roadmap row 123, phase 2).
//
// A message is a note addressed to people alone. message-service keeps
// the chats and the messages, sealed, and knows no network; this service
// sends what is written in a chat with people elsewhere, and hands it
// what comes from there. The ActivityPub id of each message, and the
// conversation each chat is known by, are kept here (MessagesInterface).
//
// Docs: docs/plans/done/direct-messages.md, "The fediverse".

// MessageCalls is what this service asks message-service:
// servicecalls.Client, or a test's fake.
type MessageCalls interface {
	OutgoingMessage(ctx context.Context, host string, messageID int64) (servicecalls.OutgoingMessage, error)
	AddRemoteMessage(ctx context.Context, host string, message servicecalls.RemoteMessage) (servicecalls.ReceivedMessage, error)
	DeleteRemoteMessage(ctx context.Context, host string, messageID, authorID int64) error
	MessagePhoto(ctx context.Context, host, token string) ([]byte, string, error)
	MessageVoiceNote(ctx context.Context, host, token string) ([]byte, string, error)
}

// messagePeopleMax is the most people a message from elsewhere may name:
// a chat's 10, and its author.
const messagePeopleMax = 11

// messaging says whether messages go out and come in at all: with
// message-service to ask, and this service's own table.
func (h *Handlers) messaging() bool {
	return h.ChatMessages != nil && h.MessageCalls != nil
}

// internalFederating answers which of some people here have turned on
// the fediverse: message-service asks before somebody from elsewhere is
// in a chat with them, whose server is then told their names.
func (h *Handlers) internalFederating(w http.ResponseWriter, r *http.Request) {
	ids := []int64{}
	for _, each := range strings.Split(r.URL.Query().Get("people"), ",") {
		if id, err := strconv.ParseInt(strings.TrimSpace(each), 10, 64); err == nil && id > 0 {
			ids = append(ids, id)
		}
	}
	if len(ids) > messagePeopleMax {
		servicecalls.Answer(w, http.StatusBadRequest, 0, "too_many")
		return
	}
	answer := servicecalls.Federating{People: []int64{}}
	if len(ids) > 0 {
		nodes, err := h.Nodes.BatchRead(&services.GraphNodeBatchReadRequest{IDs: ids, Viewer: entities.NewViewer()})
		if err != nil {
			log.Println("federating:", err)
			servicecalls.Answer(w, http.StatusInternalServerError, 0, "failed")
			return
		}
		for _, node := range nodes {
			if h.federating(node) != nil {
				answer.People = append(answer.People, node.ID)
			}
		}
	}
	servicecalls.AnswerJSON(w, answer)
}

// messageSent sends a message written here to the people of its chat on
// other servers: a Note to them alone, signed by its author, threaded on
// the message before it, in the chat's conversation. Sent once, however
// often it is heard of.
func (h *Handlers) messageSent(ctx context.Context, messageID int64) error {
	if !h.messaging() || messageID <= 0 {
		return nil
	}
	if uri, err := h.ChatMessages.URI(messageID); err != nil || uri != "" {
		return err
	}
	m, err := h.MessageCalls.OutgoingMessage(ctx, h.MessagesHost, messageID)
	if errors.Is(err, servicecalls.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	author, err := h.Nodes.Read(m.AuthorID)
	if err != nil {
		return err
	}
	if h.federating(author) == nil {
		return nil
	}

	to, inboxes, err := h.messageAddressees(m.People)
	if err != nil || len(inboxes) == 0 {
		return err
	}

	id := h.addresses.Message(newUUID())
	note := ap.NewMessage(id, h.addresses.Actor(author.UUID), messageHTML(m.Text, h.sharedPostLink(m.PostID)),
		m.CreatedAt.UTC().Format(time.RFC3339), to)
	answered := m.ReplyTo
	if answered == 0 {
		answered = m.Previous
	}
	if answered > 0 {
		if note.InReplyTo, err = h.ChatMessages.URI(answered); err != nil {
			return err
		}
	}
	if note.Conversation, err = h.chatContext(m.ChatID); err != nil {
		return err
	}
	note.Context = note.Conversation
	for _, photo := range m.Photos {
		note.Attachment = append(note.Attachment, ap.MessageImage{
			Type: "Image", MediaType: photo.Mimetype, URL: h.addresses.MessagePhoto(photo.Token),
			Name: photo.Description, Width: photo.Width, Height: photo.Height,
		})
	}
	// A voice note as a sound, a Document as Mastodon sends one, in an M4A
	// it reads as a sound by its first bytes (anahita-web row 256).
	if m.VoiceNote != nil {
		note.Attachment = append(note.Attachment, ap.MessageImage{
			Type: "Document", MediaType: "audio/mp4", URL: h.addresses.MessageVoiceNote(m.VoiceNote.Token),
		})
	}

	// Kept before it goes: what is sent is found again by its id, and its
	// deletion goes where it went.
	sentTo := &repositories.SentTo{To: note.To, Inboxes: inboxes}
	if err := h.ChatMessages.Add(m.ID, m.ChatID, id, sentTo); err != nil {
		return err
	}
	return h.sendMany(ctx, author.ID, inboxes, ap.NewMessageCreate(id+"/activity", note), "message:"+id)
}

// messageAddressees is who a message goes to, by their addresses between
// servers, and the inboxes of those on other servers: a shared one where
// there is one. Nobody on a refused server.
func (h *Handlers) messageAddressees(people []int64) ([]ap.Addressee, []string, error) {
	if len(people) == 0 {
		return nil, nil, nil
	}
	nodes, err := h.Nodes.BatchRead(&services.GraphNodeBatchReadRequest{IDs: people, Viewer: entities.NewViewer()})
	if err != nil {
		return nil, nil, err
	}
	to := []ap.Addressee{}
	inboxes := []string{}
	for _, node := range nodes {
		if !node.IsRemote() {
			if h.federating(node) != nil {
				to = append(to, ap.Addressee{Href: h.addresses.Actor(node.UUID), Handle: h.Site.Handle(node.Alias)})
			}
			continue
		}
		kept, err := h.Actors.ReadByNode(node.ID)
		if err != nil {
			return nil, nil, err
		}
		if kept == nil || (h.Blocks != nil && h.Blocks.IsBlocked(hostOf(kept.URI))) {
			continue
		}
		to = append(to, ap.Addressee{Href: kept.URI, Handle: node.Alias})
		inboxes = append(inboxes, inboxOf(kept))
	}
	return to, inboxes, nil
}

// chatContext is the conversation a chat is known by elsewhere: the one
// it began with there, or, for a chat begun here, its own address, made
// the first time a message of it goes out.
func (h *Handlers) chatContext(chatID int64) (string, error) {
	known, err := h.ChatMessages.ChatContext(chatID)
	if err != nil || known != "" {
		return known, err
	}
	if err := h.ChatMessages.AddChat(chatID, h.addresses.Chat(newUUID())); err != nil {
		return "", err
	}
	// Read again: two copies of this service may have made one each, and
	// the first one kept is the chat's.
	return h.ChatMessages.ChatContext(chatID)
}

// sharedPostLink is where a post shared in a message is read, when
// anybody may read it; "" otherwise, and then only the words go.
func (h *Handlers) sharedPostLink(postID int64) string {
	if postID <= 0 || !permissions.CanReadByID(h.Nodes, postID, entities.NewViewer()) {
		return ""
	}
	post, err := h.Nodes.Read(postID)
	if err != nil || post == nil || post.ID == 0 {
		return ""
	}
	if post.IsRemote() {
		return post.URI
	}
	return h.addresses.PostPage(post)
}

// An address in a message, made a link as it goes out.
var messageLink = regexp.MustCompile(`https?://[^\s<>"]+[^\s<>".,;:!?)\]'"]`)

// messageHTML is a message's words as the HTML other servers are sent:
// what was typed, as it was typed, never read as Markdown; a paragraph for
// each, a line break for each line, and addresses linked. The post it
// shares, when there is one, follows on a line of its own.
func messageHTML(text, link string) string {
	var out strings.Builder
	for _, paragraph := range strings.Split(strings.TrimSpace(text), "\n\n") {
		paragraph = strings.TrimSpace(paragraph)
		if paragraph == "" {
			continue
		}
		lines := strings.Split(paragraph, "\n")
		for i, line := range lines {
			lines[i] = linked(line)
		}
		out.WriteString("<p>" + strings.Join(lines, "<br>") + "</p>")
	}
	if link != "" {
		escaped := html.EscapeString(link)
		out.WriteString(`<p><a href="` + escaped + `">` + escaped + `</a></p>`)
	}
	return out.String()
}

// linked is a line, escaped, with its addresses made links.
func linked(line string) string {
	var out strings.Builder
	last := 0
	for _, at := range messageLink.FindAllStringIndex(line, -1) {
		out.WriteString(html.EscapeString(line[last:at[0]]))
		address := html.EscapeString(line[at[0]:at[1]])
		out.WriteString(`<a href="` + address + `">` + address + `</a>`)
		last = at[1]
	}
	out.WriteString(html.EscapeString(line[last:]))
	return out.String()
}

// messageDeleted sends the deletion of a message, taken back by its author
// here, to wherever it went.
func (h *Handlers) messageDeleted(ctx context.Context, messageID, authorID int64) error {
	if !h.messaging() || messageID <= 0 {
		return nil
	}
	uri, err := h.ChatMessages.URI(messageID)
	if err != nil || uri == "" {
		return err
	}
	sentTo, err := h.ChatMessages.SentTo(messageID)
	if err != nil {
		return err
	}
	if sentTo != nil && len(sentTo.Inboxes) > 0 {
		author, err := h.Nodes.Read(authorID)
		if err != nil {
			return err
		}
		if author != nil && author.ID != 0 && author.UUID != "" && !author.IsRemote() {
			deletion := ap.NewMessageDelete(uri+"/delete", h.addresses.Actor(author.UUID), uri, sentTo.To)
			if err := h.sendMany(ctx, author.ID, sentTo.Inboxes, deletion, "message-delete:"+uri); err != nil {
				return err
			}
		}
	}
	return h.ChatMessages.Delete(messageID)
}

// receivedMessage takes a note for people alone as a message: handled
// says it was one, whatever became of it. Only a Create is taken; a
// changed message stays as it first came (decision 2 of phase 2).
func (h *Handlers) receivedMessage(ctx context.Context, from *remote.Actor, note *ap.ReceivedNote,
	activity *ap.Activity) (bool, error) {
	if !h.messaging() || (note.Type != "Note" && note.Type != "ChatMessage") || !note.IsDirect() {
		return false, nil
	}
	if note.Author() != from.ID || !sameHost(note.ID, from.ID) || h.Site.IsOurs(note.ID) || len(note.ID) > 512 {
		return true, nil
	}
	if activity.Type != "Create" {
		return true, nil
	}
	if known, _, err := h.ChatMessages.ByURI(note.ID); err != nil || known > 0 {
		return true, err
	}

	addressees := note.Addressees()
	if len(addressees) > messagePeopleMax {
		return true, nil
	}
	here, elsewhere := h.messagePeople(ctx, from.ID, addressees)
	if len(here) == 0 {
		return true, nil
	}
	author, err := h.known(ctx, from)
	if err != nil || author == nil || author.ID == 0 {
		return true, err
	}

	photos := h.messagePhotos(ctx, note)
	sound := h.messageSound(ctx, note)
	kept := len(photos)
	if sound != nil {
		kept++
	}
	message := servicecalls.RemoteMessage{
		AuthorID:  author.ID,
		People:    append(here, elsewhere...),
		Text:      h.messageText(note, kept),
		Limited:   h.Blocks != nil && h.Blocks.IsLimited(hostOf(from.ID)),
		Photos:    photos,
		VoiceNote: sound,
	}
	// Its chat: the one of the message it answers, or the one its
	// conversation is known by; else message-service finds it by its
	// people, or begins one.
	if answers := note.Answers(); answers != "" {
		if message.ReplyTo, message.ChatID, err = h.ChatMessages.ByURI(answers); err != nil {
			return true, err
		}
	}
	thread := note.Thread()
	if message.ChatID == 0 && thread != "" {
		if message.ChatID, err = h.ChatMessages.ChatByContext(thread); err != nil {
			return true, err
		}
	}

	received, err := h.MessageCalls.AddRemoteMessage(ctx, h.MessagesHost, message)
	if errors.Is(err, servicecalls.ErrNotFound) && message.ChatID > 0 {
		// Its author is not in that chat (any more): by its people.
		message.ChatID, message.ReplyTo = 0, 0
		received, err = h.MessageCalls.AddRemoteMessage(ctx, h.MessagesHost, message)
	}
	switch {
	case errors.Is(err, servicecalls.ErrNotFound), errors.Is(err, servicecalls.ErrRefused),
		errors.Is(err, servicecalls.ErrTooMany):
		log.Printf("inbox: message %s from %s not taken: %v", note.ID, from.ID, err)
		return true, nil
	case err != nil:
		return true, err
	}

	if err := h.ChatMessages.Add(received.ID, received.ChatID, note.ID, nil); err != nil {
		return true, err
	}
	if thread != "" && len(thread) <= 512 {
		if err := h.ChatMessages.AddChat(received.ChatID, thread); err != nil {
			return true, err
		}
	}
	return true, nil
}

// messagePeople is who a message from elsewhere names besides its author:
// the people here who have the fediverse on, and those on other servers,
// looked up and kept when they are not known yet. Nobody on a refused
// server.
func (h *Handlers) messagePeople(ctx context.Context, author string, addresses []string) ([]int64, []int64) {
	here := []int64{}
	elsewhere := []int64{}
	for _, address := range addresses {
		if address == author || address == ap.Public {
			continue
		}
		if h.Site.IsOurs(address) {
			person := h.personByUUID(h.addresses.UUIDOf(address))
			if person != nil && h.federating(person) != nil {
				here = append(here, person.ID)
			}
			continue
		}
		if h.Blocks != nil && h.Blocks.IsBlocked(hostOf(address)) {
			continue
		}
		node, err := h.known(ctx, &remote.Actor{ID: address})
		if err != nil || node == nil || node.ID == 0 {
			continue
		}
		elsewhere = append(elsewhere, node.ID)
	}
	return here, elsewhere
}

// A name at the start of a message, as its server writes the people it is
// for in front of its words: @ana, or @alice@social.example.
var leadingName = regexp.MustCompile(`^@[\p{L}\p{N}_.\-]+(?:@[\p{L}\p{N}.\-]+)?[,:]?\s*`)

// messageText is a message from elsewhere as plain text, the way messages
// here are written: links kept as their addresses, the names of its people
// in front of its words dropped, and, when pictures or files came with it
// that are not kept as its photos, a line that says so and leads to it on
// its own server.
func (h *Handlers) messageText(note *ap.ReceivedNote, keptPhotos int) string {
	text := strings.TrimSpace(federation.PlainText(note.Content))
	for {
		cut := leadingName.ReplaceAllString(text, "")
		if cut == text {
			break
		}
		text = cut
	}
	if note.AttachmentCount() > keptPhotos {
		text = strings.TrimSpace(text + "\n\n" + attachedLine(note))
	}
	return text
}

// attachedLine is the 📎 line, with the note's address.
func attachedLine(note *ap.ReceivedNote) string {
	page := note.Page()
	if page == "" {
		page = note.ID
	}
	return messageAttachedLine + " " + page
}

// messageAttachedLine goes before the address of a message whose pictures
// or files are not all kept: a fifth picture, a video, a sound, a file, or
// a picture that could not be fetched.
const messageAttachedLine = "📎"

// messageWithdrawn takes a message out that its author elsewhere took
// back: handled says it was one.
func (h *Handlers) messageWithdrawn(ctx context.Context, author *repositories.RemoteActor, gone string) (bool, error) {
	if !h.messaging() {
		return false, nil
	}
	messageID, _, err := h.ChatMessages.ByURI(gone)
	if err != nil || messageID == 0 {
		return false, err
	}
	err = h.MessageCalls.DeleteRemoteMessage(ctx, h.MessagesHost, messageID, author.NodeID)
	switch {
	case errors.Is(err, servicecalls.ErrRefused):
		// Not theirs to take back.
		return true, nil
	case err != nil && !errors.Is(err, servicecalls.ErrNotFound):
		return true, err
	}
	return true, h.ChatMessages.Delete(messageID)
}

// messagePhotos fetches the pictures that came with a message, up to four,
// as a post's pictures from elsewhere are fetched and checked, for
// message-service to make and seal as its photos (anahita-web roadmap row
// 250). Kept as long as the message, not REMOTE_MEDIA_DAYS: its server
// may not answer again, and fetching again would tell it who reads it
// when. One from a refused server, or that cannot be had, is left out.
func (h *Handlers) messagePhotos(ctx context.Context, note *ap.ReceivedNote) []servicecalls.RemotePhoto {
	if h.Pictures == nil {
		return nil
	}
	photos := []servicecalls.RemotePhoto{}
	for _, picture := range note.Pictures() {
		if len(photos) == messagePhotosMax {
			break
		}
		if h.Blocks != nil && h.Blocks.IsBlocked(hostOf(picture.URL)) {
			continue
		}
		content, err := federation.FetchPhoto(ctx, h.Pictures, picture.URL)
		if err != nil {
			log.Printf("inbox: a photo of message %s not fetched: %v", note.ID, err)
			continue
		}
		photos = append(photos, servicecalls.RemotePhoto{
			Content:     content,
			Description: federation.CutRunes(strings.TrimSpace(picture.Name), messagePhotoDescriptionMax),
		})
	}
	return photos
}

// messageSound fetches the one sound that came with a message, as it is,
// for message-service to make into a voice note (anahita-web row 256):
// kept as long as the message, as its photos are. Up to a voice note's
// largest recording; message-service refuses one longer than five
// minutes, or with no sound, and puts the 📎 line it is given in its place.
// None from a refused server.
func (h *Handlers) messageSound(ctx context.Context, note *ap.ReceivedNote) *servicecalls.RemoteVoiceNote {
	if h.Pictures == nil {
		return nil
	}
	sounds := note.Sounds()
	if len(sounds) == 0 || (h.Blocks != nil && h.Blocks.IsBlocked(hostOf(sounds[0].URL))) {
		return nil
	}
	content, _, err := h.Pictures.Bytes(ctx, sounds[0].URL, servicecalls.VoiceNoteMaxBytes)
	if err != nil {
		log.Printf("inbox: the sound of message %s not fetched: %v", note.ID, err)
		return nil
	}
	return &servicecalls.RemoteVoiceNote{Content: content, Unmade: attachedLine(note)}
}

const (
	// messagePhotosMax is the most photos a message holds: Mastodon's
	// for a private mention.
	messagePhotosMax = 4
	// messagePhotoDescriptionMax is the longest description a message's
	// photo keeps: Mastodon's own.
	messagePhotoDescriptionMax = 1500
)

// messagePhotoToken is a message photo's token: 32 random bytes, in hex.
var messagePhotoToken = regexp.MustCompile(`^[0-9a-f]{64}$`)

// MessagePhoto answers a photo of a message sent from here, by the token in
// its address, to a server the message went to: asked of message-service,
// which answers only while the message is. Not kept by caches between.
func (h *Handlers) MessagePhoto(c echo.Context) error {
	token := c.Param("token")
	if !messagePhotoToken.MatchString(token) || !h.messaging() {
		return c.NoContent(http.StatusNotFound)
	}
	if ok, _ := h.siteFederates(); !ok {
		return c.NoContent(http.StatusNotFound)
	}
	content, mimetype, err := h.MessageCalls.MessagePhoto(c.Request().Context(), h.MessagesHost, token)
	if err != nil {
		if !errors.Is(err, servicecalls.ErrNotFound) {
			log.Println("message photo:", err)
		}
		return c.NoContent(http.StatusNotFound)
	}
	if mimetype != "image/jpeg" && mimetype != "image/png" {
		return c.NoContent(http.StatusNotFound)
	}
	header := c.Response().Header()
	header.Set("Cache-Control", "no-store")
	header.Set("X-Content-Type-Options", "nosniff")
	return c.Blob(http.StatusOK, mimetype, content)
}

// MessageVoiceNote answers the voice note of a message sent from here, by
// the token in its address, as MessagePhoto answers a photo (anahita-web
// row 256).
func (h *Handlers) MessageVoiceNote(c echo.Context) error {
	token := c.Param("token")
	if !messagePhotoToken.MatchString(token) || !h.messaging() {
		return c.NoContent(http.StatusNotFound)
	}
	if ok, _ := h.siteFederates(); !ok {
		return c.NoContent(http.StatusNotFound)
	}
	content, mimetype, err := h.MessageCalls.MessageVoiceNote(c.Request().Context(), h.MessagesHost, token)
	if err != nil {
		if !errors.Is(err, servicecalls.ErrNotFound) {
			log.Println("message voice note:", err)
		}
		return c.NoContent(http.StatusNotFound)
	}
	if mimetype != "audio/mp4" {
		return c.NoContent(http.StatusNotFound)
	}
	header := c.Response().Header()
	header.Set("Cache-Control", "no-store")
	header.Set("X-Content-Type-Options", "nosniff")
	return c.Blob(http.StatusOK, mimetype, content)
}
