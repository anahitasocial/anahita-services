package handlers

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	libs "anahita-libs/constants"
	"anahita-libs/data/entities"
	"anahita-libs/data/services"
	"anahita-libs/permissions"
	"anahita-libs/responses"
	"anahita-libs/validators"
	anthperms "curation/cmd/api/permissions"
	"curation/constants"
	curation "curation/data/services"

	"github.com/go-playground/validator/v10"
	"github.com/labstack/echo/v4"
)

// The world these tests are in (roadmap row 66): Naomi (1) owns the
// collection 200 and is the only one who may change it; Holden (2) and
// Amos (3) may not. Holden owns the collection 201.
const (
	naomi, holden, amos = 1, 2, 3
	holdensNote         = 10
	aReply              = 11
	anotherCollection   = 12
	hiddenPost          = 13
	amosNote            = 14
	walks, holdens      = 200, 201
	// Rocinante (50) is a group Holden is an admin of, with a collection;
	// Naomi has one nobody may see.
	rocinante          = 50
	rocinantes, unseen = 202, 203
)

// Posts by id, read as anybody may read them; BatchRead answers backwards,
// so that keeping the order is the handler's work.
type fakeMedia struct {
	services.MediaGRPCInterface
	nodes map[int64]*entities.AnahitaNode
}

func (f *fakeMedia) Read(id int64, viewer *entities.Viewer) (*entities.AnahitaNode, error) {
	if node, ok := f.nodes[id]; ok {
		return node, nil
	}
	return nil, errors.New("no such node")
}

func (f *fakeMedia) BatchRead(ids []int64, viewer *entities.Viewer) ([]*entities.AnahitaNode, error) {
	out := []*entities.AnahitaNode{}
	for i := len(ids) - 1; i >= 0; i-- {
		if node, ok := f.nodes[ids[i]]; ok {
			out = append(out, node)
		}
	}
	return out, nil
}

func (f *fakeMedia) BrowsePhotoFiles(ids []int64) ([]*entities.PhotoFile, error) {
	return nil, nil
}

// Every profile a public person, but Rocinante, a group; each lets whoever
// its setting says post collections and timelines there.
type fakeActors struct {
	services.ActorsGRPCInterface
	// Who may post collections on a profile: followers, admins.
	collectionsBy string
}

func (f fakeActors) Read(id int64, viewer *entities.Viewer) (*entities.AnahitaNode, error) {
	kind := libs.NodeActorPersonEntityType
	if id == rocinante {
		kind = libs.NodeActorGroupEntityType
	}
	actor := node(id, kind, id, id)
	actor.FeaturesRaw = []byte(`[{"service":"curation-service","add_permissions":[` +
		`{"entity":"collection","access":"` + f.collectionsBy + `"},` +
		`{"entity":"timeline","access":"` + f.collectionsBy + `"}]}]`)
	return actor, nil
}

func (f fakeActors) BatchRead(req *services.ActorGRPCBatchReadRequest, viewer *entities.Viewer) ([]*entities.AnahitaNode, error) {
	out := []*entities.AnahitaNode{}
	for _, id := range req.IDs {
		actor, _ := f.Read(id, viewer)
		out = append(out, actor)
	}
	return out, nil
}

// Every address signed as it is.
type fakeFiles struct {
	services.FilesGRPCInterface
}

func (fakeFiles) BatchPresign(paths []string) ([]string, error) { return paths, nil }

// Who may see what: everything but the hidden ones.
type fakeGraphNode struct {
	services.GraphNodeGRPCInterface
	hidden map[int64]bool
}

func (f *fakeGraphNode) FilterVisible(ids []int64, viewer *entities.Viewer) ([]int64, error) {
	out := []int64{}
	for _, id := range ids {
		if !f.hidden[id] {
			out = append(out, id)
		}
	}
	return out, nil
}

// The citation edges, and what was asked of them.
type fakeEdges struct {
	services.GraphEdgeGRPCInterface
	held    []*entities.AnahitaEdge
	added   []*entities.AnahitaEdge
	edited  []*entities.AnahitaEdge
	deleted []int64
}

