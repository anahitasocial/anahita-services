package handlers

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"activitypub/ap"
	"activitypub/data/repositories"
	"anahita-libs/constants"
	"anahita-libs/data/entities"
	"anahita-libs/data/services"
	"anahita-libs/federation"
	"anahita-libs/permissions"

	"anahita-libs/videos"
	"github.com/labstack/echo/v4"
	"google.golang.org/grpc/status"
	"html"
	"regexp"
)

// Posts going out.
//
// WHAT GOES OUT CANNOT BE CALLED BACK, so the rule for what does is narrow
// and is asked every time, of the post as it is now:
//
//   - a note or a photo post, written here, by somebody who is on the
//     fediverse. A photo post is sent as a note with its pictures;
//   - on their own profile, or in a group (roadmap row 73): one of another
//     server, or one here that is on the fediverse, which repeats it; not
//     on somebody else's;
//   - open to everybody: not to members, not to followers;
//   - or a reply in a thread that is open to everybody, to something other
//     servers can see: see answers;
//   - not hidden, and not removed;
//   - and a visitor may see it, by the graph's own reckoning.
//
// A post that stops being all of these after it went out is taken back from
// the servers that have it, as far as they will.

// goesOut says whether a post is one that other servers are told of, and
// who wrote it; and for a reply, what it answers. A quote goes out only
// where what it quotes is (roadmap row 162): see quoteStaysHere.
func (h *Handlers) goesOut(note *entities.AnahitaNode) (*entities.AnahitaNode, *answer) {
	author, answering := h.goesOutAsPost(note)
	if author == nil || h.quoteStaysHere(note) {
		return nil, nil
	}
	return author, answering
}

// goesOutAsPost is goesOut by what a post is, whatever it quotes.
func (h *Handlers) goesOutAsPost(note *entities.AnahitaNode) (*entities.AnahitaNode, *answer) {
	if note == nil || note.ID == 0 || note.UUID == "" || note.IsRemote() {
		return nil, nil
	}
	// A note, or a photo or video post, which other servers are sent as a
	// note with its pictures or its video. A video post with no video yet
	// is not one.
	isPhoto := note.Type == constants.NodeMediumPhotoEntityType
	isVideo := note.Type == videos.NodeType && videos.FromMeta(note.Meta) != nil
	// An audio post, as a note with its sound (roadmap row 137).
	isVideo = isVideo || (note.Type == videos.AudioNodeType && videos.AudioFromMeta(note.Meta) != nil)
	// An article, as an Article. A topic stays here (2026-10-17).
	isArticle := note.Type == constants.NodeMediumArticleEntityType
	// A collection of posts, as an OrderedCollection (roadmap row 66).
	isArticle = isArticle || isCollection(note)
	if (note.Type != constants.NodeMediumNoteEntityType && !isPhoto && !isVideo && !isArticle) || !note.Enabled || note.DeletedAt != nil || note.Hidden {
		return nil, nil
	}
	// In its author's media library only: shown within an article here,
	// and announced to nobody.
	if note.LibraryOnly {
		return nil, nil
	}
	// A draft, an article or a collection still being made: seen by its
	// author alone, and sent when it is published, as made then.
	if note.Draft {
		return nil, nil
	}
	// Somebody's own post, on their own profile; a channel's, made of its
	// feed, is the channel's on both counts. Or a post in a group of another
	// server, owned by the group and written by them, while the group's
	// server is not refused. Or a post in a group here that is on the
	// fediverse, a collection aside: the group repeats what is posted in it.
	if note.CreatedBy <= 0 {
		return nil, nil
	}
	if note.OwnerID != note.CreatedBy {
		inGroupElsewhere := note.OwnerType == constants.NodeActorActivityPubGroupEntityType && h.remoteGroup(note.OwnerID) != nil
		inGroupHere := note.OwnerType == constants.NodeActorGroupEntityType && !isCollection(note) && h.groupHereOf(note) != nil
		if !inGroupElsewhere && !inGroupHere {
			return nil, nil
		}
	}

	// A reply says nothing of its own about who may read it: its thread
	// does. And it goes out only when what it answers is something other
	// servers can see.
	var answering *answer
	if note.ParentID > 0 || note.RootID > 0 {
		if answering = h.answers(note); answering == nil {
			return nil, nil
		}
	} else if note.Access != constants.AnahitaAccessPublic {
		return nil, nil
	}

	author, err := h.Nodes.Read(note.CreatedBy)
	if err != nil || h.federating(author) == nil {
		return nil, nil
	}
	if !permissions.CanReadByID(h.Nodes, note.ID, entities.NewViewer()) {
		return nil, nil
	}
	return author, answering
}

