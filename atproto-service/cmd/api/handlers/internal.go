package handlers

import (
	"context"
	"log"
	"net/http"
	"strconv"
	"strings"

	"anahita-libs/servicecalls"
	"atproto/bsky"
)

// InternalRoutes are what the installation's own services ask of this one,
// on servicecalls.Port, which the gateway never routes (roadmap row 124):
// find somebody on Bluesky, or a post, and keep it. As the profile search
// does, but for no one signed in, and with no limit of a person's: the
// caller (import-export-worker) paces itself. And send a report on to
// Bluesky, as the person who made it (row 177, reports_out.go). And say
// how long a profile's posts may be, to the services that take them
// (anahita-web row 224).
func (h *Handlers) InternalRoutes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET "+servicecalls.PeoplePath, h.internalPerson)
	mux.HandleFunc("GET "+servicecalls.PostsPath, h.internalPost)
	mux.HandleFunc("POST "+servicecalls.ReportsPath, h.internalReport)
	mux.HandleFunc("GET "+servicecalls.PostLimitsPath, h.internalPostLimit)
	mux.HandleFunc("POST "+servicecalls.BlueskyLookingPath, h.internalLooking)
	mux.HandleFunc("POST "+servicecalls.BlueskySendsPath, h.internalSend)
	mux.HandleFunc("POST "+servicecalls.BlueskyChatActionsPath, h.internalChatAction)
	mux.HandleFunc("POST "+servicecalls.BlueskyConvosPath, h.internalConvo)
	return mux
}

// internalPostLimit says how long a profile's posts may be: Bluesky's 300
// for a profile whose account there is connected and working, a person's
// or a channel's, since its posts go there too, as one post each, whoever
// they are for (anahita-web row 224); 0, no limit of this service's, for
// any other, and where nothing is written to Bluesky. As the composer
// counts (the settings' connected and not broken). With it, the 20,000
// bytes a caption file of its videos may be (row 231), which holds only
// the posts that go to Bluesky: the service asking decides which.
func (h *Handlers) internalPostLimit(w http.ResponseWriter, r *http.Request) {
	profileID, _ := strconv.ParseInt(r.URL.Query().Get("profile_id"), 10, 64)
	if profileID <= 0 || !h.canWrite() {
		servicecalls.AnswerPostLimit(w, servicecalls.PostLimit{})
		return
	}
	account, err := h.Accounts.Read(profileID)
	if err != nil {
		log.Printf("the post limit of %d: %v", profileID, err)
		http.Error(w, "", http.StatusInternalServerError)
		return
	}
	if account == nil || account.BrokenAt != nil {
		servicecalls.AnswerPostLimit(w, servicecalls.PostLimit{})
		return
	}
	servicecalls.AnswerPostLimit(w, servicecalls.PostLimit{MaxLength: bsky.PostMax, CaptionMaxBytes: bsky.CaptionMaxBytes})
}

// internalPerson finds somebody by their handle, alice.bsky.social, and
// keeps them; somebody here who connected that account is found as
// themselves.
func (h *Handlers) internalPerson(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*bsky.Timeout)
	defer cancel()

	person, code := h.lookup(ctx, r.URL.Query().Get("address"))
	if person == nil {
		servicecalls.Answer(w, statusOfLookup(code), 0, code)
		return
	}
	servicecalls.Answer(w, http.StatusOK, person.ID, "")
}

// internalPost finds a post by its at:// address and keeps it, with
// whoever wrote it: one kept already is found as it is. Only what a repost
// may bring: a post that begins a thread.
func (h *Handlers) internalPost(w http.ResponseWriter, r *http.Request) {
	uri := strings.TrimSpace(r.URL.Query().Get("uri"))
	if !strings.HasPrefix(uri, "at://") {
		servicecalls.Answer(w, http.StatusNotFound, 0, errLookupQuery)
		return
	}
	if kept, err := h.Nodes.ReadByURI(uri); err == nil && kept != nil && kept.ID != 0 {
		servicecalls.Answer(w, http.StatusOK, kept.ID, "")
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 2*bsky.Timeout)
	defer cancel()

	node, err := h.fetchPost(ctx, uri)
	if err != nil {
		log.Println("internal post:", uri, ":", err)
		servicecalls.Answer(w, http.StatusBadGateway, 0, errLookupFailed)
		return
	}
	if node == nil {
		servicecalls.Answer(w, http.StatusNotFound, 0, errLookupNobody)
		return
	}
	servicecalls.Answer(w, http.StatusOK, node.ID, "")
}

// statusOfLookup is how a lookup's refusal is answered.
func statusOfLookup(code string) int {
	switch code {
	case errLookupBlocked:
		return http.StatusForbidden
	case errLookupFailed:
		return http.StatusBadGateway
	}
	return http.StatusNotFound
}
