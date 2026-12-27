package handlers

import (
	"context"
	"errors"
	"log"
	"net/http"
	"strings"
	"time"

	an_constants "anahita-libs/constants"
	an_entities "anahita-libs/data/entities"
	libs_services "anahita-libs/data/services"
	an_handlers "anahita-libs/handlers"
	"anahita-libs/permissions"
	"anahita-libs/posts"
	"anahita-libs/site"
	"message/constants"
	"message/data/entities"

	"github.com/labstack/echo/v4"
)

// RefusedGroupUnsuited is a group a chat cannot move into: not made for a
// chat, not its followers' alone, not the viewer's, or not new.
const RefusedGroupUnsuited = "group_unsuited"

// errUnopened is a message that could not be opened: the whole chat is
// kept, or nothing is.
var errUnopened = errors.New("a message could not be opened")

func init() {
	refusedDescriptions[RefusedGroupUnsuited] = "the group was not made by you for this chat, through POST /groups with `from_chat`, since it was asked"
}

// GroupMove moves a chat into the group an admin made for it, the last of
// the steps (plans/done/direct-messages.md, Part 3, item 17). The group is made
// as any is, by actor-service, with the rules that has; this keeps the
// messages, if they are kept, as a topic and its replies, makes the chat's
// admins the group's and its followers the group's, and deletes the chat.
//
// The messages go first: if they cannot be kept, nothing else is done, and
// the chat is as it was.
func (h *ChatHandler) GroupMove(c echo.Context) error {
	viewer := getViewer(c)
	req := &GroupMoveRequest{}
	if !an_handlers.Bound(c, req) {
		return c.NoContent(http.StatusBadRequest)
	}
	chat, status, refused := h.administered(c, req.ID)
	if status != 0 {
		return failed(c, status, refused)
	}
	if chat.GroupStage(time.Now().UTC()) != constants.GroupReady {
		return c.NoContent(http.StatusConflict)
	}

	group, err := h.Srv.ActorsGRPC.ReadOfType(req.GroupID, an_constants.NodeActorGroupEntityType, viewer)
	if err != nil || group == nil {
		log.Println(err)
		return c.NoContent(http.StatusNotFound)
	}
	if !suited(chat, group, viewer) {
		return refuse(c, http.StatusConflict, RefusedGroupUnsuited)
	}

	ctx := c.Request().Context()
	moved := &GroupMovedResponse{GroupID: group.ID}
	if chat.GroupKeep {
		topicID, err := h.keep(ctx, chat, group, viewer)
		if err != nil {
			log.Printf("chat %d: keeping its messages in group %d: %v", chat.ID, group.ID, err)
			return c.NoContent(http.StatusInternalServerError)
		}
		moved.TopicID = topicID
	}

	h.bringIn(chat, group, viewer)

	if err := h.Chats.Delete(ctx, chat.ID); err != nil {
		// The group is whole; the chat stays, and says it is ready still.
		log.Printf("chat %d: deleting it, now group %d: %v", chat.ID, group.ID, err)
		return c.NoContent(http.StatusInternalServerError)
	}
	h.discard(chat)
	return c.JSON(http.StatusOK, moved)
}

// suited says whether a chat may move into a group: one made for a chat,
// its followers' alone, made by the viewer since the chat was asked to
// become one, and followed by nobody but them yet.
func suited(chat *entities.Chat, group *an_entities.AnahitaNode, viewer *an_entities.Viewer) bool {
	return permissions.FromChat(group.Meta) &&
		group.Access == an_constants.AnahitaAccessFollowers &&
		group.CreatedBy == viewer.ID &&
		!group.CreatedAt.Before(chat.GroupAskedAt) &&
		group.FollowerCount <= 1
}

