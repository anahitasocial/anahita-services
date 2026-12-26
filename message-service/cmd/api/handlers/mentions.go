package handlers

import (
	"log"
	"strings"

	libs_constants "anahita-libs/constants"
	an_entities "anahita-libs/data/entities"
	libs_services "anahita-libs/data/services"
	"anahita-libs/event"
	"message/constants"
	"message/data/entities"
)

// Announcer sends what message-service tells the other services of:
// event.Publisher, or a test's fake.
type Announcer interface {
	Publish(payload *event.EventPayload, routingKey string) error
}

// mentioned is who a message mentions among the people in its chat: those
// in it named @alias, as a post names them, never the writer. A name on
// another server, or of somebody not in the chat, names nobody here.
func mentioned(text, domain string, people []*an_entities.AnahitaNode, writer int64) []int64 {
	names := map[string]bool{}
	for _, m := range an_entities.ParseMentions(text) {
		if m.IsLocal(domain) {
			names[strings.ToLower(m.User)] = true
		}
	}
	if len(names) == 0 {
		return nil
	}
	ids := []int64{}
	for _, p := range people {
		if p == nil || p.ID == writer || p.Alias == "" {
			continue
		}
		if names[strings.ToLower(p.Alias)] {
			ids = append(ids, p.ID)
			delete(names, strings.ToLower(p.Alias))
		}
	}
	return ids
}

// mention tells notification-service of everybody a message mentions, in
// a chat of several: they are told who and where, never the words (roadmap
// row 123, the user, 2026-12-25). In a chat of two, the other reads
// everything already. Only those in the chat, not those asked or asking.
// Done after the message is sent, so that nobody waits for it.
func (env *Env) mention(chat *entities.Chat, text string, viewer *an_entities.Viewer) {
	if chat.Direct || env.Announcer == nil || !strings.Contains(text, "@") {
		return
	}
	ids := []int64{}
	for _, f := range chat.Followers {
		if f.PersonID != viewer.ID && f.State == constants.StateAccepted {
			ids = append(ids, f.PersonID)
		}
	}
	if len(ids) == 0 {
		return
	}
	people, err := env.Srv.ActorsGRPC.BatchRead(&libs_services.ActorGRPCBatchReadRequest{IDs: ids}, viewer)
	if err != nil {
		log.Println("message: who a message mentions:", err)
		return
	}
	for _, id := range mentioned(text, env.Config.GetDomainName(), people, viewer.ID) {
		_ = env.Announcer.Publish(&event.EventPayload{
			Name:          event.EventChatMentioned,
			SourceService: "message-service",
			SubjectID:     viewer.ID,
			SubjectType:   libs_constants.NodeActorPersonEntityType,
			ObjectID:      chat.ID,
			ObjectType:    event.ChatObjectType,
			TargetID:      id,
			TargetType:    libs_constants.NodeActorPersonEntityType,
			ViewerID:      viewer.ID,
		}, event.EventChatMentioned)
	}
}

// tell tells notification-service that somebody read a chat of several
// further, or left it: what told them of being mentioned there is read,
// or goes.
func (env *Env) tell(name string, chat *entities.Chat, personID int64) {
	if chat.Direct || env.Announcer == nil {
		return
	}
	_ = env.Announcer.Publish(&event.EventPayload{
		Name:          name,
		SourceService: "message-service",
		SubjectID:     personID,
		SubjectType:   libs_constants.NodeActorPersonEntityType,
		ObjectID:      chat.ID,
		ObjectType:    event.ChatObjectType,
	}, name)
}
