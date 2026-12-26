package main

import (
	"anahita-libs/data"
	"anahita-libs/moderation"
	"anahita-libs/server"
	"anahita-libs/servicecalls"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"strconv"
	"strings"
	"time"

	"activitypub/cmd/api/handlers"
	"activitypub/config"
	"activitypub/data/repositories"
	"activitypub/fetch"

	"anahita-libs/constants"
	"anahita-libs/crypt"
	"anahita-libs/data/services"
	"anahita-libs/event"
	"anahita-libs/federation"
	"anahita-libs/sessions"
	"anahita-libs/site"

	_ "github.com/go-sql-driver/mysql"
)

// The kinds of owner, from another server, whose posts and pictures the
// sweeps look after: people, and the groups they post in (roadmap row 73).
var remoteOwnerTypes = []string{
	constants.NodeActorActivityPubPersonEntityType,
	constants.NodeActorActivityPubGroupEntityType,
}

func main() {
	config := config.NewConfig()
	if err := config.Validate(); err != nil {
		log.Fatalf("config validation failed: %v", err)
	}
	e := server.New(config.IsDev(), constants.RequestBodyMaxSizeLimit)

	// Where this installation is, as other servers will be told. Said once
	// at the start: an address that changed between two requests would make
	// one person two.
	addresses := site.FromEnv()
	if err := addresses.CanFederate(); err != nil {
		log.Printf("this installation is not on the fediverse: %v", err)
	} else {
		log.Printf("on the fediverse as %s, reached at %s", addresses.Domain, addresses.APIURL)
	}

	// Fails here, at the start, on a key that is wrong: not in the middle
	// of somebody turning federation on.
	secrets, err := crypt.NewCrypt(config)
	if err != nil {
		log.Fatalf("the key that signing keys are kept under: %v", err)
	}

	db, err := data.Open(config.GetDSN(), data.Pool{MaxOpen: 10, MaxIdle: 5})
	if err != nil {
		log.Fatalf("could not connect to the database: %v", err)
	}

	// Who asks, from the token: authorize refuses a request with none,
	// setViewer lets it through.
	authorize, setViewer := server.SignIn(config)
	// Counts for the rate limits, and the proofs of step-up.
	session := sessions.NewSession(config)

	// The servers refused, limited and allowed: one list for every protocol
	// (anahita-libs/federation), never refusing this server's own names.
	blocks := repositories.NewBlocks(db).WithOwn(addresses.Domain, addresses.APIURL)

	env := &handlers.Env{
		Site:           addresses,
		Nodes:          services.NewGraphNodeGRPC(config),
		Listing:        services.NewActorsGRPC(config),
		Profiles:       services.NewActorsGRPC(config),
		Admins:         services.NewActorAdminsGRPC(config),
		Accounts:       repositories.NewAccounts(db),
		Keys:           repositories.NewKeys(db),
		Actors:         repositories.NewActors(db),
		Follows:        repositories.NewFollows(db),
		Objects:        repositories.NewObjects(db),
		GroupAnnounces: repositories.NewGroupAnnounces(db),
		Quotes:         repositories.NewQuotes(db),
		Blocks:         blocks,
		Allows:         blocks,
		// The accounts refused one by one (docs/plans/done/refused-accounts.md).
		RefusedAccounts: federation.NewRefusedAccounts(db),
		ModerationLog: func(entry moderation.Entry) {
			moderation.Log(db, entry)
		},
		KnownProfiles: repositories.NewKnownProfiles(db),
		PhotoPostsOf: func(ownerID int64) ([]int64, error) {
			return federation.PhotoPostsOf(db, ownerID)
		},
		Missed:      repositories.NewMissed(db),
		FollowEdges: services.NewSocialgraphFollowGRPC(config),
		Likes:       services.NewLikesGRPC(config),
		Reposts:     services.NewRepostGRPC(config),
		Relations:   services.NewSocialgraphGRPC(config),
		Events:      services.NewEventsGRPC(config),
		Edges:       services.NewGraphEdgeGRPC(config),
		BlockEdges:  services.NewSocialgraphBlockGRPC(config),
		MuteEdges:   services.NewSocialgraphMuteGRPC(config),
		Removals:    services.NewMediaGRPC(config),
		Crypt:       secrets,
		Limiter:     session,
		Session:     session,
	}
	h := handlers.NewHandlers(env)

	// What reads from other servers, signed as the installation. It goes
	// only to public addresses, except in the lab, where every server is
	// at a private one.
	userAgent := "Anahita/1.0 (+" + addresses.WebURL + ")"
	client := fetch.New(userAgent, h.SignAsInstance)
	if config.Lab {
		log.Println("ACTIVITYPUB_LAB is on: private addresses are fetched from. For the federation lab only.")
		client = fetch.NewWith(userAgent, h.SignAsInstance, fetch.LabAddresses)
	}
	if err := client.SignWith(config.HTTPSignatures); err != nil {
		log.Fatalf("ACTIVITYPUB_HTTP_SIGNATURES: %v", err)
	}
	env.Fetcher = client
	env.Poster = client
	env.Lab = config.Lab
	env.TakesLocations = config.TakesLocations
	// The locations a post from elsewhere is tagged with.
	env.Tags = services.NewGraphEdgeGRPC(config)
	env.PeopleTags = services.NewGraphEdgeGRPC(config)
	env.Pictures = client
	env.Files = services.NewFilesGRPC(config)
	env.Cards = handlers.NewCards(config.LinkPreviewURL)
	env.PhotoFiles = services.NewMediaGRPC(config)
	env.Detacher = services.NewMediaGRPC(config)
	// The locations a post was tagged with, which go out with it.
	env.Locations = services.NewGraphGRPC(config)
	env.Announce = event.NewLazyPublisher(config).Publish

	// What is to be sent to other servers waits in a table, and is sent
	// from there until it arrives or two days have passed.
	queue, err := federation.NewQueue(db, "activitypub_deliveries")
	if err != nil {
		log.Fatalf("the queue of what is to be sent: %v", err)
	}
	env.Queue = queue

	// A report another server sent goes to abuse-report-service, on its
	// internal port (roadmap row 177).
	// And messages with the fediverse go to message-service, and come from
	// it (anahita-web roadmap row 123, phase 2).
	if calls, err := servicecalls.NewClient(30 * time.Second); err != nil {
		log.Println("reports and messages from other servers will not be taken:", err)
	} else {
		env.Reports, env.ReportsHost = calls, config.AbuseReportHost
		env.ChatMessages, env.MessageCalls, env.MessagesHost = repositories.NewMessages(db), calls, config.MessageHost
		env.Servers = repositories.NewServers(db)
	}

	// `app-binary lookup @alice@example.net`: look somebody up as the
	// installation, print who was found, and stop. See docs/federation.md.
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

	// `app-binary reread https://mastodon.example/users/alice/statuses/1`:
	// read a post that is kept here again from its own server, and keep
	// what it says now. For a post that was kept before something about
	// keeping posts was put right. See docs/federation.md.
	if len(os.Args) == 3 && os.Args[1] == "reread" {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		if err := h.RereadFromTheCommandLine(ctx, os.Args[2]); err != nil {
			fmt.Fprintln(os.Stderr, "not read again:", err)
			os.Exit(1)
		}
		fmt.Println("read again and kept")
		return
	}

	// For the lab only: `app-binary lab-follow|lab-unfollow|lab-post|
	// lab-unpost …` do what somebody here would do by pressing a button. See
	// handlers/lab.go.
	if len(os.Args) > 1 && strings.HasPrefix(os.Args[1], "lab-") {
		if !config.Lab {
			log.Fatal(os.Args[1], " is for the federation lab: ACTIVITYPUB_LAB is not on")
		}
		if err := lab(h, config, os.Args[1:]); err != nil {
			fmt.Fprintln(os.Stderr, "not done:", err)
			os.Exit(1)
		}
		return
	}

	// From here on this is the service, answering requests: what need not
	// hold up an answer is done beside it. The commands above are done by
	// then, having waited for all of their own work.
	env.Later = func(work func()) { go work() }

	// The pictures of posts from other servers that have been left alone
	// for a while are removed from storage, to be copied again when asked
	// for. Any copy may do it: what one has removed the next does not find.
	go handlers.RunPictureSweep(context.Background(), time.Hour, func() int {
		removed := 0
		for _, ownerType := range remoteOwnerTypes {
			removed += h.PictureKeeper().DeleteOldPictures(db, ownerType, time.Now(), 200)
		}
		return removed
	})

	// And what nobody here holds to goes altogether: the posts of
	// somebody nobody follows any more, and then whoever nothing is left
	// of. See anahita-libs/federation/retention.go for the rules.
	go handlers.RunTidy(context.Background(), time.Hour, func() (int, int) {
		rules, now := federation.RetentionFromEnv(), time.Now()
		// Posts of people and of groups elsewhere (roadmap row 73) alike.
		var posts []int64
		for _, ownerType := range remoteOwnerTypes {
			due, err := federation.OldPosts(db, ownerType, rules, now, 200)
			if err != nil {
				log.Println("looking for posts that are due to go:", err)
			}
			posts = append(posts, due...)
		}
		removed, _ := h.Tidy(posts, nil)
		// After the posts, so that whoever has just been left with
		// none is found in the same round.
		var people []int64
		for _, ownerType := range remoteOwnerTypes {
			stale, err := federation.StalePeople(db, ownerType, rules, now, 200)
			if err != nil {
				log.Println("looking for people of whom nothing is left:", err)
			}
			people = append(people, stale...)
		}
		_, forgotten := h.Tidy(nil, people)
		// And whoever was removed but kept for what hung from them, once
		// nothing does (roadmap row 73), whatever the rules.
		left, err := federation.LeftBehind(db, "activitypub_actors", remoteOwnerTypes, now, 200)
		if err != nil {
			log.Println("looking for people kept for what hung from them:", err)
		}
		return removed, forgotten + h.LetGo(left)
	})

	// What the bus lost is looked for now and then. See handlers/sweep.go.
	go h.RunSweep(context.Background(), 5*time.Minute)

	// Any number of copies of this service may run: a row of the queue is
	// handed to one of them at a time.
	go queue.Run(context.Background(), 5*time.Second, 10, h.Deliver)

	// What happens here that another server has to be told. Without the
	// bus the service still answers and is still followed; it is following
	// from here that waits.
	go listen(h, config)

	NewRoutes(h, authorize, setViewer).Init(e)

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

// lab runs one of the lab's commands.
func lab(h *handlers.Handlers, config *config.Config, args []string) error {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()

	switch {
	case args[0] == "lab-follow" && len(args) == 3:
		return h.LabFollow(ctx, args[1], args[2], true)
	case args[0] == "lab-unfollow" && len(args) == 3:
		return h.LabFollow(ctx, args[1], args[2], false)
	case args[0] == "lab-join" && len(args) == 2:
		return h.LabJoin(args[1])
	case args[0] == "lab-leave" && len(args) == 2:
		return h.LabLeave(ctx, args[1])
	case args[0] == "lab-post" && len(args) == 3:
		id, err := h.LabPost(services.NewMediaGRPC(config), args[1], args[2])
		if err == nil {
			fmt.Println("posted as note", id)
		}
		return err
	case args[0] == "lab-unpost" && len(args) == 2:
		id, err := strconv.ParseInt(args[1], 10, 64)
		if err != nil {
			return err
		}
		return h.LabUnpost(services.NewMediaGRPC(config), id)
	}
	return errors.New("lab-join <name here>, lab-leave <name here>, lab-follow <name here> <handle>, lab-unfollow <name here> <handle>, lab-post <name here> <text>, lab-unpost <note id>")
}

// listen hears what happens here, for as long as the bus is there, and
// comes back to it when it is not.
func listen(h *handlers.Handlers, config *config.Config) {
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
