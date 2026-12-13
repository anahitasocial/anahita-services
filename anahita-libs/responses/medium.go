package responses

import (
	"anahita-libs/constants"
	"anahita-libs/data/entities"
	"anahita-libs/timelines"
	"anahita-libs/videos"
	"time"
)

// MediumNodeItem is a post or a reply in a list.
type MediumNodeItem struct {
	// Its id.
	ID int64 `json:"id"`
	// What it is called on the server it came from, and that server, when it
	// came from another. Left out of everything made here.
	URI string `json:"uri,omitempty"`
	// The server it came from, when it came from another.
	OriginDomain string `json:"origin_domain,omitempty"`
	// What kind of post it is: `node.medium.text-service.note.v1` for a note,
	// and so on.
	Type string `json:"type"`
	// Its title, where it has one.
	Title string `json:"title,omitempty"`
	// Its short name, where it has one.
	Alias string `json:"alias,omitempty"`
	// Its words, as Markdown.
	Content string `json:"content,omitempty"`
	// When it was written.
	CreatedAt time.Time `json:"created_at,omitempty"`
	// The kind of file it holds, where it holds one.
	Mimetype string `json:"mimetype,omitempty"`
	// The language the author said it is written in. Left out when they did
	// not say.
	Language string `json:"language,omitempty"`
	// On a reply: the post or reply it answers, and the post at the top of
	// its thread. Left out on anything that is not a reply.
	ParentID int64 `json:"parent_id,omitempty"`
	// On a reply: the post at the top of its thread.
	RootID int64 `json:"root_id,omitempty"`
	// On a note that carries one: the preview of a link in it.
	LinkPreview *LinkPreview `json:"link_preview,omitempty"`
	// The cards of the pages it shows within its text, an article's or a
	// topic's: an address on a line of its own each.
	LinkPreviews []*LinkPreview `json:"link_previews,omitempty"`
	// On a photo post from another server whose pictures are no longer
	// stored here.
	MediaRemoved *MediaRemoved `json:"media_removed,omitempty"`
	// What a video post plays, or a post from elsewhere once its video was
	// copied here.
	Video *Video `json:"video,omitempty"`
	// What an audio post plays (roadmap row 137).
	Audio *Audio `json:"audio,omitempty"`
	// On a post from another network: the video or sound it carries, kept
	// there until somebody here plays it (roadmap rows 120 and 137).
	MediaElsewhere *Elsewhere `json:"media_elsewhere,omitempty"`
	// Its content warning, when it has one: shown in place of the post
	// until the reader chooses to see it.
	Warning *Warning `json:"warning,omitempty"`
	// That it is in its author's media library only, in their own list of
	// photos or videos, which alone lists it with the rest (roadmap row
	// 178).
	LibraryOnly bool `json:"library_only,omitempty"`
	// That it is a draft, seen by its author alone: in a list, their own
	// drafts (`?drafts=1`).
	Draft bool `json:"draft,omitempty"`
	// On a note that quotes a post: that post, or why it is not shown.
	Quote *QuoteEmbed `json:"quote,omitempty"`
	// The id of the post it quotes, whether or not it is shown.
	QuoteID int64 `json:"quote_id,omitempty"`
	// On a reply: removed, and kept as an empty placeholder because other
	// replies hang from it. It carries no text and no author.
	Deleted bool `json:"deleted,omitempty"`
	// On a reply: hidden from its thread. Sent only to somebody who may
	// show it again.
	Hidden bool `json:"hidden,omitempty"`
	// Who may see it: `public`, `registered`, `followers`, `leaders`,
	// `mutuals`, `admins` or `myself` (permissions.md).
	Access string `json:"access,omitempty"`
	// How many like it.
	LikesCount int64 `json:"likes_count"`
	// How many notes quote it.
	QuoteCount int64 `json:"quote_count"`
	// How many have reposted it.
	RepostCount int64 `json:"repost_count"`
	// How many replies are under it.
	CommentCount int64 `json:"comment_count"`
	// Whether the viewer likes it.
	IsLikedByViewer bool `json:"is_liked_by_viewer"`
	// Whether the viewer has saved it. Sent to them alone, like the rest
	// of what is said here about the viewer.
	IsSavedByViewer bool `json:"is_saved_by_viewer,omitempty"`
	// The viewer's word filters it matches where it is read, each with the
	// words of it the post has: folded, its pictures blurred, or, for
	// Hide, left out before it is sent (roadmap row 211 of anahita-web).
	// Sent to the viewer alone.
	Filtered []entities.FilterMatch `json:"filtered,omitempty"`
	// Whether the viewer has reposted it.
	IsRepostedByViewer bool `json:"is_reposted_by_viewer"`
	// Whether the viewer asked to be told of its replies (Follow post,
	// docs/notifications.md).
	IsSubscribedByViewer bool `json:"is_subscribed_by_viewer,omitempty"`
	// What the viewer may do with it, as on the post's own page: reply,
	// like, quote and the rest. Left out where a list does not say.
	Authorized *NodeAuthorized `json:"authorized,omitempty"`

	// Related Entities
	Author *Author `json:"author,omitempty"`
	// Which of a channel's admins wrote it, sent to its admins and the
	// server's administrators only: everybody else sees the channel alone.
	WrittenBy *Author `json:"written_by,omitempty"`
	// The profile it is on.
	Owner *Owner `json:"owner,omitempty"`

	// Media URLs
	Cover map[string]Image `json:"cover_urls,omitempty"`
	// A photo post's first picture, in each size there is: `square`,
	// `small`, `medium`, `large`, `original`.
	Portrait map[string]Image `json:"portrait_urls,omitempty"`
	// The images of a photo post, in order. The first is the one
	// portrait_urls shows.
	Files []*PhotoFile `json:"files,omitempty"`
	// On a collection: how many posts in it the viewer may see.
	ItemCount *uint64 `json:"item_count,omitempty"`
	// On a timeline: read newest first, its owner's choice; oldest first
	// when left out.
	NewestFirst bool `json:"newest_first,omitempty"`
	// On a post in a timeline's list of posts: its date and label there.
	Dated *entities.Dated `json:"dated,omitempty"`
	// On a post in a collection's list of posts: who put it in, when that
	// was neither the profile it is on nor whoever made the collection.
	AddedBy *Author `json:"added_by,omitempty"`

	// Its hashtags, in the order it was tagged. Only when asked for
	// (`include=tags`), and then an empty list for a post with none.
	Hashtags *[]PostHashtag `json:"hashtags,omitempty"`
	// Its locations, in the order it was tagged. As hashtags.
	Locations *[]PostLocation `json:"locations,omitempty"`
	// The profiles its text names, here or on other servers, in the
	// order named; a name that is nobody known here is left out. As
	// hashtags.
	Mentions *[]PostMention `json:"mentions,omitempty"`
}

