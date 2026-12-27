package handlers

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"sort"
	"strconv"

	an_entities "anahita-libs/data/entities"
	"anahita-libs/servicecalls"
	"message/constants"
	"message/data/entities"
)

// InternalHandler answers what the installation's own services ask, on
// servicecalls.Port, which the gateway never routes.
type InternalHandler struct {
	*Env
}

// Routes are moderation-service asking for the messages somebody
// reports, import-export-worker for a person's chats, for their download,
// and activitypub-service for messages with the fediverse
// (internal_remote.go).
func (h *InternalHandler) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST "+servicecalls.MessagesPath, h.reported)
	mux.HandleFunc("GET "+servicecalls.ChatsPath, h.chats)
	mux.HandleFunc("GET "+servicecalls.ChatMessagesPath, h.chatMessages)
	// activitypub-service's, for messages with the fediverse.
	mux.HandleFunc("GET "+servicecalls.OutgoingMessagesPath, h.outgoing)
	mux.HandleFunc("POST "+servicecalls.RemoteMessagesPath, h.remoteAdd)
	mux.HandleFunc("DELETE "+servicecalls.RemoteMessagesPath, h.remoteDelete)
	mux.HandleFunc("GET "+servicecalls.OutgoingReactionsPath, h.outgoingReaction)
	mux.HandleFunc("POST "+servicecalls.RemoteReactionsPath, h.remoteReactionAdd)
	mux.HandleFunc("DELETE "+servicecalls.RemoteReactionsPath, h.remoteReactionDelete)
	mux.HandleFunc("POST "+servicecalls.BlueskyMessagesPath, h.blueskyAdd)
	mux.HandleFunc("POST "+servicecalls.BlueskyChatStatesPath, h.blueskyChatState)
	mux.HandleFunc("POST "+servicecalls.BlueskyRemovalsPath, h.blueskyRemoval)
	return mux
}

// number is a whole number from the query, 0 when there is none.
func number(r *http.Request, name string) int64 {
	n, _ := strconv.ParseInt(r.URL.Query().Get(name), 10, 64)
	return max(n, 0)
}

// pageOf is the limit asked for, at most MaxPageSize.
func pageOf(r *http.Request) uint64 {
	limit := number(r, "limit")
	if limit <= 0 || limit > constants.MaxPageSize {
		limit = constants.MaxPageSize
	}
	return uint64(limit)
}

// chats answers a page of the chats a person is in, for
// their download: those they took part in, not a request they never
// answered, nor one they declined or left.
func (h *InternalHandler) chats(w http.ResponseWriter, r *http.Request) {
	person := number(r, "person_id")
	if person == 0 {
		servicecalls.Answer(w, http.StatusBadRequest, 0, "malformed")
		return
	}
	list, err := h.Chats.Browse(r.Context(), person, constants.StateAccepted, pageOf(r), uint64(number(r, "offset")))
	if err != nil {
		log.Println(err)
		servicecalls.Answer(w, http.StatusInternalServerError, 0, "failed")
		return
	}
	answer := make([]servicecalls.Chat, 0, len(list))
	for _, c := range list {
		people := []int64{}
		for _, m := range c.Followers {
			if m.PersonID != person {
				people = append(people, m.PersonID)
			}
		}
		answer = append(answer, servicecalls.Chat{
			ID: c.ID, Network: c.Network, People: people, CreatedAt: c.CreatedAt,
		})
	}
	servicecalls.AnswerJSON(w, answer)
}

// chatMessages answers a page of a chat's messages, oldest
// first, for a person's download: their own always; somebody else's only
// when that person lets theirs go in other people's downloads, and
// otherwise withheld, its words and its post left out; and none of
// anybody the person blocks, whose messages they do not read.
func (h *InternalHandler) chatMessages(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	person := &an_entities.Viewer{ID: number(r, "person_id")}
	if person.ID == 0 {
		servicecalls.Answer(w, http.StatusBadRequest, 0, "malformed")
		return
	}
	c, follower, status := h.chat(ctx, number(r, "chat_id"), person)
	if c == nil || follower.State != constants.StateAccepted {
		if status == 0 {
			status = http.StatusNotFound
		}
		servicecalls.Answer(w, status, 0, "not_found")
		return
	}
	page, err := h.Chats.MessagesAfterFor(ctx, person.ID, c.ID, number(r, "after"), since(c, person), pageOf(r))
	if err != nil {
		log.Println(err)
		servicecalls.Answer(w, http.StatusInternalServerError, 0, "failed")
		return
	}
	allowed, err := h.Settings.InDownloads(ctx, c.PersonIDs())
	if err != nil {
		log.Println(err)
		servicecalls.Answer(w, http.StatusInternalServerError, 0, "failed")
		return
	}
	hidden := h.hidden(c, person)

	answer := make([]servicecalls.ExcerptMessage, 0, len(page))
	for _, m := range page {
		if hidden[m.AuthorID] {
			continue
		}
		// A notice is nobody's words, and is left out.
		opened := h.open(c, m)
		if opened == nil || opened.Notice != "" {
			continue
		}
		item := servicecalls.ExcerptMessage{ID: m.ID, AuthorID: m.AuthorID, CreatedAt: m.CreatedAt}
		if m.AuthorID != person.ID && !allowed[m.AuthorID] {
			item.Withheld = true
			answer = append(answer, item)
			continue
		}
		item.Text = opened.Text
		if opened.Post != nil {
			item.PostID = opened.Post.ID
		}
		answer = append(answer, item)
	}
	servicecalls.AnswerJSON(w, answer)
}

