package handlers

import (
	"log"

	"anahita-libs/data/entities"
)

// markViewerState says, of each post in a list, whether the viewer liked
// it, reposted it and saved it, as a feed's posts say: so that the row under
// a post found by search, or tagged with a hashtag or a location, shows its
// Like and Repost as they are. Profiles in the same list are left as they
// are. It is said to the viewer about themselves alone, and a failure
// leaves the marks off and is logged; it does not fail the list.
func markViewerState(env *Env, viewerID int64, nodes []*entities.AnahitaNode) {
	if viewerID <= 0 || len(nodes) == 0 {
		return
	}

	ids := extractNodeIDs(nodes)

	liked, err := env.Repos.LikesRel.IsLikedMany(viewerID, ids)
	if err != nil {
		log.Printf("reading what %d liked failed: %v", viewerID, err)
	} else {
		for _, node := range nodes {
			if status := liked[node.ID]; status != nil {
				node.IsLikedByViewer = status.IsLiked
			}
		}
	}

	reposted, err := env.Repos.Reposts.IsRepostedMany(viewerID, ids)
	if err != nil {
		log.Printf("reading what %d reposted failed: %v", viewerID, err)
	} else {
		for _, node := range nodes {
			node.IsRepostedByViewer = reposted[node.ID]
		}
	}

	markSaved(env, viewerID, nodes)
}