// PostHashtag is a hashtag a post carries.
type PostHashtag struct {
	// The hashtag's id.
	ID int64 `json:"id"`
	// Its name, without the #.
	Name string `json:"name"`
}

// PostLocation is a location a post is tagged with.
type PostLocation struct {
	// The location's id.
	ID int64 `json:"id"`
	// Its name.
	Name string `json:"name"`
	// Its alias, in its address.
	Alias string `json:"alias"`
	// Where it is.
	Latitude  float64 `json:"latitude"`
	Longitude float64 `json:"longitude"`
}

// PostMention is a profile a post names.
type PostMention struct {
	// The profile's id.
	ID int64 `json:"id"`
	// Its name.
	Name string `json:"name"`
	// Its handle, without the @: a name here, name@server elsewhere in
	// the fediverse, or a Bluesky handle.
	Handle string `json:"handle"`
}

// MediumNode is a post or a reply, read on its own or answered with after a
// change.
type MediumNode struct {
	// Its id.
	ID int64 `json:"id"`
	// What it is called on the server it came from, and that server, when it
	// came from another. Left out of everything made here.
	URI string `json:"uri,omitempty"`
	// The server it came from, when it came from another.
	OriginDomain string `json:"origin_domain,omitempty"`
	// What kind of post it is: `node.medium.text-service.note.v1` for a note,
	// and so on.
	Type string `json:"type"`
	// Its title, where it has one.
	Title string `json:"title,omitempty"`
	// Its short name, where it has one.
	Alias string `json:"alias,omitempty"`
	// Its words, as Markdown.
	Content string `json:"content,omitempty"`
	// When it was written.
	CreatedAt time.Time `json:"created_at,omitempty"`
	// When it was last changed.
	UpdatedAt time.Time `json:"updated_at,omitempty"`
	// The kind of file it holds, where it holds one.
	Mimetype string `json:"mimetype,omitempty"`
	// The language it is written in, as its author said (`en`, `fa`).
	Language string `json:"language,omitempty"`
	// As on MediumNodeItem.
	ParentID int64 `json:"parent_id,omitempty"`
	// On a reply: the post at the top of its thread.
	RootID int64 `json:"root_id,omitempty"`
	// On a note that carries one: the preview of a link in it.
	LinkPreview *LinkPreview `json:"link_preview,omitempty"`
	// The cards of the pages it shows within its text, an article's or a
	// topic's: an address on a line of its own each.
	LinkPreviews []*LinkPreview `json:"link_previews,omitempty"`
	// On a photo post from another server whose pictures are no longer
	// stored here.
	MediaRemoved *MediaRemoved `json:"media_removed,omitempty"`
	// What a video post plays, or a post from elsewhere once its video was
	// copied here.
	Video *Video `json:"video,omitempty"`
	// What an audio post plays (roadmap row 137).
	Audio *Audio `json:"audio,omitempty"`
	// On a post from another network: the video or sound it carries, kept
	// there until somebody here plays it (roadmap rows 120 and 137).
	MediaElsewhere *Elsewhere `json:"media_elsewhere,omitempty"`
	// On a note that quotes a post: that post, or why it is not shown.
	Quote *QuoteEmbed `json:"quote,omitempty"`
	// The id of the post it quotes, whether or not it is shown.
	QuoteID int64 `json:"quote_id,omitempty"`
	// On a reply read on its own: the post at the top of its thread.
	Root *Parent `json:"root,omitempty"`
	// Who may quote this post, when its author has said: "anyone",
	// "followers" or "nobody". Left out when they have not, and their own
	// setting applies.
	QuotePolicy string `json:"quote_policy,omitempty"`
	// Whether whoever can see it may download what it holds. Sent on a post
	// that holds a file, for whoever may change it.
	AllowDownload *bool `json:"allow_download,omitempty"`
	// Its content warning, when it has one: shown in place of the post
	// until the reader chooses to see it.
	Warning *Warning `json:"warning,omitempty"`
	// That it is in its author's media library only: put up to be shown in
	// an article, and listed nowhere else.
	LibraryOnly bool `json:"library_only,omitempty"`
	// That it is a draft, an article or a topic still being written, seen
	// by its author alone.
	Draft bool `json:"draft,omitempty"`
	// How many people cite it, each once, never its author.
	CitationCount int64 `json:"citation_count"`
	// On a collection: how many posts in it the viewer may see.
	ItemCount *uint64 `json:"item_count,omitempty"`
	// On a timeline: read newest first, its owner's choice; oldest first
	// when left out.
	NewestFirst bool `json:"newest_first,omitempty"`
	// On a post in a timeline's list of posts: its date and label there.
	Dated *entities.Dated `json:"dated,omitempty"`
	// On a post in a collection's list of posts: who put it in, when that
	// was neither the profile it is on nor whoever made the collection.
	AddedBy *Author `json:"added_by,omitempty"`
	// On a reply: removed, and kept as an empty placeholder because other
	// replies hang from it. It carries no text and no author.
	Deleted bool `json:"deleted,omitempty"`
	// On a reply: hidden from its thread. Sent only to somebody who may
	// show it again.
	Hidden bool `json:"hidden,omitempty"`
	// Who may see it: `public`, `registered`, `followers`, `leaders`,
	// `mutuals`, `admins` or `myself` (permissions.md).
	Access string `json:"access,omitempty"`
	// How many times it has been read.
	ViewCount int64 `json:"view_count"`
	// How many like it.
	LikesCount int64 `json:"likes_count"`
	// How many notes quote it.
	QuoteCount int64 `json:"quote_count"`
	// How many have reposted it.
	RepostCount int64 `json:"repost_count"`
	// How many replies are under it.
	CommentCount int64 `json:"comment_count"`
	// Whether it takes replies at all.
	CommentStatus bool `json:"comment_status"`
	// Who may reply, as the author set it: "anyone", "nobody", or any of
	// "followers", "following" and "mentioned" joined by commas. Not on a
	// reply, which follows the post at the top of its thread.
	ReplyAccess string `json:"reply_access,omitempty"`
	// Whether it is pinned to the profile it is on, which it then leads.
	Pinned bool `json:"pinned"`
	// Whether it is shown: false when it has been disabled.
	Enabled bool `json:"enabled"`

	// Whether the viewer likes it.
	IsLikedByViewer bool `json:"is_liked_by_viewer"`
	// Whether the viewer has saved it. Sent to them alone, like the rest
	// of what is said here about the viewer.
	IsSavedByViewer bool `json:"is_saved_by_viewer,omitempty"`
	// The viewer's word filters it matches where it is read, each with the
	// words of it the post has: folded, its pictures blurred, or, for
	// Hide, left out before it is sent (roadmap row 211 of anahita-web).
	// Sent to the viewer alone.
	Filtered []entities.FilterMatch `json:"filtered,omitempty"`
	// Whether the viewer has reposted it.
	IsRepostedByViewer bool `json:"is_reposted_by_viewer"`
	// Whether the viewer asked to be told of its replies (Follow post,
	// docs/notifications.md).
	IsSubscribedByViewer bool `json:"is_subscribed_by_viewer,omitempty"`

	// Authorization Information
	Authorized *NodeAuthorized `json:"authorized,omitempty"`

	// Related Entities
	Author *Author `json:"author,omitempty"`
	// Which of a channel's admins wrote it, sent to its admins and the
	// server's administrators only: everybody else sees the channel alone.
	WrittenBy *Author `json:"written_by,omitempty"`
	// Who changed it last. Never on a channel's post, which its admins
	// change as the channel.
	Editor *Editor `json:"editor,omitempty"`
	// The profile it is on.
	Owner *Owner `json:"owner,omitempty"`

	// Media URLs
	Cover map[string]Image `json:"cover_urls,omitempty"`
	// A photo post's first picture, in each size there is: `square`,
	// `small`, `medium`, `large`, `original`.
	Portrait map[string]Image `json:"portrait_urls,omitempty"`
	// The images of a photo post, in order. The first is the one
	// portrait_urls shows.
	Files []*PhotoFile `json:"files,omitempty"`
}