func (f *fakeEdges) BatchReadByFilters(req *services.GraphEdgeBatchReadByFiltersRequest) ([]*entities.AnahitaEdge, error) {
	out := []*entities.AnahitaEdge{}
	for _, edge := range f.held {
		if req.NodeAID > 0 && edge.NodeAID != req.NodeAID {
			continue
		}
		if req.NodeBID > 0 && edge.NodeBID != req.NodeBID {
			continue
		}
		if req.NodeAType != "" && edge.NodeAType != req.NodeAType {
			continue
		}
		if req.NodeBType != "" && edge.NodeBType != req.NodeBType {
			continue
		}
		if len(req.Types) > 0 && edge.Type != req.Types[0] {
			continue
		}
		out = append(out, edge)
	}
	return out, nil
}

func (f *fakeEdges) BatchAdd(edges []*entities.AnahitaEdge) ([]*entities.AnahitaEdge, error) {
	f.added = append(f.added, edges...)
	f.held = append(f.held, edges...)
	return edges, nil
}

func (f *fakeEdges) BatchEdit(edges []*entities.AnahitaEdge) ([]*entities.AnahitaEdge, error) {
	f.edited = append(f.edited, edges...)
	return edges, nil
}

func (f *fakeEdges) BatchDeleteByFilters(req *services.GraphEdgeBatchDeleteByFiltersRequest) error {
	kept := []*entities.AnahitaEdge{}
	for _, edge := range f.held {
		if edge.NodeAID == req.NodeAID && edge.Type == req.Types[0] && edge.NodeBType == req.NodeBType {
			f.deleted = append(f.deleted, edge.ID)
			continue
		}
		kept = append(kept, edge)
	}
	f.held = kept
	return nil
}

func (f *fakeEdges) BatchDelete(ids []int64) error {
	f.deleted = append(f.deleted, ids...)
	return nil
}

// Nobody is related to anybody, but for the admins and the followers of
// a profile.
type fakeSocialgraph struct {
	services.SocialgraphGRPCInterface
	// The admins of each profile.
	admins map[int64][]int64
	// The followers of each profile.
	followers map[int64][]int64
}

func (f fakeSocialgraph) Browse(ids []int64, viewer int64) (map[int64]*entities.ActorRelation, error) {
	out := map[int64]*entities.ActorRelation{}
	for _, id := range ids {
		rel := &entities.ActorRelation{}
		for _, admin := range f.admins[id] {
			rel.HasAdmin = rel.HasAdmin || admin == viewer
		}
		for _, follower := range f.followers[id] {
			rel.IsLeading = rel.IsLeading || follower == viewer
		}
		out[id] = rel
	}
	return out, nil
}

// Anybody may read. A profile changes its own collections, and Holden
// Rocinante's, as its admin.
type fakePerms struct {
	permissions.MediumPermissionsInterface
}

func (fakePerms) CanRead(*permissions.MediumAccessContext) (bool, error)   { return true, nil }
func (fakePerms) CanDelete(*permissions.MediumAccessContext) (bool, error) { return false, nil }
func (fakePerms) CanAdministrate(*permissions.MediumAccessContext) (bool, error) {
	return false, nil
}
func (fakePerms) CanEdit(ctx *permissions.MediumAccessContext) (bool, error) {
	owner := ctx.Medium.GetOwnerID()
	if ctx.Viewer.ID == owner || (owner == rocinante && ctx.Viewer.ID == holden) {
		return true, nil
	}
	return false, errors.New("not an editor")
}

func node(id int64, kind string, owner, author int64) *entities.AnahitaNode {
	n := entities.NewAnahitaNode()
	n.ID, n.Type, n.OwnerID, n.CreatedBy = id, kind, owner, author
	n.OwnerType = libs.NodeActorPersonEntityType
	if owner == rocinante {
		n.OwnerType = libs.NodeActorGroupEntityType
	}
	n.Access = libs.AnahitaAccessPublic
	return n
}

const note = "node.medium.text-service.note.v1"

