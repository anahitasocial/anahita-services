package handlers

import (
	"encoding/json"
	"log"
	"net/http"
	"slices"
	"strings"
	"time"

	libs_constants "anahita-libs/constants"
	lib_entities "anahita-libs/data/entities"
	libs_services "anahita-libs/data/services"
	"anahita-libs/moderation"
	libs_responses "anahita-libs/responses"
	"auth/data/repositories"

	"github.com/labstack/echo/v4"
)

// The moderation log (roadmap row 232 of anahita-web): what administrators
// do, read by every administrator, the whole of it.
type moderationLogHandler struct {
	*Env
}

func newModerationLogHandler(env *Env) *moderationLogHandler {
	return &moderationLogHandler{env}
}

// ModerationLogBrowse narrows the log.
type ModerationLogBrowse struct {
	// Who did it: a person's id.
	ActorID int64 `query:"actor_id"`
	// A kind of action: `profiles`, `posts`, `reports`, `signups`,
	// `servers` or `server`.
	Kind string `query:"kind"`
	// Who it was about: a person's id.
	SubjectID int64 `query:"subject_id"`
	// How many, 20 unless asked; 100 at most.
	Limit int `query:"limit"`
	// Where the page starts.
	Start int `query:"start"`
}

// ModerationLogItem is one entry.
type ModerationLogItem struct {
	ID int64 `json:"id"`
	// What was done: `post-deleted`, `server-limited`, and so on.
	Action string `json:"action"`
	// Its kind, as `kind` filters by.
	Kind string `json:"kind"`
	// Who did it; 0 for the server itself.
	ActorID int64 `json:"actor_id"`
	// Their profile, while it can be read.
	Actor *libs_responses.NodeItem `json:"actor,omitempty"`
	// What it was done to.
	Target ModerationLogTarget `json:"target"`
	// Who it was about, when it was about somebody.
	SubjectID int64 `json:"subject_id,omitempty"`
	// Their profile, while it is there: left out once it is deleted.
	Subject *libs_responses.NodeItem `json:"subject,omitempty"`
	// What else was kept: a reason, a case's decision, counts.
	Details json.RawMessage `json:"details,omitempty"`
	// When.
	CreatedAt string `json:"created_at"`
}

// ModerationLogTarget is what an entry was done to.
type ModerationLogTarget struct {
	// A node's type, or `server`, `refused-account`, `account-rule`,
	// `invite`, `oauth-client`, `signing-key`, `case`, `signup-request`,
	// `sign-in-entry` or `site`.
	Type string `json:"type"`
	// Its id, when it has one.
	ID int64 `json:"id,omitempty"`
	// Its name when it was done: a handle, a domain, a post's opening words.
	Name string `json:"name"`
	// The node, while it is there: what to lead to. Left out once it is
	// gone, and for what is not a node.
	Node *libs_responses.NodeItem `json:"node,omitempty"`
}

func (h *moderationLogHandler) mayRead(viewer *lib_entities.Viewer) bool {
	return viewer != nil && viewer.IsAdminOrSuperAdmin() &&
		viewer.HasScope(libs_constants.OAuthScopeActorsRead)
}

