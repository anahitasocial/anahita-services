package bsky

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"time"

	"github.com/coder/websocket"
)

// What is posted, heard as it happens.
//
// Jetstream is a feed of everything done on the network, which a reader
// narrows to the accounts it wants to hear of. One connection is held
// open, told whose posts are wanted, and told again when that changes.
// Each thing heard has a time; the time of the last one dealt with is
// kept, and a connection that begins again asks for what came after it,
// so that what was posted while nobody listened is still heard.
//
// Bluesky runs several Jetstreams, and one of them can fall behind or stop
// passing things on while still answering: it was seen on 2026-10-13, when
// one of the four had nothing of the last hour and the other three had all
// of it. Such a one cannot be told from a quiet evening by listening to it.
// So no one of them is relied on: each is listened to for a turn and then
// the next, and each begins far enough back to hear again what the ones
// before it were asked for. What one of them kept back is heard from the
// next, some minutes late.

const (
	// The most accounts one connection may ask to hear of.
	MaxWanted = 10000
	// The most one message may weigh. A post is a few kilobytes.
	maxMessage = 1 << 20
	// How far back a connection that begins again asks from, before the
	// last thing it dealt with: hearing a post twice costs nothing.
	rewind = 5 * time.Second

	pingEvery = 30 * time.Second
	saveEvery = 5 * time.Second

	// How long one Jetstream is listened to before the next.
	DefaultTurn = 10 * time.Minute
	// How many turns back a turn begins from, when nothing was heard in
	// them: enough to go round every other Jetstream of four.
	turnsBack = 3
)

// Event is one thing heard.
type Event struct {
	DID string `json:"did"`
	// When it happened, in microseconds: what a connection begins again
	// from.
	TimeUS int64  `json:"time_us"`
	Kind   string `json:"kind"`
	// For kind "commit": a record made, changed or deleted.
	Commit *struct {
		Operation  string          `json:"operation"`
		Collection string          `json:"collection"`
		RKey       string          `json:"rkey"`
		Record     json.RawMessage `json:"record"`
	} `json:"commit"`
	// For kind "account": whether the account is still there.
	Account *struct {
		Active bool   `json:"active"`
		Status string `json:"status"`
	} `json:"account"`
}

// Stream is one listener.
type Stream struct {
	// Where the Jetstreams are, each like
	// "wss://jetstream1.us-east.bsky.network/subscribe". They are listened
	// to in turn.
	URLs      []string
	UserAgent string
	// Turn is how long one of them is listened to. DefaultTurn when 0.
	Turn time.Duration
	// Which of them the next turn is with.
	next int
	// Wanted is the accounts to hear of, asked at the start and whenever
	// Changed says so. With Everyone, it says only whether to listen at
	// all: nobody is nothing to listen for.
	Wanted func() ([]string, error)
	// Collections is the kinds of record to hear of; posts, reposts,
	// profiles and postgates when none are named.
	Collections []string
	// Everyone is hearing of those records from every account, not only
	// the ones wanted: answers to events here, by people nobody here
	// follows (roadmap row 200).
	Everyone bool
	// Changed is sent on when who is wanted may have changed.
	Changed <-chan struct{}
	// Cursor is the time of the last thing dealt with, or 0 for none.
	Cursor func() int64
	// Save keeps that time.
	Save func(timeUS int64)
	// Handle deals with one thing heard. One at a time, in the order they
	// came.
	Handle func(ctx context.Context, event *Event)
}

// ErrTurnOver is one Jetstream's turn having ended, with nothing wrong:
// the caller runs it again, at once, and the next one is listened to.
var ErrTurnOver = errors.New("the next Jetstream's turn")

// ErrNobodyWanted is there being nobody to listen for: no connection is
// made, since one that names nobody is sent everybody.
var ErrNobodyWanted = errors.New("nobody on Bluesky is followed from here")