func citation(collection, ownerType string, from, to int64, ordering int32) *entities.AnahitaEdge {
	return &entities.AnahitaEdge{
		ID: from*1000 + to, Type: libs.EdgeMediumCitationType,
		NodeAID: from, NodeAType: ownerType, NodeBID: to, NodeBType: note,
		Ordering: ordering, CreatedBy: naomi,
	}
}

// world is the handler, with Walks holding the given posts in that order.
func world(holding ...int64) (*CollectionHandler, *fakeEdges) {
	reply := node(aReply, note, holden, holden)
	reply.RootID = holdensNote
	edges := &fakeEdges{}
	for i, id := range holding {
		edges.held = append(edges.held, citation("", constants.NodeMediumCollectionType, walks, id, int32(i+1)))
	}
	return &CollectionHandler{kind: constants.Collection, Env: &Env{
		Perms: &anthperms.Permissions{Media: fakePerms{}},
		Srv: &curation.Services{
			MediaGRPC: &fakeMedia{nodes: map[int64]*entities.AnahitaNode{
				walks:             node(walks, constants.NodeMediumCollectionType, naomi, naomi),
				holdens:           node(holdens, constants.NodeMediumCollectionType, holden, holden),
				holdensNote:       node(holdensNote, note, holden, holden),
				aReply:            reply,
				anotherCollection: node(anotherCollection, constants.NodeMediumCollectionType, naomi, naomi),
				hiddenPost:        node(hiddenPost, note, amos, amos),
				amosNote:          node(amosNote, note, amos, amos),
				rocinantes:        node(rocinantes, constants.NodeMediumCollectionType, rocinante, holden),
				unseen:            node(unseen, constants.NodeMediumCollectionType, naomi, naomi),
			}},
			GraphNodeGRPC: &fakeGraphNode{hidden: map[int64]bool{hiddenPost: true, unseen: true}},
			GraphEdgeGRPC: edges,
			FilesGRPC:     fakeFiles{},
			ActorsGRPC:    fakeActors{collectionsBy: libs.ItemAccessApprove},
			SocialgraphGRPC: fakeSocialgraph{
				admins: map[int64][]int64{rocinante: {holden}},
				// Amos follows Rocinante and Naomi.
				followers: map[int64][]int64{rocinante: {amos}, naomi: {amos}},
			},
		},
	}}, edges
}

// ask makes a request of a handler as somebody, with the route's
// parameters, a query and a JSON body.
func ask(handler echo.HandlerFunc, as int64, params map[string]int64, query string, body any) *httptest.ResponseRecorder {
	e := echo.New()
	e.Validator = validators.NewRequestValidator(validator.New())
	var payload string
	if body != nil {
		raw, _ := json.Marshal(body)
		payload = string(raw)
	}
	// Echo binds the query of a GET alone; a body is a PATCH's.
	method := http.MethodGet
	if body != nil {
		method = http.MethodPatch
	}
	req := httptest.NewRequest(method, "/?"+query, strings.NewReader(payload))
	if body != nil {
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	}
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)
	names, values := []string{}, []string{}
	for name, value := range params {
		names = append(names, name)
		values = append(values, strconv.FormatInt(value, 10))
	}
	c.SetParamNames(names...)
	c.SetParamValues(values...)
	viewer := entities.NewViewer()
	if as > 0 {
		viewer.ID, viewer.PersonType, viewer.Authenticated = as, libs.PersonTypeRegistered, true
		viewer.Scopes = []string{libs.OAuthScopeMediaWrite}
	}
	c.Set(libs.ViewerContextKey, viewer)
	_ = handler(c)
	return rec
}

func refusal(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	got := responses.Refusal{}
	_ = json.Unmarshal(rec.Body.Bytes(), &got)
	return got.Error
}

