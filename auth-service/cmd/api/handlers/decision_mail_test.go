package handlers

import (
	"fmt"
	"strings"
	"testing"

	"anahita-libs/event"
)

// WHAT THIS GUARDS (roadmap row 158 of anahita-web): a decision of the
// server's administrators is told by email with why. A disabled account
// cannot read its notifications; a group's admins are told it was the
// administrators who deleted it, not one of themselves.

func TestADisabledAccountIsToldWhy(t *testing.T) {
	user := testUser(t, 21, "naomi@example.com", "correct horse battery staple")
	env := newTestEnv(user)
	env.Repos.ModerationLog = &fakeModerationLog{}
	h := newAccountDeletedHandler(env.Env)

	if err := h.HandleEvents(&event.EventPayload{
		Name:         "node.actor.person.person.disabled.v1",
		ObjectID:     21,
		ModerationID: 9,
	}); err != nil {
		t.Fatalf("HandleEvents: %v", err)
	}

	sent := env.Mail.waitFor(t, 1)
	body := fmt.Sprint(sent[0].Data)
	if !strings.Contains(sent[0].Subject, "disabled") || !strings.Contains(body, "Insults in replies.") ||
		!strings.Contains(body, "Be kind") || !strings.Contains(body, "appeal") {
		t.Errorf("subject %q, body %s", sent[0].Subject, body)
	}
}

// Disabled by nobody's decision, as by a person's own deletion: no email
// from here.
func TestADisablingThatWasNoDecisionSendsNothing(t *testing.T) {
	user := testUser(t, 21, "naomi@example.com", "correct horse battery staple")
	env := newTestEnv(user)
	h := newAccountDeletedHandler(env.Env)

	_ = h.HandleEvents(&event.EventPayload{Name: "node.actor.person.person.disabled.v1", ObjectID: 21})

	env.Mail.expectNoneMatching(t, "")
}

func TestAGroupDeletedByTheAdministratorsSaysWhy(t *testing.T) {
	env, mail := newGroupEnv(t)
	env.Repos.ModerationLog = &fakeModerationLog{}
	h := newAccountDeletedHandler(env.Env)

	if err := h.HandleEvents(&event.EventPayload{
		Name:         "node.actor.group.group.deleted.v1",
		ObjectID:     4242,
		ModerationID: 9,
	}); err != nil {
		t.Fatalf("HandleEvents: %v", err)
	}

	for _, m := range mail.waitFor(t, 2) {
		body := fmt.Sprint(m.Data)
		if !strings.Contains(m.Subject, "was deleted") || !strings.Contains(body, "the administrators of") ||
			!strings.Contains(body, "Insults in replies.") {
			t.Errorf("subject %q, body %s", m.Subject, body)
		}
	}
}

// An appeal rejected is emailed to somebody whose account is disabled,
// with the note; not to one who can read the bell, nor before an answer.
func TestARejectedAppealIsEmailedToADisabledAccount(t *testing.T) {
	user := testUser(t, 21, "naomi@example.com", "correct horse battery staple")
	user.Enabled = false
	env := newTestEnv(user)
	env.Repos.ModerationLog = &fakeModerationLog{status: "rejected", note: "The insults were clear."}
	h := newAccountDeletedHandler(env.Env)

	if err := h.HandleAppealAnswered(&event.EventPayload{
		Name: event.EventAppealAnswered, ObjectID: 4, SubjectID: 21, ModerationID: 9,
	}); err != nil {
		t.Fatal(err)
	}
	sent := env.Mail.waitFor(t, 1)
	body := fmt.Sprint(sent[0].Data)
	if !strings.Contains(sent[0].Subject, "appeal") || !strings.Contains(body, "decision stands") ||
		!strings.Contains(body, "The insults were clear.") {
		t.Errorf("subject %q, body %s", sent[0].Subject, body)
	}
}

func TestAnAppealAnsweredToAnEnabledAccountSendsNothing(t *testing.T) {
	user := testUser(t, 21, "naomi@example.com", "correct horse battery staple")
	user.Enabled = true
	env := newTestEnv(user)
	env.Repos.ModerationLog = &fakeModerationLog{status: "rejected"}
	h := newAccountDeletedHandler(env.Env)

	_ = h.HandleAppealAnswered(&event.EventPayload{
		Name: event.EventAppealAnswered, ObjectID: 4, SubjectID: 21, ModerationID: 9,
	})
	env.Mail.expectNoneMatching(t, "")
}

// An appeal accepted of an account turned off is emailed: the account is
// back, and its owner could not read the bell to learn it.
func TestAnAcceptedAppealOfADisabledAccountIsEmailed(t *testing.T) {
	user := testUser(t, 21, "naomi@example.com", "correct horse battery staple")
	user.Enabled = true
	env := newTestEnv(user)
	env.Repos.ModerationLog = &fakeModerationLog{status: "accepted", note: "Our mistake.", action: "profile-disabled"}
	h := newAccountDeletedHandler(env.Env)

	if err := h.HandleAppealAnswered(&event.EventPayload{
		Name: event.EventAppealAnswered, ObjectID: 4, SubjectID: 21, TargetID: 21, ModerationID: 9,
	}); err != nil {
		t.Fatal(err)
	}
	sent := env.Mail.waitFor(t, 1)
	body := fmt.Sprint(sent[0].Data)
	if !strings.Contains(sent[0].Subject, "is back") || !strings.Contains(body, "Our mistake.") {
		t.Errorf("subject %q, body %s", sent[0].Subject, body)
	}
}

// An appeal accepted of a post is the bell's to tell.
func TestAnAcceptedAppealOfAPostSendsNothing(t *testing.T) {
	user := testUser(t, 21, "naomi@example.com", "correct horse battery staple")
	user.Enabled = true
	env := newTestEnv(user)
	env.Repos.ModerationLog = &fakeModerationLog{status: "accepted", action: "post-deleted"}
	h := newAccountDeletedHandler(env.Env)

	_ = h.HandleAppealAnswered(&event.EventPayload{
		Name: event.EventAppealAnswered, ObjectID: 4, SubjectID: 21, TargetID: 900, ModerationID: 9,
	})
	env.Mail.expectNoneMatching(t, "")
}
