// Package handlers answers message-service's routes (docs/messages.md).
package handlers

import (
	"context"
	"database/sql"
	"errors"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	an_entities "anahita-libs/data/entities"
	libs_services "anahita-libs/data/services"
	an_mw "anahita-libs/middleware"
	"anahita-libs/permissions"
	"anahita-libs/ratelimit"
	"anahita-libs/responses"
	"message/config"
	"message/constants"
	"message/data/entities"
	"message/data/repositories"
	"message/data/services"
	"message/seal"

	"github.com/labstack/echo/v4"
)

type Env struct {
	Config   *config.Config
	Srv      *services.Services
	Chats    repositories.ChatsInterface
	Settings repositories.SettingsInterface
	// The photos in messages (photos.go).
	Photos repositories.PhotosInterface
	// The voice notes in messages (anahita-web row 256).
	VoiceNotes repositories.VoiceNotesInterface
	// The API's own address, which a photo's sizes are read at
	// (site.Addresses.APIURL); "" in a test.
	API string
	// Each chat's key, opened and kept.
	Keys *seal.Keyring
	// Counts chats begun and messages sent.
	Limiter ratelimit.Counter
	// Tells notification-service who was mentioned in a chat, and who
	// read it or left it (mentions.go), and activitypub-service of a
	// message to send to other servers (remote.go). None in a test.
	Announcer Announcer
	// Asks activitypub-service which people here take part in the
	// fediverse (remote.go). None in a test, where nobody does.
	Calls Calls
	// Tells atproto-service that somebody has Anahita open
	// (bluesky_looking.go). None in a test.
	Looking BlueskyLooking
	// Sends what is written in a chat on Bluesky there, and says what
	// else is done in one (bluesky_out.go). None in a test.
	Bluesky BlueskyChats
	// Asks translation-service for a message in another language, and
	// its language (translations.go). None in a test, but its own.
	Translator Translator

	// Each message's language, as translation-service told it.
	languages languageMemory
}

type Handlers struct {
	Chat      *ChatHandler
	Message   *MessageHandler
	Reaction  *ReactionHandler
	Photo     *PhotoHandler
	VoiceNote *VoiceNoteHandler
	Settings  *SettingsHandler
	// Whether the viewer may write to somebody.
	Person *PersonHandler
	// What the installation's own services ask, on servicecalls.Port.
	Internal *InternalHandler
	// What the other services tell of: a person purged.
	Events *EventsHandler
}

func NewHandlers(env *Env) *Handlers {
	return &Handlers{
		Chat:      &ChatHandler{Env: env},
		Message:   &MessageHandler{Env: env},
		Reaction:  &ReactionHandler{Env: env},
		Photo:     &PhotoHandler{Env: env},
		VoiceNote: &VoiceNoteHandler{Env: env},
		Settings:  &SettingsHandler{Env: env},
		Person:    &PersonHandler{Env: env},
		Internal:  &InternalHandler{Env: env},
		Events:    &EventsHandler{Env: env},
	}
}

// Refusals a client can tell apart.
const (
	// Nobody named can be written to: not a person here or on the
	// fediverse, or gone.
	RefusedPeople = "people_not_found"
	// One of them takes no messages from the viewer: their choice, or a
	// block either way. Which is not said.
	RefusedCannotMessage = "cannot_message"
	// The message says nothing, or more than 1,000 characters.
	RefusedLength = "length"
	// The post shared is not there, or the viewer may not see it.
	RefusedPost = "post_not_found"
	// A name longer than 100 characters, or one for a chat of two.
	RefusedName = "name"
	// A chat of two, to which nobody is added and which has no name nor
	// invite link: a new chat is begun with everybody instead.
	RefusedDirect = "direct"
	// The chat would have more than 10 people in it.
	RefusedFull = "full"
	// The message answered is not in the chat, or the viewer cannot read it.
	RefusedReply = "reply_not_found"
	// What was sent as a reaction is not one emoji.
	RefusedEmoji = "emoji"
	// Somebody here who would be in a chat with people on other servers
	// has not turned on the fediverse.
	RefusedFederation = "not_federating"
	// A chat with people on other servers never becomes a group.
	RefusedRemote = "remote"
	// What Bluesky's app manages in a chat on Bluesky is not done here:
	// its people, its name and links, reactions; and a message there is
	// removed, never deleted (roadmap row 123, phase 5).
	RefusedBluesky = "bluesky"
	// Writing in a chat on Bluesky needs one's own Bluesky account,
	// connected with an app password that allows direct messages.
	RefusedBlueskyAccount = "bluesky_account"
	// The message could not reach the other network, and was not kept.
	RefusedNotSent = "not_sent"
	// Somebody on Bluesky is in a chat of two with the viewer alone: a
	// group with people there is made in Bluesky's app.
	RefusedBlueskyAlone = "bluesky_alone"
	// A timer for vanishing messages that is not one of those offered.
	RefusedVanish = "vanish"
)

