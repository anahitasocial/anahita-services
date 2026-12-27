package responses

import (
	"encoding/json"

	libs_responses "anahita-libs/responses"
)

// ModerationLogItem is one entry of the moderation log.
type ModerationLogItem struct {
	ID int64 `json:"id"`
	// What was done: `post-deleted`, `server-limited`, and so on.
	Action string `json:"action"`
	// Its kind, as `kind` filters by.
	Kind string `json:"kind"`
	// Who did it; 0 for the server itself.
	ActorID int64 `json:"actor_id"`
	// Their profile, while it can be read.
	Actor *libs_responses.NodeItem `json:"actor,omitempty"`
	// What it was done to.
	Target ModerationLogTarget `json:"target"`
	// Who it was about, when it was about somebody.
	SubjectID int64 `json:"subject_id,omitempty"`
	// Their profile, while it is there: left out once it is deleted.
	Subject *libs_responses.NodeItem `json:"subject,omitempty"`
	// What else was kept: a reason, a case's decision, counts.
	Details json.RawMessage `json:"details,omitempty"`
	// When.
	CreatedAt string `json:"created_at"`
}

// ModerationLogTarget is what an entry was done to.
type ModerationLogTarget struct {
	// A node's type, or `server`, `refused-account`, `account-rule`,
	// `invite`, `oauth-client`, `signing-key`, `case`, `signup-request`,
	// `sign-in-entry` or `site`.
	Type string `json:"type"`
	// Its id, when it has one.
	ID int64 `json:"id,omitempty"`
	// Its name when it was done: a handle, a domain, a post's opening words.
	Name string `json:"name"`
	// The node, while it is there: what to lead to. Left out once it is
	// gone, and for what is not a node.
	Node *libs_responses.NodeItem `json:"node,omitempty"`
}
