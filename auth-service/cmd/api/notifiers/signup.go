package notifiers

import (
	"errors"
	"fmt"
	"time"

	"auth/data/entities"
	"auth/messages"
)

type signupNotifier struct {
	*Env
}

func newSignupNotifier(env *Env) *signupNotifier {
	return &signupNotifier{env}
}

// EmailConfirmCode sends the code that proves control of an address, to a new
// account or to somebody applying to join.
//
// No link: the page that wants the code is the one signup led to.
func (h *signupNotifier) EmailConfirmCode(user *entities.User, code string) error {
	return h.sendCode(
		user.Email,
		fmt.Sprintf(messages.SignupConfirmCodeSubject, code),
		messages.SignupConfirmCodeTitle,
		fmt.Sprintf(messages.SignupConfirmCodeBody, user.Alias),
		code,
	)
}

// EmailSignupRequestReceived tells the administrators somebody is waiting:
// the first of them, when the queue stops being empty (roadmap row 190;
// the handlers decide when).
//
// Sent once the address is CONFIRMED, not when the request is submitted —
// otherwise this is the thing a spam wave turns into a mail flood aimed at the
// people who would otherwise be dealing with it.
func (h *signupNotifier) EmailSignupRequestReceived(sr *entities.SignupRequest) error {
	who := "@" + sr.Username
	if sr.Name != "" {
		who = fmt.Sprintf("%s (@%s)", sr.Name, sr.Username)
	}
	return h.tellAdministrators(
		messages.SignupRequestReceivedSubject,
		messages.SignupRequestReceivedTitle,
		func(admin *entities.User) string {
			body := fmt.Sprintf(messages.SignupRequestReceivedBody, admin.Name, who)
			if sr.Body != "" {
				body += fmt.Sprintf(messages.SignupRequestReceivedSaid, sr.Body)
			}
			return body
		},
	)
}

// EmailSignupQueueWaiting tells the administrators how many are waiting,
// and since when: once a day while the queue is not empty (roadmap row
// 190), in place of a mail for each request.
func (h *signupNotifier) EmailSignupQueueWaiting(count int, since time.Time) error {
	return h.tellAdministrators(
		fmt.Sprintf(messages.SignupQueueWaitingSubject, count),
		messages.SignupQueueWaitingTitle,
		func(admin *entities.User) string {
			return fmt.Sprintf(messages.SignupQueueWaitingBody,
				admin.Name, count, since.UTC().Format("2 January 2006"))
		},
	)
}

// EmailSignupCapReached tells the administrators the open form made the
// day's accounts, and that the rest of the day's wait for approval.
func (h *signupNotifier) EmailSignupCapReached(most int) error {
	return h.tellAdministrators(
		fmt.Sprintf(messages.SignupCapReachedSubject, most),
		messages.SignupCapReachedTitle,
		func(admin *entities.User) string {
			return fmt.Sprintf(messages.SignupCapReachedBody, admin.Name, most)
		},
	)
}

// tellAdministrators sends one mail to every administrator and super
// administrator, with the way to the queue.
//
// Errors are accumulated rather than short-circuiting, so one administrator
// with a dead address does not stop the others being told.
func (h *signupNotifier) tellAdministrators(
	subject, title string, body func(admin *entities.User) string,
) error {
	admins, err := administrators(h.Repos)
	if err != nil {
		return err
	}

	// Straight to the queue rather than the front page. An administrator
	// clicking through from this mail is coming to do one thing.
	//
	// The queue is a tab of the web app's administration area. This used to
	// say /settings/signup-requests, a page that never existed.
	actionURL := fmt.Sprintf("%s/admin/signup-requests", h.Config.GetFrontendURL())

	var sendErrors []error
	for _, admin := range admins {
		if err := h.send(
			admin.Email,
			subject,
			title,
			body(admin),
			messages.SignupRequestReceivedActionLabel,
			actionURL,
		); err != nil {
			sendErrors = append(sendErrors,
				fmt.Errorf("signup notice to admin %d failed: %w", admin.ID, err))
		}
	}

	return errors.Join(sendErrors...)
}

// EmailSignupRequestApproved tells somebody they are in.
func (h *signupNotifier) EmailSignupRequestApproved(sr *entities.SignupRequest) error {
	greeting := sr.Name
	if greeting == "" {
		greeting = sr.Username
	}

	return h.send(
		sr.Email,
		messages.SignupRequestApprovedSubject,
		messages.SignupRequestApprovedTitle,
		fmt.Sprintf(messages.SignupRequestApprovedBody, greeting),
		messages.SignupRequestApprovedActionLabel,
		fmt.Sprintf("%s/oauth/login", h.Config.GetAuthURL()),
	)
}

// EmailSignupRequestRejected tells somebody they are not.
//
// Sent, rather than silence. Somebody who is never coming should be told so
// instead of waiting — silence reads as a broken site, and the person keeps
// checking. No reason is given: a rejection note written for a moderator's
// records is not written to be read by its subject, and passing it on turns
// every decision into an argument.
func (h *signupNotifier) EmailSignupRequestRejected(sr *entities.SignupRequest) error {
	greeting := sr.Name
	if greeting == "" {
		greeting = sr.Username
	}

	return h.send(
		sr.Email,
		messages.SignupRequestRejectedSubject,
		messages.SignupRequestRejectedTitle,
		fmt.Sprintf(messages.SignupRequestRejectedBody, greeting),
		messages.SignupRequestRejectedActionLabel,
		h.Config.GetFrontendURL(),
	)
}

// EmailSignup welcomes a brand-new self-serve user. Invitees go
// through inviteNotifier.EmailAccept instead.
func (h *signupNotifier) EmailSignup(user *entities.User) error {
	// Falls back to the username: signup does not collect a display name, so
	// a brand-new account has none until onboarding.
	greeting := user.Name
	if greeting == "" {
		greeting = user.Alias
	}

	body := fmt.Sprintf(
		messages.SignupBody,
		greeting,
	)

	// /dashboard, and the frontend URL rather than the "complete domain name".
	//
	// This was "%s/downloads" on GetCompleteDomainName(), and both halves were
	// wrong: Anahita has no downloads route, and that getter builds
	// "https://www." + DOMAIN_NAME, which in development is
	// https://www.localhost:3000 — not a host that exists. GetFrontendURL is
	// the configured address of the web app and the one every other link
	// should use.
	actionURL := fmt.Sprintf(
		"%s/dashboard",
		h.Config.GetFrontendURL(),
	)

	return h.send(
		user.Email,
		messages.SignupSubject,
		messages.SignupTitle,
		body,
		messages.SignupActionLabel,
		actionURL,
	)
}