var refusedDescriptions = map[string]string{
	RefusedPeople:         "somebody named is not a person here or on the fediverse",
	RefusedCannotMessage:  "somebody named does not take messages from the viewer",
	RefusedLength:         "a message has words, a post, photos, or some of each, and at most 1,000 characters",
	RefusedPost:           "the post is not there, or the viewer may not see it",
	RefusedName:           "a name has at most 100 characters, and a chat of two has none",
	RefusedDirect:         "a chat of two has nobody added to it, no name and no invite link",
	RefusedFull:           "a chat has at most 10 people in it",
	RefusedFederation:     "everybody here in a chat with people on other servers has turned on the fediverse",
	RefusedRemote:         "a chat with people on other servers never becomes a group",
	RefusedBluesky:        "a chat on Bluesky is managed in Bluesky's app, and a message in it is removed, not deleted",
	RefusedBlueskyAccount: "writing in a chat on Bluesky needs a Bluesky account connected with an app password that allows direct messages",
	RefusedNotSent:        "the message could not reach the other network, and was not kept",
	RefusedBlueskyAlone:   "somebody on Bluesky is written to in a chat of two, with nobody else",
	RefusedVanish:         "a chat's timer is 0 (off), 86400 (a day), 604800 (a week) or 2419200 (four weeks)",
}

func refuse(c echo.Context, status int, code string) error {
	return c.JSON(status, responses.Refusal{Error: code, Description: refusedDescriptions[code]})
}

func getViewer(c echo.Context) *an_entities.Viewer {
	return an_mw.GetViewer(c)
}

// limited counts one more against a limit, and says whether it is passed.
func (env *Env) limited(scope string, viewer *an_entities.Viewer, limit ratelimit.Limit) bool {
	if env.Limiter == nil {
		return false
	}
	exceeded, _ := ratelimit.Check(env.Limiter, scope, idString(viewer.ID), limit)
	return exceeded
}

// body checks and reads what a message says: its words, and the post it
// shares, which the viewer must be able to see. "" and nil, or a refusal.
// Its photos and voice note are checked apart (photosFor, voiceNoteFor),
// for they are the chat's; here only whether it has any, for then it needs
// no words.
func (env *Env) body(fields MessageFields, viewer *an_entities.Viewer) (entities.Body, string) {
	length := utf8.RuneCountInString(fields.Text)
	if length > constants.MaxLength || (length == 0 && fields.Post == nil && len(fields.Photos) == 0 && fields.VoiceNote == nil) {
		return entities.Body{}, RefusedLength
	}
	body := entities.Body{Text: fields.Text}
	if fields.Post != nil {
		post, err := env.Srv.MediaGRPC.Read(fields.Post.ID, viewer)
		if err != nil || post == nil || post.ID == 0 || !permissions.CanReadByID(env.Srv.GraphNodeGRPC, post.ID, viewer) {
			return entities.Body{}, RefusedPost
		}
		body.Post = &entities.SharedPost{ID: post.ID, Type: post.Type}
	}
	return body, ""
}

