package handlers

import (
	"errors"
	"testing"
)

// A second follow refused by the edges' unique key is the follow already
// there, not a failure; any other refusal still is one.
func TestDuplicateEdge(t *testing.T) {
	for _, tc := range []struct {
		err  error
		want bool
	}{
		{errors.New("Error 1062 (23000): Duplicate entry 'edge.actor.follow.v1-1-node.actor.person-service.person.v1-' for key 'edges.uc_edge'"), true},
		{errors.New("Error 1062 (23000): Duplicate entry 'x' for key 'nodes.uq_unique_alias'"), false},
		{errors.New("Error 1213 (40001): Deadlock found when trying to get lock"), false},
		{nil, false},
	} {
		if got := isDuplicateEdge(tc.err); got != tc.want {
			t.Errorf("isDuplicateEdge(%v) = %v, want %v", tc.err, got, tc.want)
		}
	}
}
