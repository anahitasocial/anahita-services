package handlers

import (
	"context"
	"log"
	"net/http"
	"time"

	libs_constants "anahita-libs/constants"
	an_entities "anahita-libs/data/entities"
	libs_services "anahita-libs/data/services"
	"anahita-libs/event"
	"message/constants"
	"message/data/entities"
)

// Messages with the fediverse (roadmap row 123, phase 2). message-service
// knows no network: somebody on another server is a person whose node is
// kept by activitypub-service, in a chat as anybody is, and marked remote.
// What goes out, and what comes in, is activitypub-service's
// (internal.go, servicecalls).

// Calls asks activitypub-service: servicecalls.Client, or a test's fake.
type Calls interface {
	Federating(ctx context.Context, host string, people []int64) ([]int64, error)
	SealedPeople(ctx context.Context, host string, people []int64) ([]int64, error)
}

// sealed is those of these people from other servers whose server keeps
// messages encrypted, as its NodeInfo says: the web app draws their
// messages as this server's. None when activitypub-service cannot say.
func (env *Env) sealed(people []int64) map[int64]bool {
	on := map[int64]bool{}
	if env.Calls == nil || len(people) == 0 {
		return on
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	ids, err := env.Calls.SealedPeople(ctx, env.Config.ActivityPubHost, people)
	if err != nil {
		log.Println("message: whose server keeps messages encrypted:", err)
		return on
	}
	for _, id := range ids {
		on[id] = true
	}
	return on
}

// onFediverse says whether a node is a person on another ActivityPub
// server.
func onFediverse(node *an_entities.AnahitaNode) bool {
	return node != nil && node.IsRemote() && node.Type == libs_constants.NodeActorActivityPubPersonEntityType
}

// onBlueskyPerson says whether a node is somebody on Bluesky, kept here as
// anybody there is: never a person here who connected an account.
func onBlueskyPerson(node *an_entities.AnahitaNode) bool {
	return node != nil && node.IsRemote() && node.Type == libs_constants.NodeActorATProtoPersonEntityType
}

// federating is those of these people here who have turned on the
// fediverse; none when activitypub-service cannot say, or is not run.
func (env *Env) federating(ctx context.Context, people []int64) map[int64]bool {
	on := map[int64]bool{}
	if env.Calls == nil || len(people) == 0 {
		return on
	}
	ids, err := env.Calls.Federating(ctx, env.Config.ActivityPubHost, people)
	if err != nil {
		log.Println("message: who takes part in the fediverse:", err)
		return on
	}
	for _, id := range ids {
		on[id] = true
	}
	return on
}

// allFederating says whether every one of these people here has turned
// on the fediverse.
func (env *Env) allFederating(ctx context.Context, people []int64) bool {
	on := env.federating(ctx, people)
	for _, id := range people {
		if !on[id] {
			return false
		}
	}
	return true
}

// place is where each of people would stand in a chat the viewer asks
// them into, with here, the people here who are in it already, the viewer
// among them: a person here by their own choice of who may message them;
// somebody on another server in it, unless a block either way stops it,
// for their own server decides what they see. With anybody from
// elsewhere, everybody here in the chat must have turned on the fediverse,
// for their names go to that server. Which of people are from elsewhere
// is said too. Somebody on Bluesky is in a chat of two with the viewer
// alone, and is said too (bluesky), for whether Bluesky lets the viewer
// write to them is Bluesky's to say (bluesky_out.go). Anybody who is none
// of these refuses the whole.
func (env *Env) place(ctx context.Context, people, here []int64, viewer *an_entities.Viewer) (
	map[int64]string, map[int64]bool, int64, int, string) {
	var bluesky int64
	nodes, err := env.Srv.ActorsGRPC.BatchRead(&libs_services.ActorGRPCBatchReadRequest{IDs: people}, viewer)
	if err != nil {
		log.Println(err)
		return nil, nil, 0, http.StatusInternalServerError, ""
	}
	byID := map[int64]*an_entities.AnahitaNode{}
	for _, node := range nodes {
		byID[node.ID] = node
	}
	local := []int64{}
	remote := map[int64]bool{}
	for _, id := range people {
		node := byID[id]
		switch {
		case node != nil && node.IsPerson() && !node.IsRemote():
			local = append(local, id)
		case onFediverse(node):
			remote[id] = true
		case onBlueskyPerson(node):
			// With the viewer alone: Bluesky's groups are made there.
			if len(people) != 1 || len(here) != 1 || here[0] != viewer.ID {
				return nil, nil, 0, http.StatusUnprocessableEntity, RefusedBlueskyAlone
			}
			remote[id] = true
			bluesky = id
		default:
			return nil, nil, 0, http.StatusUnprocessableEntity, RefusedPeople
		}
	}

	allows, err := env.Settings.Allows(ctx, local)
	if err != nil {
		log.Println(err)
		return nil, nil, 0, http.StatusInternalServerError, ""
	}
	states := map[int64]string{}
	for _, id := range people {
		between := BetweenOf(env.relation(id, viewer.ID), env.relation(viewer.ID, id))
		if remote[id] {
			if between.Blocked {
				return nil, nil, 0, http.StatusForbidden, RefusedCannotMessage
			}
			states[id] = constants.StateAccepted
			continue
		}
		state, ok := Admit(allows[id], between)
		if !ok {
			return nil, nil, 0, http.StatusForbidden, RefusedCannotMessage
		}
		states[id] = state
	}

	if len(remote) > 0 && bluesky == 0 && !env.allFederating(ctx, append(append([]int64{}, here...), local...)) {
		return nil, nil, 0, http.StatusUnprocessableEntity, RefusedFederation
	}
	return states, remote, bluesky, 0, ""
}

// localPresent is the people here in a chat, or asked to be.
func localPresent(chat *entities.Chat) []int64 {
	ids := []int64{}
	for _, f := range chat.Followers {
		if !f.Remote && (f.State == constants.StateAccepted || f.State == constants.StateRequest) {
			ids = append(ids, f.PersonID)
		}
	}
	return ids
}

// sent tells activitypub-service of a message written here in a chat
// with people on other servers, or taken back: the writer, the chat and
// the message, never the words, which it asks for (internal.go).
func (env *Env) sent(name string, chat *entities.Chat, messageID, writer int64) {
	// A chat on Bluesky is sent there as it is written (bluesky_out.go).
	if env.Announcer == nil || chat == nil || !chat.Remote() || onBluesky(chat) {
		return
	}
	if err := env.Announcer.Publish(&event.EventPayload{
		Name:          name,
		SourceService: "message-service",
		SubjectID:     writer,
		SubjectType:   libs_constants.NodeActorPersonEntityType,
		ObjectID:      chat.ID,
		ObjectType:    event.ChatObjectType,
		TargetID:      messageID,
		TargetType:    event.ChatMessageObjectType,
		ViewerID:      writer,
	}, name); err != nil {
		log.Printf("message: telling of message %d in chat %d: %v", messageID, chat.ID, err)
	}
}