// THE RULE THIS GUARDS: whoever may change a collection puts in, at its
// end, any post they can see but a reply or a collection; one in it
// already stays where it is; it holds at most 100; nobody else puts in.
func TestAPostIsPutAtTheEndByWhoeverMayChangeIt(t *testing.T) {
	h, edges := world(amosNote)
	put := func(as, post int64) *httptest.ResponseRecorder {
		return ask(h.PutItem, as, map[string]int64{"id": walks, "post_id": post}, "", nil)
	}

	if rec := put(naomi, holdensNote); rec.Code != http.StatusOK || len(edges.added) != 1 {
		t.Fatalf("Naomi puts in Holden's note: %d, added %d", rec.Code, len(edges.added))
	}
	added := edges.added[0]
	if added.NodeAID != walks || added.NodeBID != holdensNote || added.Ordering != 2 ||
		added.Type != libs.EdgeMediumCitationType || added.CreatedBy != naomi {
		t.Errorf("added %+v; want a citation from 200 to 10, second, by Naomi", added)
	}

	if rec := put(naomi, amosNote); rec.Code != http.StatusOK || len(edges.added) != 1 {
		t.Errorf("a post in it already: %d, added %d more", rec.Code, len(edges.added)-1)
	}
	for name, each := range map[string]struct {
		as, post int64
		status   int
		err      string
	}{
		"a reply":                       {naomi, aReply, http.StatusUnprocessableEntity, ErrItemNotAllowed},
		"a collection":                  {naomi, anotherCollection, http.StatusUnprocessableEntity, ErrItemNotAllowed},
		"itself":                        {naomi, walks, http.StatusUnprocessableEntity, ErrItemNotAllowed},
		"a post Naomi may not see":      {naomi, hiddenPost, http.StatusNotFound, ""},
		"a post that is not":            {naomi, 999, http.StatusNotFound, ""},
		"Holden, who may not change it": {holden, holdensNote, http.StatusForbidden, ""},
	} {
		rec := put(each.as, each.post)
		if rec.Code != each.status || (each.err != "" && refusal(t, rec) != each.err) {
			t.Errorf("%s: %d %q; want %d %q", name, rec.Code, refusal(t, rec), each.status, each.err)
		}
	}
	if len(edges.added) != 1 {
		t.Errorf("%d added by what was refused", len(edges.added)-1)
	}

	// Not a collection at all: as if there were none.
	rec := ask(h.PutItem, naomi, map[string]int64{"id": holdensNote, "post_id": amosNote}, "", nil)
	if rec.Code != http.StatusNotFound {
		t.Errorf("putting into a note: %d; want 404", rec.Code)
	}
}

func TestAFullCollectionTakesNoMore(t *testing.T) {
	full := []int64{}
	for i := int64(0); i < constants.MaxItems; i++ {
		full = append(full, 1000+i)
	}
	h, edges := world(full...)
	rec := ask(h.PutItem, naomi, map[string]int64{"id": walks, "post_id": holdensNote}, "", nil)
	if rec.Code != http.StatusUnprocessableEntity || refusal(t, rec) != ErrCollectionFull || len(edges.added) != 0 {
		t.Errorf("the 101st: %d %q, added %d", rec.Code, refusal(t, rec), len(edges.added))
	}
}

// THE RULE THIS GUARDS: a post is taken out by whoever may change the
// collection, and by its own author, never asked before it was put in;
// by nobody else.
func TestAPostIsTakenOutByAnEditorOrItsAuthor(t *testing.T) {
	out := func(as, post int64) (int, []int64) {
		h, edges := world(holdensNote, amosNote)
		rec := ask(h.DeleteItem, as, map[string]int64{"id": walks, "post_id": post}, "", nil)
		return rec.Code, edges.deleted
	}
	for name, each := range map[string]struct {
		as, post int64
		status   int
		gone     int
	}{
		"Naomi, its editor":                {naomi, amosNote, http.StatusOK, 1},
		"Holden, of his own":               {holden, holdensNote, http.StatusOK, 1},
		"Holden, of Amos's":                {holden, amosNote, http.StatusForbidden, 0},
		"Amos, of a post it does not hold": {amos, anotherCollection, http.StatusNotFound, 0},
	} {
		status, deleted := out(each.as, each.post)
		if status != each.status || len(deleted) != each.gone {
			t.Errorf("%s: %d, deleted %v; want %d, %d deleted", name, status, deleted, each.status, each.gone)
		}
	}
}

