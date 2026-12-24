package handlers

import (
	"errors"
	"log"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"auth/constants"
	"auth/data/entities"
	"auth/data/repositories"
	"auth/requests"

	"anahita-libs/moderation"
	"anahita-libs/servicecalls"

	"github.com/labstack/echo/v4"
)

// ---------------------------------------------------------------------
// Appealing at sign-in (anahita-web row 158).
//
// Somebody whose account an administrator disabled, deleted or archived
// cannot sign in, and so cannot appeal as everybody else does, from their
// settings. Once their password, code or passkey is right, the sign-in page
// tells them the decision and its reason, and offers one box to appeal.
// Nothing more: no session is made.
// ---------------------------------------------------------------------

// sessionKeyPendingAppeal holds the account whose decision is being
// appealed, written once the password or the code was right, as
// sessionKeyPendingRestore is for a restore.
const sessionKeyPendingAppeal = "oauth_pending_appeal"

// barred is why an account cannot be signed in to, once somebody has
// proved it is theirs.
type barred int

const (
	// Nothing bars it.
	notBarred barred = iota
	// An administrator's decision bars it: the appeal page.
	barredByDecision
	// Its owner deleted it: the restore form.
	barredDeleted
	// Archived, by no decision to appeal: memorialised.
	barredArchived
	// Disabled, by no decision to appeal: a sign-up waiting, say.
	barredDisabled
	// The log could not be read: nothing is decided on a guess.
	barredUnknown
)

// barredBy is what keeps an account out, and the administrators' decision
// when it is one. In this order: deleted, archived, disabled, for deleting
// turns off enabled too.
//
// A decision stands when it is the latest of its kind and its undoing:
// disabled and not enabled since, deleted and not restored since. Deleted
// or archived, it must also be as recent as the deletion or the archiving
// itself: an administrator's deletion undone long ago does not stand for
// the owner's own deletion since.
func (h *Env) barredBy(user *entities.User) (barred, *repositories.Standing) {
	var (
		actions []string
		since   *time.Time
		other   barred
	)
	switch {
	case user.DeletedAt != nil:
		actions, since, other = []string{moderation.ProfileDeleted, moderation.ProfileRestored}, user.DeletedAt, barredDeleted
	case user.ArchivedAt != nil:
		actions, since, other = []string{moderation.ProfileArchived}, user.ArchivedAt, barredArchived
	case !user.Enabled:
		actions, other = []string{moderation.ProfileDisabled, moderation.ProfileEnabled}, barredDisabled
	default:
		return notBarred, nil
	}

	standing, err := h.Repos.ModerationLog.Standing(user.ID, actions...)
	if err != nil {
		log.Printf("sign-in: could not read the decisions about %d: %v", user.ID, err)
		return barredUnknown, nil
	}
	if standing == nil || standing.Action != actions[0] {
		return other, nil
	}
	if since != nil && standing.DecidedAt.Before(since.Add(-time.Minute)) {
		return other, nil
	}
	return barredByDecision, standing
}

// deletionNotice is what the password reset pages say of an account
// scheduled for deletion: when it will be erased, and whether signing in
// offers it back, or, when the administrators deleted it, an appeal.
func (h *Env) deletionNotice(user *entities.User, data map[string]any) {
	if user == nil || user.DeletedAt == nil {
		return
	}
	data["ScheduledForDeletion"] = true
	data["PurgeDate"] = user.DeletedAt.
		AddDate(0, 0, constants.AccountGraceDays()).
		Format("2 January 2006")
	if bar, _ := h.barredBy(user); bar == barredByDecision {
		data["DeletedByAdministrators"] = true
	}
}

// answerBarred is the page for an account that cannot be used, for the
// paths that answer with pages: the password and the code. disabled is
// what a disabled account is told, each path its own words.
func (h *oauthHandler) answerBarred(c echo.Context, user *entities.User, bar barred,
	standing *repositories.Standing, disabled string) error {
	switch bar {
	case barredByDecision:
		log.Printf("sign-in: a decision stands, offering an appeal (user=%d log=%d)", user.ID, standing.LogID)
		if _, err := h.Session.Add(c, sessionKeyPendingAppeal, user.Email); err != nil {
			log.Println("appeal: pending state write failed:", err)
			return h.renderLoginError(c, "Could not continue. Please try again.")
		}
		return h.renderTemplate(c, "account_appeal.html", h.appealContext(c, user, standing, "", ""))
	case barredDeleted:
		log.Printf("sign-in: account scheduled for deletion, offering restore (user=%d)", user.ID)
		return h.renderRestoreForm(c, user)
	case barredArchived:
		log.Printf("sign-in: rejected archived account (user=%d)", user.ID)
		return h.renderLoginError(c,
			"This account has been archived. Its posts remain readable, but it "+
				"can no longer be signed in to. Contact support if you believe "+
				"this is a mistake.")
	case barredUnknown:
		return h.renderLoginError(c, "Could not sign you in. Please try again.")
	default:
		log.Printf("sign-in: rejected disabled account (user=%d)", user.ID)
		return h.renderLoginError(c, disabled)
	}
}