// answer is what a reply answers, as it is known between servers.
type answer struct {
	// The address of what is answered.
	ID string
	// Whoever wrote it, when they are on another server: their address,
	// what they are called, and where they are written to.
	Actor  string
	Handle string
	Inbox  string
}

// answers finds what a reply answers, or nil when the reply is not one
// that goes out: its thread is not open to everybody, or what it answers
// is nothing other servers have.
//
// What other servers have is a note that came from one of them, or a note
// here that itself went out. So a thread of somebody's own notes goes out
// whole, each on the heels of the one before, and a reply under a note
// that stayed here stays here too.
func (h *Handlers) answers(reply *entities.AnahitaNode) *answer {
	if reply.ParentID <= 0 || reply.RootID <= 0 {
		return nil
	}

	root, err := h.Nodes.Read(reply.RootID)
	if err != nil || root == nil || root.ID == 0 || !root.Enabled || root.Access != constants.AnahitaAccessPublic {
		return nil
	}

	parent := root
	if reply.ParentID != reply.RootID {
		if parent, err = h.Nodes.Read(reply.ParentID); err != nil || parent == nil || parent.ID == 0 {
			return nil
		}
	}
	if !parent.Enabled || parent.DeletedAt != nil || !(isPost(parent) || isCollection(parent)) {
		return nil
	}

	if !parent.IsRemote() {
		sent, err := h.Objects.Read(parent.ID)
		if err != nil || sent == nil {
			return nil
		}
		// A collection is answered at its announcement, the post every
		// server was sent of it, so that a server that shows no
		// collection shows the reply under that post (decision 55).
		if isCollection(parent) {
			return &answer{ID: h.addresses.CollectionAnnouncement(sent.UUID)}
		}
		return &answer{ID: h.addresses.Note(sent.UUID)}
	}

	// From another server: whoever wrote it is told.
	if h.Blocks != nil && h.Blocks.IsBlocked(hostOf(parent.URI)) {
		return nil
	}
	// A post from elsewhere in a group here is the group's, which is
	// nobody's elsewhere: whoever wrote it is answered, and the group
	// repeats the reply (roadmap row 73).
	answered := parent.OwnerID
	if parent.OwnerType == constants.NodeActorGroupEntityType {
		answered = parent.CreatedBy
	}
	kept, err := h.Actors.ReadByNode(answered)
	if err != nil || kept == nil {
		return nil
	}
	// In a group of another server, whoever wrote it is answered, and the
	// group is sent the reply, to repeat it as Lemmy and Pixelfed do (roadmap
	// row 73).
	writerKept := kept
	if parent.OwnerType == constants.NodeActorActivityPubGroupEntityType && parent.CreatedBy != parent.OwnerID {
		if writerKept, err = h.Actors.ReadByNode(parent.CreatedBy); err != nil || writerKept == nil {
			return nil
		}
	}
	writer, err := h.Nodes.Read(writerKept.NodeID)
	if err != nil || writer == nil || writer.Alias == "" {
		return nil
	}

	return &answer{ID: parent.URI, Actor: writerKept.URI, Handle: "@" + writer.Alias, Inbox: inboxOf(kept)}
}

// inboxOf is where somebody of another server is written to: their server's
// shared inbox, or their own.
func inboxOf(kept *repositories.RemoteActor) string {
	if kept.SharedInbox != "" {
		return kept.SharedInbox
	}
	return kept.Inbox
}

// remoteGroup is the group of another server with that id, or nil, also
// when its server is refused.
func (h *Handlers) remoteGroup(id int64) *entities.AnahitaNode {
	if id <= 0 {
		return nil
	}
	group, err := h.Nodes.Read(id)
	if err != nil || group == nil || !group.IsRemoteGroup() {
		return nil
	}
	if h.Blocks != nil && h.Blocks.IsBlocked(hostOf(group.URI)) {
		return nil
	}
	return group
}

// groupOf is the group of another server a post is in, or nil: the group
// that owns it, or, for a reply, the one that owns its thread.
func (h *Handlers) groupOf(note *entities.AnahitaNode) *entities.AnahitaNode {
	if note.OwnerType == constants.NodeActorActivityPubGroupEntityType {
		return h.remoteGroup(note.OwnerID)
	}
	if note.RootID <= 0 {
		return nil
	}
	root, err := h.Nodes.Read(note.RootID)
	if err != nil || root == nil || root.OwnerType != constants.NodeActorActivityPubGroupEntityType {
		return nil
	}
	return h.remoteGroup(root.OwnerID)
}

// How long a photo post's pictures are waited for before it is left to the
// sweep. A variable, so that tests do not wait.
var picturesWait = 2 * time.Second

func (h *Handlers) hasPictures(postID int64) bool {
	files, err := h.PhotoFiles.BrowsePhotoFiles([]int64{postID})
	return err == nil && len(files) > 0
}