// THE RULE THIS GUARDS: a new order names every post the collection
// holds, each once, and gives them the places 1 to n.
func TestANewOrderNamesEachPostOnce(t *testing.T) {
	h, edges := world(holdensNote, amosNote, hiddenPost)
	order := func(as int64, ids ...int64) *httptest.ResponseRecorder {
		return ask(h.EditOrder, as, map[string]int64{"id": walks}, "", map[string][]int64{"order": ids})
	}

	if rec := order(naomi, hiddenPost, holdensNote, amosNote); rec.Code != http.StatusOK || len(edges.edited) != 3 {
		t.Fatalf("a new order: %d, edited %d", rec.Code, len(edges.edited))
	}
	got := map[int64]int32{}
	for _, edge := range edges.edited {
		got[edge.NodeBID] = edge.Ordering
	}
	if got[hiddenPost] != 1 || got[holdensNote] != 2 || got[amosNote] != 3 {
		t.Errorf("places %v; want 13 first, 10 second, 14 third", got)
	}

	for name, ids := range map[string][]int64{
		"one left out":  {holdensNote, amosNote},
		"one twice":     {holdensNote, amosNote, amosNote},
		"one not in it": {holdensNote, amosNote, aReply},
		"one too many":  {holdensNote, amosNote, hiddenPost, aReply},
	} {
		if rec := order(naomi, ids...); rec.Code != http.StatusUnprocessableEntity || refusal(t, rec) != ErrOrderMismatch {
			t.Errorf("%s: %d %q; want order_mismatch", name, rec.Code, refusal(t, rec))
		}
	}
	if rec := order(holden, amosNote, holdensNote, hiddenPost); rec.Code != http.StatusForbidden {
		t.Errorf("Holden orders Naomi's: %d; want 403", rec.Code)
	}
	if len(edges.edited) != 3 {
		t.Errorf("%d edited by what was refused", len(edges.edited)-3)
	}
}

// THE RULE THIS GUARDS: Add to collection is told which of one profile's
// collections hold a post, the viewer's own unless another is named.
func TestWhichCollectionsHoldAPost(t *testing.T) {
	h, edges := world(holdensNote)
	edges.held = append(edges.held,
		citation("", constants.NodeMediumCollectionType, holdens, holdensNote, 1),
		// An article citing it is not a collection.
		citation("", "node.medium.text-service.article.v1", amosNote, holdensNote, 0),
	)
	holders := func(as int64, query string) []int64 {
		rec := ask(h.Holders, as, map[string]int64{"post_id": holdensNote}, query, nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("%d", rec.Code)
		}
		got := HoldersResponse{}
		_ = json.Unmarshal(rec.Body.Bytes(), &got)
		sort.Slice(got.Data, func(i, j int) bool { return got.Data[i] < got.Data[j] })
		return got.Data
	}
	if got := holders(naomi, ""); len(got) != 1 || got[0] != walks {
		t.Errorf("Naomi's: %v; want [200]", got)
	}
	if got := holders(holden, ""); len(got) != 1 || got[0] != holdens {
		t.Errorf("Holden's: %v; want [201]", got)
	}
	if got := holders(naomi, "owner_id=2"); len(got) != 1 || got[0] != holdens {
		t.Errorf("Holden's, asked by Naomi: %v; want [201]", got)
	}
	if got := holders(amos, ""); len(got) != 0 {
		t.Errorf("Amos's: %v; want none", got)
	}
}

// The posts read whole come in the order the graph gave, whatever order
// they were read in; one not read is left out.
func TestItemsKeepTheirOrder(t *testing.T) {
	read := []*entities.AnahitaNode{node(3, note, 1, 1), node(1, note, 1, 1), nil}
	got := inOrder([]int64{1, 2, 3}, read)
	if len(got) != 2 || got[0].ID != 1 || got[1].ID != 3 {
		t.Errorf("in order %v; want 1 then 3", got)
	}
}

// Counts in memory, as Valkey would.
type fakeCounter map[string]int64

func (f fakeCounter) Incr(key string, ttl time.Duration) (int64, error) {
	f[key]++
	return f[key], nil
}

func (f fakeCounter) Del(keys ...string) error { return nil }