// appealContext is the appeal page: the decision, its reason, and the
// appeal, or the box to make one while there is time.
func (h *oauthHandler) appealContext(c echo.Context, user *entities.User,
	standing *repositories.Standing, text, errMsg string) map[string]any {
	endsAt := moderation.AppealEndsAt(standing.DecidedAt)
	data := map[string]any{
		"CSRFToken":  h.loginCSRFToken(c),
		"Error":      errMsg,
		"Action":     standing.Action,
		"Reason":     standing.Why.Reason,
		"Rule":       standing.Why.Rule,
		"Appeal":     standing.Appeal,
		"AppealText": standing.AppealText,
		"AppealNote": standing.AppealNote,
		"EndsOn":     endsAt.Format("2 January 2006"),
		"Open":       standing.Appeal == "" && time.Now().Before(endsAt),
		"Text":       text,
	}
	if standing.Action == moderation.ProfileDeleted {
		data["PurgeDate"] = h.purgeDate(user)
	}
	return data
}

// pendingAppeal is the account on the appeal page, and its decision, as
// they are now.
func (h *oauthHandler) pendingAppeal(c echo.Context) (*entities.User, *repositories.Standing) {
	email, err := h.Session.Read(c, sessionKeyPendingAppeal)
	if err != nil || email == "" {
		return nil, nil
	}
	user, err := h.Repos.Users.ReadByEmail(email)
	if err != nil || user == nil {
		_ = h.Session.Delete(c, sessionKeyPendingAppeal)
		return nil, nil
	}
	bar, standing := h.barredBy(user)
	if bar != barredByDecision {
		_ = h.Session.Delete(c, sessionKeyPendingAppeal)
		return nil, nil
	}
	return user, standing
}

// ReadAppeal shows the appeal page again, so that a refresh does not
// become a sign-in with nothing typed.
//
//	GET /oauth/login/appeal
func (h *oauthHandler) ReadAppeal(c echo.Context) error {
	user, standing := h.pendingAppeal(c)
	if user == nil {
		return c.Redirect(http.StatusFound, "/oauth/login")
	}
	return h.renderTemplate(c, "account_appeal.html", h.appealContext(c, user, standing, "", ""))
}

// AddAppeal appeals the decision, through abuse-report-service on the
// internal port, and shows the appeal.
//
//	POST /oauth/login/appeal   text
func (h *oauthHandler) AddAppeal(c echo.Context) error {
	user, standing := h.pendingAppeal(c)
	if user == nil {
		return c.Redirect(http.StatusFound, "/oauth/login")
	}

	req := &requests.OAuthLoginAppeal{}
	if err := c.Bind(req); err != nil {
		return h.renderTemplate(c, "account_appeal.html",
			h.appealContext(c, user, standing, "", "Say why, in at most 1,000 characters."))
	}
	text := strings.TrimSpace(req.Text)
	if !h.loginCSRFValid(c, req.CSRFToken) {
		return h.renderTemplate(c, "account_appeal.html",
			h.appealContext(c, user, standing, text, "This page expired. Please send it again."))
	}
	if text == "" || utf8.RuneCountInString(text) > appealTextMax {
		return h.renderTemplate(c, "account_appeal.html",
			h.appealContext(c, user, standing, text, "Say why, in at most 1,000 characters."))
	}

	if h.Srv.Appeals == nil {
		log.Println("appeal: no client for abuse-report-service")
		return h.renderTemplate(c, "account_appeal.html",
			h.appealContext(c, user, standing, text, "Could not send your appeal. Please try again."))
	}
	_, err := h.Srv.Appeals.Add(user.ID, standing.LogID, text)
	switch {
	case err == nil, errors.Is(err, servicecalls.ErrAppealed), errors.Is(err, servicecalls.ErrClosed):
		// Shown as it now is: appealed, or past its time.
	default:
		log.Printf("appeal: could not be filed (user=%d log=%d): %v", user.ID, standing.LogID, err)
		return h.renderTemplate(c, "account_appeal.html",
			h.appealContext(c, user, standing, text, "Could not send your appeal. Please try again."))
	}

	if err == nil {
		log.Printf("appeal: filed at sign-in (user=%d log=%d)", user.ID, standing.LogID)
	}
	_ = h.Session.Delete(c, sessionKeyPendingAppeal)
	if now, err := h.Repos.ModerationLog.Standing(user.ID, standing.Action); err == nil && now != nil {
		standing = now
	}
	return h.renderTemplate(c, "account_appeal.html", h.appealContext(c, user, standing, "", ""))
}

// appealTextMax is as much as somebody appealing may write, as
// abuse-report-service keeps.
const appealTextMax = 1000
