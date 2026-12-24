package handlers

import (
	"database/sql"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"auth/constants"
	"auth/data/entities"
	"auth/requests"
	"auth/responses"

	libs_requests "anahita-libs/requests"
	libs_responses "anahita-libs/responses"

	libs_constants "anahita-libs/constants"
	"anahita-libs/moderation"

	"github.com/labstack/echo/v4"
)

type inviteHandler struct {
	*Env
}

func newInviteHandler(env *Env) *inviteHandler {
	return &inviteHandler{env}
}

func (h *inviteHandler) Browse(c echo.Context) error {
	var (
		err    error
		viewer = getViewer(c)
		req    = libs_requests.NewBrowse()
	)

	if err = c.Bind(req); err != nil {
		log.Println(err)
		return c.NoContent(http.StatusBadRequest)
	}

	if err = c.Validate(req); err != nil {
		log.Println(err)
		return c.NoContent(http.StatusBadRequest)
	}

	if err := h.Perms.Invite.CanBrowse(viewer); err != nil {
		log.Println(err)
		return c.NoContent(http.StatusForbidden)
	}

	resp := &responses.InviteList{
		Data: []*responses.InviteItem{},
		Pagination: libs_responses.Pagination{
			Limit:  req.Limit,
			Offset: req.Offset,
		},
	}

	// The viewer's OWN invitations, not the site's.
	//
	// An invite row carries the address it was sent to, so an unscoped
	// list handed every administrator the address of everybody every
	// other administrator had invited — people who have no account
	// here and never agreed to appear on anybody's screen. Being
	// allowed to invite is not being allowed to read someone else's
	// correspondence.
	//
	// Scoped for administrators too, not only for ordinary accounts.
	// There is no operational need to read another person's
	// invitations: revoking one is CanDeleteOwn, which is already
	// limited the same way, and an abuse investigation belongs in the
	// audit trail rather than in a management screen.
	resp.Pagination.Total, err = h.Repos.Tokens.CountFrom(constants.TokenTypeInvite, viewer.ID)
	if err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}

	invites, err := h.Repos.Tokens.BrowseFrom(constants.TokenTypeInvite, viewer.ID, req)
	if err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}

	invitesResp := &responses.InviteResponse{}
	resp.Data = invitesResp.MapInviteItems(invites)

	// How many are waiting, by the same count Add checks against the
	// viewer's entitlement (userinfo), so that a client can stop offering
	// the form at the limit.
	resp.Pending, err = h.Repos.Tokens.CountPendingFrom(constants.TokenTypeInvite, viewer.ID)
	if err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}

	return c.JSON(http.StatusOK, resp)
}