// keep writes the chat's messages in the group: the first a topic, the
// rest its replies, each its own author's, oldest first, in as few calls as
// the graph takes. Notices are left out, and so are the messages of anybody
// who took theirs out or is no longer in the chat. A post a message shared
// is kept as its address on this server, on a line of its own after the
// words, which a topic draws as the post itself and a reply as a link; it
// is read with each reader's own permissions, as in the chat, never
// copied. It answers the topic, 0 when nothing was left to keep. If a
// later part cannot be written, what was written is deleted.
func (h *ChatHandler) keep(ctx context.Context, chat *entities.Chat, group *an_entities.AnahitaNode, viewer *an_entities.Viewer) (int64, error) {
	kept := map[int64]bool{}
	for _, f := range chat.Followers {
		kept[f.PersonID] = f.State == constants.StateAccepted && !f.KeptOut
	}

	web := site.FromEnv().Web
	var parts []*an_entities.AnahitaNode
	var after int64
	for {
		page, err := h.Chats.MessagesAfter(ctx, chat.ID, after, time.Time{}, 200)
		if err != nil {
			return 0, err
		}
		for _, m := range page {
			after = m.ID
			if !kept[m.AuthorID] {
				continue
			}
			opened := h.open(chat, m)
			if opened == nil {
				return 0, errUnopened
			}
			if opened.Notice != "" {
				continue
			}
			body := keptBody(opened.Text, opened.Post, web)
			if body == "" {
				continue
			}
			parts = append(parts, archived(group, m, body, len(parts) == 0))
		}
		if len(page) < 200 {
			break
		}
	}
	if len(parts) == 0 {
		return 0, nil
	}

	var made []int64
	undo := func() {
		for i := len(made) - 1; i >= 0; i-- {
			if err := h.Srv.MediaGRPC.Delete(made[i], viewer); err != nil {
				log.Printf("chat %d: deleting post %d kept from it: %v", chat.ID, made[i], err)
			}
		}
	}
	var topicID int64
	for len(parts) > 0 {
		n := min(len(parts), an_constants.ArchivePartsMax)
		written, err := h.Srv.MediaGRPC.AddArchive(topicID, parts[:n], viewer)
		if err != nil {
			undo()
			return 0, err
		}
		for _, w := range written {
			made = append(made, w.ID)
		}
		if topicID == 0 && len(written) > 0 {
			topicID = written[0].ID
		}
		parts = parts[n:]
	}
	return topicID, nil
}

// keptBody is what a message says in the group: its words, and the address
// of the post it shared on a line of its own, as an address is embedded
// (anahita-libs/embeds). `web` makes an address of the web app.
func keptBody(words string, post *entities.SharedPost, web func(string) string) string {
	text := strings.TrimSpace(words)
	if post == nil || post.ID <= 0 {
		return text
	}
	address := web(posts.Page(post.Type, post.ID))
	if text == "" {
		return address
	}
	return text + "\n\n" + address
}

// archived is one message as a post of the group: the first a topic the
// group owns, named for it, its followers' alone and answered by nobody;
// the others replies their authors own. Each keeps when it was sent.
func archived(group *an_entities.AnahitaNode, m *entities.Message, text string, first bool) *an_entities.AnahitaNode {
	post := an_entities.NewAnahitaNode()
	post.Service = an_constants.TextService
	post.Body = text
	post.Enabled = true
	post.CreatedBy = m.AuthorID
	post.ModifiedBy = m.AuthorID
	post.CreatedAt = m.CreatedAt
	if first {
		post.Type = posts.TopicType
		post.Name = group.Name
		post.OwnerID = group.ID
		post.OwnerType = group.Type
		post.Access = an_constants.AnahitaAccessFollowers
		an_handlers.SetReplyAccess(post, an_constants.ReplyAccessNobody)
		post.Meta = permissions.WithFromChat(post.Meta)
		return post
	}
	post.Type = an_constants.NodeMediumNoteEntityType
	post.OwnerID = m.AuthorID
	post.OwnerType = an_constants.NodeActorPersonEntityType
	post.CommentStatus = false
	return post
}

// bringIn makes the chat's admins the group's, and its followers follow
// it, quietly: they knew a day ahead. The viewer is both already. What
// cannot be done is said in the log, and the rest is done all the same.
func (h *ChatHandler) bringIn(chat *entities.Chat, group *an_entities.AnahitaNode, viewer *an_entities.Viewer) {
	ids := []int64{}
	for _, f := range chat.Followers {
		if f.State == constants.StateAccepted && f.PersonID != viewer.ID {
			ids = append(ids, f.PersonID)
		}
	}
	if len(ids) == 0 {
		return
	}
	people, err := h.Srv.ActorsGRPC.BatchRead(&libs_services.ActorGRPCBatchReadRequest{IDs: ids}, viewer)
	if err != nil {
		log.Printf("chat %d: reading its followers for group %d: %v", chat.ID, group.ID, err)
		return
	}
	for _, person := range people {
		follow := libs_services.NewSocialgraphFollowRequest().Add
		follow.Source = person
		follow.Target = group
		follow.Viewer = viewer
		follow.Quiet = true
		if err := h.Srv.SocialgraphFollowGRPC.Add(follow); err != nil {
			log.Printf("chat %d: %d following group %d: %v", chat.ID, person.ID, group.ID, err)
		}
		if chat.IsAdmin(person.ID) {
			if _, err := h.Srv.ActorAdminsGRPC.Add(group, person, viewer); err != nil {
				log.Printf("chat %d: %d an admin of group %d: %v", chat.ID, person.ID, group.ID, err)
			}
		}
	}
}
