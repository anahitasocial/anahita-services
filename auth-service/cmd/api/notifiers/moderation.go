package notifiers

import (
	"fmt"
	"strings"
	"time"

	"anahita-libs/data/entities"
	"auth/constants"
	auth_entities "auth/data/entities"
	"auth/messages"
)

type moderationNotifier struct {
	*Env
}

func newModerationNotifier(env *Env) *moderationNotifier {
	return &moderationNotifier{env}
}

// EmailDisabled tells a person the administrators disabled their account,
// why, and that they may appeal by signing in (roadmap row 158 of
// anahita-web). A disabled account cannot read its notifications.
func (h *moderationNotifier) EmailDisabled(person *auth_entities.User, why entities.Moderation) error {
	return h.send(
		person.Email,
		messages.AccountDisabledSubject,
		messages.AccountDisabledTitle,
		fmt.Sprintf(messages.AccountDisabledBody, person.Name, decisionWhy(why)),
		messages.AccountDisabledActionLabel,
		h.signInURL(),
	)
}

// EmailDeleted tells a person the administrators deleted their account,
// why, when it is erased, and that until then they may appeal by signing
// in. Sent in place of AccountDelete.EmailScheduled.
func (h *moderationNotifier) EmailDeleted(person *auth_entities.User, deletedAt time.Time, why entities.Moderation) error {
	purgeDate := deletedAt.
		Add(time.Duration(constants.AccountGraceDays()) * 24 * time.Hour).
		Format("2 January 2006")
	return h.send(
		person.Email,
		messages.AccountDeletedByAdministratorsSubject,
		messages.AccountDeletedByAdministratorsTitle,
		fmt.Sprintf(messages.AccountDeletedByAdministratorsBody, person.Name, decisionWhy(why), purgeDate),
		messages.AccountDeletedByAdministratorsActionLabel,
		h.signInURL(),
	)
}

// EmailGroupDeleted tells one administrator of a group that the server's
// administrators deleted it, and why. Sent in place of
// GroupLifecycle.EmailGroupDeleted.
func (h *moderationNotifier) EmailGroupDeleted(admin *auth_entities.User, groupName, groupAlias string, why entities.Moderation) error {
	return h.send(
		admin.Email,
		fmt.Sprintf(messages.GroupDeletedByAdministratorsSubject, groupName),
		messages.GroupDeletedByAdministratorsTitle,
		fmt.Sprintf(messages.GroupDeletedByAdministratorsBody, admin.Name, groupName, decisionWhy(why)),
		messages.GroupDeletedByAdministratorsActionLabel,
		fmt.Sprintf("%s/groups/%s", h.Config.GetFrontendURL(), groupAlias),
	)
}

// EmailAppealRejected tells a person whose account cannot be signed in to
// that their appeal was rejected, with the administrators' note (roadmap
// row 158 of anahita-web).
func (h *moderationNotifier) EmailAppealRejected(person *auth_entities.User, note string) error {
	answer := ""
	if note = strings.TrimSpace(note); note != "" {
		answer = fmt.Sprintf(messages.AppealNote, note)
	}
	return h.send(
		person.Email,
		messages.AppealRejectedSubject,
		messages.AppealRejectedTitle,
		strings.TrimSpace(fmt.Sprintf(messages.AppealRejectedBody, person.Name, answer)),
		messages.AppealRejectedActionLabel,
		h.signInURL(),
	)
}

// EmailAppealAccepted tells a person whose account was turned off or
// deleted that their appeal was accepted and the account is back.
func (h *moderationNotifier) EmailAppealAccepted(person *auth_entities.User, note string) error {
	answer := ""
	if note = strings.TrimSpace(note); note != "" {
		answer = fmt.Sprintf(messages.AppealNote, note)
	}
	return h.send(
		person.Email,
		messages.AppealAcceptedSubject,
		messages.AppealAcceptedTitle,
		strings.TrimSpace(fmt.Sprintf(messages.AppealAcceptedBody, person.Name, answer)),
		messages.AppealAcceptedActionLabel,
		h.signInURL(),
	)
}

func (h *moderationNotifier) signInURL() string {
	return fmt.Sprintf("%s/oauth/login", h.Config.GetAuthURL())
}

// decisionWhy is why, in a sentence or two: the rule, the reason, both, or
// that there was none.
func decisionWhy(why entities.Moderation) string {
	said := []string{}
	if rule := strings.TrimSpace(why.Rule); rule != "" {
		said = append(said, fmt.Sprintf(messages.DecisionWhyRule, rule))
	}
	if reason := strings.TrimSpace(why.Reason); reason != "" {
		sentence := fmt.Sprintf(messages.DecisionWhyReason, reason)
		if !strings.ContainsAny(reason[len(reason)-1:], ".!?") {
			sentence += "."
		}
		said = append(said, sentence)
	}
	if len(said) == 0 {
		return messages.DecisionNoReason
	}
	return strings.Join(said, " ")
}
