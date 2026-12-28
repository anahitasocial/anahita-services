package handlers

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"log"
	"math"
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
	mux.HandleFunc("GET "+servicecalls.ChatPhotoPath, h.chatPhoto)
	mux.HandleFunc("GET "+servicecalls.ChatVoiceNotePath, h.chatVoiceNote)
	// activitypub-service's, for messages with the fediverse.
	mux.HandleFunc("GET "+servicecalls.OutgoingMessagesPath, h.outgoing)
	mux.HandleFunc("POST "+servicecalls.RemoteMessagesPath, h.remoteAdd)
	mux.HandleFunc("GET "+servicecalls.MessagePhotoPath, h.messagePhoto)
	mux.HandleFunc("GET "+servicecalls.MessageVoiceNotePath, h.messageVoiceNote)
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
	opened := []*MessageResponse{}
	for _, m := range page {
		if hidden[m.AuthorID] {
			continue
		}
		// A notice is nobody's words, and is left out.
		r := h.open(c, m)
		if r == nil || r.Notice != "" {
			continue
		}
		item := servicecalls.ExcerptMessage{ID: m.ID, AuthorID: m.AuthorID, CreatedAt: m.CreatedAt}
		if m.AuthorID != person.ID && !allowed[m.AuthorID] {
			item.Withheld = true
			answer = append(answer, item)
			continue
		}
		item.Text = r.Text
		if r.Post != nil {
			item.PostID = r.Post.ID
		}
		answer = append(answer, item)
		opened = append(opened, r)
	}
	// Their photos, by id, to be read one at a time (chatPhoto).
	h.withPhotos(ctx, c, opened)
	h.withVoiceNotes(ctx, c, opened)
	photos := map[int64][]servicecalls.ExcerptPhoto{}
	sounds := map[int64]*servicecalls.ExcerptVoiceNote{}
	for _, r := range opened {
		for _, p := range r.Photos {
			photos[r.ID] = append(photos[r.ID], servicecalls.ExcerptPhoto{
				ID: p.ID, Width: p.Width, Height: p.Height, Description: p.Description})
		}
		if r.VoiceNote != nil {
			sounds[r.ID] = &servicecalls.ExcerptVoiceNote{ID: r.VoiceNote.ID, Duration: int(math.Round(r.VoiceNote.Duration))}
		}
	}
	for i := range answer {
		answer[i].Photos = photos[answer[i].ID]
		answer[i].VoiceNote = sounds[answer[i].ID]
	}
	servicecalls.AnswerJSON(w, answer)
}

// chatPhoto answers one photo of a message, opened, at its largest size,
// for a person's download, by the rules chatMessages keeps: a message
// they may read, their own, or of somebody who lets theirs go in other
// people's downloads.
//
//	200  the photo
//	404  not theirs to have
func (h *InternalHandler) chatPhoto(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	person := &an_entities.Viewer{ID: number(r, "person_id")}
	if person.ID == 0 {
		servicecalls.Answer(w, http.StatusBadRequest, 0, "malformed")
		return
	}
	c, follower, _ := h.chat(ctx, number(r, "chat_id"), person)
	if c == nil || follower.State != constants.StateAccepted {
		servicecalls.Answer(w, http.StatusNotFound, 0, "not_found")
		return
	}
	p, err := h.Photos.Read(ctx, number(r, "photo_id"))
	if err != nil || p.ChatID != c.ID || p.MessageID == 0 || !h.maySee(ctx, c, p, person) {
		servicecalls.Answer(w, http.StatusNotFound, 0, "not_found")
		return
	}
	if status := h.inDownload(ctx, p.MessageID, person); status != http.StatusOK {
		servicecalls.Answer(w, status, 0, downloadRefusal(status))
		return
	}
	plain, err := h.openPhoto(c, p, constants.PhotoLargest)
	if err != nil {
		log.Println(err)
		servicecalls.Answer(w, http.StatusNotFound, 0, "not_found")
		return
	}
	w.Header().Set("Content-Type", p.Mimetype)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(plain)
}

// chatVoiceNote answers the voice note of a message, opened, for a
// person's download, by the rules chatPhoto keeps.
//
//	200  the voice note, an M4A
//	404  not theirs to have
func (h *InternalHandler) chatVoiceNote(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	person := &an_entities.Viewer{ID: number(r, "person_id")}
	if person.ID == 0 {
		servicecalls.Answer(w, http.StatusBadRequest, 0, "malformed")
		return
	}
	c, follower, _ := h.chat(ctx, number(r, "chat_id"), person)
	if c == nil || follower.State != constants.StateAccepted {
		servicecalls.Answer(w, http.StatusNotFound, 0, "not_found")
		return
	}
	v, err := h.VoiceNotes.Read(ctx, number(r, "voice_note_id"))
	if err != nil || v.ChatID != c.ID || v.MessageID == 0 || !h.mayRead(ctx, c, v.MessageID, v.AddedBy, person) {
		servicecalls.Answer(w, http.StatusNotFound, 0, "not_found")
		return
	}
	if status := h.inDownload(ctx, v.MessageID, person); status != http.StatusOK {
		servicecalls.Answer(w, status, 0, downloadRefusal(status))
		return
	}
	plain, err := h.openVoiceNote(c, v)
	if err != nil {
		log.Println(err)
		servicecalls.Answer(w, http.StatusNotFound, 0, "not_found")
		return
	}
	w.Header().Set("Content-Type", constants.VoiceNoteMimetype)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(plain)
}

// inDownload says whether what a message holds may go in a person's
// download: theirs, or of somebody who lets theirs go in other people's.
// 200 when it may, 404 when not.
func (h *InternalHandler) inDownload(ctx context.Context, messageID int64, person *an_entities.Viewer) int {
	m, err := h.Chats.Message(ctx, messageID)
	if err != nil {
		return http.StatusNotFound
	}
	if m.AuthorID == person.ID {
		return http.StatusOK
	}
	allowed, err := h.Settings.InDownloads(ctx, []int64{m.AuthorID})
	if err != nil {
		log.Println(err)
		return http.StatusInternalServerError
	}
	if !allowed[m.AuthorID] {
		return http.StatusNotFound
	}
	return http.StatusOK
}

// downloadRefusal is the reason inDownload's status is given with.
func downloadRefusal(status int) string {
	if status == http.StatusNotFound {
		return "not_found"
	}
	return "failed"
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
		sound, err := copies.voiceNote(ctx, m.ID, opened.VoiceNote, picked[m.ID])
		if err != nil {
			log.Println(err)
			copies.undo()
			return none, http.StatusInternalServerError, "failed"
		}
		item.VoiceNote = sound
		excerpt.Messages = append(excerpt.Messages, item)
	}
	return excerpt, http.StatusOK, ""
}