// THE RULE THIS GUARDS: one person puts at most ItemsPerHour posts in
// collections an hour, every attempt counted, a post put in again too;
// past it, nothing more is put in. Each person is counted apart.
func TestPuttingPostsInIsLimited(t *testing.T) {
	h, edges := world()
	h.Limiter = fakeCounter{}
	put := func(as, in, post int64) int {
		return ask(h.PutItem, as, map[string]int64{"id": in, "post_id": post}, "", nil).Code
	}
	for i := 0; i < constants.ItemsPerHour; i++ {
		if code := put(naomi, walks, holdensNote); code != http.StatusOK {
			t.Fatalf("attempt %d refused: %d", i+1, code)
		}
	}
	if code := put(naomi, walks, amosNote); code != http.StatusTooManyRequests {
		t.Errorf("attempt %d: %d; want 429", constants.ItemsPerHour+1, code)
	}
	if len(edges.added) != 1 {
		t.Errorf("%d put in; want the one", len(edges.added))
	}
	if code := put(holden, rocinantes, amosNote); code == http.StatusTooManyRequests {
		t.Errorf("Holden counted with Naomi")
	}
}

// THE RULE THIS GUARDS (decision 60, the user, 2026-12-08): nothing goes in
// a profile's collections without its consent. Its followers, where its
// setting lets them, ask, and the post waits, in no list of its posts, until
// whoever may change it approves it, when it goes in as put in by whoever
// asked; or declines it, or whoever asked withdraws it. By default, and to
// anybody who does not follow it, nothing at all; nor in a draft.
func TestAFollowersPostWaitsForApproval(t *testing.T) {
	h, edges := world()
	params := func(in, post int64) map[string]int64 { return map[string]int64{"id": in, "post_id": post} }
	put := func(as, in, post int64) int { return ask(h.PutItem, as, params(in, post), "", nil).Code }

	if code := put(amos, walks, holdensNote); code != http.StatusAccepted {
		t.Fatalf("Amos, who follows Naomi, asks: %d; want 202", code)
	}
	if len(edges.added) != 1 || edges.added[0].Type != libs.EdgeMediumItemRequestType || edges.added[0].CreatedBy != amos {
		t.Fatalf("asked as %+v; want one request, by Amos", edges.added)
	}
	if code := put(amos, walks, holdensNote); code != http.StatusAccepted || len(edges.added) != 1 {
		t.Errorf("asked again: %d, %d edges; want 202 and still one", code, len(edges.added))
	}
	if code := put(holden, walks, amosNote); code != http.StatusForbidden {
		t.Errorf("Holden, who does not follow her: %d; want 403", code)
	}

	// Amos sees his own waiting; Holden nothing; Naomi all.
	waiting := func(as int64) int {
		rec := ask(h.Requests, as, map[string]int64{"id": walks}, "", nil)
		got := struct {
			Data []struct {
				AddedBy *struct {
					ID int64 `json:"id"`
				} `json:"added_by"`
			} `json:"data"`
		}{}
		_ = json.Unmarshal(rec.Body.Bytes(), &got)
		if len(got.Data) > 0 && (got.Data[0].AddedBy == nil || got.Data[0].AddedBy.ID != amos) {
			t.Errorf("waiting, to %d, not said to be Amos's", as)
		}
		return len(got.Data)
	}
	if n, m, o := waiting(naomi), waiting(amos), waiting(holden); n != 1 || m != 1 || o != 0 {
		t.Errorf("waiting: Naomi %d, Amos %d, Holden %d; want 1, 1, 0", n, m, o)
	}

	// Only Naomi approves; it goes in as Amos's.
	approve := func(as int64) int { return ask(h.ApproveRequest, as, params(walks, holdensNote), "", nil).Code }
	if code := approve(amos); code != http.StatusForbidden {
		t.Errorf("Amos approves his own: %d; want 403", code)
	}
	if code := approve(naomi); code != http.StatusOK {
		t.Fatalf("Naomi approves: %d", code)
	}
	last := edges.added[len(edges.added)-1]
	if last.Type != libs.EdgeMediumCitationType || last.CreatedBy != amos || last.NodeBID != holdensNote {
		t.Errorf("approved as %+v; want Holden's note, put in by Amos", last)
	}
	if len(edges.deleted) != 1 {
		t.Errorf("the request stayed: %v", edges.deleted)
	}

	// Declined, by Naomi, or withdrawn, by Amos; not by Holden.
	edges.held = append(edges.held, &entities.AnahitaEdge{ID: 77, Type: libs.EdgeMediumItemRequestType,
		NodeAID: walks, NodeBID: amosNote, CreatedBy: amos})
	takeAway := func(as int64) int { return ask(h.DeleteRequest, as, params(walks, amosNote), "", nil).Code }
	if code := takeAway(holden); code != http.StatusNotFound {
		t.Errorf("Holden takes it away: %d; want 404", code)
	}
	if code := takeAway(amos); code != http.StatusNoContent {
		t.Errorf("Amos withdraws it: %d; want 204", code)
	}

	// Nothing in a draft, and nothing by default.
	nodes := h.Srv.MediaGRPC.(*fakeMedia).nodes
	nodes[walks].Draft = true
	if code := put(amos, walks, amosNote); code != http.StatusForbidden {
		t.Errorf("Amos, into Naomi's draft: %d; want 403", code)
	}
	nodes[walks].Draft = false
	h.Srv.ActorsGRPC = fakeActors{collectionsBy: libs.AnahitaAccessAdmins}
	if code := put(amos, walks, amosNote); code != http.StatusForbidden {
		t.Errorf("Amos, where Naomi alone adds: %d; want 403", code)
	}
	if code := put(amos, rocinantes, amosNote); code != http.StatusForbidden {
		t.Errorf("Amos, where Rocinante's admins alone add: %d; want 403", code)
	}
	if code := put(holden, rocinantes, amosNote); code != http.StatusOK {
		t.Errorf("Holden, its admin: %d; want 200", code)
	}
}

