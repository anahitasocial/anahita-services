package handlers

import (
	"anahita-libs/policy"
	"database/sql"
	"errors"
	"log"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"anahita-libs/constants"
	lib_entities "anahita-libs/data/entities"
	"anahita-libs/moderation"
	libs_responses "anahita-libs/responses"

	auth_constants "auth/constants"
	"auth/data/entities"
	"auth/data/repositories"
	auth_requests "auth/requests"
	"auth/screening"

	"github.com/labstack/echo/v4"
)

// The approval queue's administration surface.
//
// JSON, and administrator-only. The SCREEN that consumes it belongs with the
// other settings work and is not here; these endpoints are what it will call,
// and what makes `REGISTRATION_MODE=approval` usable in the meantime.

type signupRequestsHandler struct {
	*Env
}

func newSignupRequestsHandler(env *Env) *signupRequestsHandler {
	return &signupRequestsHandler{env}
}

// SignupRequestItem is what an administrator sees.
//
// NO PASSWORD HASH, and no token. The hash is in the row because approval
// needs it, and it leaves the building for nobody — a queue that serialises
// credentials is a far worse thing to leak than a list of people who would
// like to join.
type SignupRequestItem struct {
	// The request's id: what answering it names.
	ID int64 `json:"id"`
	// The username asked for.
	Username string `json:"username"`
	// Their address, confirmed.
	Email string `json:"email"`
	// Their name.
	Name string `json:"name"`
	// What they say of themselves.
	Body string `json:"body"`
	// Their website.
	WebsiteURL string `json:"website_url"`
	// `pending`.
	Status string `json:"status"`
	// Who invited them, when somebody did: a person's id.
	InvitedBy int64 `json:"invited_by,omitempty"`
	// The address they asked from.
	CreatedIP string `json:"created_ip"`
	// The network that address is in, /24 or /64; "" for a request made
	// before it was kept.
	Network string `json:"network"`
	// How many requests came from that network on the day this one did,
	// this one among them, whatever became of them.
	FromNetwork int `json:"from_network"`
	// The domain of their email address.
	Domain string `json:"domain"`
	// Why an open server sent it to approval: `cap` (the day's accounts
	// were made), `away` (no administrator about for a week), `domain` or
	// `address` (an administrators' rule); "" in approval mode.
	QueuedBecause string `json:"queued_because"`
	// When they asked.
	CreatedAt string `json:"created_at"`

	// UsernameTaken says whether the name they asked for is still free.
	//
	// Computed at read time rather than stored, because it changes underneath
	// the queue: somebody else may take it while a request waits. An
	// administrator deciding without this finds out by having the approval
	// fail.
	UsernameTaken bool `json:"username_taken"`
}

func (h *signupRequestsHandler) mapSignupRequest(
	sr *entities.SignupRequest,
) SignupRequestItem {
	taken, err := h.Repos.Users.IsUsername(sr.Username)
	if err != nil {
		log.Println("signup requests: username check failed:", err)
	}

	return SignupRequestItem{
		ID:            sr.ID,
		Username:      sr.Username,
		Email:         sr.Email,
		Name:          sr.Name,
		Body:          sr.Body,
		WebsiteURL:    sr.WebsiteURL,
		Status:        sr.Status,
		InvitedBy:     sr.InvitedBy,
		CreatedIP:     sr.CreatedIP,
		Network:       sr.Network,
		Domain:        screening.DomainOf(sr.Email),
		QueuedBecause: sr.QueuedBecause,
		CreatedAt:     sr.CreatedAt.Format(time.RFC3339),
		UsernameTaken: taken,
	}
}

