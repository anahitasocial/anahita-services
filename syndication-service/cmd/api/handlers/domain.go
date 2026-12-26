package handlers

import (
	"errors"
	"fmt"
	"log"
	"net/http"
	"time"

	"syndication/data/repositories"

	an_constants "anahita-libs/constants"
	"anahita-libs/data/entities"
	"anahita-libs/domains"
	an_handlers "anahita-libs/handlers"
	"anahita-libs/ratelimit"
	"anahita-libs/sessions"

	"github.com/labstack/echo/v4"
)

// A profile's verified domain (roadmap row 63 of anahita-web): a person, a
// group or a channel proves it holds a domain by a TXT record, and shows it
// with a mark. Here, beside a channel's proof, with the same table, checker
// and daily look (the user, 2026-12-05). See docs/profiles.md.
type domainHandler struct {
	*Env
}

// Why a domain is refused, as `{"error": "…"}`.
const (
	refusedDomainTaken = "domain_taken"
	refusedStepUp      = "step_up_required"
)

// The states of a profile's domain.
const (
	// Its token is given and not yet found.
	DomainProving = "proving"
	// Found, and found again each day.
	DomainVerified = "verified"
	// Not found since failing_since: still verified for a week.
	DomainFailing = "failing"
	// Gone a week: the mark is off until it is found again.
	DomainLapsed = "lapsed"
)

// Each check looks a name up in DNS: a few times an hour each.
var domainCheckLimit = ratelimit.Limit{Max: 30, Window: time.Hour}

// The kinds of profile with a domain, by the first part of their address.
var domainKinds = map[string]string{
	"people":   an_constants.NodeActorPersonEntityType,
	"groups":   an_constants.NodeActorGroupEntityType,
	"channels": an_constants.NodeActorChannelEntityType,
}

// What instance.json calls each kind, for one the server does not offer.
var domainKindOffered = map[string]string{
	"groups":   "group",
	"channels": "channel",
}

// DomainRequest names a profile.
type DomainRequest struct {
	// The profile's id.
	ID int64 `param:"id" validate:"required,min=1"`
}

// DomainSetRequest is the domain a profile is to prove.
type DomainSetRequest struct {
	// The profile's id.
	ID int64 `param:"id" validate:"required,min=1"`
	// `example.org`, or a name under it, `news.example.org`.
	Domain string `json:"domain" validate:"required,max=253"`
}

// ProfileDomain is a profile's domain, as those who may edit it see it.
type ProfileDomain struct {
	// The domain, as DNS knows it (punycode), and as people read it.
	Domain  string `json:"domain"`
	Display string `json:"display"`
	// `proving`, `verified`, `failing` (not found lately; verified for a
	// week since `failing_since`) or `lapsed`.
	State string `json:"state"`
	// A TXT record of this name, holding the token.
	RecordName string `json:"record_name"`
	Token      string `json:"token"`
	// Proved by a channel's feed being connected: changed or taken off
	// only with the feed.
	FromFeed     bool       `json:"from_feed,omitempty"`
	VerifiedAt   *time.Time `json:"verified_at,omitempty"`
	CheckedAt    *time.Time `json:"checked_at,omitempty"`
	FailingSince *time.Time `json:"failing_since,omitempty"`
}

// Read is a profile's domain, for whoever may edit the profile.
//
// GET /:kind/:id/domain
func (h *domainHandler) Read(c echo.Context) error {
	profile, status := h.profileEdited(c)
	if status != 0 {
		return c.NoContent(status)
	}
	ctx := c.Request().Context()
	domain, err := h.Srv.Domains.OfProfile(ctx, profile.ID)
	if errors.Is(err, repositories.ErrNotFound) {
		return c.NoContent(http.StatusNotFound)
	}
	if err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}
	fromFeed, err := h.fromFeed(c, profile)
	if err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}
	return c.JSON(http.StatusOK, h.shown(domain, fromFeed))
}

