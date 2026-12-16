package repositories

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

// The recorded timelines (anahita-web roadmap rows 206 and 220): each made
// with terms and a start, and an end if its maker said, gathered again
// every hour or every day while it records. Record runs it for its days,
// Stop stops it, and the row stays, stopped, until the timeline goes
// (curation_recordings).

const dbTimeout = 5 * time.Second

// Recording is one recorded timeline.
type Recording struct {
	TimelineID int64
	// Who made it: its posts are gathered as they may see them.
	MakerID int64
	// Its terms, a custom feed's definition.
	Definition json.RawMessage
	// Its window: from its start until its end, or, with none, now.
	Start time.Time
	End   *time.Time
	// How many days each Record runs.
	Days int
	// "hourly" or "daily".
	Every string
	// The run under way, and its next gathering; nil while stopped.
	RunFrom  *time.Time
	RunUntil *time.Time
	NextAt   *time.Time
	// The posts gathered into it so far: one taken out stays out.
	Gathered []int64
	// Whether its draft is published when a run ends by itself.
	PublishWhenDone bool
}

// Recording says whether a run is under way.
func (r *Recording) Recording() bool {
	return r.RunUntil != nil
}

// RecordingsInterface keeps the recorded timelines.
type RecordingsInterface interface {
	// Add keeps one, running or stopped as it says.
	Add(recording *Recording) error
	// Read is one timeline's, or nil.
	Read(timelineID int64) (*Recording, error)
	// Running are those of these timelines that are recording.
	Running(timelineIDs []int64) ([]*Recording, error)
	// Due are those running whose next gathering has come, the longest
	// waiting first.
	Due(now time.Time, limit int) ([]*Recording, error)
	// Gathered says what was gathered at a run, and when the next is.
	Gathered(timelineID int64, gathered []int64, next time.Time) error
	// Run starts a run, from now until its end, gathered next at next.
	Run(timelineID int64, from, until, next time.Time) error
	// Stop stops the run under way; the recording stays.
	Stop(timelineID int64) error
	// Delete forgets one, with its timeline.
	Delete(timelineID int64) error
	// TakeTurn is this copy's turn to gather, or nil when another copy
	// has it. Given back with the function it answers.
	TakeTurn(ctx context.Context) (func(), error)
}

type Recordings struct {
	db *sql.DB
}

func NewRecordings(db *sql.DB) *Recordings {
	return &Recordings{db: db}
}

const recordingColumns = `timeline_id, maker_id, definition, start_at, end_at, days, every,
    run_starts_at, run_ends_at, next_at, gathered, publish_when_done`

const addRecording = `
INSERT INTO curation_recordings
    (` + recordingColumns + `, created_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`

func (repo *Recordings) Add(recording *Recording) error {
	ctx, cancel := context.WithTimeout(context.Background(), dbTimeout)
	defer cancel()

	gathered, err := idsJSON(recording.Gathered)
	if err != nil {
		return err
	}
	_, err = repo.db.ExecContext(ctx, addRecording,
		recording.TimelineID, recording.MakerID, string(recording.Definition),
		recording.Start.UTC(), utcOrNil(recording.End), recording.Days, recording.Every,
		utcOrNil(recording.RunFrom), utcOrNil(recording.RunUntil), utcOrNil(recording.NextAt),
		gathered, recording.PublishWhenDone, time.Now().UTC())
	return err
}

const readRecording = `
SELECT ` + recordingColumns + `
FROM curation_recordings
WHERE timeline_id = ?`

func (repo *Recordings) Read(timelineID int64) (*Recording, error) {
	ctx, cancel := context.WithTimeout(context.Background(), dbTimeout)
	defer cancel()

	recording, err := scanRecording(repo.db.QueryRowContext(ctx, readRecording, timelineID))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return recording, err
}

const runningRecordings = `
SELECT ` + recordingColumns + `
FROM curation_recordings
WHERE timeline_id IN (%s)
  AND run_ends_at IS NOT NULL`

func (repo *Recordings) Running(timelineIDs []int64) ([]*Recording, error) {
	running := []*Recording{}
	if len(timelineIDs) == 0 {
		return running, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), dbTimeout)
	defer cancel()

	marks := strings.TrimSuffix(strings.Repeat("?, ", len(timelineIDs)), ", ")
	args := make([]any, 0, len(timelineIDs))
	for _, id := range timelineIDs {
		args = append(args, id)
	}
	rows, err := repo.db.QueryContext(ctx, fmt.Sprintf(runningRecordings, marks), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	for rows.Next() {
		recording, err := scanRecording(rows)
		if err != nil {
			return nil, err
		}
		running = append(running, recording)
	}
	return running, rows.Err()
}

const dueRecordings = `
SELECT ` + recordingColumns + `
FROM curation_recordings
WHERE next_at <= ?
ORDER BY next_at
LIMIT ?`

