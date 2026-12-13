package responses

import "anahita-libs/data/entities"

// WordFilters is a person's word filters (roadmap row 211 of anahita-web),
// in the order they were made.
type WordFilters struct {
	Filters []entities.WordFilter `json:"filters"`
}