// Browse lists the queue, oldest first.
//
//	GET /signup-requests
//
// Answers { "data": [...], "pagination": { offset, limit, total } },
// the same envelope as /invites and every other browse in Anahita.
// This used to return { "signup_requests": [...], "total": n }, which
// no client's browse path knows how to read — actions/create.js in the
// React client unwraps data.data and takes limit/offset/total off
// pagination, so the queue would have arrived empty with a total of
// zero and no way to page through it.
func (h *signupRequestsHandler) Browse(c echo.Context) error {
	viewer := getViewer(c)

	if err := h.Perms.SignupRequest.CanBrowse(viewer); err != nil {
		log.Println("signup requests browse:", err)
		return c.NoContent(http.StatusForbidden)
	}

	req := &auth_requests.SignupRequestBrowse{}
	if err := c.Bind(req); err != nil {
		return c.NoContent(http.StatusBadRequest)
	}
	if err := c.Validate(req); err != nil {
		return c.NoContent(http.StatusBadRequest)
	}
	limit, offset := req.Limit, req.Offset
	filter := repositories.SignupRequestFilter{
		Network: strings.TrimSpace(req.Network),
		Domain:  screening.CleanDomain(req.Domain),
	}

	requests, err := h.Repos.SignupRequests.BrowsePending(filter, limit, offset)
	if err != nil {
		log.Println("signup requests browse:", err)
		return c.NoContent(http.StatusInternalServerError)
	}

	total, err := h.Repos.SignupRequests.CountPending(filter)
	if err != nil {
		log.Println("signup requests browse: count failed:", err)
	}

	// How many came from each network that day, in one query for the page.
	var networks []string
	for _, sr := range requests {
		if sr.Network != "" && !slices.Contains(networks, sr.Network) {
			networks = append(networks, sr.Network)
		}
	}
	counts, err := h.Repos.SignupRequests.FromNetworks(networks)
	if err != nil {
		log.Println("signup requests browse: counting networks failed:", err)
	}

	items := make([]SignupRequestItem, 0, len(requests))
	for _, sr := range requests {
		item := h.mapSignupRequest(sr)
		if sr.Network != "" {
			item.FromNetwork = counts[repositories.NetworkDay(sr.Network, sr.CreatedAt)]
		}
		items = append(items, item)
	}

	return c.JSON(http.StatusOK, &libs_responses.List[SignupRequestItem]{
		Data: items,
		Pagination: libs_responses.Pagination{
			Limit:  limit,
			Offset: offset,
			Total:  uint64(total),
		},
	})
}

// SignupDecided is the answer given to a request.
type SignupDecided struct {
	// `approved` or `rejected`.
	Status string `json:"status"`
	// The account made, when it was approved.
	PersonID int64 `json:"person_id,omitempty"`
}

type decisionBody struct {
	Note string `json:"note"`
}

// Approve creates the account somebody asked for.
//
//	POST /signup-requests/:id/approve
func (h *signupRequestsHandler) Approve(c echo.Context) error {
	viewer := getViewer(c)

	if err := h.Perms.SignupRequest.CanApprove(viewer); err != nil {
		log.Println("signup requests approve:", err)
		return c.NoContent(http.StatusForbidden)
	}

	sr, ok := h.readPendingSignupRequest(c)
	if !ok {
		return nil
	}

	body := &decisionBody{}
	_ = c.Bind(body)

	personID, refused := h.approve(sr, viewer.ID, body.Note)
	if refused != nil {
		return refused.send(c)
	}

	return c.JSON(http.StatusOK, &SignupDecided{
		Status:   entities.SignupRequestStatusApproved,
		PersonID: personID,
	})
}

// decisionRefused is why a request could not be answered: what a single
// answer sends, and what a bulk one lists.
type decisionRefused struct {
	status      int
	code        string
	description string
}

func (r *decisionRefused) send(c echo.Context) error {
	if r.code == "" {
		return c.NoContent(r.status)
	}
	return refuse(c, r.status, r.code, r.description)
}

var (
	refusedUsernameTaken = &decisionRefused{http.StatusConflict, "username_taken",
		"The username on this request has been taken since it was submitted. Ask them to " +
			"choose another, or reject it."}
	refusedAlreadyDecided = &decisionRefused{http.StatusConflict, "already_decided",
		"Another administrator has already answered this request."}
	refusedNotVerified = &decisionRefused{http.StatusConflict, "not_verified",
		"This person has not confirmed their email address yet."}
	refusedNotFound = &decisionRefused{status: http.StatusNotFound, code: "not_found",
		description: "There is no such request."}
	refusedFailed = &decisionRefused{status: http.StatusInternalServerError}
)