func (h *inviteHandler) Add(c echo.Context) error {
	var (
		err    error
		viewer = getViewer(c)
		req    = &requests.InviteAdd{}
	)

	if err = c.Bind(req); err != nil {
		log.Println(err)
		return c.NoContent(http.StatusBadRequest)
	}

	if err = c.Validate(req); err != nil {
		log.Println(err)
		return c.NoContent(http.StatusBadRequest)
	}

	// `closed` suspends invitations along with self-serve registration, and
	// it is the only mode that does. Checked before the permission so an
	// administrator is told the site is locked down rather than that they
	// lack a privilege they plainly have.
	if !h.Config.AllowsInvitations() {
		log.Println("invite add: refused, registration is closed")
		return refuse(c, http.StatusForbidden, "invitations_closed",
			"This site is locked down and is not issuing invitations.")
	}

	if err := h.Perms.Invite.CanAdd(viewer); err != nil {
		log.Println(err)
		// 403. This said StatusPaymentRequired — 402 — which is not a
		// permission failure and is not something any client knows how to
		// act on.
		return c.NoContent(http.StatusForbidden)
	}

	browseReq := libs_requests.NewBrowse()
	browseReq.Limit = libs_constants.MaxPageSize

	// sql.ErrNoRows is the ANSWER, not a failure: nobody holds this address,
	// which is the whole point of inviting them.
	//
	// Treating every error as a fault meant this returned 500 for every
	// legitimate invitation — the only address that did NOT 500 was one that
	// already had an account, which is the case that is supposed to be
	// refused. Sending an invite has never worked. Same bug, same shape, as
	// the existing-account check in invite_accept.go.
	user, err := h.Repos.Users.ReadByEmail(req.Email)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		log.Println("invite add: existing-account check failed:", err)
		return c.NoContent(http.StatusInternalServerError)
	}
	if user != nil {
		return c.NoContent(http.StatusConflict)
	}

	// The cap on outstanding invitations, before the rate limits.
	//
	// Checked first because hitting your own cap is not abuse and should not
	// spend rate-limit budget — the counters exist to meter somebody sending
	// too fast, and this person is not sending at all.
	//
	// Self-healing: pending excludes used and expired invitations, so a slot
	// frees when somebody accepts, when a link lapses, and when it is revoked.
	// Nobody has to administer a reset.
	isAdmin := viewer != nil && viewer.IsAdminOrSuperAdmin()
	maxPending := h.Config.GetInvitePendingMax(isAdmin)

	pending, err := h.Repos.Tokens.CountPendingFrom(constants.TokenTypeInvite, viewer.ID)
	if err != nil {
		log.Println("invite add: could not count outstanding invitations:", err)
		return c.NoContent(http.StatusInternalServerError)
	}

	if pending >= maxPending {
		log.Printf("invite add: at the cap (person=%d, pending=%d, max=%d)",
			viewer.ID, pending, maxPending)
		// Says the number and how a slot frees. "You have reached your limit"
		// leaves somebody with nothing to do but wait for something they have
		// not been told about.
		return refuse(c, http.StatusConflict, "too_many_invitations", fmt.Sprintf(
			"You have %d invitations outstanding, which is the limit. "+
				"One frees up when an invitation is accepted, expires, or you "+
				"revoke it.", pending))
	}

	// Metered here, after the cheap refusals and before anything is written
	// or sent.
	//
	// Two counters, because they answer different questions. The per-person
	// one bounds how fast one account can turn the mail service into an
	// outbound relay. The per-recipient one bounds how often ONE address can
	// be mailed by this site — a thing no single inviter's budget can see,
	// since a person who does not want to be invited is not made happier by
	// the invitations arriving from different senders.
	//
	// Both count, so they belong on the path where the attempt happens. See
	// the note on rateLimitExceeded.
	if h.rateLimitExceeded(rateLimitScopeInvitePerson, strconv.FormatInt(viewer.ID, 10)) {
		log.Printf("invite add: rate limited (person=%d)", viewer.ID)
		return c.NoContent(http.StatusTooManyRequests)
	}

	if h.rateLimitExceeded(rateLimitScopeInviteEmail, strings.ToLower(req.Email)) {
		// Deliberately the same status as the counter above, and nothing in
		// the body. Saying "that address has been invited too often" would
		// tell an inviter something about somebody else's mail — including
		// that somebody else had invited them.
		log.Println("invite add: recipient rate limited")
		return c.NoContent(http.StatusTooManyRequests)
	}

	token := entities.NewToken()
	token.ExpiredAfter = constants.TokenExpiryTime
	token.Type = constants.TokenTypeInvite
	token.IsUsed = false
	token.CreatedAt = time.Now()
	token.CreatedBy = viewer.ID
	token.UpdatedAt = time.Now()
	token.UpdatedBy = viewer.ID
	token.RecipientEmail = req.Email
	token.Status = constants.TokenStatusPending
	if err := token.GenerateToken(); err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}

	if err = token.Validate(); err != nil {
		log.Println(err)
		return c.NoContent(http.StatusBadRequest)
	}

	token, err = h.Repos.Tokens.Add(token)
	if err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}

	// The invitation itself. Until this was restored the token existed only
	// in the JSON response, so an invitee was never sent their link and could
	// not accept — a broken feature rather than a missing notification.
	//
	// The inviter is re-read rather than taken from the viewer: the message
	// names them ("Ada Lovelace invited you to join"), and a Viewer carries a
	// single Name off the JWT rather than the given/family pair. Same posture
	// as the password handler, which re-reads for the same reason.
	inviter, err := h.Repos.Users.ReadByID(viewer.ID)
	if err != nil || inviter == nil {
		// Not fatal. The invitation exists and the token is valid; failing the
		// request here would leave a usable invite that the caller believes
		// failed. Logged so a silent stop is visible.
		log.Println("invite: could not read inviter for notification:", err)
	} else {
		notifyInviter := *inviter
		recipient := token.RecipientEmail
		go func() {
			if err := h.Notif.Invite.EmailInvite(&notifyInviter, recipient, token); err != nil {
				log.Printf(
					"failed to send invite email for token %d to %s: %v",
					token.ID, recipient, err,
				)
			}
		}()
	}

	// An administrator letting somebody in. Not the address it went to:
	// the log is kept for good, and the address is not theirs to keep.
	if isAdmin {
		h.moderated(moderation.Entry{
			ActorID: viewer.ID, Action: moderation.InviteSent,
			TargetType: moderation.TargetInvite, TargetID: token.ID,
		})
	}

	invitesResp := &responses.InviteResponse{}
	return c.JSON(http.StatusOK, invitesResp.MapInviteItem(token))
}