// Run listens until something goes wrong or `ctx` is done, and says what.
// The caller runs it again.
func (s *Stream) Run(ctx context.Context) error {
	wanted, err := s.wanted()
	if err != nil {
		return err
	}
	if len(wanted) == 0 {
		return ErrNobodyWanted
	}

	if len(s.URLs) == 0 {
		return errors.New("no Jetstream to listen to")
	}
	turn := s.Turn
	if turn <= 0 {
		turn = DefaultTurn
	}
	from := s.URLs[s.next%len(s.URLs)]
	s.next++
	began := time.Now()

	address := from + "?requireHello=true"
	if cursor := s.Cursor(); cursor > 0 {
		address += "&cursor=" + strconv.FormatInt(cursor-rewind.Microseconds(), 10)
	}
	if _, err := url.Parse(address); err != nil {
		return err
	}

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	dialCtx, dialed := context.WithTimeout(ctx, Timeout)
	conn, _, err := websocket.Dial(dialCtx, address, &websocket.DialOptions{
		HTTPHeader: http.Header{"User-Agent": {s.UserAgent}},
	})
	dialed()
	if err != nil {
		return err
	}
	defer conn.CloseNow()
	conn.SetReadLimit(maxMessage)

	if err := s.tell(ctx, conn, wanted); err != nil {
		return err
	}

	// Read beside the rest, so that a connection that has gone quiet is
	// still pinged and still told who is wanted.
	heard := make(chan *Event, 256)
	failed := make(chan error, 2)
	go func() {
		for {
			_, raw, err := conn.Read(ctx)
			if err != nil {
				failed <- err
				return
			}
			event := &Event{}
			if json.Unmarshal(raw, event) != nil {
				continue
			}
			select {
			case heard <- event:
			case <-ctx.Done():
				return
			}
		}
	}()

	told := wanted
	// The place that is kept moves on with what is heard. When a whole
	// turn ends it also moves, with nothing heard, to some turns before
	// this one began: the next Jetstream then hears again everything the
	// last few were asked for, in case one of them kept it back, and no
	// more than that. Not before the turn ends: a connection that is lost
	// early may not have been sent yet what it was asked for.
	var latest int64
	saved := s.Cursor()
	save := func() {
		if latest > saved {
			s.Save(latest)
			saved = latest
		}
	}
	defer save()

	over := time.NewTimer(turn)
	defer over.Stop()

	// The connection is asked now and then whether it is still there, from
	// beside the loop: the answer is read by the reader above, which stops
	// reading while it waits to hand over something heard, and the loop
	// below must be free to take it. Asked from inside the loop, a busy
	// moment looked like a dead connection.
	go func() {
		ticker := time.NewTicker(pingEvery)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				pingCtx, pinged := context.WithTimeout(ctx, Timeout)
				err := conn.Ping(pingCtx)
				pinged()
				if err != nil && ctx.Err() == nil {
					select {
					case failed <- fmt.Errorf("the connection went quiet: %w", err):
					default:
					}
					return
				}
			}
		}
	}()

	keep := time.NewTicker(saveEvery)
	defer keep.Stop()

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()

		case err := <-failed:
			return err

		case <-over.C:
			if floor := began.Add(-turnsBack * turn).UnixMicro(); floor > latest {
				latest = floor
			}
			over.Reset(turn)
			began = time.Now()
			// Only with more than one is there a next to turn to.
			if len(s.URLs) > 1 {
				_ = conn.Close(websocket.StatusNormalClosure, "")
				return ErrTurnOver
			}

		case event := <-heard:
			s.Handle(ctx, event)
			if event.TimeUS > latest {
				latest = event.TimeUS
			}

		case <-keep.C:
			save()

		case <-s.Changed:
			wanted, err = s.wanted()
			if err != nil {
				return err
			}
			if len(wanted) == 0 {
				_ = conn.Close(websocket.StatusNormalClosure, "")
				return ErrNobodyWanted
			}
			// Said only when it is news: this is asked every minute.
			if slices.Equal(wanted, told) {
				continue
			}
			if err := s.tell(ctx, conn, wanted); err != nil {
				return err
			}
			told = wanted
		}
	}
}

func (s *Stream) wanted() ([]string, error) {
	wanted, err := s.Wanted()
	if err != nil {
		return nil, err
	}
	if len(wanted) > MaxWanted {
		wanted = wanted[:MaxWanted]
	}
	return wanted, nil
}

// tell says whose posts and profiles are wanted.
func (s *Stream) tell(ctx context.Context, conn *websocket.Conn, wanted []string) error {
	collections := s.Collections
	if len(collections) == 0 {
		collections = []string{PostCollection, RepostCollection, ProfileCollection, PostgateCollection}
	}
	payload := map[string]any{
		"wantedCollections":   collections,
		"maxMessageSizeBytes": maxMessage,
	}
	if !s.Everyone {
		payload["wantedDids"] = wanted
	}
	message := map[string]any{"type": "options_update", "payload": payload}
	raw, err := json.Marshal(message)
	if err != nil {
		return err
	}

	ctx, cancel := context.WithTimeout(ctx, Timeout)
	defer cancel()
	return conn.Write(ctx, websocket.MessageText, raw)
}