// approve makes the account a pending, confirmed request asks for, and
// tells them; the person's id, or why not.
func (h *signupRequestsHandler) approve(
	sr *entities.SignupRequest, decidedBy int64, note string,
) (int64, *decisionRefused) {
	// The username is checked again HERE, not only when they asked.
	//
	// A request can wait for days, and somebody else can take the name in the
	// meantime. Without this the approval fails on a duplicate-key error from
	// the graph, which tells the administrator nothing and leaves the request
	// in the queue looking untouched.
	if taken, err := h.Repos.Users.IsUsername(sr.Username); err != nil {
		log.Println("signup requests approve: username check failed:", err)
		return 0, refusedFailed
	} else if taken {
		return 0, refusedUsernameTaken
	}

	// The account, through the same path signup uses: the actor first, then
	// the credential row, with a compensating purge if the second fails.
	actor := lib_entities.NewAnahitaNode()
	actor.Type = constants.NodeActorPersonEntityType
	actor.Service = constants.PersonService
	actor.Alias = sr.Username
	actor.Name = sr.Name
	// Not the request's body: that answers "Why do you want to join?", for
	// the administrators, and is not a bio (roadmap row 190).
	actor.WebsiteURL = sr.WebsiteURL
	// Public, unless the installation allows nothing new to be: then a new
	// profile is for signed-in people, like everything else created here.
	actor.Access = policy.MinContentAccess()
	actor.PersonType = constants.PersonTypeRegistered
	actor.Enabled = true
	actor.CreatedAt = time.Now()
	actor.UpdatedAt = time.Now()

	created, err := h.Srv.ActorsGRPC.Add(actor, signupViewer())
	if err != nil {
		log.Println("signup requests approve: could not create the actor:", err)
		if isDuplicateHandle(err) {
			return 0, refusedUsernameTaken
		}
		return 0, refusedFailed
	}

	user := entities.NewUser()
	user.ID = created.ID
	user.Alias = created.Alias
	user.Name = created.Name
	user.Email = sr.Email
	user.Password = sr.Password
	user.PersonType = constants.PersonTypeRegistered
	user.Enabled = true
	user.CreatedAt = time.Now()
	user.UpdatedAt = time.Now()
	// Verified already: confirming the address is what put this request in
	// front of an administrator in the first place.
	user.EmailVerifiedAt = sr.EmailVerifiedAt
	// The member who vouched, when a member's invitation is how this request
	// arrived; 0, written as NULL, for a cold application. Onboarding shows
	// the inviter first, and the request row is not somewhere it should have
	// to look once the account exists.
	user.InvitedBy = sr.InvitedBy

	if _, err := h.Repos.Users.Add(user); err != nil {
		log.Println("signup requests approve: could not create the account:", err)
		if purgeErr := h.purgeOrphanedActor(created.ID); purgeErr != nil {
			log.Printf("signup requests approve: orphaned actor %d: %v (purge also failed: %v)",
				created.ID, err, purgeErr)
		}
		return 0, refusedFailed
	}

	// The site's rules, as the request agreed to them on the form, recorded
	// on the account with where the request came from (roadmap row 102).
	if sr.RulesVersion != "" {
		agreedAt := sr.CreatedAt
		if err := h.Repos.Users.EditRulesConsent(user.ID, &entities.Consent{
			Accepted: true, AcceptedAt: &agreedAt, Version: sr.RulesVersion,
			IP: sr.CreatedIP, UserAgent: sr.CreatedUserAgent,
		}); err != nil {
			log.Println("signup requests approve: recording the site's rules:", err)
		}
	}

	// Recorded LAST. If this fails the account exists and the request still
	// says pending, which a second approval attempt turns into a
	// duplicate-username refusal — visible, and recoverable by rejecting the
	// stale entry. The other order would mark somebody approved and leave them
	// with no account at all.
	if err := h.Repos.SignupRequests.Decide(
		sr.ID, entities.SignupRequestStatusApproved, decidedBy, note,
	); err != nil {
		log.Printf("signup requests approve: account %d created but the "+
			"request was not marked approved: %v", created.ID, err)
	}

	// Settle any invitations still outstanding to this address.
	//
	// The same sweep the invite-accept path runs, and needed here for
	// the case it cannot cover: under `approval` an invited person
	// lands in this queue rather than in an account, so their
	// invitation is consumed while several others may still be
	// pending — and they are only really spent once somebody says yes,
	// which is here. Doing it at queue time would spend them on a
	// request that might be rejected.
	//
	// Also covers a cold applicant who happened to be invited by
	// somebody else while they were waiting.
	if _, err := h.Repos.Tokens.InvalidateOutstanding(
		auth_constants.TokenTypeInvite, sr.Email,
	); err != nil {
		log.Printf("signup requests approve: could not settle invitations for %s: %v",
			sr.Email, err)
	}

	notifyRequest := *sr
	go func() {
		if err := h.Notif.Signup.EmailSignupRequestApproved(&notifyRequest); err != nil {
			log.Println("signup requests approve: notification failed:", err)
		}
	}()

	h.moderated(moderation.Entry{
		ActorID: decidedBy, Action: moderation.SignupApproved,
		TargetType: moderation.TargetSignup, TargetID: sr.ID, TargetName: sr.Username,
		SubjectID: created.ID, Details: noted(note),
	})

	return created.ID, nil
}

