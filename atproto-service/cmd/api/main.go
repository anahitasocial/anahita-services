package main

import (
	"anahita-libs/data"
	"anahita-libs/server"
	"anahita-libs/servicecalls"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"time"

	"atproto/bsky"
	"atproto/cmd/api/handlers"
	"atproto/config"
	"atproto/data/repositories"

	"anahita-libs/constants"
	"anahita-libs/crypt"
	"anahita-libs/data/services"
	"anahita-libs/event"
	"anahita-libs/federation"
	"anahita-libs/sessions"
	"anahita-libs/site"

	_ "github.com/go-sql-driver/mysql"
)

func main() {
	config := config.NewConfig()
	if err := config.Validate(); err != nil {
		log.Fatalf("config validation failed: %v", err)
	}
	e := server.New(config.IsDev(), constants.RequestBodyMaxSizeLimit)

	// Where this installation is. Reading Bluesky asks nothing of it but
	// a way out: its name is used only to say who is asking, and to know
	// a handle of its own when one is typed.
	addresses := site.FromEnv()

	db, err := data.Open(config.GetDSN(), data.Pool{MaxOpen: 10, MaxIdle: 5})
	if err != nil {
		log.Fatalf("could not connect to the database: %v", err)
	}

	// Who asks, from the token: authorize refuses a request with none,
	// setViewer lets it through.
	authorize, _ := server.SignIn(config)

	userAgent := "Anahita/1.0"
	if addresses.WebURL != "" {
		userAgent += " (+" + addresses.WebURL + ")"
	}
	client := bsky.NewClient(config.AppViewURL, userAgent)
	blocks := federation.NewBlocks(db)
	nodes := services.NewGraphNodeGRPC(config)

	// Sent on when who is followed on Bluesky may have changed. One
	// waiting is enough: what is asked then is who is followed now.
	changed := make(chan struct{}, 1)

	env := &handlers.Env{
		Site:    addresses,
		Nodes:   nodes,
		Actors:  repositories.NewActors(db),
		Bluesky: client,
		Blocks:  blocks,
		// The accounts refused one by one (docs/plans/done/refused-accounts.md).
		RefusedAccounts: federation.NewRefusedAccounts(db),
		PhotoPostsOf: func(ownerID int64) ([]int64, error) {
			return federation.PhotoPostsOf(db, ownerID)
		},
		Reposts:       services.NewRepostGRPC(config),
		RepostRecords: repositories.NewReposts(db),
		Keeper: &federation.Keeper{
			Nodes:      nodes,
			Files:      services.NewFilesGRPC(config),
			PhotoFiles: services.NewMediaGRPC(config),
			Pictures:   client,
			// Bluesky keeps pictures on hosts of its own: only a refusal
			// stops them, not a list of servers allowed.
			Refused: blocks.IsRefused,
		},
		Transfers: services.NewFileTransfersGRPC(config),
		Cards:     federation.NewCards(config.LinkPreviewURL),
		Announce:  event.NewLazyPublisher(config).Publish,
		Limiter:   sessions.NewSession(config),
		Progress: handlers.LazyProgress(func() (handlers.ProgressStore, error) {
			return sessions.NewCache(config)
		}),
		CDN:    config.CDNURL,
		Settle: 3 * time.Second,
		// An account's server, for a post's video (roadmap row 120).
		PDS: handlers.CachedPDS(func(ctx context.Context, did string) (string, error) {
			return client.PDSOf(ctx, config.DirectoryURL, did)
		}),
		Changed: func() {
			select {
			case changed <- struct{}{}:
			default:
			}
		},
	}
	// Writing to Bluesky, as accounts people here connected. It needs a
	// key to keep their tokens under; without one the service reads
	// Bluesky and writes nothing.
	var queue *federation.Queue
	if config.CanKeepSecrets() {
		secrets, err := crypt.NewCrypt(config)
		if err != nil {
			log.Fatalf("the key that tokens are kept under: %v", err)
		}
		if queue, err = federation.NewQueue(db, "atproto_writes"); err != nil {
			log.Fatalf("the queue of what is to be written: %v", err)
		}
		env.Accounts = repositories.NewAccounts(db)
		env.Sent = repositories.NewSent(db)
		env.Answers = repositories.NewAnswers(db)
		// Events, written as their hosts' calendar records (roadmap row
		// 200).
		env.Events = services.NewEventsGRPC(config)
		env.Missed = repositories.NewMissed(db)
		env.Writer = client
		env.Crypt = secrets
		env.Queue = queue
		env.Directory = config.DirectoryURL
		env.FollowersMost = config.FollowersMost
		env.PicturesWait = 3 * time.Second
		env.Media = services.NewMediaGRPC(config)
		env.Likes = services.NewLikesGRPC(config)
		env.FollowEdges = services.NewSocialgraphFollowGRPC(config)
		env.Relations = services.NewSocialgraphGRPC(config)
		env.Kept = repositories.NewKept(db)
		env.Verify = client
		// Chats on Bluesky, sent to message-service on its internal port
		// (anahita-web roadmap row 123, phase 5).
		if calls, err := servicecalls.NewClient(30 * time.Second); err != nil {
			log.Println("chats on Bluesky will not be read:", err)
		} else {
			env.Chats, env.Chat = repositories.NewChats(db), client
			env.MessageCalls, env.MessagesHost = calls, config.MessageHost
		}
	} else {
		log.Println("CRYPT_LOCAL_KEY is not set: Bluesky is read, and nothing is written to it")
	}

	h := handlers.NewHandlers(env)

	// `app-binary lookup alice.bsky.social`: look somebody up, print who
	// was found, and stop. See docs/federation.md.
	if len(os.Args) == 3 && os.Args[1] == "lookup" {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		found, err := h.LookupFromTheCommandLine(ctx, os.Args[2])
		if err != nil {
			fmt.Fprintln(os.Stderr, "not found:", err)
			os.Exit(1)
		}
		out, _ := json.MarshalIndent(found, "", "  ")
		fmt.Println(string(out))
		return
	}

	// From here on this is the service, answering requests: what need not
	// hold up an answer is done beside it.
	env.Later = func(work func()) { go work() }

	ctx := context.Background()

	// What is posted on Bluesky by whoever is followed from here.
	go listenToBluesky(ctx, db, repositories.TakeTurn, &bsky.Stream{
		URLs:      config.JetstreamURLs,
		UserAgent: userAgent,
		Wanted:    h.Wanted,
		Changed:   changed,
		Cursor: func() int64 {
			at, err := repositories.NewCursor(db).Read()
			if err != nil {
				log.Println("where the listener was could not be read:", err)
			}
			return at
		},
		Save: func(at int64) {
			if err := repositories.NewCursor(db).Edit(at); err != nil {
				log.Println("where the listener is could not be kept:", err)
			}
		},
		Handle: h.Heard,
	})

	// Answers to events here, from every account on Bluesky (roadmap row
	// 200): heard while an event was written there from here, which is
	// asked again each minute.
	answersChanged := make(chan struct{}, 1)
	go func() {
		ticker := time.NewTicker(time.Minute)
		defer ticker.Stop()
		for range ticker.C {
			select {
			case answersChanged <- struct{}{}:
			default:
			}
		}
	}()
	go listenToBluesky(ctx, db, func(ctx context.Context, db *sql.DB) (*repositories.Turn, error) {
		return repositories.TakeTurnOf(ctx, db, repositories.AnswersLock)
	}, &bsky.Stream{
		URLs:        config.JetstreamURLs,
		UserAgent:   userAgent,
		Wanted:      h.AnswersWanted,
		Collections: []string{bsky.CalendarRsvpCollection},
		Everyone:    true,
		Changed:     answersChanged,
		Cursor: func() int64 {
			at, err := repositories.NewCursorOf(db, repositories.CursorAnswers).Read()
			if err != nil {
				log.Println("where the listener to answers was could not be read:", err)
			}
			return at
		},
		Save: func(at int64) {
			if err := repositories.NewCursorOf(db, repositories.CursorAnswers).Edit(at); err != nil {
				log.Println("where the listener to answers is could not be kept:", err)
			}
		},
		Handle: h.HeardAnswer,
	})

	// What waits to be written to Bluesky. Any number of copies may run:
	// a row is handed to one of them at a time.
	if queue != nil {
		go queue.Run(ctx, 2*time.Second, 10, h.Write)
	}

	// What people on Bluesky did to what was written from here, asked of
	// each connected account now and then.
	if queue != nil {
		go h.RunReactions(ctx, time.Minute)
		// And what they took back, which the account is not told of.
		// Once soon after starting, for what was taken back while this
		// was stopped, and then every few minutes.
		go func() {
			sleep(ctx, 30*time.Second)
			h.VerifyReactions()
			h.RunVerify(ctx, 5*time.Minute)
		}()
	}

	// The chats of each account that allows messages, read when due: often
	// while its person has Messages open here, seldom otherwise.
	if queue != nil {
		go h.RunChats(ctx, 5*time.Second)
	}

	// The pictures of posts from Bluesky that have been left alone for a
	// while are removed from storage, to be copied again when asked for.
	// Any copy may do it: what one has removed the next does not find.
	go handlers.RunPictureSweep(ctx, time.Hour, func() int {
		return env.Keeper.DeleteOldPictures(db, constants.NodeActorATProtoPersonEntityType, time.Now(), 200)
	})

	// And what nobody here holds to goes altogether: the posts of
	// somebody nobody follows any more, and then whoever nothing is left
	// of. See anahita-libs/federation/retention.go for the rules.
	go handlers.RunTidy(ctx, time.Hour, func() (int, int) {
		rules, now := federation.RetentionFromEnv(), time.Now()
		posts, err := federation.OldPosts(db, constants.NodeActorATProtoPersonEntityType, rules, now, 200)
		if err != nil {
			log.Println("looking for posts that are due to go:", err)
		}
		removed, _ := h.Tidy(posts, nil)
		// After the posts, so that whoever has just been left with
		// none is found in the same round.
		people, err := federation.StalePeople(db, constants.NodeActorATProtoPersonEntityType, rules, now, 200)
		if err != nil {
			log.Println("looking for people of whom nothing is left:", err)
		}
		_, forgotten := h.Tidy(nil, people)
		// And whoever was removed but kept for what hung from them, once
		// nothing does (roadmap row 73), whatever the rules.
		left, err := federation.LeftBehind(db, "atproto_actors", []string{constants.NodeActorATProtoPersonEntityType}, now, 200)
		if err != nil {
			log.Println("looking for people kept for what hung from them:", err)
		}
		return removed, forgotten + h.LetGo(left)
	})

	// An account refused is removed within a minute, with what is here of
	// it.
	go handlers.RunRefusedSweep(ctx, 30*time.Second, h.ForgetRefused)

	// What the bus lost is looked for now and then.
	go h.RunCatchUp(ctx, time.Minute)

	// That somebody here followed somebody on Bluesky. Without the bus it
	// is found a minute later.
	go listenToBus(h, config)

	NewRoutes(h, authorize).Init(e)

	// What the installation's own services ask, on a port the gateway never
	// routes (roadmap row 124).
	go func() {
		if err := servicecalls.Serve(h.InternalRoutes()); err != nil {
			log.Println("servicecalls:", err)
		}
	}()

	// Served until told to stop, then stopped gracefully.
	server.Run(e)
}

