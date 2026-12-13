package handlers

import (
	"log"
	"strings"
	"time"

	"anahita-libs/constants"
	"anahita-libs/data/entities"
	"anahita-libs/site"
	"anahita-libs/wordfilters"
)

// includes is what a list of posts carries beyond what it always does,
// asked for by the request.
type includes struct {
	// Tags: each post's hashtags, locations and mentions (include=tags;
	// roadmap row 204 of anahita-web).
	Tags bool
	// Place: where the list is read, for the viewer's word filters
	// (entities.FilterPlaces; roadmap row 211 of anahita-web). None for a
	// list no filter applies to: a post's own page, Saved, a collection.
	Place string
}

// decoratePosts finishes a list of posts for the viewer, the one step every
// handler that returns posts takes (decorate_posts_test.go names them):
//
//  1. Whether the viewer liked, reposted and saved each, always. Said to
//     the viewer alone, of their own doing; a signed-out viewer is told
//     nothing.
//  2. Each post's tags, only when include asks for them, read once for
//     the whole list, never once a post.
//  3. The viewer's word filters each post matches, where the list is read
//     (include.Place): marked, and a post one hides kept in the list, so
//     that its pages are counted as read, to be left out when the answer
//     is written (entities.HiddenByFilter). The viewer's own posts are
//     never filtered.
//
// A repost is finished through the post it reposts (its Parent), which is
// what is shown. Profiles and tags in the same list are left as they are. A failure
// leaves that part off and is logged; it does not fail the list.
//
// What is the list's own stays where it is: whether the viewer subscribed
// (medium.go), and what a feed's threads hold (markThreads).
func decoratePosts(env *Env, viewerID int64, nodes []*entities.AnahitaNode, include includes) {
	posts := shownPosts(nodes)
	if len(posts) == 0 {
		return
	}

	markViewerState(env, viewerID, posts)

	if include.Tags {
		readTags(env, posts)
	}

	markFiltered(env, viewerID, posts, include.Place)
}

// markFiltered gives each post the viewer's word filters it matches in a
// place: their filters read once, and the pictures' descriptions of the
// whole list in one query, only when a filter applies there.
func markFiltered(env *Env, viewerID int64, posts []*entities.AnahitaNode, place string) {
	if viewerID <= 0 || place == "" || len(posts) == 0 || env.Repos.WordFilters == nil {
		return
	}
	filters, err := env.Repos.WordFilters.Read(viewerID)
	if err != nil {
		log.Printf("reading the word filters of %d failed: %v", viewerID, err)
		return
	}
	set := wordfilters.For(filters, place, time.Now())
	if set == nil {
		return
	}

	others := make([]*entities.AnahitaNode, 0, len(posts))
	for _, post := range posts {
		if post.CreatedBy != viewerID && post.OwnerID != viewerID {
			others = append(others, post)
		}
	}
	if len(others) == 0 {
		return
	}

	described := map[int64][]string{}
	if files, err := env.Repos.PhotoFiles.Browse(extractNodeIDs(others)); err != nil {
		log.Printf("reading the descriptions of %d posts' pictures failed: %v", len(others), err)
	} else {
		for _, file := range files {
			if file.AltText != "" {
				described[file.NodeID] = append(described[file.NodeID], file.AltText)
			}
		}
	}

	for _, post := range others {
		post.Filtered = set.Match(post.ID, wordfilters.Text(post, described[post.ID]))
	}
}

// shownPosts is the posts a list shows: each node, or for a repost the post
// it reposts. What is not a post (a profile, a hashtag), and a repost whose
// post is not there, is left out.
func shownPosts(nodes []*entities.AnahitaNode) []*entities.AnahitaNode {
	posts := make([]*entities.AnahitaNode, 0, len(nodes))
	for _, node := range nodes {
		if node == nil {
			continue
		}
		if node.Type == constants.NodeBaseRepostType {
			node = node.Parent
		}
		if node == nil || node.ID <= 0 || !node.IsMedium() {
			continue
		}
		posts = append(posts, node)
	}

	return posts
}

// markViewerState says, of each post, whether the viewer liked it,
// reposted it and saved it.
func markViewerState(env *Env, viewerID int64, posts []*entities.AnahitaNode) {
	if viewerID <= 0 || len(posts) == 0 {
		return
	}

	ids := extractNodeIDs(posts)

	liked, err := env.Repos.LikesRel.IsLikedMany(viewerID, ids)
	if err != nil {
		log.Printf("reading what %d liked failed: %v", viewerID, err)
	} else {
		for _, post := range posts {
			if status := liked[post.ID]; status != nil {
				post.IsLikedByViewer = status.IsLiked
			}
		}
	}

	reposted, err := env.Repos.Reposts.IsRepostedMany(viewerID, ids)
	if err != nil {
		log.Printf("reading what %d reposted failed: %v", viewerID, err)
	} else {
		for _, post := range posts {
			post.IsRepostedByViewer = reposted[post.ID]
		}
	}

	markSaved(env, viewerID, posts)
}

// readTags gives each post its hashtags and locations, from the graph's
// edges, and the profiles its text names, here or elsewhere, by their
// handles: two queries for the whole list. A name that is nobody known
// here is left out. The posts are ones the list already let the viewer
// see: hashtags and locations are public, and a mention names a profile
// the post names in its own words.
func readTags(env *Env, posts []*entities.AnahitaNode) {
	tags, err := env.Repos.Tags.OfPosts(extractNodeIDs(posts))
	if err != nil {
		log.Printf("reading the tags of %d posts failed: %v", len(posts), err)
		return
	}

	domain := site.FromEnv().Domain
	named := make(map[int64][]string, len(posts))
	handles := []string{}
	for _, post := range posts {
		named[post.ID] = mentionedHandles(post.Body, domain)
		handles = append(handles, named[post.ID]...)
	}

	profiles, err := env.Repos.Tags.ProfilesByHandle(entities.UniqueString(handles))
	if err != nil {
		log.Printf("reading the profiles %d posts name failed: %v", len(posts), err)
		profiles = nil
	}

	for _, post := range posts {
		post.Tags = tags[post.ID]
		if post.Tags == nil {
			post.Tags = &entities.PostTags{
				Hashtags:  []entities.PostTag{},
				Locations: []entities.PostTag{},
				Mentions:  []entities.PostTag{},
			}
		}
		seen := map[int64]bool{}
		for _, handle := range named[post.ID] {
			if profile, ok := profiles[handle]; ok && !seen[profile.ID] {
				seen[profile.ID] = true
				post.Tags.Mentions = append(post.Tags.Mentions, profile)
			}
		}
	}
}

// mentionedHandles is the handles a text names, in lower case, in the
// order named: a name here (worf), one elsewhere in the fediverse
// (worf@ds9.example) and a Bluesky handle (worf.bsky.social), as each is
// kept in nodes.alias.
func mentionedHandles(text, domain string) []string {
	handles := []string{}
	for _, mention := range entities.ParseMentions(text) {
		handle := strings.ToLower(mention.User)
		if !mention.IsLocal(domain) && !mention.IsBluesky() {
			handle += "@" + mention.Host
		}
		handles = append(handles, handle)
	}

	return entities.UniqueString(handles)
}

// filterPlace is a place a request names, or none for one that is not.
func filterPlace(place string) string {
	if entities.IsFilterPlace(place) {
		return place
	}
	return ""
}