// noted is a decision's note as the moderation log's details, or none.
func noted(note string) map[string]any {
	if strings.TrimSpace(note) == "" {
		return nil
	}
	return map[string]any{"note": note}
}

// Reject refuses a request.
//
//	POST /signup-requests/:id/reject
func (h *signupRequestsHandler) Reject(c echo.Context) error {
	viewer := getViewer(c)

	if err := h.Perms.SignupRequest.CanReject(viewer); err != nil {
		log.Println("signup requests reject:", err)
		return c.NoContent(http.StatusForbidden)
	}

	sr, ok := h.readPendingSignupRequest(c)
	if !ok {
		return nil
	}

	body := &decisionBody{}
	_ = c.Bind(body)

	if refused := h.reject(sr, viewer.ID, body.Note); refused != nil {
		return refused.send(c)
	}

	return c.JSON(http.StatusOK, &SignupDecided{Status: entities.SignupRequestStatusRejected})
}

// reject turns a request down and tells them; or why not.
func (h *signupRequestsHandler) reject(
	sr *entities.SignupRequest, decidedBy int64, note string,
) *decisionRefused {
	if err := h.Repos.SignupRequests.Decide(
		sr.ID, entities.SignupRequestStatusRejected, decidedBy, note,
	); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			// Somebody else decided it between the read and the write.
			return refusedAlreadyDecided
		}
		log.Println("signup requests reject:", err)
		return refusedFailed
	}

	h.moderated(moderation.Entry{
		ActorID: decidedBy, Action: moderation.SignupDeclined,
		TargetType: moderation.TargetSignup, TargetID: sr.ID, TargetName: sr.Username,
		Details: noted(note),
	})

	notifyRequest := *sr
	go func() {
		if err := h.Notif.Signup.EmailSignupRequestRejected(&notifyRequest); err != nil {
			log.Println("signup requests reject: notification failed:", err)
		}
	}()

	return nil
}

// SignupRequestsDecision answers many requests at once.
type SignupRequestsDecision struct {
	// The requests' ids, 200 at most.
	IDs []int64 `json:"ids"`
	// Why, for the record: the administrators see it, the people do not.
	Note string `json:"note"`
}

// SignupRequestsDecided says what became of each.
type SignupRequestsDecided struct {
	// The ids answered.
	Done []int64 `json:"done"`
	// The ids that could not be, each with why: `username_taken`,
	// `already_decided`, `not_verified`, `not_found` or `failed`.
	Refused []SignupRequestRefused `json:"refused"`
}