// Edit starts proving a domain, or another in place of the one there was: a
// new token, and the mark off until it is found. After step-up.
//
// PUT /:kind/:id/domain
func (h *domainHandler) Edit(c echo.Context) error {
	profile, status := h.profileEdited(c)
	if status != 0 {
		return c.NoContent(status)
	}
	req := &DomainSetRequest{}
	if err := c.Bind(req); err != nil || c.Validate(req) != nil {
		return c.NoContent(http.StatusBadRequest)
	}
	viewer := getViewer(c)
	if err := h.requireStepUp(viewer.ID); err != nil {
		return stepUpRefusal(c, err)
	}

	site, err := domains.SiteOf(req.Domain)
	if err != nil {
		return c.JSON(http.StatusBadRequest, refusal{refusedNotADomain})
	}

	ctx := c.Request().Context()
	if status := h.refuseFromFeed(c, profile); status != 0 {
		return c.JSON(status, refusal{refusedHasFeed})
	}
	if taken, err := h.Srv.Domains.TakenByAnother(ctx, site.Domain, profile.ID); err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	} else if taken {
		return c.JSON(http.StatusConflict, refusal{refusedDomainTaken})
	}

	token, err := domains.NewToken()
	if err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}
	if err := h.Srv.Domains.DeleteOfProfile(ctx, profile.ID); err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}
	if _, err := h.Srv.ActorsGRPC.EditVerifiedDomain(profile.ID, ""); err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}
	id, err := h.Srv.Domains.AddForProfile(ctx, &repositories.Domain{
		Domain:    site.Domain,
		Host:      site.Domain,
		Token:     token,
		PersonID:  viewer.ID,
		ProfileID: profile.ID,
	})
	if err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}
	h.clearStepUp(viewer.ID)

	domain, err := h.Srv.Domains.Read(ctx, id)
	if err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}
	return c.JSON(http.StatusCreated, h.shown(domain, false))
}

// Check looks for the token in the TXT record now, as often as the one
// proving likes, within the limit. Found, the profile is marked verified.
//
// POST /:kind/:id/domain/check
func (h *domainHandler) Check(c echo.Context) error {
	profile, status := h.profileEdited(c)
	if status != 0 {
		return c.NoContent(status)
	}
	viewer := getViewer(c)
	if ratelimit.Exceeded(h.Limiter, "domain_check", fmt.Sprint(viewer.ID), domainCheckLimit) {
		return c.NoContent(http.StatusTooManyRequests)
	}

	ctx := c.Request().Context()
	domain, err := h.Srv.Domains.OfProfile(ctx, profile.ID)
	if errors.Is(err, repositories.ErrNotFound) {
		return c.NoContent(http.StatusNotFound)
	}
	if err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}
	fromFeed, err := h.fromFeed(c, profile)
	if err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}

	site := domains.Site{Host: domain.Host, Domain: domain.Domain}
	method := domains.MethodDNS
	if fromFeed {
		// A feed's site may have proved it by the file: it is looked at as
		// it was proved.
		method, err = h.Domains.Check(ctx, site, domain.Token)
	} else {
		err = h.Domains.CheckRecord(ctx, site, domain.Token)
	}
	if errors.Is(err, domains.ErrNotFound) {
		return c.JSON(http.StatusOK, h.shown(domain, fromFeed))
	}
	if err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}

	// Proved meanwhile by another profile: one profile a domain.
	if taken, err := h.Srv.Domains.TakenByAnother(ctx, domain.Domain, profile.ID); err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	} else if taken {
		return c.JSON(http.StatusConflict, refusal{refusedDomainTaken})
	}

	if err := h.Srv.Domains.Proved(ctx, domain.ID, method); err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}
	if _, err := h.Srv.ActorsGRPC.EditVerifiedDomain(profile.ID, domain.Domain); err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}
	if fromFeed && domain.FailingSince != nil {
		_ = h.Srv.Channels.ResumeAfterProof(ctx, domain.ID)
	}

	domain, err = h.Srv.Domains.Read(ctx, domain.ID)
	if err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}
	return c.JSON(http.StatusOK, h.shown(domain, fromFeed))
}

// Delete takes the domain off, and the mark with it. After step-up.
//
// DELETE /:kind/:id/domain
func (h *domainHandler) Delete(c echo.Context) error {
	profile, status := h.profileEdited(c)
	if status != 0 {
		return c.NoContent(status)
	}
	viewer := getViewer(c)
	if err := h.requireStepUp(viewer.ID); err != nil {
		return stepUpRefusal(c, err)
	}

	ctx := c.Request().Context()
	if _, err := h.Srv.Domains.OfProfile(ctx, profile.ID); errors.Is(err, repositories.ErrNotFound) {
		return c.NoContent(http.StatusNotFound)
	} else if err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}
	if status := h.refuseFromFeed(c, profile); status != 0 {
		return c.JSON(status, refusal{refusedHasFeed})
	}
	if err := h.Srv.Domains.DeleteOfProfile(ctx, profile.ID); err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}
	if _, err := h.Srv.ActorsGRPC.EditVerifiedDomain(profile.ID, ""); err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}
	h.clearStepUp(viewer.ID)
	return c.NoContent(http.StatusNoContent)
}

// shown is a domain as its profile's editors see it.
func (h *domainHandler) shown(d *repositories.Domain, fromFeed bool) ProfileDomain {
	return ProfileDomain{
		Domain:       d.Domain,
		Display:      domains.Display(d.Domain),
		State:        domainState(d, time.Now()),
		RecordName:   domains.RecordPrefix + d.Domain,
		Token:        d.Token,
		FromFeed:     fromFeed,
		VerifiedAt:   d.VerifiedAt,
		CheckedAt:    d.CheckedAt,
		FailingSince: d.FailingSince,
	}
}

