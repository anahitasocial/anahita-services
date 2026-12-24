package sweeper

import (
	"log"
	"time"

	"graph/data/repositories"
)

// Held deletes the posts an administrator deleted whose time to appeal has
// run out (roadmap row 158 of anahita-web; APPEAL_DAYS), as a delete would
// have at the time: a post with its thread, and a reply that was answered
// emptied, its answers shown again. Each was said to have gone when it was
// held, so nothing is told now. Its list of images goes, and the file sweep
// takes its files.
//
// A hold that fails is logged and left for the next run.
func Held(repos *repositories.Repositories) int {
	if repos == nil || repos.HeldPosts == nil {
		return 0
	}
	due, err := repos.HeldPosts.Due(time.Now().UTC(), BatchSize)
	if err != nil {
		log.Println("sweeper: reading the held posts failed:", err)
		return 0
	}

	swept := 0
	for _, id := range due {
		if err := sweepHeld(repos, id); err != nil {
			log.Printf("sweeper: the held post %d: %v", id, err)
			continue
		}
		swept++
	}
	if swept > 0 {
		log.Printf("sweeper: %d held post(s) deleted, their time to appeal over", swept)
	}
	return swept
}

func sweepHeld(repos *repositories.Repositories, id int64) error {
	node, err := repos.Nodes.Read(id)
	if err != nil || node == nil || node.ID == 0 {
		// Gone already, by a purge of its profile: nothing to keep.
		return repos.HeldPosts.Release(id, false)
	}

	if node.RootID > 0 {
		answered, err := repos.Replies.HasReplies(id)
		if err != nil {
			return err
		}
		if answered {
			if err := repos.Replies.Tombstone(id, node.ModifiedBy); err != nil {
				return err
			}
			if err := repos.HeldPosts.Release(id, true); err != nil {
				return err
			}
			return repos.Replies.Recount(node.RootID, node.ParentID)
		}
	}

	gone, err := repos.Nodes.DeleteSubtree(id)
	if err != nil {
		return err
	}
	ids := make([]int64, 0, len(gone))
	for _, each := range gone {
		ids = append(ids, each.ID)
	}
	if err := repos.PhotoFiles.DeleteForNodes(ids); err != nil {
		log.Printf("sweeper: the image lists of %v: %v", ids, err)
	}
	return repos.HeldPosts.Release(id, false)
}
