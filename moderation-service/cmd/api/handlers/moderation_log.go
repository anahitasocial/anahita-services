package handlers

import (
	"encoding/json"
	"log"
	"net/http"
	"slices"
	"strings"
	"time"

	"moderation/data/repositories"
	"moderation/requests"
	"moderation/responses"

	libs_constants "anahita-libs/constants"
	libs_entities "anahita-libs/data/entities"
	"anahita-libs/moderation"
	libs_responses "anahita-libs/responses"

	"github.com/labstack/echo/v4"
)

// The moderation log (roadmap row 232 of anahita-web): what administrators
// do, read by every administrator, the whole of it. Every service writes it;
// this is where it is read (roadmap row 247).
type moderationLogHandler struct {
	*Env
}

// Browse is the log, newest first.
//
//	GET /moderation-log
func (h *moderationLogHandler) Browse(c echo.Context) error {
	if err := h.Perms.CanBrowseCases(getViewer(c)); err != nil {
		return c.NoContent(http.StatusForbidden)
	}

	req := &requests.ModerationLogBrowse{}
	if err := (&echo.DefaultBinder{}).BindQueryParams(c, req); err != nil {
		return c.NoContent(http.StatusBadRequest)
	}
	filter := repositories.ModerationLogFilter{ActorID: req.ActorID, SubjectID: req.SubjectID}
	if kind := strings.TrimSpace(req.Kind); kind != "" {
		if !slices.Contains(moderation.Kinds, kind) {
			return c.JSON(http.StatusBadRequest, libs_responses.Refusal{
				Error:       "kind_unknown",
				Description: "The kind is one of " + strings.Join(moderation.Kinds, ", ") + ".",
			})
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
	nodes := h.readNodes(ids)

	items := make([]*responses.ModerationLogItem, 0, len(entries))
	for _, entry := range entries {
		item := &responses.ModerationLogItem{
			ID:        entry.ID,
			Action:    entry.Action,
			Kind:      moderation.KindOf(entry.Action),
			ActorID:   entry.ActorID,
			Actor:     nodeItem(nodes, entry.ActorID),
			SubjectID: entry.SubjectID,
			Subject:   presentItem(nodes, entry.SubjectID),
			Target: responses.ModerationLogTarget{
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

	return c.JSON(http.StatusOK, libs_responses.List[*responses.ModerationLogItem]{
		Data: items, Pagination: logPage(total, limit, offset),
	})
}

// Actors is who appears in the log as having done something, the most
// recent first: for the select of who did it.
//
//	GET /moderation-log/actors
func (h *moderationLogHandler) Actors(c echo.Context) error {
	if err := h.Perms.CanBrowseCases(getViewer(c)); err != nil {
		return c.NoContent(http.StatusForbidden)
	}

	ids, err := h.Repos.ModerationLog.Actors()
	if err != nil {
		log.Println("moderation log actors:", err)
		return c.NoContent(http.StatusInternalServerError)
	}
	nodes := h.readNodes(ids)

	items := make([]*libs_responses.NodeItem, 0, len(ids))
	for _, id := range ids {
		if item := nodeItem(nodes, id); item != nil {
			items = append(items, item)
		}
	}
	return c.JSON(http.StatusOK, libs_responses.List[*libs_responses.NodeItem]{
		Data: items, Pagination: logPage(len(items), len(items), 0),
	})
}

func logPage(total, limit, offset int) libs_responses.Pagination {
	return libs_responses.Pagination{Total: uint64(total), Limit: uint64(limit), Offset: uint64(offset)}
}

func nodeItem(nodes map[int64]*libs_entities.AnahitaNode, id int64) *libs_responses.NodeItem {
	node := nodes[id]
	if id <= 0 || node == nil {
		return nil
	}
	return (&libs_responses.NodeResponse{}).MapNodeItem(node)
}

// presentItem is a node while it is there, and nil once it is deleted.
func presentItem(nodes map[int64]*libs_entities.AnahitaNode, id int64) *libs_responses.NodeItem {
	if node := nodes[id]; node == nil || node.DeletedAt != nil {
		return nil
	}
	return nodeItem(nodes, id)
}
