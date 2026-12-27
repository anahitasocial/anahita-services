// Package scoring turns what the signals found into suggestions, best
// first, each with the reasons it is one.
//
// It reads nothing and knows nothing of the database: given the same finds
// it gives the same answer, so that an answer can be explained.
package scoring

import (
	"sort"
	"time"

	"recommendation/constants"
)

// Hit is one profile found by one signal: how strongly, and the ids of what
// it was found through (the leaders who follow it, the hashtags shared).
type Hit struct {
	ID    int64
	Count int
	IDs   []int64
}

// Reason is why a profile is suggested, as it is sent.
type Reason struct {
	// Which reason: `follows_you`, `followed_by_leaders`,
	// `cited_by_leaders`, `inviter`, `hosted_by_leader`, `shared_interest`,
	// `you_engaged`, `cited`, `popular` or `featured` (recommendations.md).
	Type string `json:"type"`
	// How strongly.
	Count int `json:"count"`
	// Up to three of what it was found through: the people or the hashtags,
	// named in the answer's `related`.
	IDs []int64 `json:"ids,omitempty"`

	weight float64
}

// Suggestion is one profile, with what it scored and why.
type Suggestion struct {
	ActorID int64    `json:"actor_id"`
	Score   float64  `json:"score"`
	Reasons []Reason `json:"reasons"`
}

// Rank puts the profiles found in order. `found` is each signal's hits by
// the reason's name, and `lastActive` when each profile was last visited or
// posted to. A profile with no date is taken as dormant. `weights` is how
// much each reason counts for: the service's own, or the viewer's.
func Rank(found map[string][]Hit, lastActive map[int64]time.Time, now time.Time, weights map[string]constants.Weight) []Suggestion {
	byActor := gather(found, constants.RankingOrder, weights)
	for _, suggestion := range byActor {
		suggestion.Score *= activity(lastActive[suggestion.ActorID], now)
	}
	return ordered(byActor)
}

// RankBy puts what was found in order by these reasons alone, in `order`,
// with nothing for how lately it was alive: related posts and similar
// profiles, where old and useful counts as much as new.
func RankBy(found map[string][]Hit, order []string, weights map[string]constants.Weight) []Suggestion {
	return ordered(gather(found, order, weights))
}

// gather adds up what each reason gives each node found.
func gather(found map[string][]Hit, order []string, weights map[string]constants.Weight) map[int64]*Suggestion {
	byActor := map[int64]*Suggestion{}

	for _, reason := range order {
		weight := weights[reason]
		// Set to nothing, a reason is not one.
		if weight.Each <= 0 {
			continue
		}

		for _, hit := range found[reason] {
			if hit.ID <= 0 || hit.Count <= 0 {
				continue
			}

			points := float64(hit.Count) * weight.Each
			if points > weight.Most {
				points = weight.Most
			}

			suggestion, ok := byActor[hit.ID]
			if !ok {
				suggestion = &Suggestion{ActorID: hit.ID}
				byActor[hit.ID] = suggestion
			}

			ids := hit.IDs
			if len(ids) > constants.MaxIDsInAReason {
				ids = ids[:constants.MaxIDsInAReason]
			}

			suggestion.Score += points
			// It counts, and is not said (constants.UnsaidWeights).
			if constants.IsUnsaid(reason) {
				continue
			}
			suggestion.Reasons = append(suggestion.Reasons, Reason{
				Type:   reason,
				Count:  hit.Count,
				IDs:    ids,
				weight: points,
			})
		}
	}

	return byActor
}

// ordered is the best first, each with the reason that counted most
// leading, and none that scored nothing.
func ordered(byActor map[int64]*Suggestion) []Suggestion {
	ranked := make([]Suggestion, 0, len(byActor))
	for _, suggestion := range byActor {
		if suggestion.Score <= 0 {
			continue
		}

		// The reason that counted most leads. The order they were added
		// in, most personal first, settles a tie.
		sort.SliceStable(suggestion.Reasons, func(i, j int) bool {
			return suggestion.Reasons[i].weight > suggestion.Reasons[j].weight
		})

		ranked = append(ranked, *suggestion)
	}

	sort.Slice(ranked, func(i, j int) bool {
		if ranked[i].Score != ranked[j].Score {
			return ranked[i].Score > ranked[j].Score
		}
		return ranked[i].ActorID < ranked[j].ActorID
	})

	return ranked
}

// ActiveWithin leaves out whoever has not been here, nor posted, for longer
// than `days`. For people: somebody who has gone will not see that they
// were followed, and has nothing new to show. No days is no limit.
func ActiveWithin(ranked []Suggestion, lastActive map[int64]time.Time, now time.Time, days int) []Suggestion {
	if days <= 0 {
		return ranked
	}
	within := time.Duration(days) * 24 * time.Hour

	kept := make([]Suggestion, 0, len(ranked))
	for _, suggestion := range ranked {
		last := lastActive[suggestion.ActorID]
		if last.IsZero() || now.Sub(last) > within {
			continue
		}
		kept = append(kept, suggestion)
	}
	return kept
}

// activity is how much a profile's score is kept by, for how lately it was
// last alive.
func activity(last time.Time, now time.Time) float64 {
	if last.IsZero() {
		return constants.DormantFactor
	}

	quiet := now.Sub(last)

	switch {
	case quiet <= constants.ActiveWithin:
		return 1
	case quiet <= constants.DormantAfter:
		return constants.QuietFactor
	default:
		return constants.DormantFactor
	}
}