type MediumNodeResponse struct{}

func (r *MediumNodeResponse) MapMediumNodeItem(node *entities.AnahitaNode) *MediumNodeItem {
	if node == nil {
		return nil
	}

	return &MediumNodeItem{
		Authorized: func() *NodeAuthorized {
			if node.Authorized != nil {
				return NewNodeAuthorized(node)
			}
			return nil
		}(),
		ID:                   node.ID,
		URI:                  node.URI,
		OriginDomain:         node.OriginDomain,
		Type:                 node.Type,
		Title:                node.Name,
		Alias:                node.Alias,
		Content:              node.Body,
		QuoteCount:           node.QuoteCount,
		CreatedAt:            node.CreatedAt,
		Mimetype:             node.Mimetype,
		Language:             node.Language,
		ParentID:             replyParent(node),
		RootID:               node.RootID,
		LinkPreview:          NewLinkPreview(node),
		LinkPreviews:         NewLinkPreviews(node),
		MediaRemoved:         NewMediaRemoved(node),
		Video:                NewVideo(node),
		Audio:                NewAudio(node),
		MediaElsewhere:       NewElsewhere(node),
		Warning:              NewWarning(node),
		LibraryOnly:          node.LibraryOnly,
		Draft:                node.Draft,
		Quote:                NewQuoteEmbed(node),
		QuoteID:              node.QuoteID,
		Deleted:              node.RootID > 0 && node.DeletedAt != nil,
		Hidden:               node.Hidden,
		Access:               node.Access,
		LikesCount:           node.LikesCount,
		IsLikedByViewer:      node.IsLikedByViewer,
		IsSubscribedByViewer: node.IsSubscribedByViewer,
		IsSavedByViewer:      node.IsSavedByViewer,
		Filtered:             node.Filtered,
		RepostCount:          node.RepostCount,
		IsRepostedByViewer:   node.IsRepostedByViewer,
		CommentCount:         node.CommentCount,
		Author: func() *Author {
			if node.Author != nil {
				return NewAuthor(node.Author)
			}
			return nil
		}(),
		WrittenBy: writtenByOf(node),
		Owner: func() *Owner {
			if node.Owner != nil {
				return NewOwner(node.Owner)
			}
			return nil
		}(),
		Cover: func() map[string]Image {
			if node.Cover != nil {
				return NewCover(node.Cover)
			}
			return nil
		}(),
		Portrait: func() map[string]Image {
			if node.Portrait != nil {
				return NewPortrait(node.Portrait)
			}
			return nil
		}(),
		Files:     NewPhotoFiles(node.Files),
		ItemCount: node.ItemCount,
		NewestFirst: node.Type == constants.NodeMediumTimelineEntityType &&
			timelines.NewestFirst(node.Meta),
		Dated:     node.Dated,
		AddedBy:   addedByOf(node),
		Hashtags:  postHashtags(node.Tags),
		Locations: postLocations(node.Tags),
		Mentions:  postMentions(node.Tags),
	}
}