// THE RULE THIS GUARDS (decision 60): whoever put a post in takes it out;
// nobody takes out what somebody else put in, but whoever may change the
// collection and the post's author.
func TestWhoeverPutAPostInTakesItOut(t *testing.T) {
	h, edges := world(amosNote, holdensNote)
	edges.held[1].CreatedBy = amos
	out := func(as, post int64) int {
		return ask(h.DeleteItem, as, map[string]int64{"id": walks, "post_id": post}, "", nil).Code
	}
	if code := out(holden, amosNote); code != http.StatusForbidden {
		t.Errorf("Holden takes out Amos's note, which Naomi put in: %d; want 403", code)
	}
	if code := out(amos, holdensNote); code != http.StatusOK {
		t.Errorf("Amos takes out what he put in: %d; want 200", code)
	}
}

// THE RULE THIS GUARDS (the user, 2026-12-08): a post somebody else put
// in says who, so the profile's own picks are told from theirs; what the
// profile or the collection's maker put in says nothing.
func TestAPostPutInBySomebodyElseSaysWho(t *testing.T) {
	h, edges := world(amosNote, holdensNote)
	edges.held[1].CreatedBy = amos
	graph := &datedGraph{}
	h.Srv.GraphGRPC = graph

	rec := ask(h.Items, naomi, map[string]int64{"id": walks}, "", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("items: %d %s", rec.Code, rec.Body.String())
	}
	got := struct {
		Data []struct {
			ID      int64 `json:"id"`
			AddedBy *struct {
				ID int64 `json:"id"`
			} `json:"added_by"`
		} `json:"data"`
	}{}
	_ = json.Unmarshal(rec.Body.Bytes(), &got)
	by := map[int64]int64{}
	for _, item := range got.Data {
		if item.AddedBy != nil {
			by[item.ID] = item.AddedBy.ID
		}
	}
	if len(got.Data) != 2 || by[holdensNote] != amos || by[amosNote] != 0 {
		t.Errorf("added by %v of %d; want Holden's note by Amos alone", by, len(got.Data))
	}
}

// fakeGraph answers a list of a collection's posts with only its total.
type fakeGraph struct {
	services.GraphGRPCInterface
	total uint64
	asked *services.GrapBrowseNeighboursRequest
}