// Locations reads what a post is tied to in the graph: here, the locations
// it was tagged with.
type Locations interface {
	BrowseConnectionNodes(req *services.GraphBrowseConnectionNodesRequest) ([]*entities.AnahitaNode, uint64, error)
}

// placesOf is the locations a post was tagged with, the first chosen first,
// as the Places it goes out with (roadmap row 82, part 3b). Read as a super
// administrator would, the post having been judged to go out already.
func (h *Handlers) placesOf(post *entities.AnahitaNode) []federation.Place {
	if h.Locations == nil {
		return nil
	}
	viewer := entities.NewViewer()
	viewer.PersonType = constants.PersonTypeSuperAdmin
	found, _, err := h.Locations.BrowseConnectionNodes(&services.GraphBrowseConnectionNodesRequest{
		NodeId:      post.ID,
		EdgeType:    constants.EdgeTagLocationType,
		Direction:   constants.GraphQueryDirectionInbound,
		Hops:        1,
		Limit:       uint64(constants.MaxLocationsOfAPost),
		Ordering:    constants.OrderingConnected,
		OrderingDir: constants.DirAsc,
		Viewer:      viewer,
	})
	if err != nil {
		log.Printf("post %d: reading its locations: %v", post.ID, err)
		return nil
	}
	places := []federation.Place{}
	for _, location := range found {
		if location == nil || location.Type != constants.NodeBaseLocationEntityType {
			continue
		}
		if location.GeoLatitude == 0 && location.GeoLongitude == 0 {
			continue
		}
		places = append(places, federation.Place{
			Name:      location.Name,
			Latitude:  location.GeoLatitude,
			Longitude: location.GeoLongitude,
			URL:       h.addresses.LocationPage(location.ID, location.Alias),
		})
	}
	return places
}

// PeopleTags reads who is tagged in a post.
type PeopleTags interface {
	BatchReadByFilters(req *services.GraphEdgeBatchReadByFiltersRequest) ([]*entities.AnahitaEdge, error)
}