// postHashtags, postLocations and postMentions are nil when the tags were
// not read, and an empty list when the post has none.
func postHashtags(tags *entities.PostTags) *[]PostHashtag {
	if tags == nil {
		return nil
	}
	out := make([]PostHashtag, 0, len(tags.Hashtags))
	for _, tag := range tags.Hashtags {
		out = append(out, PostHashtag{ID: tag.ID, Name: tag.Name})
	}
	return &out
}

func postLocations(tags *entities.PostTags) *[]PostLocation {
	if tags == nil {
		return nil
	}
	out := make([]PostLocation, 0, len(tags.Locations))
	for _, tag := range tags.Locations {
		out = append(out, PostLocation{
			ID:        tag.ID,
			Name:      tag.Name,
			Alias:     tag.Alias,
			Latitude:  tag.Latitude,
			Longitude: tag.Longitude,
		})
	}
	return &out
}

func postMentions(tags *entities.PostTags) *[]PostMention {
	if tags == nil {
		return nil
	}
	out := make([]PostMention, 0, len(tags.Mentions))
	for _, tag := range tags.Mentions {
		out = append(out, PostMention{ID: tag.ID, Name: tag.Name, Handle: tag.Alias})
	}
	return &out
}

func (r *MediumNodeResponse) MapMediumNode(node *entities.AnahitaNode) *MediumNode {
	if node == nil {
		return nil
	}

	return &MediumNode{
		ID:             node.ID,
		URI:            node.URI,
		OriginDomain:   node.OriginDomain,
		Type:           node.Type,
		Title:          node.Name,
		Alias:          node.Alias,
		Content:        node.Body,
		QuoteCount:     node.QuoteCount,
		CreatedAt:      node.CreatedAt,
		UpdatedAt:      node.UpdatedAt,
		Mimetype:       node.Mimetype,
		Language:       node.Language,
		ParentID:       replyParent(node),
		RootID:         node.RootID,
		LinkPreview:    NewLinkPreview(node),
		LinkPreviews:   NewLinkPreviews(node),
		MediaRemoved:   NewMediaRemoved(node),
		Video:          NewVideo(node),
		Audio:          NewAudio(node),
		MediaElsewhere: NewElsewhere(node),
		Quote:          NewQuoteEmbed(node),
		QuoteID:        node.QuoteID,
		Root:           NewRoot(node.Root),
		QuotePolicy:    node.QuotePolicy,
		AllowDownload:  allowDownloadOf(node),
		Warning:        NewWarning(node),
		LibraryOnly:    node.LibraryOnly,
		Draft:          node.Draft,
		CitationCount:  node.CitationCount,
		ItemCount:      node.ItemCount,
		NewestFirst: node.Type == constants.NodeMediumTimelineEntityType &&
			timelines.NewestFirst(node.Meta),
		Dated:                node.Dated,
		AddedBy:              addedByOf(node),
		Deleted:              node.RootID > 0 && node.DeletedAt != nil,
		Hidden:               node.Hidden,
		Access:               node.Access,
		LikesCount:           node.LikesCount,
		IsLikedByViewer:      node.IsLikedByViewer,
		IsSubscribedByViewer: node.IsSubscribedByViewer,
		IsSavedByViewer:      node.IsSavedByViewer,
		Filtered:             node.Filtered,
		RepostCount:          node.RepostCount,
		IsRepostedByViewer:   node.IsRepostedByViewer,
		CommentCount:         node.CommentCount,
		CommentStatus:        node.CommentStatus,
		ReplyAccess:          replyAccess(node),
		Pinned:               node.Pinned,
		ViewCount:            node.ViewCount,
		Authorized: func() *NodeAuthorized {
			if node.Authorized != nil {
				return NewNodeAuthorized(node)
			}
			return nil
		}(),
		Author: func() *Author {
			if node.Author != nil {
				return NewAuthor(node.Author)
			}
			return nil
		}(),
		WrittenBy: writtenByOf(node),
		Editor: func() *Editor {
			if node.Editor != nil && !ownedByChannel(node) {
				return NewEditor(node.Editor)
			}
			return nil
		}(),
		Owner: func() *Owner {
			if node.Owner != nil {
				return NewOwner(node.Owner)
			}
			return nil
		}(),
		Cover: func() map[string]Image {
			if node.Cover != nil {
				return NewCover(node.Cover)
			}
			return nil
		}(),
		Portrait: func() map[string]Image {
			if node.Portrait != nil {
				return NewPortrait(node.Portrait)
			}
			return nil
		}(),
		Files: NewPhotoFiles(node.Files),
	}
}

