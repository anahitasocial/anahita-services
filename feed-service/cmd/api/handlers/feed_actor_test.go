package handlers

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"anahita-libs/constants"
	"anahita-libs/data/entities"
	an_services "anahita-libs/data/services"
	"anahita-libs/validators"
	"feed/cmd/api/permissions"
	"feed/config"
	"feed/data/services"

	"github.com/go-playground/validator/v10"
	"github.com/labstack/echo/v4"
)

// oneProfile is the profile a feed is of.
type oneProfile struct {
	an_services.ActorsGRPCInterface
}

func (oneProfile) Read(id int64, viewer *entities.Viewer) (*entities.AnahitaNode, error) {
	n := entities.NewAnahitaNode()
	n.ID = id
	n.Type = constants.NodeActorPersonEntityType
	return n, nil
}

// postsOf is a profile with so many posts, and a graph that must not be
// asked to count them.
type postsOf struct {
	an_services.FeedActorGRPCInterface
	t       *testing.T
	posts   int
	limited uint64
}

func (f *postsOf) Count(*an_services.FeedActorCountRequest, *entities.Viewer) (uint64, error) {
	f.t.Error("a profile's posts were counted")
	return 0, nil
}

func (f *postsOf) Browse(req *an_services.FeedActorBrowseRequest, _ *entities.Viewer) ([]*entities.AnahitaNode, error) {
	f.limited = req.Limit
	var nodes []*entities.AnahitaNode
	for i := int(req.Offset); i < f.posts && uint64(len(nodes)) < req.Limit; i++ {
		n := entities.NewAnahitaNode()
		n.ID = int64(100 + i)
		n.Type = "something.else"
		nodes = append(nodes, n)
	}
	return nodes, nil
}

// THE RULE THIS GUARDS (banu.io's speed plan, item 9): a profile's feed is
// not counted, as the home feed is not. It reads one post more than the
// page, and says whether there is another page.
func TestAProfilesFeedSaysWhetherThereIsMore(t *testing.T) {
	cases := []struct {
		posts, start int
		page         int
		more         bool
	}{
		{posts: 25, start: 0, page: 20, more: true},
		{posts: 25, start: 20, page: 5, more: false},
		{posts: 20, start: 0, page: 20, more: false},
		{posts: 0, start: 0, page: 0, more: false},
	}
	for _, c := range cases {
		feed := &postsOf{t: t, posts: c.posts}
		srv := &services.Services{ActorsGRPC: oneProfile{}, FeedActorGRPC: feed, FilesGRPC: signingFiles{}}
		cfg := &config.Config{DefaultsPath: "../../../../feed-defaults"}
		h := NewFeedActorHandler(&Env{Config: cfg, Srv: srv, Perms: permissions.NewPermissions(&permissions.Env{Config: cfg, Srv: srv})})

		e := echo.New()
		e.Validator = validators.NewRequestValidator(validator.New())
		e.GET("/feeds/actor/:actor_id/", h.Browse)
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, fmt.Sprintf("/feeds/actor/7/?start=%d&limit=20", c.start), nil))

		var got struct {
			Data       []json.RawMessage `json:"data"`
			Pagination struct {
				Total   uint64 `json:"total"`
				HasMore *bool  `json:"has_more"`
			} `json:"pagination"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || rec.Code != http.StatusOK {
			t.Fatalf("%d %s", rec.Code, rec.Body.String())
		}
		if feed.limited != 21 {
			t.Errorf("%d posts from %d: asked the graph for %d, want 21", c.posts, c.start, feed.limited)
		}
		if len(got.Data) != c.page || got.Pagination.HasMore == nil || *got.Pagination.HasMore != c.more || got.Pagination.Total != 0 {
			t.Errorf("%d posts from %d: %d sent, has_more %v, total %d; want %d, %v, 0",
				c.posts, c.start, len(got.Data), got.Pagination.HasMore, got.Pagination.Total, c.page, c.more)
		}
	}
}