// chat is one the viewer is in, accepted or asked, and where they
// stand; 404 for anybody else, and for one they declined or left.
func (env *Env) chat(ctx context.Context, id int64, viewer *an_entities.Viewer) (*entities.Chat, *entities.Follower, int) {
	c, err := env.Chats.Read(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil, http.StatusNotFound
	}
	if err != nil {
		log.Println(err)
		return nil, nil, http.StatusInternalServerError
	}
	follower := c.Follower(viewer.ID)
	if follower == nil || (follower.State != constants.StateAccepted && follower.State != constants.StateRequest) {
		return nil, nil, http.StatusNotFound
	}
	return c, follower, 0
}

// ours is a chat the viewer is in or is asked to be, as chat is, or a chat
// of two they left or declined: there is only ever one chat between two
// people, kept with its history, and leaving it only takes it off their
// list. Reading it is theirs again, and writing in it brings it back.
func (env *Env) ours(ctx context.Context, id int64, viewer *an_entities.Viewer) (*entities.Chat, *entities.Follower, int) {
	c, err := env.Chats.Read(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil, http.StatusNotFound
	}
	if err != nil {
		log.Println(err)
		return nil, nil, http.StatusInternalServerError
	}
	follower := c.Follower(viewer.ID)
	if follower == nil {
		return nil, nil, http.StatusNotFound
	}
	switch follower.State {
	case constants.StateAccepted, constants.StateRequest:
	case constants.StateLeft, constants.StateDeclined:
		if !c.Direct {
			return nil, nil, http.StatusNotFound
		}
	default:
		return nil, nil, http.StatusNotFound
	}
	return c, follower, 0
}

// since is when a person began to read a chat: in a chat of several, when
// they joined it, for what was said before is the others' alone (2026-12-26); in a chat of two, its beginning, for there is only ever one,
// with its history.
func since(c *entities.Chat, person *an_entities.Viewer) time.Time {
	// A chat on Bluesky: a person comes into it here when their own
	// account first reads it, often long after they joined it there, so
	// the time they came in would hide their own past in it.
	if c.Direct || c.Network == constants.NetworkATProto {
		return time.Time{}
	}
	if f := c.Follower(person.ID); f != nil {
		return f.JoinedAt
	}
	return time.Now()
}

// relation is the graph's relation of a to b; nil when it cannot be read.
func (env *Env) relation(a, b int64) *an_entities.ActorRelation {
	rel, err := env.Srv.SocialgraphGRPC.Read(a, b)
	if err != nil {
		log.Printf("relation of %d to %d: %v", a, b, err)
		return nil
	}
	return rel
}

// hidden is who, in a chat of more than two, the viewer blocks:
// their messages are left out of what the viewer reads. In a chat
// of two a block stops it instead (MessageHandler.Add).
func (env *Env) hidden(c *entities.Chat, viewer *an_entities.Viewer) map[int64]bool {
	hidden := map[int64]bool{}
	if c.Direct {
		return hidden
	}
	for _, m := range c.Followers {
		if m.PersonID == viewer.ID {
			continue
		}
		if rel := env.relation(viewer.ID, m.PersonID); rel != nil && rel.IsBlocking {
			hidden[m.PersonID] = true
		}
	}
	return hidden
}

// open opens a message; nil when it cannot be, which is said in the log.
func (env *Env) open(c *entities.Chat, m *entities.Message) *MessageResponse {
	key, err := env.Keys.Key(c)
	if err != nil {
		log.Println(err)
		return nil
	}
	body, err := seal.Open(key, m)
	if err != nil {
		log.Println(err)
		return nil
	}
	return &MessageResponse{
		ID:          m.ID,
		ChatID:      m.ChatID,
		AuthorID:    m.AuthorID,
		Text:        body.Text,
		Post:        body.Post,
		Notice:      body.Notice,
		Keep:        body.Keep,
		VanishAfter: body.VanishAfter,
		CreatedAt:   m.CreatedAt,
		VanishAt:    vanishAt(m),
		ReplyTo:     replyOf(body),
		Photos:      photoRefs(body),
		VoiceNote:   voiceNoteRef(body),
	}
}