func (r *MediumNodeResponse) MapMediumNodeItems(nodes []*entities.AnahitaNode) []*MediumNodeItem {
	if nodes == nil {
		return nil
	}

	results := make([]*MediumNodeItem, 0, len(nodes))
	for _, node := range nodes {
		// Hidden by one of the viewer's word filters (roadmap row 211 of
		// anahita-web): counted in the page, and not sent.
		if entities.HiddenByFilter(node) {
			continue
		}
		results = append(results, r.MapMediumNodeItem(node))
	}
	return results
}

// replyParent is what a reply answers. A post that is not a reply reports
// none, even where an older kind of row used parent_id for something else.
func replyParent(node *entities.AnahitaNode) int64 {
	if node.RootID <= 0 {
		return 0
	}
	return node.ParentID
}

// replyAccess is who may reply to a post, as it is read. Nothing for a
// reply.
func replyAccess(node *entities.AnahitaNode) string {
	if node.RootID > 0 {
		return ""
	}

	return constants.EffectiveReplyAccess(node.ReplyAccess, node.CommentStatus)
}

// allowDownloadOf is a post's download switch, for a post that has one: a
// note has nothing to download and says nothing about it.
func allowDownloadOf(node *entities.AnahitaNode) *bool {
	if node == nil || (node.Type != constants.NodeMediumPhotoEntityType && node.Type != videos.NodeType) {
		return nil
	}
	allow := node.AllowDownload
	return &allow
}

// ownedByChannel says whether a post is a channel's, made by one of its
// admins as the channel: who wrote or changed it is not shown.
func ownedByChannel(node *entities.AnahitaNode) bool {
	return node.OwnerType == constants.NodeActorChannelEntityType ||
		(node.Owner != nil && node.Owner.Type == constants.NodeActorChannelEntityType)
}

// writtenByOf is the admin who wrote a channel's post, where it was read for
// the viewer (handlers.SetWrittenBy).
func addedByOf(node *entities.AnahitaNode) *Author {
	if node.AddedBy == nil || node.AddedBy.ID == 0 {
		return nil
	}
	return NewAuthor(node.AddedBy)
}

func writtenByOf(node *entities.AnahitaNode) *Author {
	if node.WrittenBy == nil || node.WrittenBy.ID == 0 {
		return nil
	}
	return NewAuthor(node.WrittenBy)
}