// listenToBluesky keeps one listener going for as long as the service
// runs, in whichever copy of it has the turn.
//
// Only one copy listens: two would keep every post twice over, and each
// would move the other's place in what has been said. The rest wait, and
// one of them takes over when the one listening stops.
func listenToBluesky(ctx context.Context, db *sql.DB, takeTurn func(context.Context, *sql.DB) (*repositories.Turn, error), stream *bsky.Stream) {
	const (
		// How long is waited before asking for the turn again, and before
		// listening again after a connection is lost.
		wait = 30 * time.Second
		// How often the turn is checked to be still held.
		check = 20 * time.Second
	)

	for ctx.Err() == nil {
		turn, err := takeTurn(ctx, db)
		if err != nil || turn == nil {
			if err != nil {
				log.Println("the listener's turn could not be asked for:", err)
			}
			sleep(ctx, wait)
			continue
		}
		log.Println("this copy listens to Bluesky")

		for ctx.Err() == nil && turn.Held(ctx) {
			// Listening stops with the turn: a copy that has lost it and
			// does not know would listen beside whoever took it.
			listening, stop := context.WithCancel(ctx)
			go func() {
				ticker := time.NewTicker(check)
				defer ticker.Stop()
				for {
					select {
					case <-listening.Done():
						return
					case <-ticker.C:
						if !turn.Held(listening) {
							stop()
							return
						}
					}
				}
			}()

			err := stream.Run(listening)
			stop()

			switch {
			case errors.Is(err, bsky.ErrTurnOver):
				// Nothing wrong: on to the next Jetstream, at once.
			case errors.Is(err, bsky.ErrNobodyWanted):
				// Nobody to listen for: wait to be told that there is.
				select {
				case <-ctx.Done():
				case <-stream.Changed:
				}
			case ctx.Err() == nil:
				log.Printf("listening to Bluesky stopped (%v): beginning again in %s", err, wait)
				sleep(ctx, wait)
			}
		}

		turn.Give()
		log.Println("this copy no longer listens to Bluesky")
	}
}

func sleep(ctx context.Context, d time.Duration) {
	select {
	case <-ctx.Done():
	case <-time.After(d):
	}
}

// listenToBus hears what happens here, for as long as the bus is there,
// and comes back to it when it is not.
func listenToBus(h *handlers.Handlers, config *config.Config) {
	for {
		conn, err := event.ConnectToAMQP(config)
		if err == nil {
			var consumer event.Consumer
			if consumer, err = event.NewConsumer(conn); err == nil {
				log.Println("listening for what happens here")
				err = consumer.Listen(handlers.EventTopics, h.HandleEvent)
			}
			_ = conn.Close()
		}
		log.Printf("the bus is not there (%v): trying again in ten seconds", err)
		time.Sleep(10 * time.Second)
	}
}
