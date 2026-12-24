package messages

// Sent when the server's administrators decide something about a person's
// account, or a group they administer, that can be appealed (roadmap row
// 158 of anahita-web). Each says why, as the administrator said it, and how
// to appeal; never who decided: it was the server that did.
const (
	// A disabled account cannot read its notifications, so it is told here.
	//
	// Two verbs: given name, why (DecisionWhy).
	AccountDisabledSubject     = "Your {{site}} account is disabled"
	AccountDisabledTitle       = "Account disabled"
	AccountDisabledBody        = "Hello %s, the administrators of {{site}} disabled your account, and it cannot be used until they enable it again. %s You may appeal: sign in with your password and say why the decision should be undone."
	AccountDisabledActionLabel = "Sign in"

	// In place of AccountDeleteScheduled when it was the administrators
	// who deleted the account: signing in appeals, it does not restore.
	//
	// Three verbs: given name, why, the date it is erased.
	AccountDeletedByAdministratorsSubject     = "Your {{site}} account was deleted"
	AccountDeletedByAdministratorsTitle       = "Account deleted by the administrators"
	AccountDeletedByAdministratorsBody        = "Hello %s, the administrators of {{site}} deleted your account. %s It will be permanently erased on %s. Until then you may appeal: sign in with your password and say why the decision should be undone."
	AccountDeletedByAdministratorsActionLabel = "Sign in"

	// In place of GroupDeleted when it was the server's administrators who
	// deleted the group.
	//
	// Subject: group name. Body: given name, group name, why.
	GroupDeletedByAdministratorsSubject     = "The {{site}} group \"%s\" was deleted"
	GroupDeletedByAdministratorsTitle       = "A group you administer was deleted"
	GroupDeletedByAdministratorsBody        = "Hello %s, the administrators of {{site}} deleted the group \"%s\" that you administer. %s Its posts will be permanently removed when the grace period ends. Until then any of its admins may appeal from the group's settings."
	GroupDeletedByAdministratorsActionLabel = "Open the group"

	// An appeal rejected, told by email to somebody whose account cannot
	// be signed in to: disabled, or deleted by the administrators. Anybody
	// else reads it under the bell.
	//
	// Two verbs: given name, the administrators' note (AppealNote) or "".
	AppealRejectedSubject     = "Your appeal to {{site}} was answered"
	AppealRejectedTitle       = "Appeal not accepted"
	AppealRejectedBody        = "Hello %s, the administrators of {{site}} looked at your appeal again, and the decision stands. %s"
	AppealRejectedActionLabel = "Sign in"
	// One verb: the note.
	AppealNote = "Their answer: \"%s\""

	// An appeal accepted of an account turned off or deleted, which is
	// back: told by email, as the bell could not tell it.
	//
	// Two verbs: given name, the administrators' note (AppealNote) or "".
	AppealAcceptedSubject     = "Your {{site}} account is back"
	AppealAcceptedTitle       = "Appeal accepted"
	AppealAcceptedBody        = "Hello %s, the administrators of {{site}} looked at your appeal again and undid their decision: your account is back, and you can sign in. %s"
	AppealAcceptedActionLabel = "Sign in"

	// Why, as the administrator gave it: the rule, their words, both or
	// neither. One verb each.
	DecisionWhyRule   = "The rule it breaks: \"%s\"."
	DecisionWhyReason = "Their reason: \"%s\""
	DecisionNoReason  = "They gave no reason."
)
