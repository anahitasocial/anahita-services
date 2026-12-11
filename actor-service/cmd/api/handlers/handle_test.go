package handlers

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"actor/data/services"
	libconstants "anahita-libs/constants"
	"anahita-libs/data/entities"
	libservices "anahita-libs/data/services"

	"github.com/labstack/echo/v4"
)

// Profiles kept by alias and type, every one of them visible.
type fakeHandleNodes struct {
	libservices.GraphNodeGRPCInterface
	kept map[string]*entities.AnahitaNode
}

func (f *fakeHandleNodes) ReadByAlias(req *libservices.GraphNodeReadByAlias) (*entities.AnahitaNode, error) {
	if node, ok := f.kept[req.NodeType+" "+req.Alias]; ok {
		return node, nil
	}
	return entities.NewAnahitaNode(), nil
}

func (f *fakeHandleNodes) FilterVisible(ids []int64, _ *entities.Viewer) ([]int64, error) {
	return ids, nil
}

// THE RULE THIS GUARDS: a handle with a server in it may be a group of
// another server as well as a person, and is read where a group is (roadmap
// row 73, phase 5).
func TestAHandleMayBeAGroupOfAnotherServer(t *testing.T) {
	rust := entities.NewAnahitaNode()
	rust.ID, rust.Alias, rust.Type = 31, "rust@lemmy.example", libconstants.NodeActorActivityPubGroupEntityType
	nodes := &fakeHandleNodes{kept: map[string]*entities.AnahitaNode{rust.Type + " " + rust.Alias: rust}}
	h := NewPersonHandler(&Env{Srv: &services.Services{GraphNodeGRPC: nodes}})

	for alias, want := range map[string]int{"@rust@lemmy.example": http.StatusOK, "rust": http.StatusNotFound} {
		rec := httptest.NewRecorder()
		c := echo.New().NewContext(httptest.NewRequest(http.MethodGet, "/", nil), rec)
		c.SetParamNames("alias")
		c.SetParamValues(alias)
		c.Set(libconstants.ViewerContextKey, entities.NewViewer())
		if err := h.Handle(c); err != nil {
			t.Fatal(err)
		}
		var found HandleResponse
		_ = json.Unmarshal(rec.Body.Bytes(), &found)
		if rec.Code != want || (want == http.StatusOK && (found.Kind != "groups" || found.ID != 31)) {
			t.Errorf("%s: %d %+v", alias, rec.Code, found)
		}
	}
}