// peopleIn is who is in a photo or a video, their tags approved (roadmap
// row 103), as the Mentions it goes out with: only somebody whose profile
// is on the fediverse (federating), as for a name in a post's words, so a
// tag tells another server of nobody who has not chosen to be known there.
func (h *Handlers) peopleIn(post *entities.AnahitaNode) []federation.Named {
	if h.PeopleTags == nil || (post.Type != constants.NodeMediumPhotoEntityType && post.Type != videos.NodeType) {
		return nil
	}
	req := services.NewGraphEdgeRequest().BatchReadByFilters
	req.Types = []string{constants.EdgeTagPersonType}
	req.NodeBID = post.ID
	req.Ordering = "created_at"
	req.OrderingDir = "asc"
	edges, err := h.PeopleTags.BatchReadByFilters(req)
	if err != nil {
		log.Printf("post %d: reading who is in it: %v", post.ID, err)
		return nil
	}
	// Read together, in the order they were tagged (roadmap row 170).
	var ids []int64
	for _, edge := range edges {
		if edge.Meta == constants.TagApproved {
			ids = append(ids, edge.NodeAID)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	people, err := h.Nodes.BatchRead(&services.GraphNodeBatchReadRequest{IDs: ids, Viewer: entities.NewViewer()})
	if err != nil {
		log.Printf("post %d: reading who is in it: %v", post.ID, err)
		return nil
	}
	var named []federation.Named
	for _, person := range people {
		if person == nil || h.federating(person) == nil {
			continue
		}
		named = append(named, federation.Named{
			Name: "@" + person.Alias + "@" + h.addresses.Site.Domain,
			Href: h.addresses.Actor(person.UUID),
		})
	}
	return named
}

// described is a note as other servers are sent it, a reply with what it
// answers.
func (h *Handlers) described(note, author *entities.AnahitaNode, answering *answer) *ap.Note {
	links := h.linksFor(note.Body)
	sent := ap.NewNote(h.addresses, note, author, links)
	if note.Type == constants.NodeMediumArticleEntityType {
		sent.AsArticle(h.addresses, note, articleSummary(note, links))
	}
	if answering != nil {
		sent.Answering(answering.ID, answering.Actor, answering.Handle)
	}
	// Where it is, as its author chose: the first as its location, all
	// in its tags.
	if places := h.placesOf(note); len(places) > 0 {
		sent.WithPlaces(places)
	}
	// Who is in it, named beside the words as mentioned, which is what has
	// their followers' servers know whose picture it is.
	sent.WithPeople(h.peopleIn(note))
	// The group it is in, as its audience: one of another server, or one
	// here on the fediverse.
	if group := h.groupOf(note); group != nil {
		sent.InGroup(group.URI, "@"+group.Alias)
	} else if group := h.groupHereOf(note); group != nil {
		sent.InGroup(h.addresses.Actor(group.UUID), "@"+group.Alias+"@"+h.addresses.Site.Domain)
	}
	// A photo post goes with its pictures, each at an address of this
	// installation's that leads to it for as long as the post goes out.
	if note.Type == constants.NodeMediumPhotoEntityType && h.PhotoFiles != nil {
		if files, err := h.PhotoFiles.BrowsePhotoFiles([]int64{note.ID}); err == nil {
			sent.WithPictures(h.addresses, note, files)
		}
	}
	// A video post goes with its video, at a size other servers take, and
	// its title above its words, since a note has no title of its own.
	if note.Type == videos.NodeType {
		if video := videos.FromMeta(note.Meta); video != nil {
			if file := video.Shared(ap.VideoMax); file != nil {
				sent.WithVideo(h.addresses, note, video, file)
				sent.WithCaptions(h.addresses, note, video)
			}
		}
		if title := strings.TrimSpace(note.Name); title != "" {
			sent.Content = "<p>" + html.EscapeString(title) + "</p>" + sent.Content
		}
	}
	// An audio post goes with its sound and its cover, its title above its
	// words as a video's is.
	if note.Type == videos.AudioNodeType {
		sent.WithAudio(h.addresses, note, videos.AudioFromMeta(note.Meta))
		if title := strings.TrimSpace(note.Name); title != "" {
			sent.Content = "<p>" + html.EscapeString(title) + "</p>" + sent.Content
		}
	}
	// The post it quotes, as a quote between servers or by a line that
	// leads to it, and who may quote it (roadmap row 156).
	h.withQuote(sent, note, author)
	// Its content warning, once what it carries is known.
	return sent.WithWarning(note)
}

// quotedAddress is where a post that quotes leads to the post it quotes,
// or nothing: see federation.QuotedAddress.
func (h *Handlers) quotedAddress(note *entities.AnahitaNode) string {
	if note == nil || note.QuoteID <= 0 {
		return ""
	}
	quoted, err := h.Nodes.Read(note.QuoteID)
	if err != nil || quoted == nil {
		return ""
	}
	public := permissions.CanReadByID(h.Nodes, quoted.ID, entities.NewViewer())
	return federation.QuotedAddress(quoted, public, h.addresses.Site.Web)
}

// Video sends a server that asks for a video post's file to where it is,
// and VideoPoster to its poster: signed addresses in storage, good for a
// short while. Only of a post that goes out, asked each time, as a picture
// is.
func (h *Handlers) Video(c echo.Context) error {
	return h.videoFile(c, func(meta []byte) string {
		// An audio post's sound is sent from here too (roadmap row 137).
		if audio := videos.AudioFromMeta(meta); audio != nil {
			return audio.Key
		}
		if file := videos.FromMeta(meta).Shared(ap.VideoMax); file != nil {
			return file.Key
		}
		return ""
	})
}

// Recording sends a server that asks for one of an audio album's
// recordings to where it is (roadmap row 205 of anahita-web), as Video
// does for its first.
func (h *Handlers) Recording(c echo.Context) error {
	position, err := strconv.Atoi(c.Param("position"))
	if err != nil || position < 0 {
		return c.NoContent(http.StatusNotFound)
	}
	return h.videoFile(c, func(meta []byte) string {
		if audio := videos.AudioFromMeta(meta); audio != nil && position < len(audio.Album) {
			return audio.Album[position].Key
		}
		return ""
	})
}

// Captions sends a server that asks for one of a video post's tracks to
// where it is (roadmap row 231 of anahita-web), by the file it is kept in:
// "3.vtt".
func (h *Handlers) Captions(c echo.Context) error {
	name := "captions-" + c.Param("file")
	return h.videoFile(c, func(meta []byte) string {
		if video := videos.FromMeta(meta); video != nil {
			if caption, ok := videos.CaptionByFile(video.Captions, name); ok {
				return caption.Key
			}
		}
		return ""
	})
}

func (h *Handlers) VideoPoster(c echo.Context) error {
	return h.videoFile(c, func(meta []byte) string {
		if audio := videos.AudioFromMeta(meta); audio != nil {
			return audio.Cover
		}
		if video := videos.FromMeta(meta); video != nil {
			return video.Poster
		}
		return ""
	})
}

func (h *Handlers) videoFile(c echo.Context, keyOf func(meta []byte) string) error {
	uuid := c.Param("uuid")
	if !uuidShape.MatchString(uuid) || h.Files == nil {
		return c.NoContent(http.StatusNotFound)
	}
	if ok, _ := h.siteFederates(); !ok {
		return c.NoContent(http.StatusNotFound)
	}
	post, err := h.Nodes.ReadByUUID(uuid)
	if err != nil || post == nil || !videos.IsOurs(post.Type) {
		return c.NoContent(http.StatusNotFound)
	}
	if author, _ := h.goesOut(post); author == nil {
		return c.NoContent(http.StatusNotFound)
	}
	key := keyOf(post.Meta)
	if key == "" {
		return c.NoContent(http.StatusNotFound)
	}

	request := services.NewFileRequest().Presign
	request.Path = key
	address, err := h.Files.Presign(request)
	if err != nil || address == "" {
		return c.NoContent(http.StatusNotFound)
	}
	c.Response().Header().Set("Cache-Control", "public, max-age=180")
	return c.Redirect(http.StatusFound, address)
}

// Picture sends a server that asks for one of a photo post's pictures to
// where it is: a signed address in storage, good for a short while. Only a
// picture of a post that goes out, which is asked each time, so that a
// post closed to its followers stops giving its pictures to anybody.
func (h *Handlers) Picture(c echo.Context) error {
	uuid := c.Param("uuid")
	position, err := strconv.Atoi(c.Param("position"))
	// Up to the most any installation allows: a post made before the limit
	// here was lowered keeps its pictures.
	if !uuidShape.MatchString(uuid) || err != nil || position < 0 || position >= constants.PhotoMaxFilesCeiling {
		return c.NoContent(http.StatusNotFound)
	}
	if ok, _ := h.siteFederates(); !ok || h.PhotoFiles == nil || h.Files == nil {
		return c.NoContent(http.StatusNotFound)
	}

	post, err := h.Nodes.ReadByUUID(uuid)
	if err != nil || post == nil || post.Type != constants.NodeMediumPhotoEntityType {
		return c.NoContent(http.StatusNotFound)
	}
	if author, _ := h.goesOut(post); author == nil {
		return c.NoContent(http.StatusNotFound)
	}

	files, err := h.PhotoFiles.BrowsePhotoFiles([]int64{post.ID})
	if err != nil || position >= len(files) {
		return c.NoContent(http.StatusNotFound)
	}
	sizes, err := post.PortraitsFor(files[position].Filename)
	if err != nil {
		return c.NoContent(http.StatusNotFound)
	}
	// The largest copy kept: other servers make their own smaller ones.
	stored, ok := sizes[entities.PortraitSizeOriginal]
	if !ok || stored.Url == "" {
		return c.NoContent(http.StatusNotFound)
	}

	request := services.NewFileRequest().Presign
	request.Path = stored.Url
	address, err := h.Files.Presign(request)
	if err != nil || address == "" {
		return c.NoContent(http.StatusNotFound)
	}

	c.Response().Header().Set("Cache-Control", "public, max-age=180")
	return c.Redirect(http.StatusFound, address)
}

// toReaders queues something about a post for everybody it is for: its
// author's followers and, for a reply, whoever it answers. A follower's
// server that is also the server of whoever is answered is sent it once.
func (h *Handlers) toReaders(ctx context.Context, author *entities.AnahitaNode, replyInbox string, activity any, what string) error {
	inboxes, err := h.Follows.FollowerInboxes(author.ID)
	if err != nil {
		return err
	}
	return h.sendMany(ctx, author.ID, append(inboxes, replyInbox), activity, what)
}

// linksFor says where the people and hashtags a post names are, for the
// links made of them. Somebody here is linked only when they are on the
// fediverse; somebody elsewhere, only when they are known here.
//
// In the text, somebody elsewhere links to their profile's page, as
// Mastodon writes it: its app opens a link as the profile it names only
// when it is the page it keeps for them (roadmap row 199). Somebody here
// keeps their address: Mastodon keeps a page only on the host of the
// profile's address (`mismatching_origin?`), and ours are on the API's
// host, so for ours it keeps the address as their page.
//
// Everybody `text` names is read before it is needed, in a read for each
// kind of profile and not one for each name (roadmap row 170). A name not
// read ahead, which the words as rendered could hold where the text as
// written does not seem to, is read on its own when it is met.
func (h *Handlers) linksFor(text string) federation.Links {
	here := map[string]*entities.AnahitaNode{}
	elsewhere := map[string]string{}
	// The page of each somebody elsewhere who has one kept, by address.
	pages := map[string]string{}
	var hereNames, elsewhereNames []string
	for _, mention := range entities.ParseMentions(text) {
		if mention.Host == "" || h.isOurDomain(mention.Host) {
			name := strings.ToLower(mention.User)
			if _, ok := here[name]; !ok && aliasHere(name) {
				here[name] = nil
				hereNames = append(hereNames, name)
			}
			continue
		}
		alias := strings.ToLower(mention.User) + "@" + mention.Host
		if _, ok := elsewhere[alias]; !ok {
			elsewhere[alias] = ""
			elsewhereNames = append(elsewhereNames, alias)
		}
	}

	// A person, a channel or a group: they share the space of handles, so
	// one name is one of them, and a person is looked for first.
	if len(hereNames) > 0 {
		for _, nodeType := range profileTypes {
			found, err := h.Nodes.BatchReadByAliases(&services.GraphNodeBatchReadByAliasesRequest{Aliases: hereNames, NodeType: nodeType, Viewer: entities.NewViewer()})
			if err != nil {
				// Each is read on its own when it is met, as before.
				log.Printf("reading who a post names: %v", err)
				here = map[string]*entities.AnahitaNode{}
				break
			}
			for _, profile := range found {
				name := strings.ToLower(profile.Alias)
				if seen, ok := here[name]; ok && seen == nil && profile.ID > 0 {
					here[name] = profile
				}
			}
		}
	}
	if len(elsewhereNames) > 0 {
		found, err := h.Nodes.BatchReadByAliases(&services.GraphNodeBatchReadByAliasesRequest{Aliases: elsewhereNames, NodeType: constants.NodeActorActivityPubPersonEntityType, Viewer: entities.NewViewer()})
		if err != nil {
			log.Printf("reading who a post names: %v", err)
			elsewhere = map[string]string{}
		}
		for _, known := range found {
			if alias := strings.ToLower(known.Alias); known.URI != "" {
				if _, ok := elsewhere[alias]; ok {
					elsewhere[alias] = known.URI
					pages[known.URI] = known.WebsiteURL
				}
			}
		}
	}

	return federation.Links{
		Hashtag: h.addresses.Hashtag,
		Mention: func(user, host string) string {
			if host == "" || h.isOurDomain(host) {
				person, ok := here[strings.ToLower(user)]
				if !ok {
					person = h.personByAlias(user)
				}
				if person = h.federating(person); person != nil {
					return h.addresses.Actor(person.UUID)
				}
				return ""
			}
			alias := strings.ToLower(user) + "@" + host
			if uri, ok := elsewhere[alias]; ok {
				return uri
			}
			req := services.NewGraphNodeRequest().ReadByAlias
			req.Alias = alias
			req.NodeType = constants.NodeActorActivityPubPersonEntityType
			if known, err := h.Nodes.ReadByAlias(req); err == nil && known != nil && known.URI != "" {
				pages[known.URI] = known.WebsiteURL
				return known.URI
			}
			return ""
		},
		MentionPage: func(user, host, href string) string {
			if host == "" || h.isOurDomain(host) {
				return ""
			}
			if page := pages[href]; strings.HasPrefix(page, "https://") {
				return page
			}
			return ""
		},
	}
}

// Note serves a post made here to a server that asks for it.
func (h *Handlers) Note(c echo.Context) error {
	uuid := c.Param("uuid")
	if !uuidShape.MatchString(uuid) {
		return c.NoContent(http.StatusNotFound)
	}
	if ok, _ := h.siteFederates(); !ok {
		return c.NoContent(http.StatusNotFound)
	}

	note, err := h.Nodes.ReadByUUID(uuid)
	// A collection is served at its own address.
	if err != nil || note == nil || isCollection(note) {
		return c.NoContent(http.StatusNotFound)
	}
	author, answering := h.goesOut(note)
	if author == nil {
		return c.NoContent(http.StatusNotFound)
	}

	described := h.described(note, author, answering)
	c.Response().Header().Set("Cache-Control", "public, max-age=180")
	return pageOrActivity(c, described.URL, described.WithContext())
}

// NoteLikes says how many like a post that went out, and never who.
func (h *Handlers) NoteLikes(c echo.Context) error {
	return h.noteCount(c, func(note *entities.AnahitaNode) *ap.Collection {
		return ap.NewCount(h.addresses.NoteLikes(note.UUID), note.LikesCount).WithContext()
	})
}

// NoteShares says how many have reposted a post that went out, and never
// who.
func (h *Handlers) NoteShares(c echo.Context) error {
	return h.noteCount(c, func(note *entities.AnahitaNode) *ap.Collection {
		return ap.NewCount(h.addresses.NoteShares(note.UUID), note.RepostCount).WithContext()
	})
}

// noteCount answers with one of a post's counts, where the post itself
// would be answered.
func (h *Handlers) noteCount(c echo.Context, count func(*entities.AnahitaNode) *ap.Collection) error {
	uuid := c.Param("uuid")
	if !uuidShape.MatchString(uuid) {
		return c.NoContent(http.StatusNotFound)
	}
	if ok, _ := h.siteFederates(); !ok {
		return c.NoContent(http.StatusNotFound)
	}
	note, err := h.Nodes.ReadByUUID(uuid)
	if err != nil || note == nil || isCollection(note) {
		return c.NoContent(http.StatusNotFound)
	}
	if author, _ := h.goesOut(note); author == nil {
		return c.NoContent(http.StatusNotFound)
	}
	c.Response().Header().Set("Cache-Control", "public, max-age=180")
	return activityJSON(c, count(note))
}

// Outbox says how many posts a person has sent out, and not which. A server
// that follows them is sent each as it is made.
func (h *Handlers) Outbox(c echo.Context) error {
	person := h.actorOf(c)
	if person == nil {
		return c.NoContent(http.StatusNotFound)
	}
	count, err := h.Objects.Count(person.ID)
	if err != nil {
		return c.NoContent(http.StatusServiceUnavailable)
	}
	return activityJSON(c, ap.NewCollection(h.addresses.Outbox(person.UUID), count))
}

// toFollowers queues something for every server that has a follower of a
// person here.
func (h *Handlers) toFollowers(ctx context.Context, author *entities.AnahitaNode, activity any, what string) error {
	inboxes, err := h.Follows.FollowerInboxes(author.ID)
	if err != nil {
		return err
	}
	return h.sendMany(ctx, author.ID, inboxes, activity, what)
}

// posted is a post having been made here, or changed: other servers are
// told, or told to drop it, by what it is now.
func (h *Handlers) posted(ctx context.Context, nodeID int64) error {
	return h.tellOf(ctx, nodeID, false)
}

// relocated is a location added to a post or taken off it, from its page:
// the post itself says nothing changed, so it is sent again as an Update
// with the time of this change (roadmap row 82, part 3b). One that never
// went out is sent as it would have been.
func (h *Handlers) relocated(ctx context.Context, nodeID int64) error {
	return h.tellOf(ctx, nodeID, true)
}

// gone is a node read from graph-grpc-service that is not there: deleted
// with its whole thread, say, rather than kept as deleted. The graph says
// so in the words of the database's own error, which is all a gRPC error
// from it carries.
func gone(err error) bool {
	return err != nil && status.Convert(err).Message() == sql.ErrNoRows.Error()
}

// tellOf tells other servers of a post as it is now: made, changed, or, with
// `retagged`, given other locations.
func (h *Handlers) tellOf(ctx context.Context, nodeID int64, retagged bool) error {
	note, err := h.Nodes.Read(nodeID)
	if err != nil && !gone(err) {
		return err
	}
	if err != nil || note == nil || note.ID == 0 {
		return h.removed(ctx, nodeID)
	}
	// An event, the kind people go to, goes by its own rules (roadmap row
	// 200): the bus and the sweep alike come here.
	if note.Type == constants.NodeActorEventEntityType {
		return h.tellOfEvent(ctx, note)
	}
	// One of another server is its own server's to tell of.
	if isEventElsewhere(note) {
		return nil
	}

	// What it answers is the note before it in a thread written in one go,
	// and not told of yet: the notes of such a thread are heard of in no
	// set order. That is told of first, if it goes out at all, so the
	// thread goes out whole and in order, and not at the next sweep
	// (roadmap row 101). An older note of the writer's that never went out
	// still does not.
	if note.ParentID > 0 && !note.IsRemote() {
		if parent, err := h.Nodes.Read(note.ParentID); err == nil && federation.WrittenTogether(parent, note) {
			if known, err := h.Objects.Read(parent.ID); err == nil && known == nil {
				if err := h.posted(ctx, parent.ID); err != nil {
					return err
				}
			}
		}
	}

	author, answering := h.goesOut(note)
	if author == nil {
		// A quote of a post on another server whose author has not been
		// asked: they are asked first, and it goes out only when they let
		// it (roadmap row 162).
		if asked, err := h.askFirst(ctx, note); asked || err != nil {
			return err
		}
		// Not one that goes out. If it did before (it was open to
		// everybody and is not now), it is taken back.
		return h.removed(ctx, nodeID)
	}

	// A collection goes as one, with the posts in it.
	if isCollection(note) {
		return h.tellOfCollection(ctx, note, author, retagged)
	}

	// A photo post is heard of the moment it is made, a moment before its
	// pictures are listed. It is not sent without them: it is looked at
	// once more, and failing that is left for the sweep, which finds a post
	// that should have gone out and did not.
	if note.Type == constants.NodeMediumPhotoEntityType && h.PhotoFiles != nil {
		if !h.hasPictures(note.ID) {
			time.Sleep(picturesWait)
			if !h.hasPictures(note.ID) {
				return nil
			}
		}
	}

	sent := h.described(note, author, answering)
	replyInbox := ""
	if answering != nil {
		replyInbox = answering.Inbox
	}
	// In a group of another server, the group is sent it, to repeat it to
	// its followers; a reply under a reply here, in its thread, too. Kept
	// with it, so that a change or a deletion reaches the group as well.
	if group := h.groupOf(note); group != nil && replyInbox == "" {
		if kept, err := h.Actors.ReadByNode(group.ID); err == nil && kept != nil {
			replyInbox = inboxOf(kept)
		}
	}

	begun, err := h.Objects.Begin(&repositories.Object{NodeID: note.ID, UUID: note.UUID, ActorID: author.ID, ReplyInbox: replyInbox})
	if err != nil {
		return err
	}
	// In a group here, the group repeats it to its own followers.
	groupHere := h.groupHereOf(note)
	if begun {
		create := ap.NewCreate(h.addresses, sent, note.UUID)
		if err := h.toReaders(ctx, author, replyInbox, create, "create:"+note.UUID); err != nil {
			return err
		}
		if err := h.groupHereRepeats(ctx, note.ID, groupHere, "", create, "create:"+note.UUID); err != nil {
			return err
		}
		return h.Objects.Told(note.ID, note.UpdatedAt)
	}

	// Known already: this is a change to it. Only when it says it was
	// changed, so that hearing of its making twice sends nothing twice; or
	// when its locations changed, which its own dates do not show, said as
	// changed now and sent once for each such change.
	key := fmt.Sprintf("update:%s:%s", note.UUID, sent.Updated)
	if retagged {
		now := time.Now().UTC()
		sent.Updated = now.Format(time.RFC3339)
		key = fmt.Sprintf("update:%s:locations:%d", note.UUID, now.UnixNano())
	}
	if sent.Updated == "" {
		return nil
	}
	update := ap.NewUpdate(h.addresses.Activity(newUUID()), sent)
	if err := h.toReaders(ctx, author, replyInbox, update, key); err != nil {
		return err
	}
	if err := h.groupHereRepeats(ctx, note.ID, groupHere, "", update, key); err != nil {
		return err
	}
	// What other servers now have, so that the sweep can tell a change
	// they were never sent from one they were.
	return h.Objects.Told(note.ID, note.UpdatedAt)
}

// removed is a post having gone, or having stopped being one that goes out:
// the servers that were told of it are told to drop it. A post they were
// never told of is nothing to them, and nothing is sent.
func (h *Handlers) removed(ctx context.Context, nodeID int64) error {
	object, err := h.Objects.Read(nodeID)
	if err != nil || object == nil {
		return err
	}
	// A repost is taken back by undoing it, not by saying it is gone.
	if object.Kind == repositories.KindRepost {
		return h.unreposted(ctx, object)
	}

	ended, err := h.Objects.End(nodeID)
	if err != nil || !ended {
		return err
	}

	author, err := h.Nodes.Read(object.ActorID)
	if err != nil || author == nil || author.UUID == "" {
		return err
	}
	if object.Kind == repositories.KindCollection {
		return h.collectionRemoved(ctx, object, author)
	}
	if object.Kind == repositories.KindEvent {
		return h.eventRemoved(ctx, object, author)
	}
	deletion := ap.NewDelete(h.addresses.Activity(newUUID()), h.addresses.Actor(author.UUID), h.addresses.Note(object.UUID))
	if err := h.toReaders(ctx, author, object.ReplyInbox, deletion, "delete:"+object.UUID); err != nil {
		return err
	}
	// The group here that repeated it repeats its going, and forgets it.
	return h.groupHereRepeatsGone(ctx, nodeID, deletion, "delete:"+object.UUID)
}

// articleSummary is an article summed up for other servers: its first
// paragraph of words, as plain text, cut at a word near 300 characters.
// A heading, a picture, a quotation, a list or an address on a line of its
// own is passed over. Nothing when the article has no such paragraph.
func articleSummary(article *entities.AnahitaNode, links federation.Links) string {
	for _, paragraph := range strings.Split(strings.ReplaceAll(article.Body, "\r\n", "\n"), "\n\n") {
		paragraph = strings.TrimSpace(paragraph)
		if paragraph == "" || strings.ContainsAny(paragraph[:1], "#!>|-*<`") ||
			strings.HasPrefix(paragraph, "http://") || strings.HasPrefix(paragraph, "https://") {
			continue
		}
		words := strings.Join(strings.Fields(html.UnescapeString(tags.ReplaceAllString(federation.ToHTML(paragraph, links).HTML, " "))), " ")
		if words == "" {
			continue
		}
		if letters := []rune(words); len(letters) > summaryMax {
			cut := string(letters[:summaryMax])
			if at := strings.LastIndex(cut, " "); at > summaryMax/2 {
				cut = cut[:at]
			}
			words = strings.TrimRight(cut, " ,;:.") + "…"
		}
		return html.EscapeString(words)
	}
	return ""
}

// The longest an article's summary is, and the marks taken out of it.
const summaryMax = 300

var tags = regexp.MustCompile(`<[^>]*>`)
