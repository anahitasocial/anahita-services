package handlers

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"strings"

	"activitypub/ap"
	"activitypub/fetch"

	"anahita-libs/servicecalls"
)

// internalReport sends a report on, to the server of the post or profile
// reported, as a Flag from this installation (roadmap row 177): the
// reporter here chose to, and is never named. Queued, and tried again
// until it arrives. Answered with the server it went to.
//
// Only what is from the fediverse, and kept here, can be reported there:
// anything else is not found.
func (h *Handlers) internalReport(w http.ResponseWriter, r *http.Request) {
	if ok, reason := h.siteFederates(); !ok {
		servicecalls.Answer(w, http.StatusConflict, 0, reason)
		return
	}

	var report servicecalls.Report
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&report); err != nil || report.TargetID <= 0 {
		servicecalls.Answer(w, http.StatusBadRequest, 0, errLookupQuery)
		return
	}

	inbox, objects, err := h.reported(report.TargetID)
	if err != nil {
		log.Println("report out:", report.TargetID, ":", err)
		servicecalls.Answer(w, http.StatusBadGateway, 0, errLookupFailed)
		return
	}
	if inbox == "" {
		servicecalls.Answer(w, http.StatusNotFound, 0, errLookupNobody)
		return
	}
	server := hostOf(objects[0])
	if h.Blocks != nil && h.Blocks.IsBlocked(server) {
		servicecalls.Answer(w, http.StatusForbidden, 0, errLookupBlocked)
		return
	}

	id := h.addresses.Activity(newUUID())
	flag := ap.NewFlag(id, h.addresses.Instance(), objects, strings.TrimSpace(report.Content))

	ctx, cancel := context.WithTimeout(r.Context(), fetch.Timeout)
	defer cancel()
	if err := h.send(ctx, instanceNodeID, inbox, flag, "flag "+id); err != nil {
		log.Println("report out: queueing", id, ":", err)
		servicecalls.Answer(w, http.StatusBadGateway, 0, errLookupFailed)
		return
	}
	servicecalls.AnswerSent(w, server)
}

// reported is where a report of a node goes and what it names: the inbox
// of whoever is answerable for it there, its shared one when it has one,
// and the profile's address, then the post's. "" when it is not from the
// fediverse.
func (h *Handlers) reported(targetID int64) (string, []string, error) {
	node, err := h.Nodes.Read(targetID)
	if err != nil || node == nil || node.ID == 0 {
		return "", nil, err
	}
	if !strings.HasPrefix(node.URI, "https://") {
		return "", nil, nil
	}

	author := node
	objects := []string{}
	if !node.IsActor() {
		authorID := node.CreatedBy
		if authorID <= 0 {
			authorID = node.OwnerID
		}
		if author, err = h.Nodes.Read(authorID); err != nil || author == nil {
			return "", nil, err
		}
		objects = append(objects, node.URI)
	}

	kept, err := h.Actors.ReadByNode(author.ID)
	if err != nil || kept == nil || !strings.HasPrefix(kept.URI, "https://") {
		return "", nil, err
	}
	inbox := kept.SharedInbox
	if inbox == "" {
		inbox = kept.Inbox
	}
	return inbox, append([]string{kept.URI}, objects...), nil
}
