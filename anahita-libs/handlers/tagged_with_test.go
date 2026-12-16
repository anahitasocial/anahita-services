package handlers

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"anahita-libs/constants"
	"anahita-libs/data/entities"
	"anahita-libs/data/services"
	"anahita-libs/permissions"
	"anahita-libs/validators"

	"github.com/go-playground/validator/v10"
	"github.com/labstack/echo/v4"
)

type taggedPerms struct {
	permissions.TaggablePermissionsInterface
	may bool
}

func (p taggedPerms) CanBrowse(*entities.Viewer) (bool, error) { return p.may, nil }

type taggedNodes struct {
	services.GraphNodeGRPCInterface
}

func (taggedNodes) Read(id int64) (*entities.AnahitaNode, error) {
	if id != 7 {
		return nil, errors.New("no such node")
	}
	n := entities.NewAnahitaNode()
	n.ID = 7
	return n, nil
}

type taggedGraph struct {
	services.GraphGRPCInterface
	asked *services.GraphBrowseConnectionNodesRequest
}

func (g *taggedGraph) BrowseConnectionNodes(req *services.GraphBrowseConnectionNodesRequest) ([]*entities.AnahitaNode, uint64, error) {
	g.asked = req
	post := entities.NewAnahitaNode()
	post.ID = 12
	return []*entities.AnahitaNode{post}, 3, nil
}

type taggedFiles struct{ services.FilesGRPCInterface }

func (taggedFiles) BatchPresign(paths []string) ([]string, error) { return paths, nil }

type taggedMedia struct{ services.MediaGRPCInterface }

func (taggedMedia) BrowsePhotoFiles([]int64) ([]*entities.PhotoFile, error) { return nil, nil }

// THE RULE THIS GUARDS (roadmap row 170): the posts a hashtag or a location
// is on are listed alike, those the viewer may see, by the edge of its
// kind; refused to somebody who may not browse, and a tag that is not there
// is not found.
func TestThePostsATagIsOnAreListedAlike(t *testing.T) {
	graph := &taggedGraph{}
	readers := func(may bool) TagReaders {
		return TagReaders{Perms: taggedPerms{may: may}, Nodes: taggedNodes{}, Graph: graph, Files: taggedFiles{}, Media: taggedMedia{}}
	}
	ask := func(r TagReaders, id string) *httptest.ResponseRecorder {
		e := echo.New()
		e.Validator = validators.NewRequestValidator(validator.New())
		rec := httptest.NewRecorder()
		c := e.NewContext(httptest.NewRequest(http.MethodGet, "/", nil), rec)
		c.SetParamNames("id")
		c.SetParamValues(id)
		_ = TaggedWith(c, r, constants.EdgeTagLocationType)
		return rec
	}

	if rec := ask(readers(false), "7"); rec.Code != http.StatusForbidden {
		t.Errorf("somebody who may not browse: %d", rec.Code)
	}
	if rec := ask(readers(true), "8"); rec.Code != http.StatusNotFound {
		t.Errorf("a tag that is not there: %d", rec.Code)
	}

	rec := ask(readers(true), "7")
	var page struct {
		Data       []struct{ ID int64 } `json:"data"`
		Pagination struct{ Total uint64 }
	}
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &page) != nil || len(page.Data) != 1 || page.Pagination.Total != 3 {
		t.Fatalf("a page: %d %s", rec.Code, rec.Body.String())
	}
	if a := graph.asked; a.NodeId != 7 || a.EdgeType != constants.EdgeTagLocationType || !a.AccessCheck || a.Direction != constants.GraphQueryDirectionOutbound {
		t.Errorf("asked the graph %+v", a)
	}
}

func (taggedNodes) ReadByAlias(req *services.GraphNodeReadByAlias) (*entities.AnahitaNode, error) {
	if req.Alias != "2026" || req.NodeType != constants.NodeBaseHashtagEntityType {
		return nil, errors.New("no such node")
	}
	n := entities.NewAnahitaNode()
	n.ID = 7
	return n, nil
}

// THE RULE THIS GUARDS (banu.io's speed plan, item 9): a hashtag's posts are
// asked for by its name with ?by=alias, so that its page need not wait for
// the hashtag's id. Only so marked, because a name may be all digits; and
// only where the service says what a name is read as (a location has none).
func TestAHashtagsPostsAreAskedForByItsName(t *testing.T) {
	ask := func(aliasType, id, query string) (*httptest.ResponseRecorder, *taggedGraph) {
		graph := &taggedGraph{}
		r := TagReaders{Perms: taggedPerms{may: true}, Nodes: taggedNodes{}, Graph: graph, Files: taggedFiles{}, Media: taggedMedia{}, AliasType: aliasType}
		e := echo.New()
		e.Validator = validators.NewRequestValidator(validator.New())
		rec := httptest.NewRecorder()
		c := e.NewContext(httptest.NewRequest(http.MethodGet, "/"+query, nil), rec)
		c.SetParamNames("id")
		c.SetParamValues(id)
		_ = TaggedWith(c, r, constants.EdgeTagHashtagType)
		return rec, graph
	}
	hashtag := constants.NodeBaseHashtagEntityType

	if rec, graph := ask(hashtag, "2026", "?by=alias"); rec.Code != http.StatusOK || graph.asked == nil || graph.asked.NodeId != 7 {
		t.Errorf("#2026 by its name: %d %+v", rec.Code, graph.asked)
	}
	if rec, _ := ask(hashtag, "2026", ""); rec.Code != http.StatusNotFound {
		t.Errorf("2026 unmarked is an id, and there is none: %d", rec.Code)
	}
	if rec, _ := ask(hashtag, "nowhere", "?by=alias"); rec.Code != http.StatusNotFound {
		t.Errorf("a name that is not there: %d", rec.Code)
	}
	if rec, _ := ask("", "2026", "?by=alias"); rec.Code != http.StatusNotFound {
		t.Errorf("a location has no name to be asked by: %d", rec.Code)
	}
}