// SignupRequestRefused is one request a bulk answer left.
type SignupRequestRefused struct {
	ID    int64  `json:"id"`
	Error string `json:"error"`
}

// signupBulkMax is how many requests one bulk answer takes.
const signupBulkMax = 200

// ApproveMany approves many requests at once, one after another.
//
//	POST /signup-requests/approve
func (h *signupRequestsHandler) ApproveMany(c echo.Context) error {
	viewer := getViewer(c)
	if err := h.Perms.SignupRequest.CanApprove(viewer); err != nil {
		return c.NoContent(http.StatusForbidden)
	}
	return h.decideMany(c, func(sr *entities.SignupRequest, note string) *decisionRefused {
		_, refused := h.approve(sr, viewer.ID, note)
		return refused
	})
}

// RejectMany turns many requests down at once.
//
//	POST /signup-requests/reject
func (h *signupRequestsHandler) RejectMany(c echo.Context) error {
	viewer := getViewer(c)
	if err := h.Perms.SignupRequest.CanReject(viewer); err != nil {
		return c.NoContent(http.StatusForbidden)
	}
	return h.decideMany(c, func(sr *entities.SignupRequest, note string) *decisionRefused {
		return h.reject(sr, viewer.ID, note)
	})
}

func (h *signupRequestsHandler) decideMany(
	c echo.Context, decide func(*entities.SignupRequest, string) *decisionRefused,
) error {
	req := &SignupRequestsDecision{}
	if err := c.Bind(req); err != nil || len(req.IDs) == 0 {
		return refuse(c, http.StatusBadRequest, "ids_required", "Name the requests to answer.")
	}
	if len(req.IDs) > signupBulkMax {
		return refuse(c, http.StatusBadRequest, "too_many", "At most 200 requests at once.")
	}

	answer := &SignupRequestsDecided{Done: []int64{}, Refused: []SignupRequestRefused{}}
	seen := map[int64]bool{}
	for _, id := range req.IDs {
		if seen[id] {
			continue
		}
		seen[id] = true
		sr, refused := h.readPending(id)
		if refused == nil {
			refused = decide(sr, req.Note)
		}
		if refused != nil {
			code := refused.code
			if code == "" {
				code = "failed"
			}
			answer.Refused = append(answer.Refused, SignupRequestRefused{ID: id, Error: code})
			continue
		}
		answer.Done = append(answer.Done, id)
	}
	return c.JSON(http.StatusOK, answer)
}

// readPending loads a request that is waiting for an answer, or says why
// it is not.
func (h *signupRequestsHandler) readPending(id int64) (*entities.SignupRequest, *decisionRefused) {
	if id <= 0 {
		return nil, refusedNotFound
	}
	sr, err := h.Repos.SignupRequests.ReadByID(id)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, refusedNotFound
		}
		log.Println("signup requests: read failed:", err)
		return nil, refusedFailed
	}
	if sr.IsDecided() {
		return nil, refusedAlreadyDecided
	}
	// An unverified request is not in the queue and must not be decidable from
	// it — approving one would create an account on an address nobody has
	// shown they can receive mail at, which is the whole thing verification is
	// for.
	if !sr.IsEmailVerified() {
		return nil, refusedNotVerified
	}
	return sr, nil
}

// readPendingSignupRequest loads the request named in the path, or writes the
// refusal and says so with false. Not an error for the caller to return:
// c.NoContent's is nil once it has written, so the caller went on with no
// request at all.
func (h *signupRequestsHandler) readPendingSignupRequest(
	c echo.Context,
) (*entities.SignupRequest, bool) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		_ = c.NoContent(http.StatusBadRequest)
		return nil, false
	}

	sr, refused := h.readPending(id)
	if refused != nil {
		if refused == refusedNotFound {
			_ = c.NoContent(http.StatusNotFound)
		} else if refused == refusedAlreadyDecided {
			_ = refuse(c, http.StatusConflict, "already_decided",
				"This request has already been answered.")
		} else {
			_ = refused.send(c)
		}
		return nil, false
	}

	return sr, true
}
