package handlers

import (
	"context"
	"log"
	"sync"
	"time"

	"anahita-libs/proto/graphpb"
	"graph/data/repositories"
)

// countEvery is how often the server's numbers are counted (roadmap row
// 233 of anahita-web): never on a request.
const countEvery = time.Hour

// serverStats is the last count, kept in memory. Each copy of the service
// counts for itself: a few counts an hour, whichever answers.
type serverStats struct {
	mu   sync.RWMutex
	last *repositories.ServerStats
}

var counted serverStats

// KeepCounting counts the server's numbers now, then every hour, for as
// long as the service runs.
func KeepCounting(env *Env) {
	for {
		countNow(env)
		time.Sleep(countEvery)
	}
}

// countNow counts once; a count that fails keeps the last one.
func countNow(env *Env) {
	if env == nil || env.Repos == nil || env.Repos.ServerStats == nil {
		return
	}
	stats, err := env.Repos.ServerStats.Count()
	if err != nil {
		log.Println("server stats: counting:", err)
		return
	}
	counted.mu.Lock()
	counted.last = stats
	counted.mu.Unlock()
}

// ReadServerStats answers the last count; counted_at is 0 before the first.
func (h *graphHandler) ReadServerStats(ctx context.Context, req *graphpb.ReadServerStatsRequest) (*graphpb.ReadServerStatsResponse, error) {
	counted.mu.RLock()
	s := counted.last
	counted.mu.RUnlock()
	if s == nil {
		return &graphpb.ReadServerStatsResponse{}, nil
	}
	return &graphpb.ReadServerStatsResponse{
		PeopleLocal:             s.PeopleLocal,
		PeopleFediverse:         s.PeopleFediverse,
		PeopleBluesky:           s.PeopleBluesky,
		GroupsLocal:             s.GroupsLocal,
		GroupsFediverse:         s.GroupsFediverse,
		EventsLocal:             s.EventsLocal,
		EventsFediverse:         s.EventsFediverse,
		EventsComingUpLocal:     s.EventsComingUpLocal,
		EventsComingUpFediverse: s.EventsComingUpFediverse,
		ActiveMonthLocal:        s.ActiveMonthLocal,
		ActiveMonthElsewhere:    s.ActiveMonthElsewhere,
		Nodes:                   s.Nodes,
		Edges:                   s.Edges,
		LastMonthItems:          s.LastMonthItems,
		LastMonthFediverse:      s.LastMonthFediverse,
		LastMonthBluesky:        s.LastMonthBluesky,
		CountedAt:               s.CountedAt.Unix(),
	}, nil
}
