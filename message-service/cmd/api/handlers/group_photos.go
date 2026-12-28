package handlers

import (
	"context"
	"fmt"
	"log"

	an_constants "anahita-libs/constants"
	an_entities "anahita-libs/data/entities"
	libs_services "anahita-libs/data/services"
	an_handlers "anahita-libs/handlers"
	"anahita-libs/images"
	"message/constants"
	"message/data/entities"
)

// A chat's photos as it becomes a group (plans/done/photos-in-messages.md, item
// 5): each message kept that has photos becomes a photo post, a reply its
// author owns, as a reply with pictures is. The group's posts are not
// sealed: each size is opened with the chat's key and stored where
// photo-service stores a post's, under the author, in the same sizes made
// the same way, so nothing needs making again. The sealed copies go with
// the chat, as its photos sweep.

// keptMessage is a message kept in the group: its words, and its photos.
type keptMessage struct {
	message *entities.Message
	body    string
	photos  []PhotoResponse
}

func hasPhotos(list []keptMessage) bool {
	for _, each := range list {
		if len(each.photos) > 0 {
			return true
		}
	}
	return false
}

// keptPhotos stores, opened, every size of the photos of the messages
// kept, and answers each message's images, by its id, with the paths
// stored, so that they can be deleted if the posts are not made. A photo
// no longer there is left out.
func (h *ChatHandler) keptPhotos(ctx context.Context, chat *entities.Chat, list []keptMessage) (map[int64][]*an_entities.PhotoFile, []string, error) {
	ids := []int64{}
	for _, each := range list {
		if len(each.photos) > 0 {
			ids = append(ids, each.message.ID)
		}
	}
	rows, err := h.Photos.Of(ctx, chat.ID, ids)
	if err != nil {
		return nil, nil, err
	}
	byID := map[int64]*entities.Photo{}
	for _, p := range rows {
		byID[p.ID] = p
	}

	files := map[int64][]*an_entities.PhotoFile{}
	var stored []string
	for _, each := range list {
		for _, ref := range each.photos {
			p := byID[ref.ID]
			if p == nil || p.MessageID != each.message.ID {
				continue
			}
			name, err := images.GenerateUniqueFilename(p.Mimetype)
			if err != nil {
				return nil, stored, err
			}
			portraits, err := photoOf(each.message.AuthorID).PortraitsFor(name)
			if err != nil {
				return nil, stored, err
			}
			for _, size := range constants.PhotoSizes {
				portrait, ok := portraits[size.Name]
				if !ok {
					return nil, stored, fmt.Errorf("photo %d: no %s size for a post", p.ID, size.Name)
				}
				content, err := h.openPhoto(chat, p, size.Name)
				if err != nil {
					return nil, stored, err
				}
				add := libs_services.NewFileRequest().Add
				add.Path = portrait.Url
				add.Content = content
				add.Mimetype = p.Mimetype
				add.Size = int64(len(content))
				if _, err := h.Srv.FilesGRPC.Add(add); err != nil {
					return nil, stored, fmt.Errorf("photo %d, %s: %w", p.ID, size.Name, err)
				}
				stored = append(stored, portrait.Url)
			}
			files[each.message.ID] = append(files[each.message.ID], &an_entities.PhotoFile{
				Filename: name,
				Mimetype: p.Mimetype,
				Width:    p.Width,
				Height:   p.Height,
				AltText:  ref.Description,
			})
		}
	}
	return files, stored, nil
}

// keptOwners reads the authors of the messages with photos, for whether
// their photo posts may be downloaded: as each says for a new post. One
// that cannot be read says no.
func (h *ChatHandler) keptOwners(list []keptMessage, viewer *an_entities.Viewer) map[int64]*an_entities.AnahitaNode {
	ids := []int64{}
	seen := map[int64]bool{}
	for _, each := range list {
		if id := each.message.AuthorID; len(each.photos) > 0 && !seen[id] {
			seen[id] = true
			ids = append(ids, id)
		}
	}
	owners := map[int64]*an_entities.AnahitaNode{}
	people, err := h.Srv.ActorsGRPC.BatchRead(&libs_services.ActorGRPCBatchReadRequest{IDs: ids}, viewer)
	if err != nil {
		log.Printf("reading the authors of photos kept: %v", err)
		return owners
	}
	for _, person := range people {
		owners[person.ID] = person
	}
	return owners
}

// photoOf is a photo post of a person's, as far as where its images are
// stored goes.
func photoOf(authorID int64) *an_entities.AnahitaNode {
	post := an_entities.NewAnahitaNode()
	post.Type = an_constants.NodeMediumPhotoEntityType
	post.Service = an_constants.PhotoServiceName
	post.OwnerID = authorID
	post.OwnerType = an_constants.NodeActorPersonEntityType
	return post
}

// keptParts are the group's posts, in order, and the images of those that
// are photo posts, by their place. The first message is the topic, which
// holds no images: if it has photos, they are a reply of its author's
// under it, sent when it was. A message whose photos are all gone keeps
// its words, or is left out.
func keptParts(group *an_entities.AnahitaNode, list []keptMessage, photos map[int64][]*an_entities.PhotoFile, owners map[int64]*an_entities.AnahitaNode) ([]*an_entities.AnahitaNode, map[int]libs_services.ThreadPartFiles) {
	var parts []*an_entities.AnahitaNode
	files := map[int]libs_services.ThreadPartFiles{}
	for _, each := range list {
		pics := photos[each.message.ID]
		first := len(parts) == 0
		if first {
			if each.body != "" || len(pics) > 0 {
				parts = append(parts, archived(group, each.message, each.body, true))
			}
			if len(pics) == 0 {
				continue
			}
			files[len(parts)] = libs_services.ThreadPartFiles{Files: pics}
			parts = append(parts, photoReply(each.message, "", pics, owners[each.message.AuthorID]))
			continue
		}
		if len(pics) > 0 {
			files[len(parts)] = libs_services.ThreadPartFiles{Files: pics}
			parts = append(parts, photoReply(each.message, each.body, pics, owners[each.message.AuthorID]))
			continue
		}
		if each.body != "" {
			parts = append(parts, archived(group, each.message, each.body, false))
		}
	}
	return parts, files
}

// photoReply is a message with photos as a reply of its author's: a photo
// post, its first image named on it for everything that shows one.
func photoReply(m *entities.Message, text string, pics []*an_entities.PhotoFile, owner *an_entities.AnahitaNode) *an_entities.AnahitaNode {
	post := archived(nil, m, text, false)
	post.Type = an_constants.NodeMediumPhotoEntityType
	post.Service = an_constants.PhotoServiceName
	post.Filename = pics[0].Filename
	post.Mimetype = pics[0].Mimetype
	post.AllowDownload = an_handlers.DefaultAllowDownload(nil, owner)
	return post
}