// reported answers the messages a person picked to report, up to
// ReportBefore before the first of them, and up to ReportBetween between
// the first and the last, opened, oldest first: what the
// reporter reads there, and nothing more. moderation-service keeps the
// copy, so that what was reported stays when the messages are deleted.
//
//	200  the excerpt
//	400  none picked, too many, or not all one other person's
//	404  not a chat the reporter is in, or a message not in it
func (h *InternalHandler) reported(w http.ResponseWriter, r *http.Request) {
	var asked servicecalls.MessagesAsked
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&asked); err != nil {
		servicecalls.Answer(w, http.StatusBadRequest, 0, "malformed")
		return
	}
	excerpt, status, reason := h.excerpt(r.Context(), asked)
	if status != http.StatusOK {
		servicecalls.Answer(w, status, 0, reason)
		return
	}
	servicecalls.AnswerExcerpt(w, excerpt)
}

func (h *InternalHandler) excerpt(ctx context.Context, asked servicecalls.MessagesAsked) (servicecalls.Excerpt, int, string) {
	none := servicecalls.Excerpt{}
	picked := map[int64]bool{}
	for _, id := range asked.MessageIDs {
		if id > 0 {
			picked[id] = true
		}
	}
	if asked.ReporterID <= 0 || len(picked) == 0 || len(picked) > constants.ReportMaxPicked {
		return none, http.StatusBadRequest, "malformed"
	}

	reporter := &an_entities.Viewer{ID: asked.ReporterID}
	c, _, status := h.chat(ctx, asked.ChatID, reporter)
	if c == nil {
		return none, status, "not_found"
	}
	hidden := h.hidden(c, reporter)
	from := since(c, reporter)

	var author, first, last int64
	list := []*entities.Message{}
	for id := range picked {
		m, err := h.Chats.Message(ctx, id)
		if errors.Is(err, sql.ErrNoRows) || (err == nil && (m.ChatID != c.ID || hidden[m.AuthorID] || m.CreatedAt.Before(from))) {
			return none, http.StatusNotFound, "not_found"
		}
		if err != nil {
			log.Println(err)
			return none, http.StatusInternalServerError, "failed"
		}
		if m.AuthorID == reporter.ID || (author != 0 && m.AuthorID != author) {
			return none, http.StatusBadRequest, "mixed"
		}
		author = m.AuthorID
		if first == 0 || m.ID < first {
			first = m.ID
		}
		last = max(last, m.ID)
		list = append(list, m)
	}

	// The few before, as the reporter reads them: past anybody they block.
	before, err := h.Chats.Messages(ctx, c.ID, first, from, uint64(constants.ReportBefore*(len(hidden)+1)))
	if err != nil {
		log.Println(err)
		return none, http.StatusInternalServerError, "failed"
	}
	taken := 0
	for _, m := range before {
		if taken == constants.ReportBefore {
			break
		}
		if !hidden[m.AuthorID] {
			list = append(list, m)
			taken++
		}
	}

	// Those between, the newest of them first, as many as are kept.
	between, err := h.Chats.Messages(ctx, c.ID, last, from, uint64(constants.ReportBetween*(len(hidden)+1)))
	if err != nil {
		log.Println(err)
		return none, http.StatusInternalServerError, "failed"
	}
	taken = 0
	for _, m := range between {
		if taken == constants.ReportBetween || m.ID <= first {
			break
		}
		if !hidden[m.AuthorID] && !picked[m.ID] {
			list = append(list, m)
			taken++
		}
	}

	sort.Slice(list, func(i, j int) bool { return list[i].ID < list[j].ID })
	excerpt := servicecalls.Excerpt{AuthorID: author, Messages: []servicecalls.ExcerptMessage{}}
	copies := &reportedCopies{env: h.Env, chat: c}
	for _, m := range list {
		opened := h.open(c, m)
		// A notice is nobody's words, and is left out.
		if opened == nil || opened.Notice != "" {
			continue
		}
		item := servicecalls.ExcerptMessage{
			ID:        m.ID,
			AuthorID:  m.AuthorID,
			Text:      opened.Text,
			Picked:    picked[m.ID],
			CreatedAt: m.CreatedAt,
		}
		if opened.Post != nil {
			item.PostID = opened.Post.ID
		}
		photos, err := copies.of(ctx, m.ID, opened.Photos, picked[m.ID])
		if err != nil {
			log.Println(err)
			copies.undo()
			return none, http.StatusInternalServerError, "failed"
		}
		item.Photos = photos
		excerpt.Messages = append(excerpt.Messages, item)
	}
	return excerpt, http.StatusOK, ""
}