// seenPeople is everybody in some chats, read once for all of them: their
// nodes, and which of those from other servers are on a server that keeps
// messages encrypted.
type seenPeople struct {
	nodes  map[int64]*an_entities.AnahitaNode
	sealed map[int64]bool
}

// people reads everybody in these chats, with their pictures, and asks
// whose server keeps messages encrypted of those from elsewhere.
func (env *Env) people(list []*entities.Chat, viewer *an_entities.Viewer) seenPeople {
	ids := []int64{}
	remote := []int64{}
	seen := map[int64]bool{}
	for _, c := range list {
		for _, m := range c.Followers {
			if !seen[m.PersonID] {
				seen[m.PersonID] = true
				ids = append(ids, m.PersonID)
				if m.Remote {
					remote = append(remote, m.PersonID)
				}
			}
		}
	}
	byID := map[int64]*an_entities.AnahitaNode{}
	found := seenPeople{nodes: byID, sealed: env.sealed(remote)}
	if len(ids) == 0 {
		return found
	}
	nodes, err := env.Srv.ActorsGRPC.BatchRead(&libs_services.ActorGRPCBatchReadRequest{IDs: ids}, viewer)
	if err != nil {
		log.Println(err)
		return found
	}
	avatars := []an_entities.AnahitaNodeAvatarInterface{}
	for _, node := range nodes {
		byID[node.ID] = node
		avatars = append(avatars, node)
	}
	libs_services.BatchPresignAvatar(env.Srv.FilesGRPC, avatars)
	return found
}

// response is a chat as the viewer sees it.
func (env *Env) response(ctx context.Context, c *entities.Chat, viewer *an_entities.Viewer,
	people seenPeople) *ChatResponse {
	follower := c.Follower(viewer.ID)
	r := &ChatResponse{
		ID:          c.ID,
		Network:     c.Network,
		Direct:      c.Direct,
		Name:        c.Name,
		VanishAfter: c.VanishAfter,
		CreatedAt:   c.CreatedAt,
		Followers:   []*FollowerResponse{},
	}
	if follower != nil {
		r.State = follower.State
		r.Role = follower.Role
	}
	r.Avatar = env.avatarURLs(c)
	r.Group = groupSeen(c, viewer, time.Now().UTC())
	admin := c.IsAdmin(viewer.ID)
	if admin {
		r.InviteCode = c.InviteCode
	}
	for _, m := range c.Followers {
		if m.PersonID == viewer.ID || !constants.Present(m.State) {
			continue
		}
		if m.State == constants.StateAsking && !admin {
			continue
		}
		person := people.nodes[m.PersonID]
		if person == nil {
			person = &an_entities.AnahitaNode{ID: m.PersonID}
		}
		r.Followers = append(r.Followers, &FollowerResponse{
			ActorBrief: *responses.NewActorBrief(person),
			Role:       m.Role,
			State:      m.State,
			Sealed:     m.Remote && people.sealed[m.PersonID],
		})
	}

	// The newest message the viewer may see: past those of anybody they
	// block, in a chat of more than two.
	if c.LastMessageID > 0 {
		hidden := env.hidden(c, viewer)
		page, err := env.Chats.MessagesFor(ctx, viewer.ID, c.ID, 0, since(c, viewer), uint64(len(hidden)+1))
		if err != nil {
			log.Println(err)
		}
		for _, m := range page {
			if !hidden[m.AuthorID] {
				r.LastMessage = env.open(c, m)
				break
			}
		}
		at := c.LastMessageAt
		r.UpdatedAt = &at
		if follower != nil && c.LastMessageID > follower.LastReadID && r.LastMessage != nil && r.LastMessage.AuthorID != viewer.ID {
			r.Unread = true
		}
		if follower != nil {
			r.ReadMessageID = follower.LastReadID
		}
	}
	return r
}

// chatName is a name as given, trimmed, and whether it may be one.
func chatName(name string) (string, bool) {
	name = strings.TrimSpace(name)
	return name, utf8.RuneCountInString(name) <= constants.MaxNameLength
}

func idString(id int64) string {
	return "person:" + strconv.FormatInt(id, 10)
}
