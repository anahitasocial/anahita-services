package repositories

import (
	"anahita-libs/constants"
	"anahita-libs/data/entities"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"
)

// Each person's word filters (roadmap row 211 of anahita-web): one row a
// person, the filters as JSON, read once for each list of posts they are
// sent, by its key.

type WordFiltersRepoInterface interface {
	// Read is a person's filters, in the order they were made; none for
	// somebody who has made none.
	Read(personID int64) ([]entities.WordFilter, error)
	// Edit replaces their filters, and is what they are now.
	Edit(personID int64, filters []entities.WordFilter) ([]entities.WordFilter, error)
}

func NewWordFiltersRepo(db *sql.DB) WordFiltersRepoInterface {
	return &wordFiltersRepo{db: db, dbTimeout: constants.DBTimeout}
}

type wordFiltersRepo struct {
	db        *sql.DB
	dbTimeout time.Duration
}

const readWordFilters = `
SELECT filters
FROM word_filters
WHERE person_id = ?`

const saveWordFilters = `
INSERT INTO word_filters (person_id, filters, updated_at)
VALUES (?, ?, ?)
ON DUPLICATE KEY UPDATE
    filters = VALUES(filters),
    updated_at = VALUES(updated_at)`

const deleteWordFilters = `
DELETE FROM word_filters
WHERE person_id = ?`

func (repo *wordFiltersRepo) Read(personID int64) ([]entities.WordFilter, error) {
	filters := []entities.WordFilter{}
	if personID <= 0 {
		return filters, nil
	}

	ctx, cancel := context.WithTimeout(context.Background(), repo.dbTimeout)
	defer cancel()

	var raw string
	err := repo.db.QueryRowContext(ctx, readWordFilters, personID).Scan(&raw)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	if raw != "" {
		if err := json.Unmarshal([]byte(raw), &filters); err != nil {
			return nil, err
		}
	}
	// A filter saved before Feeds names the places it took the place of.
	for i := range filters {
		filters[i].Places = entities.CleanFilterPlaces(filters[i].Places)
	}
	return filters, nil
}

func (repo *wordFiltersRepo) Edit(personID int64, filters []entities.WordFilter) ([]entities.WordFilter, error) {
	if filters == nil {
		filters = []entities.WordFilter{}
	}

	ctx, cancel := context.WithTimeout(context.Background(), repo.dbTimeout)
	defer cancel()

	// None left: no row kept.
	if len(filters) == 0 {
		if _, err := repo.db.ExecContext(ctx, deleteWordFilters, personID); err != nil {
			return nil, err
		}
		return filters, nil
	}

	raw, err := json.Marshal(filters)
	if err != nil {
		return nil, err
	}
	if _, err := repo.db.ExecContext(ctx, saveWordFilters, personID, string(raw), time.Now().UTC()); err != nil {
		return nil, err
	}
	return filters, nil
}