func (h *inviteHandler) Delete(c echo.Context) error {
	var (
		err    error
		viewer = getViewer(c)
		req    = &requests.InviteDelete{}
	)

	if err = c.Bind(req); err != nil {
		log.Println(err)
		return c.NoContent(http.StatusBadRequest)
	}

	if err = c.Validate(req); err != nil {
		log.Println(err)
		return c.NoContent(http.StatusBadRequest)
	}

	// The token is read BEFORE the permission check, because who may revoke it
	// depends on who issued it — an administrator may revoke any, anybody
	// else only their own.
	//
	// Reading first discloses nothing: the answer to a caller who may not
	// revoke is 403 either way, and the id was already theirs to guess.
	token, err := h.Repos.Tokens.ReadByID(req.TokenID)
	if err != nil {
		log.Println(err)
		return c.NoContent(http.StatusNotFound)
	}

	if err := h.Perms.Invite.CanDeleteOwn(viewer, token.CreatedBy); err != nil {
		log.Println(err)
		return c.NoContent(http.StatusForbidden)
	}

	if err := h.Repos.Tokens.Delete(token.ID); err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}

	if viewer.IsAdminOrSuperAdmin() {
		entry := moderation.Entry{
			ActorID: viewer.ID, Action: moderation.InviteWithdrawn,
			TargetType: moderation.TargetInvite, TargetID: token.ID,
		}
		if token.CreatedBy != viewer.ID {
			entry.SubjectID = token.CreatedBy
		}
		h.moderated(entry)
	}

	// Tell the invitee their link is dead. Without this the invitation simply
	// stops working, which reads as a broken site rather than a decision —
	// and they have no account to check, so there is nowhere else to find out.
	revoker, err := h.Repos.Users.ReadByID(viewer.ID)
	if err != nil || revoker == nil {
		log.Println("invite: could not read revoker for notification:", err)
	} else {
		notifyRevoker := *revoker
		recipient := token.RecipientEmail
		go func() {
			if err := h.Notif.Invite.EmailRevoked(&notifyRevoker, recipient); err != nil {
				log.Println("invite: revocation notification failed:", err)
			}
		}()
	}

	invitesResp := &responses.InviteResponse{}
	return c.JSON(http.StatusOK, invitesResp.MapInviteItem(token))
}
