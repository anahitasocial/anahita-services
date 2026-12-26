package handlers

import (
	"context"
	"log"
	"sync"
	"time"
)

// BlueskyLooking is atproto-service, told that somebody here has Anahita
// open: their chats on Bluesky are read at once, and every few seconds
// while they do, where otherwise they are read every few minutes (roadmap
// row 123, phase 5). The web app asks for the count beside Messages on
// every page, which is when it is told.
type BlueskyLooking interface {
	EditBlueskyLooking(ctx context.Context, host string, personID int64) error
}

// lookingEvery is how often atproto-service is told of one person.
const lookingEvery = time.Minute

// lastTold is when atproto-service was last told of each person, by this
// copy of the service.
var lastTold = struct {
	sync.Mutex
	at map[int64]time.Time
}{at: map[int64]time.Time{}}

// looking tells atproto-service that a person has Anahita open, at most
// once a minute, beside the answer: nothing waits for it, and nothing
// goes wrong when it is not heard.
func (env *Env) looking(personID int64) {
	if env.Looking == nil || env.Config == nil || personID == 0 {
		return
	}
	now := time.Now()
	lastTold.Lock()
	if now.Sub(lastTold.at[personID]) < lookingEvery {
		lastTold.Unlock()
		return
	}
	lastTold.at[personID] = now
	// Kept small: those not heard of in a while are forgotten.
	if len(lastTold.at) > 10000 {
		for id, at := range lastTold.at {
			if now.Sub(at) > lookingEvery {
				delete(lastTold.at, id)
			}
		}
	}
	lastTold.Unlock()

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := env.Looking.EditBlueskyLooking(ctx, env.Config.AtprotoHost, personID); err != nil {
			log.Printf("telling atproto-service that %d has Anahita open: %v", personID, err)
		}
	}()
}
