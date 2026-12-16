package repositories

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"
)

// The timelines being recorded (anahita-web roadmap row 206): each made
// with terms and an end still to come, gathered again every hour or every
// day, as its maker picked, until its end (curation_recordings).

const dbTimeout = 5 * time.Second

// Recording is one timeline being recorded.
type Recording struct {
	TimelineID int64
	// Who made it: its posts are gathered as they may see them.
	MakerID int64
	// Its terms, a custom feed's definition.
	Definition json.RawMessage
	Start      time.Time
	End        time.Time
	// "hourly" or "daily".
	Every  string
	NextAt time.Time
	// The posts gathered into it so far: one taken out stays out.
	Gathered []int64
}

// RecordingsInterface keeps the timelines being recorded.
type RecordingsInterface interface {
	// Add begins one, or begins it again.
	Add(recording *Recording) error
	// Read is one timeline's, or nil.
	Read(timelineID int64) (*Recording, error)
	// Due are those whose next gathering has come, the longest waiting
	// first.
	Due(now time.Time, limit int) ([]*Recording, error)
	// Gathered says what was gathered at a run, and when the next is.
	Gathered(timelineID int64, gathered []int64, next time.Time) error
	// Delete stops one.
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

const addRecording = `
INSERT INTO curation_recordings
    (timeline_id, maker_id, definition, start_at, end_at, every, next_at, gathered, created_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
ON DUPLICATE KEY UPDATE
    definition = VALUES(definition),
    start_at = VALUES(start_at),
    end_at = VALUES(end_at),
    every = VALUES(every),
    next_at = VALUES(next_at),
    gathered = VALUES(gathered)`

func (repo *Recordings) Add(recording *Recording) error {
	ctx, cancel := context.WithTimeout(context.Background(), dbTimeout)
	defer cancel()

	gathered, err := idsJSON(recording.Gathered)
	if err != nil {
		return err
	}
	_, err = repo.db.ExecContext(ctx, addRecording,
		recording.TimelineID, recording.MakerID, string(recording.Definition),
		recording.Start.UTC(), recording.End.UTC(), recording.Every, recording.NextAt.UTC(),
		gathered, time.Now().UTC())
	return err
}

const readRecording = `
SELECT timeline_id, maker_id, definition, start_at, end_at, every, next_at, gathered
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

const dueRecordings = `
SELECT timeline_id, maker_id, definition, start_at, end_at, every, next_at, gathered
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
WHERE timeline_id = ?`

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
	if err := row.Scan(&recording.TimelineID, &recording.MakerID, &definition,
		&recording.Start, &recording.End, &recording.Every, &recording.NextAt, &gathered); err != nil {
		return nil, err
	}
	recording.Definition = definition
	if len(gathered) > 0 {
		if err := json.Unmarshal(gathered, &recording.Gathered); err != nil {
			return nil, err
		}
	}
	return recording, nil
}

func idsJSON(ids []int64) (string, error) {
	if ids == nil {
		ids = []int64{}
	}
	out, err := json.Marshal(ids)
	return string(out), err
}
