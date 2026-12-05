package handlers

import (
	"context"
	"log"
	"sync"
	"time"

	auth_constants "auth/constants"
	"auth/data/entities"
	"auth/data/repositories"
)

// Sign-ups when many come at once (roadmap row 190 of anahita-web; docs/
// registration.md, "When many come at once"). An open server sends to
// approval whoever signs up once the day's accounts are made, or while no
// administrator has been about for a week; and its administrators are told
// of the queue once when it stops being empty, then once a day while it is
// not, never once for each request.

// floodGate says why an open server's sign-up waits for approval: the
// day's accounts were made, or no administrator is about; "" when it does
// not.
func (e *Env) floodGate() string {
	if e.Repos.SignupFloods == nil {
		return ""
	}
	if most := e.Config.GetSignupDailyMax(); most > 0 {
		made, err := e.Repos.SignupFloods.AccountsToday()
		if err != nil {
			log.Println("signup: counting today's accounts:", err)
		} else if made >= most {
			e.tellCapReached(most)
			return entities.SignupQueuedCap
		}
	}
	if e.administratorsAway() {
		return entities.SignupQueuedAway
	}
	return ""
}

// countAccount counts an account the open form made, for the day's cap.
func (e *Env) countAccount() {
	if e.Repos.SignupFloods == nil {
		return
	}
	if err := e.Repos.SignupFloods.AddAccount(); err != nil {
		log.Println("signup: counting the account:", err)
	}
}

// When an administrator was last about, read again every ten minutes:
// once for each sign-up would be a query each, and nothing here needs to
// know to the minute.
var lastAbout struct {
	sync.Mutex
	at, read time.Time
}

const lastAboutFor = 10 * time.Minute

// administratorsAway says whether no administrator or super administrator
// has signed in, or used a session, for a week. Not when it cannot be
// read: nobody is sent to approval for a database that did not answer.
func (e *Env) administratorsAway() bool {
	lastAbout.Lock()
	defer lastAbout.Unlock()
	if time.Since(lastAbout.read) > lastAboutFor {
		at, err := e.Repos.SignupFloods.AdministratorsLastAbout()
		if err != nil {
			log.Println("signup: when an administrator was last about:", err)
			return false
		}
		lastAbout.at, lastAbout.read = at, time.Now()
	}
	return time.Since(lastAbout.at) > auth_constants.SignupAwayDays*24*time.Hour
}

// tellCapReached tells the administrators, once a day, that the day's
// accounts were made.
func (e *Env) tellCapReached(most int) {
	today := time.Now().UTC().Truncate(24 * time.Hour)
	mine, err := e.Repos.SignupFloods.Claim(repositories.SignupNoticeCap, today)
	if err != nil || !mine {
		if err != nil {
			log.Println("signup: claiming the cap notice:", err)
		}
		return
	}
	go func() {
		if err := e.Notif.Signup.EmailSignupCapReached(most); err != nil {
			log.Println("signup: telling administrators of the cap:", err)
		}
	}()
}

// queueJoined tells the administrators of a request that has joined the
// queue: of it, when the queue was empty until now; with a summary, when
// they were last told more than a day ago; else not at all.
func (e *Env) queueJoined(sr *entities.SignupRequest) {
	if e.Repos.SignupFloods == nil {
		return
	}
	pending, err := e.Repos.SignupRequests.CountPending(repositories.SignupRequestFilter{})
	if err != nil {
		log.Println("signup: counting the queue:", err)
		return
	}
	if pending == 1 {
		// The queue stops being empty: told now, whenever they were last.
		if _, err := e.Repos.SignupFloods.Claim(repositories.SignupNoticeQueue, time.Now().Add(time.Hour)); err != nil {
			log.Println("signup: claiming the queue notice:", err)
		}
		request := *sr
		go func() {
			if err := e.Notif.Signup.EmailSignupRequestReceived(&request); err != nil {
				log.Println("signup: notifying administrators failed:", err)
			}
		}()
		return
	}
	go e.summarizeQueue(pending)
}

// summarizeQueue tells the administrators how many wait, if they were last
// told of the queue more than a day ago and nobody else is telling them.
func (e *Env) summarizeQueue(pending int) {
	if pending == 0 {
		return
	}
	mine, err := e.Repos.SignupFloods.Claim(repositories.SignupNoticeQueue, time.Now().Add(-24*time.Hour))
	if err != nil || !mine {
		if err != nil {
			log.Println("signup: claiming the queue notice:", err)
		}
		return
	}
	since := time.Now()
	if first, err := e.Repos.SignupRequests.BrowsePending(repositories.SignupRequestFilter{}, 1, 0); err == nil && len(first) > 0 {
		since = first[0].CreatedAt
	}
	if err := e.Notif.Signup.EmailSignupQueueWaiting(pending, since); err != nil {
		log.Println("signup: summarizing the queue:", err)
	}
}

// WatchSignupQueue looks at the queue every hour, until ctx ends, and sends
// the administrators the day's summary when one is due: a queue nobody
// joins today is still summarized.
func (e *Env) WatchSignupQueue(ctx context.Context) {
	ticker := time.NewTicker(time.Hour)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			pending, err := e.Repos.SignupRequests.CountPending(repositories.SignupRequestFilter{})
			if err != nil {
				log.Println("signup: counting the queue:", err)
				continue
			}
			e.summarizeQueue(pending)
		}
	}
}
