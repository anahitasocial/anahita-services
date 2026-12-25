package handlers

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"sort"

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

// Routes are abuse-report-service asking for the messages somebody reports.
func (h *InternalHandler) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST "+servicecalls.MessagesPath, h.reported)
	return mux
}

// reported answers the messages a person picked to report, up to
// ReportBefore before the first of them, and up to ReportBetween between
// the first and the last, opened, oldest first: what the
// reporter reads there, and nothing more. abuse-report-service keeps the
// copy, so that what was reported stays when the messages are deleted.
//
//	200  the excerpt
//	400  none picked, too many, or not all one other person's
//	404  not a conversation the reporter is in, or a message not in it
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
	c, _, status := h.conversation(ctx, asked.ConversationID, reporter)
	if c == nil {
		return none, status, "not_found"
	}
	hidden := h.hidden(c, reporter)

	var author, first, last int64
	list := []*entities.Message{}
	for id := range picked {
		m, err := h.Conversations.Message(ctx, id)
		if errors.Is(err, sql.ErrNoRows) || (err == nil && (m.ConversationID != c.ID || hidden[m.AuthorID])) {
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
	before, err := h.Conversations.Messages(ctx, c.ID, first, uint64(constants.ReportBefore*(len(hidden)+1)))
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
	between, err := h.Conversations.Messages(ctx, c.ID, last, uint64(constants.ReportBetween*(len(hidden)+1)))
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
	for _, m := range list {
		opened := h.open(c, m)
		if opened == nil {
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
		excerpt.Messages = append(excerpt.Messages, item)
	}
	return excerpt, http.StatusOK, ""
}