func (repo *Recordings) Due(now time.Time, limit int) ([]*Recording, error) {
	ctx, cancel := context.WithTimeout(context.Background(), dbTimeout)
	defer cancel()

	rows, err := repo.db.QueryContext(ctx, dueRecordings, now.UTC(), limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	due := []*Recording{}
	for rows.Next() {
		recording, err := scanRecording(rows)
		if err != nil {
			return nil, err
		}
		due = append(due, recording)
	}
	return due, rows.Err()
}

const gatheredRecording = `
UPDATE curation_recordings
SET gathered = ?,
    next_at = ?
WHERE timeline_id = ?
  AND run_ends_at IS NOT NULL`

func (repo *Recordings) Gathered(timelineID int64, gathered []int64, next time.Time) error {
	ctx, cancel := context.WithTimeout(context.Background(), dbTimeout)
	defer cancel()

	ids, err := idsJSON(gathered)
	if err != nil {
		return err
	}
	_, err = repo.db.ExecContext(ctx, gatheredRecording, ids, next.UTC(), timelineID)
	return err
}

const runRecording = `
UPDATE curation_recordings
SET run_starts_at = ?,
    run_ends_at = ?,
    next_at = ?
WHERE timeline_id = ?`

func (repo *Recordings) Run(timelineID int64, from, until, next time.Time) error {
	ctx, cancel := context.WithTimeout(context.Background(), dbTimeout)
	defer cancel()

	_, err := repo.db.ExecContext(ctx, runRecording, from.UTC(), until.UTC(), next.UTC(), timelineID)
	return err
}

const stopRecording = `
UPDATE curation_recordings
SET run_starts_at = NULL,
    run_ends_at = NULL,
    next_at = NULL
WHERE timeline_id = ?`

func (repo *Recordings) Stop(timelineID int64) error {
	ctx, cancel := context.WithTimeout(context.Background(), dbTimeout)
	defer cancel()

	_, err := repo.db.ExecContext(ctx, stopRecording, timelineID)
	return err
}

const deleteRecording = `
DELETE FROM curation_recordings
WHERE timeline_id = ?`

func (repo *Recordings) Delete(timelineID int64) error {
	ctx, cancel := context.WithTimeout(context.Background(), dbTimeout)
	defer cancel()

	_, err := repo.db.ExecContext(ctx, deleteRecording, timelineID)
	return err
}

// The turn is a lock MySQL holds for one connection: a copy that stops
// gives it up without being asked.
const (
	recordingLock = "anahita_curation_recordings"
	takeTurn      = `SELECT GET_LOCK(CONCAT(DATABASE(), '.', ?), 0)`
	giveTurn      = `SELECT RELEASE_LOCK(CONCAT(DATABASE(), '.', ?))`
)

func (repo *Recordings) TakeTurn(ctx context.Context) (func(), error) {
	conn, err := repo.db.Conn(ctx)
	if err != nil {
		return nil, err
	}
	var taken sql.NullBool
	if err := conn.QueryRowContext(ctx, takeTurn, recordingLock).Scan(&taken); err != nil || !taken.Bool {
		_ = conn.Close()
		return nil, err
	}
	return func() {
		ctx, cancel := context.WithTimeout(context.Background(), dbTimeout)
		defer cancel()
		_, _ = conn.ExecContext(ctx, giveTurn, recordingLock)
		_ = conn.Close()
	}, nil
}

type scanner interface {
	Scan(dest ...any) error
}

func scanRecording(row scanner) (*Recording, error) {
	recording := &Recording{}
	var definition, gathered []byte
	var end, runFrom, runUntil, next sql.NullTime
	if err := row.Scan(&recording.TimelineID, &recording.MakerID, &definition,
		&recording.Start, &end, &recording.Days, &recording.Every,
		&runFrom, &runUntil, &next, &gathered, &recording.PublishWhenDone); err != nil {
		return nil, err
	}
	recording.Definition = definition
	recording.End = timeOrNil(end)
	recording.RunFrom = timeOrNil(runFrom)
	recording.RunUntil = timeOrNil(runUntil)
	recording.NextAt = timeOrNil(next)
	if len(gathered) > 0 {
		if err := json.Unmarshal(gathered, &recording.Gathered); err != nil {
			return nil, err
		}
	}
	return recording, nil
}

func timeOrNil(t sql.NullTime) *time.Time {
	if !t.Valid {
		return nil
	}
	v := t.Time
	return &v
}

func utcOrNil(t *time.Time) any {
	if t == nil {
		return nil
	}
	return t.UTC()
}

func idsJSON(ids []int64) (string, error) {
	if ids == nil {
		ids = []int64{}
	}
	out, err := json.Marshal(ids)
	return string(out), err
}