func domainState(d *repositories.Domain, now time.Time) string {
	switch {
	case !d.Proved():
		return DomainProving
	case d.Lapsed(now):
		return DomainLapsed
	case d.FailingSince != nil:
		return DomainFailing
	}
	return DomainVerified
}

// profileEdited is the profile of the address, made here, which the viewer
// may edit: the person themselves, a group's or channel's admins, or the
// server's administrators. Anybody else is refused, and a profile that is
// not there, or from elsewhere, is not found.
func (h *domainHandler) profileEdited(c echo.Context) (*entities.AnahitaNode, int) {
	viewer := getViewer(c)
	if viewer == nil || !viewer.Authenticated || viewer.ID <= 0 {
		return nil, http.StatusUnauthorized
	}
	if !viewer.HasScope(an_constants.OAuthScopeActorsWrite) {
		return nil, http.StatusForbidden
	}
	kind := kindOf(c)
	entityType, ok := domainKinds[kind]
	if !ok {
		return nil, http.StatusNotFound
	}
	if offered, ok := domainKindOffered[kind]; ok && !an_handlers.ProfileOffered(h.Srv.GraphGRPC, offered) {
		return nil, http.StatusNotFound
	}
	req := &DomainRequest{}
	if err := (&echo.DefaultBinder{}).BindPathParams(c, req); err != nil || c.Validate(req) != nil {
		return nil, http.StatusBadRequest
	}

	profile, err := h.Srv.ActorsGRPC.ReadOfType(req.ID, entityType, viewer)
	if err != nil || profile == nil || profile.ID == 0 || profile.URI != "" {
		return nil, http.StatusNotFound
	}
	if viewer.IsAdmin() || (kind == "people" && viewer.ID == profile.ID) {
		return profile, 0
	}
	if kind == "people" {
		return nil, http.StatusForbidden
	}
	admins, err := h.Srv.ActorAdminsGRPC.Browse(profile.ID)
	if err != nil {
		log.Println(err)
		return nil, http.StatusInternalServerError
	}
	for _, admin := range admins {
		if admin != nil && admin.ID == viewer.ID {
			return profile, 0
		}
	}
	return nil, http.StatusForbidden
}

// kindOf is the first part of the address: people, groups or channels.
func kindOf(c echo.Context) string {
	path := c.Path()
	for kind := range domainKinds {
		if len(path) > len(kind)+1 && path[1:len(kind)+1] == kind {
			return kind
		}
	}
	return ""
}

// fromFeed says whether the profile is a channel reading a feed: its domain
// is the feed's (the user, 2026-11-23).
func (h *domainHandler) fromFeed(c echo.Context, profile *entities.AnahitaNode) (bool, error) {
	if profile.Type != an_constants.NodeActorChannelEntityType {
		return false, nil
	}
	_, err := h.Srv.Channels.Of(c.Request().Context(), profile.ID)
	if errors.Is(err, repositories.ErrNotFound) {
		return false, nil
	}
	return err == nil, err
}

// refuseFromFeed refuses to change a domain a feed rests on: 409, or 500
// when that cannot be told.
func (h *domainHandler) refuseFromFeed(c echo.Context, profile *entities.AnahitaNode) int {
	fromFeed, err := h.fromFeed(c, profile)
	if err != nil {
		log.Println(err)
		return http.StatusInternalServerError
	}
	if fromFeed {
		return http.StatusConflict
	}
	return 0
}

// requireStepUp refuses unless the viewer proved themselves at
// auth-service's /reauth/* in the last few minutes. Fails closed.
func (h *Env) requireStepUp(personID int64) error {
	if h.Session == nil {
		return errors.New("step-up: no session store; refusing")
	}
	return sessions.RequireStepUp(h.Session, personID)
}

// clearStepUp spends the proof: one proof, one change.
func (h *Env) clearStepUp(personID int64) {
	if h.Session == nil {
		return
	}
	if err := sessions.ClearStepUp(h.Session, personID); err != nil {
		log.Printf("step-up: clear failed (person=%d): %v", personID, err)
	}
}

// stepUpRefusal is 403 `step_up_required` for a missing proof, which the
// app answers by asking for one, and 500 when the store cannot be read.
func stepUpRefusal(c echo.Context, err error) error {
	if errors.Is(err, sessions.ErrStepUpRequired) {
		return c.JSON(http.StatusForbidden, refusal{refusedStepUp})
	}
	log.Println(err)
	return c.NoContent(http.StatusInternalServerError)
}
