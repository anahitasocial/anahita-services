package sweeper

import (
	"log"
	"time"

	"anahita-libs/data/entities"
	"anahita-libs/event"
	"graph/data/repositories"
	"graph/deletion"
)

const (
	// OldPostsPeople is how many people's old posts one run looks at, the
	// one longest waiting first.
	OldPostsPeople = 100

	// OldPostsEach is the most posts of one person a run deletes, and
	// OldPostsMax the most in all: a long backlog, somebody's first day
	// with it on, is worked off over several runs and never holds up the
	// server.
	OldPostsEach = 200
	OldPostsMax  = 1000
)

// OldPosts deletes the posts their authors asked to be deleted when old
// (roadmap row 132 of anahita-web, docs/plans/old-posts.md), oldest first,
// each as its author's own Delete would: from the fediverse and Bluesky
// too, by the events it publishes. Its files go in the nightly file sweep.
//
// Not without a publisher: a post deleted here and never taken back from
// other servers would be a promise broken there.
//
// A post that fails is logged and left for the next run.
func OldPosts(repos *repositories.Repositories, publisher *event.Publisher) int {
	if repos == nil || repos.OldPosts == nil {
		return 0
	}
	if publisher == nil {
		log.Println("sweeper: no publisher, old posts left for a run that can tell other servers")
		return 0
	}

	now := time.Now().UTC()
	people, err := repos.OldPosts.Due(now, OldPostsPeople)
	if err != nil {
		log.Println("sweeper: reading who deletes old posts failed:", err)
		return 0
	}

	deleted := 0
	for _, personID := range people {
		if deleted >= OldPostsMax {
			break
		}
		limit := OldPostsMax - deleted
		if limit > OldPostsEach {
			limit = OldPostsEach
		}
		deleted += oldPostsOf(repos, publisher, personID, now, limit)
		if err := repos.OldPosts.Swept(personID, now); err != nil {
			log.Printf("sweeper: the old posts of %d: %v", personID, err)
		}
	}
	if deleted > 0 {
		log.Printf("sweeper: %d old post(s) deleted, as their authors asked", deleted)
	}
	return deleted
}

// oldPostsOf deletes up to limit of one person's old posts, and is how many
// went.
func oldPostsOf(repos *repositories.Repositories, publisher *event.Publisher, personID int64, now time.Time, limit int) int {
	choice, err := repos.OldPosts.Read(personID)
	if err != nil {
		log.Printf("sweeper: the old posts choice of %d: %v", personID, err)
		return 0
	}
	if choice.AfterDays <= 0 || choice.StartsAt.IsZero() || choice.StartsAt.After(now) {
		return 0
	}

	person, err := repos.Nodes.Read(personID)
	if err != nil || person == nil || person.ID == 0 {
		log.Printf("sweeper: reading %d for their old posts: %v", personID, err)
		return 0
	}
	viewer := entities.NewViewer()
	viewer.ID = person.ID
	viewer.PersonType = person.PersonType
	viewer.Username = person.Alias

	ids, err := repos.OldPosts.Next(personID, choice, now, limit)
	if err != nil {
		log.Printf("sweeper: finding the old posts of %d: %v", personID, err)
		return 0
	}

	deleted := 0
	for _, id := range ids {
		node, err := repos.Nodes.Read(id)
		if err != nil || node == nil || node.ID == 0 {
			// Gone already, with a thread that went before it.
			continue
		}
		gone, err := deletion.Delete(repos, node, personID)
		if err != nil {
			log.Printf("sweeper: deleting the old post %d of %d: %v", id, personID, err)
			continue
		}
		deletion.Published(publisher, gone, node.Owner, viewer)
		deleted++
	}
	return deleted
}
