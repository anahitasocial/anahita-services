package handlers

import (
	"context"
	"strings"

	"anahita-libs/constants"
	"anahita-libs/data/entities"
	"anahita-libs/data/services"
	"anahita-libs/permissions"
	"atproto/bsky"
)

// mentioned says who the names in a post are on Bluesky, for the post
// written there (roadmap row 199):
//
//  1. a Bluesky handle, `@ana.bsky.social`, is that account, by its DID:
//     kept here, or asked of Bluesky, as a lookup is;
//  2. somebody here is their own Bluesky account when their posts go
//     there already, the account they connected and that works, and when
//     they let the author mention them (permissions.CanMention): nothing
//     is said of them that they have not made public;
//  3. somebody on the fediverse, whom Bluesky has no account for, is a
//     link to this server's page for them, which every reader can open
//     and which leads on to their own.
//
// Anybody else stays words. Each name is asked about once a post.
func (h *Handlers) mentioned(ctx context.Context, note *entities.AnahitaNode) func(entities.Mention) bsky.Mentioned {
	seen := map[string]bsky.Mentioned{}
	return func(mention entities.Mention) bsky.Mentioned {
		key := strings.ToLower(mention.User + "@" + mention.Host)
		if found, ok := seen[key]; ok {
			return found
		}
		var found bsky.Mentioned
		switch {
		case mention.IsBluesky():
			found.DID = h.blueskyAccount(ctx, strings.ToLower(mention.User))
		case mention.IsLocal(h.Site.Domain):
			found.DID = h.ownAccount(note, strings.ToLower(mention.User))
		default:
			found.Page = h.Site.Web("/@" + strings.ToLower(mention.User) + "@" + mention.Host)
		}
		seen[key] = found
		return found
	}
}

// blueskyAccount is the DID of a Bluesky handle: of the account kept here
// by it, or as Bluesky answers for it now. "" for none, or one refused.
func (h *Handlers) blueskyAccount(ctx context.Context, handle string) string {
	if !bsky.ValidHandle(handle) || h.refused(handle) {
		return ""
	}
	if h.Nodes != nil {
		req := services.NewGraphNodeRequest().ReadByAlias
		req.Alias = handle
		req.NodeType = constants.NodeActorATProtoPersonEntityType
		if known, err := h.Nodes.ReadByAlias(req); err == nil && known != nil && known.ID > 0 {
			if did := strings.TrimPrefix(known.URI, "at://"); did != known.URI && bsky.ValidDID(did) && !h.refusedAccount(did) {
				return did
			}
		}
	}
	if h.Bluesky == nil {
		return ""
	}
	profile, _ := h.find(ctx, handle)
	if profile == nil || !bsky.ValidDID(profile.DID) {
		return ""
	}
	return profile.DID
}

// ownAccount is the DID of the Bluesky account of somebody here, a person
// or a channel, when their posts go there and the note's author may
// mention them. "" otherwise.
func (h *Handlers) ownAccount(note *entities.AnahitaNode, alias string) string {
	if h.Nodes == nil || h.Accounts == nil || !h.canWrite() {
		return ""
	}
	var named *entities.AnahitaNode
	for _, kind := range []string{constants.NodeActorPersonEntityType, constants.NodeActorChannelEntityType} {
		req := services.NewGraphNodeRequest().ReadByAlias
		req.Alias = alias
		req.NodeType = kind
		if found, err := h.Nodes.ReadByAlias(req); err == nil && found != nil && found.ID > 0 {
			named = found
			break
		}
	}
	if named == nil || !named.Enabled {
		return ""
	}

	account, err := h.Accounts.Read(named.ID)
	if err != nil || account == nil || account.BrokenAt != nil || !bsky.ValidDID(account.DID) {
		return ""
	}

	author := entities.NewViewer()
	author.ID = note.GetAuthorID()
	if writer, err := h.Nodes.Read(author.ID); err == nil && writer != nil {
		author.PersonType = writer.PersonType
	}
	var relation *entities.ActorRelation
	if named.Type == constants.NodeActorPersonEntityType && named.ID != author.ID {
		if h.Relations == nil {
			return ""
		}
		relations, err := h.Relations.Browse([]int64{named.ID}, author.ID)
		if err != nil {
			return ""
		}
		relation = relations[named.ID]
	}
	if !permissions.CanMention(named, author, relation) {
		return ""
	}
	return account.DID
}
