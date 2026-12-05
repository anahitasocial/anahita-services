package repositories

import (
	"context"
	"database/sql"
	"time"

	an_constants "anahita-libs/constants"
)

// Sign-ups when many come at once (roadmap row 190 of anahita-web; docs/
// registration.md, "When many come at once"): how many accounts the open
// form made today, when the administrators were last told of each thing,
// and when one of them was last about.

// SignupFloodsInterface is what the open form and the administrators'
// mail ask.
type SignupFloodsInterface interface {
	// AccountsToday is how many accounts the open form made today (UTC).
	AccountsToday() (int, error)
	// AddAccount counts one more for today.
	AddAccount() error
	// Claim records that the administrators are told of kind now, when
	// they were last told of it before since, or never; and says whether
	// this caller is the one to tell them. Two copies of auth-service
	// asking at once: only one is.
	Claim(kind string, since time.Time) (bool, error)
	// AdministratorsLastAbout is when an administrator or a super
	// administrator last signed in or refreshed a session; zero if never.
	AdministratorsLastAbout() (time.Time, error)
}

// What the administrators are told of, once each.
const (
	// SignupNoticeQueue: the queue has people waiting.
	SignupNoticeQueue = "queue"
	// SignupNoticeCap: the day's accounts were made.
	SignupNoticeCap = "cap"
)

func NewSignupFloods(db *sql.DB) SignupFloodsInterface {
	return &signupFloods{db: db}
}

type signupFloods struct {
	db *sql.DB
}

const accountsToday = `
SELECT accounts
FROM signup_days
WHERE counted_on = UTC_DATE()`

func (repo *signupFloods) AccountsToday() (int, error) {
	ctx, cancel := context.WithTimeout(context.Background(), dbTimeout)
	defer cancel()

	var count int
	err := repo.db.QueryRowContext(ctx, accountsToday).Scan(&count)
	if err == sql.ErrNoRows {
		return 0, nil
	}
	return count, err
}

const addAccount = `
INSERT INTO signup_days (counted_on, accounts)
VALUES (UTC_DATE(), 1)
ON DUPLICATE KEY UPDATE accounts = accounts + 1`

func (repo *signupFloods) AddAccount() error {
	ctx, cancel := context.WithTimeout(context.Background(), dbTimeout)
	defer cancel()

	_, err := repo.db.ExecContext(ctx, addAccount)
	return err
}

// The row is made when there is none; moved to now only when it is older
// than since. MySQL counts 1 row for a row made, 2 for one changed and 0
// for one left as it was.
const claimNotice = `
INSERT INTO signup_notices (kind, sent_at)
VALUES (?, UTC_TIMESTAMP())
ON DUPLICATE KEY UPDATE sent_at = IF(sent_at < ?, UTC_TIMESTAMP(), sent_at)`

func (repo *signupFloods) Claim(kind string, since time.Time) (bool, error) {
	ctx, cancel := context.WithTimeout(context.Background(), dbTimeout)
	defer cancel()

	result, err := repo.db.ExecContext(ctx, claimNotice, kind, since.UTC())
	if err != nil {
		return false, err
	}
	affected, err := result.RowsAffected()
	return affected > 0, err
}

// A refresh token is made at each sign-in and each time a session is
// refreshed, so its newest is when somebody was last about; sign-ins
// alone would miss an administrator who stays signed in.
const administratorsLastAbout = `
SELECT MAX(t.created_at)
FROM oauth_refresh_tokens t
JOIN nodes n ON n.id = t.user_id
WHERE n.person_type IN (?, ?)`

func (repo *signupFloods) AdministratorsLastAbout() (time.Time, error) {
	ctx, cancel := context.WithTimeout(context.Background(), dbTimeout)
	defer cancel()

	var last sql.NullTime
	err := repo.db.QueryRowContext(ctx, administratorsLastAbout,
		an_constants.PersonTypeAdmin, an_constants.PersonTypeSuperAdmin).Scan(&last)
	if err != nil || !last.Valid {
		return time.Time{}, err
	}
	return last.Time, nil
}