func (f *fakeGraph) BrowseNeighbours(req *services.GrapBrowseNeighboursRequest) ([]*entities.AnahitaNode, uint64, error) {
	f.asked = req
	return nil, f.total, nil
}

// THE RULE THIS GUARDS: a collection says how many of its posts the viewer
// may see, counted as its list of posts counts them, so that the number
// under its title is the number of posts under it (the user, 2026-12-07).
func TestACollectionSaysHowManyOfItsPostsTheViewerMaySee(t *testing.T) {
	h, _ := world(holdensNote, hiddenPost)
	graph := &fakeGraph{total: 1}
	h.Srv.GraphGRPC = graph

	rec := ask(h.Read, amos, map[string]int64{"id": walks}, "", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("read: %d %s", rec.Code, rec.Body.String())
	}
	got := struct {
		ItemCount *uint64 `json:"item_count"`
	}{}
	_ = json.Unmarshal(rec.Body.Bytes(), &got)
	if got.ItemCount == nil || *got.ItemCount != 1 {
		t.Fatalf("item_count: %v, want 1", got.ItemCount)
	}
	if graph.asked == nil || !graph.asked.AccessCheck || graph.asked.Viewer == nil || graph.asked.Viewer.ID != amos {
		t.Fatalf("counted without the viewer's access: %+v", graph.asked)
	}
	if graph.asked.NodeId != walks || graph.asked.Direction != libs.GraphQueryDirectionOutbound {
		t.Fatalf("counted the wrong list: %+v", graph.asked)
	}
}

// A collection's posts, as fakeMedia has them, with which reading was asked
// for.
type taggedMedia struct {
	*fakeMedia
	withTags int
}

func (f *taggedMedia) BatchReadWithTags(ids []int64, viewer *entities.Viewer) ([]*entities.AnahitaNode, error) {
	f.withTags++
	read, err := f.fakeMedia.BatchRead(ids, viewer)
	for _, node := range read {
		node.Tags = &entities.PostTags{Hashtags: []entities.PostTag{{ID: 7, Name: "rocinante"}}}
	}
	return read, err
}

type listingGraph struct {
	services.GraphGRPCInterface
	found []*entities.AnahitaNode
}

func (f *listingGraph) BrowseNeighbours(req *services.GrapBrowseNeighboursRequest) ([]*entities.AnahitaNode, uint64, error) {
	return f.found, uint64(len(f.found)), nil
}

// THE RULE THIS GUARDS (roadmap row 204 of anahita-web): a collection's
// posts carry their tags when include=tags asks for them, and only then:
// without it, the list costs what it always did, and says nothing of tags.
func TestACollectionsPostsCarryTheirTagsWhenAskedFor(t *testing.T) {
	h, _ := world(holdensNote)
	media := &taggedMedia{fakeMedia: h.Srv.MediaGRPC.(*fakeMedia)}
	h.Srv.MediaGRPC = media
	h.Srv.GraphGRPC = &listingGraph{found: []*entities.AnahitaNode{{ID: holdensNote}}}

	rec := ask(h.Items, amos, map[string]int64{"id": walks}, "", nil)
	if rec.Code != http.StatusOK || media.withTags != 0 || strings.Contains(rec.Body.String(), `"hashtags"`) {
		t.Fatalf("without include: %d, read with tags %d times, %s", rec.Code, media.withTags, rec.Body.String())
	}

	rec = ask(h.Items, amos, map[string]int64{"id": walks}, "include=tags", nil)
	if rec.Code != http.StatusOK || media.withTags != 1 {
		t.Fatalf("with include=tags: %d, read with tags %d times", rec.Code, media.withTags)
	}
	if body := rec.Body.String(); !strings.Contains(body, `"hashtags":[{"id":7,"name":"rocinante"}]`) ||
		!strings.Contains(body, `"locations":[]`) || !strings.Contains(body, `"mentions":[]`) {
		t.Errorf("tags in %s", body)
	}

	if rec := ask(h.Items, amos, map[string]int64{"id": walks}, "include=everything", nil); rec.Code != http.StatusBadRequest {
		t.Errorf("include=everything: %d; want 400", rec.Code)
	}
}