// Browse is the log, newest first.
//
//	GET /moderation-log
func (h *moderationLogHandler) Browse(c echo.Context) error {
	viewer := getViewer(c)
	if !h.mayRead(viewer) {
		return c.NoContent(http.StatusForbidden)
	}

	req := &ModerationLogBrowse{}
	if err := (&echo.DefaultBinder{}).BindQueryParams(c, req); err != nil {
		return c.NoContent(http.StatusBadRequest)
	}
	filter := repositories.ModerationLogFilter{ActorID: req.ActorID, SubjectID: req.SubjectID}
	if kind := strings.TrimSpace(req.Kind); kind != "" {
		if !slices.Contains(moderation.Kinds, kind) {
			return refuse(c, http.StatusBadRequest, "kind_unknown",
				"The kind is one of "+strings.Join(moderation.Kinds, ", ")+".")
		}
		filter.Actions = moderation.ActionsOf(kind)
	}
	limit := req.Limit
	if limit < 1 || limit > libs_constants.MaxPageSize {
		limit = libs_constants.DefaultPageSize
	}
	offset := max(req.Start, 0)

	entries, total, err := h.Repos.ModerationLog.Browse(filter, limit, offset)
	if err != nil {
		log.Println("moderation log:", err)
		return c.NoContent(http.StatusInternalServerError)
	}

	var ids []int64
	for _, entry := range entries {
		ids = append(ids, entry.ActorID, entry.SubjectID)
		if strings.HasPrefix(entry.TargetType, "node.") {
			ids = append(ids, entry.TargetID)
		}
	}
	nodes := h.readNodes(viewer, ids)

	items := make([]*ModerationLogItem, 0, len(entries))
	for _, entry := range entries {
		item := &ModerationLogItem{
			ID:        entry.ID,
			Action:    entry.Action,
			Kind:      moderation.KindOf(entry.Action),
			ActorID:   entry.ActorID,
			Actor:     nodeItem(nodes, entry.ActorID),
			SubjectID: entry.SubjectID,
			Subject:   presentItem(nodes, entry.SubjectID),
			Target: ModerationLogTarget{
				Type: entry.TargetType, ID: entry.TargetID, Name: entry.TargetName,
			},
			CreatedAt: entry.CreatedAt.UTC().Format(time.RFC3339),
		}
		if entry.Details != "" && json.Valid([]byte(entry.Details)) {
			item.Details = json.RawMessage(entry.Details)
		}
		if strings.HasPrefix(entry.TargetType, "node.") {
			item.Target.Node = presentItem(nodes, entry.TargetID)
		}
		items = append(items, item)
	}

	return c.JSON(http.StatusOK, libs_responses.List[*ModerationLogItem]{
		Data: items, Pagination: pagination(total, limit, offset),
	})
}

// Actors is who appears in the log as having done something, the most
// recent first: for the select of who did it.
//
//	GET /moderation-log/actors
func (h *moderationLogHandler) Actors(c echo.Context) error {
	viewer := getViewer(c)
	if !h.mayRead(viewer) {
		return c.NoContent(http.StatusForbidden)
	}

	ids, err := h.Repos.ModerationLog.Actors()
	if err != nil {
		log.Println("moderation log actors:", err)
		return c.NoContent(http.StatusInternalServerError)
	}
	nodes := h.readNodes(viewer, ids)

	items := make([]*libs_responses.NodeItem, 0, len(ids))
	for _, id := range ids {
		if item := nodeItem(nodes, id); item != nil {
			items = append(items, item)
		}
	}
	return c.JSON(http.StatusOK, libs_responses.List[*libs_responses.NodeItem]{
		Data: items, Pagination: pagination(len(items), len(items), 0),
	})
}

// readNodes reads the given nodes, deleted ones too and with no access
// check, for administrators, and signs their profile photos' links.
func (h *moderationLogHandler) readNodes(viewer *lib_entities.Viewer, ids []int64) map[int64]*lib_entities.AnahitaNode {
	nodes := map[int64]*lib_entities.AnahitaNode{}

	unique := []int64{}
	for _, id := range ids {
		if id > 0 && !slices.Contains(unique, id) {
			unique = append(unique, id)
		}
	}
	if len(unique) == 0 || h.Srv == nil || h.Srv.GraphNodeGRPC == nil {
		return nodes
	}

	list, err := h.Srv.GraphNodeGRPC.BatchRead(&libs_services.GraphNodeBatchReadRequest{
		IDs: unique, Viewer: viewer,
	})
	if err != nil {
		// The log is still worth reading without its faces.
		log.Println("moderation log: reading its nodes:", err)
		return nodes
	}

	var avatars []lib_entities.AnahitaNodeAvatarInterface
	for _, node := range list {
		if node == nil {
			continue
		}
		nodes[node.ID] = node
		if node.AvatarFilename != "" && node.IsActor() {
			avatars = append(avatars, node)
		}
	}
	if len(avatars) > 0 && h.Srv.FilesGRPC != nil {
		libs_services.BatchPresignAvatar(h.Srv.FilesGRPC, avatars)
	}
	return nodes
}

func nodeItem(nodes map[int64]*lib_entities.AnahitaNode, id int64) *libs_responses.NodeItem {
	node := nodes[id]
	if id <= 0 || node == nil {
		return nil
	}
	return (&libs_responses.NodeResponse{}).MapNodeItem(node)
}

// presentItem is a node while it is there, and nil once it is deleted.
func presentItem(nodes map[int64]*lib_entities.AnahitaNode, id int64) *libs_responses.NodeItem {
	if node := nodes[id]; node == nil || node.DeletedAt != nil {
		return nil
	}
	return nodeItem(nodes, id)
}
