// Package moderation keeps the moderation log (roadmap row 232 of
// anahita-web; docs/moderation-log.md): one record of what administrators
// do, written by each service once a change has succeeded, kept for good
// and read by every administrator.
package moderation

import (
	"context"
	"database/sql"
	"encoding/json"
	"log"
	"strings"
	"time"
	"unicode/utf8"

	"anahita-libs/data/entities"
)

// Entry is one thing an administrator did.
type Entry struct {
	// ActorID is the administrator who did it; 0 for the server itself.
	ActorID int64
	// Action is one of the actions below.
	Action string
	// TargetType is what it was done to: a node's type, or one of the
	// Target kinds below.
	TargetType string
	// TargetID is its id, when it has one.
	TargetID int64
	// TargetName is its name at the time (NameOf), since it may be gone
	// later: a handle, a domain, a post's opening words.
	TargetName string
	// SubjectID is the person it was about, when it was about one: a
	// post's author, the profile itself. Appeals list a person's decisions
	// by it (roadmap row 158).
	SubjectID int64
	// Details are what else is worth keeping: a reason, a severity, a
	// case's decision, how many.
	Details map[string]any
}

// What an action may be done to, besides a node.
const (
	TargetServer         = "server"
	TargetAccountRule    = "account-rule"
	TargetInvite         = "invite"
	TargetOAuthClient    = "oauth-client"
	TargetSigningKey     = "signing-key"
	TargetCase           = "case"
	TargetAppeal         = "appeal"
	TargetSignup         = "signup-request"
	TargetSignInEntry    = "sign-in-entry"
	TargetSite           = "site"
	TargetRefusedAccount = "refused-account"
)

// nameMax is the most of a name kept, in characters.
const nameMax = 120

// insert writes one entry.
const insert = `
INSERT INTO moderation_log
  (actor_id, action, target_type, target_id, target_name, subject_id, details, created_at)
VALUES
  (?, ?, ?, ?, ?, ?, ?, ?)`

// Write keeps an entry and answers its id, or says why it could not.
func Write(ctx context.Context, db *sql.DB, entry Entry) (int64, error) {
	details := ""
	if len(entry.Details) > 0 {
		raw, err := json.Marshal(entry.Details)
		if err != nil {
			return 0, err
		}
		details = string(raw)
	}
	result, err := db.ExecContext(ctx, insert,
		entry.ActorID, entry.Action, entry.TargetType, nullable(entry.TargetID),
		cut(entry.TargetName), nullable(entry.SubjectID), details, time.Now().UTC())
	if err != nil {
		return 0, err
	}
	return result.LastInsertId()
}

// Log keeps an entry once the change it records has succeeded, and answers
// its id: 0 when it could not. A failure to write is logged, and does not
// undo the change: the change happened.
func Log(db *sql.DB, entry Entry) int64 {
	if db == nil {
		log.Printf("moderation log: no database for %s", entry.Action)
		return 0
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	id, err := Write(ctx, db, entry)
	if err != nil {
		log.Printf("moderation log: %s on %s %d: %v", entry.Action, entry.TargetType, entry.TargetID, err)
		return 0
	}
	return id
}

// NameOf is what a node is called, for the log: a profile's handle, a
// post's title, or else its opening words.
func NameOf(node *entities.AnahitaNode) string {
	if node == nil {
		return ""
	}
	if node.IsActor() && node.Alias != "" {
		return node.Alias
	}
	if name := strings.TrimSpace(node.Name); name != "" {
		return name
	}
	return strings.Join(strings.Fields(node.Body), " ")
}

// cut keeps a name to nameMax characters.
func cut(name string) string {
	name = strings.TrimSpace(name)
	if utf8.RuneCountInString(name) <= nameMax {
		return name
	}
	runes := []rune(name)
	return strings.TrimSpace(string(runes[:nameMax-1])) + "…"
}

func nullable(id int64) any {
	if id <= 0 {
		return nil
	}
	return id
}
