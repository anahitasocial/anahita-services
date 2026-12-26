package handlers

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"syndication/data/repositories"

	an_constants "anahita-libs/constants"
	"anahita-libs/data/entities"
	"anahita-libs/domains"

	"github.com/labstack/echo/v4"
)

// stepUps is where auth-service keeps step-up proofs: one, or none.
type stepUps struct{ proved bool }

func (s *stepUps) Exists(string) (bool, error) { return s.proved, nil }
func (s *stepUps) Del(...string) error         { s.proved = false; return nil }

func person(id int64) *entities.Viewer {
	v := entities.NewViewer()
	v.ID, v.Authenticated = id, true
	v.PersonType = an_constants.PersonTypeRegistered
	v.Scopes = []string{an_constants.OAuthScopeActorsWrite}
	return v
}

func (f *fixture) domainHandler(session *stepUps) *domainHandler {
	env := *f.h.Env
	env.Session = session
	return &domainHandler{&env}
}

// callDomain calls a domain route at /<kind>/<id>/domain.
func (f *fixture) callDomain(handler echo.HandlerFunc, viewer *entities.Viewer, kind, id, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPut, "/", strings.NewReader(body))
	req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	rec := httptest.NewRecorder()
	c := f.e.NewContext(req, rec)
	c.SetPath("/" + kind + "/:id/domain")
	c.SetParamNames("id")
	c.SetParamValues(id)
	c.Set(an_constants.ViewerContextKey, viewer)
	_ = handler(c)
	return rec
}

func shownDomain(t *testing.T, rec *httptest.ResponseRecorder) ProfileDomain {
	t.Helper()
	var d ProfileDomain
	if err := json.Unmarshal(rec.Body.Bytes(), &d); err != nil {
		t.Fatalf("answered %d %s", rec.Code, rec.Body.String())
	}
	return d
}

func TestAPersonProvesTheirDomain(t *testing.T) {
	f := newFixture()
	session := &stepUps{}
	h := f.domainHandler(session)
	amos := person(5)

	if rec := f.callDomain(h.Read, amos, "people", "5", ""); rec.Code != http.StatusNotFound {
		t.Errorf("no domain yet: %d", rec.Code)
	}

	// Not without proving it is them.
	refusedWith(t, f.callDomain(h.Edit, amos, "people", "5", `{"domain": "Rocinante.example"}`),
		http.StatusForbidden, refusedStepUp)

	session.proved = true
	rec := f.callDomain(h.Edit, amos, "people", "5", `{"domain": "Rocinante.example"}`)
	d := shownDomain(t, rec)
	if rec.Code != http.StatusCreated || d.Domain != "rocinante.example" || d.State != DomainProving ||
		d.RecordName != "_anahita.rocinante.example" || !strings.HasPrefix(d.Token, "anahita-") {
		t.Fatalf("set: %d %+v", rec.Code, d)
	}
	if session.proved {
		t.Error("the step-up proof was not spent")
	}

	// Not in the record yet; a file is not enough for a profile.
	f.checker.method = domains.MethodFile
	if d := shownDomain(t, f.callDomain(h.Check, amos, "people", "5", "")); d.State != DomainProving {
		t.Errorf("checked with no record: %+v", d)
	}
	if f.actors.verified[5] != "" {
		t.Errorf("marked before it was proved: %v", f.actors.verified)
	}

	f.checker.method = domains.MethodDNS
	if d := shownDomain(t, f.callDomain(h.Check, amos, "people", "5", "")); d.State != DomainVerified {
		t.Errorf("checked: %+v", d)
	}
	if f.actors.verified[5] != "rocinante.example" {
		t.Errorf("not marked: %v", f.actors.verified)
	}

	// Taken off: after step-up, and the mark with it.
	refusedWith(t, f.callDomain(h.Delete, amos, "people", "5", ""), http.StatusForbidden, refusedStepUp)
	session.proved = true
	if rec := f.callDomain(h.Delete, amos, "people", "5", ""); rec.Code != http.StatusNoContent {
		t.Errorf("deleted: %d", rec.Code)
	}
	if f.actors.verified[5] != "" || len(f.domains.rows) != 0 {
		t.Errorf("still there: %v, %v", f.actors.verified, f.domains.rows)
	}
}

func TestOnlyWhoMayEditAProfileProvesItsDomain(t *testing.T) {
	f := newFixture()
	h := f.domainHandler(&stepUps{proved: true})

	// Somebody else's profile.
	if rec := f.callDomain(h.Edit, person(6), "people", "5", `{"domain": "tycho.example"}`); rec.Code != http.StatusForbidden {
		t.Errorf("another person: %d", rec.Code)
	}
	// A channel's admin (7, in the fixture) may; another person may not.
	if rec := f.callDomain(h.Edit, person(6), "channels", "900", `{"domain": "tycho.example"}`); rec.Code != http.StatusForbidden {
		t.Errorf("not its admin: %d", rec.Code)
	}
	if rec := f.callDomain(h.Edit, person(7), "channels", "900", `{"domain": "tycho.example"}`); rec.Code != http.StatusCreated {
		t.Errorf("its admin: %d %s", rec.Code, rec.Body.String())
	}
	// A kind with no domain.
	if rec := f.callDomain(h.Read, person(5), "events", "5", ""); rec.Code != http.StatusNotFound {
		t.Errorf("an event: %d", rec.Code)
	}
}

func TestADomainIsOneProfiles(t *testing.T) {
	f := newFixture()
	h := f.domainHandler(&stepUps{proved: true})
	f.domains.taken = true

	refusedWith(t, f.callDomain(h.Edit, person(5), "people", "5", `{"domain": "ganymede.example"}`),
		http.StatusConflict, refusedDomainTaken)
	refusedWith(t, f.callDomain(h.Edit, person(5), "people", "5", `{"domain": "localhost"}`),
		http.StatusBadRequest, refusedNotADomain)
}

func TestAChannelsFeedHoldsItsDomain(t *testing.T) {
	f := newFixture()
	h := f.domainHandler(&stepUps{proved: true})
	f.channels.added = []*repositories.Channel{{NodeID: 900, FeedURL: "https://example.com/feed.xml"}}
	f.domains.rows[1] = &repositories.Domain{ID: 1, Domain: "example.com", Host: "www.example.com", ProfileID: 900}
	f.domains.nextID = 1

	d := shownDomain(t, f.callDomain(h.Read, admin(7), "channels", "900", ""))
	if d.Domain != "example.com" || !d.FromFeed || d.State != DomainProving {
		t.Errorf("shown: %+v", d)
	}
	refusedWith(t, f.callDomain(h.Edit, admin(7), "channels", "900", `{"domain": "other.example"}`),
		http.StatusConflict, refusedHasFeed)
	refusedWith(t, f.callDomain(h.Delete, admin(7), "channels", "900", ""),
		http.StatusConflict, refusedHasFeed)
}
