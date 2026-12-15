package handlers

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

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

// meetingFeed answers only once counting and reading have both begun: asked
// one after the other, each gives up waiting for the other and says so.
type meetingFeed struct {
	an_services.FeedActorGRPCInterface
	counting, reading chan struct{}
	alone             chan string
}

func (f *meetingFeed) Count(*an_services.FeedActorCountRequest, *entities.Viewer) (uint64, error) {
	close(f.counting)
	select {
	case <-f.reading:
	case <-time.After(time.Second):
		f.alone <- "count"
	}
	return 3, nil
}

func (f *meetingFeed) Browse(*an_services.FeedActorBrowseRequest, *entities.Viewer) ([]*entities.AnahitaNode, error) {
	close(f.reading)
	select {
	case <-f.counting:
	case <-time.After(time.Second):
		f.alone <- "browse"
	}
	return nil, nil
}

// THE RULE THIS GUARDS (banu.io's speed plan, item 9): a profile's feed
// counts its posts and reads its page at the same time, not one after the
// other; each took about 40 ms there.
func TestAProfilesFeedCountsAndReadsAtOnce(t *testing.T) {
	feed := &meetingFeed{counting: make(chan struct{}), reading: make(chan struct{}), alone: make(chan string, 2)}
	srv := &services.Services{ActorsGRPC: oneProfile{}, FeedActorGRPC: feed}
	cfg := &config.Config{DefaultsPath: "../../../../feed-defaults"}
	h := NewFeedActorHandler(&Env{Config: cfg, Srv: srv, Perms: permissions.NewPermissions(&permissions.Env{Config: cfg, Srv: srv})})

	e := echo.New()
	e.Validator = validators.NewRequestValidator(validator.New())
	e.GET("/feeds/actor/:actor_id/", h.Browse)
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/feeds/actor/7/", nil))

	close(feed.alone)
	for step := range feed.alone {
		t.Errorf("%s waited alone: the two ran one after the other", step)
	}
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"total":3`) {
		t.Errorf("%d %s", rec.Code, rec.Body.String())
	}
	if timing := rec.Header().Get("Server-Timing"); !strings.Contains(timing, "count;") || !strings.Contains(timing, "browse;") {
		t.Errorf("Server-Timing %q", timing)
	}
}
