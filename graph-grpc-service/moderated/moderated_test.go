package moderated

import (
	"testing"

	"anahita-libs/constants"
	"anahita-libs/data/entities"
)

const (
	person  = constants.NodeActorPersonEntityType
	group   = "node.actor.group-service.group.v1"
	note    = "node.medium.text-service.note.v1"
	hashtag = constants.NodeBaseHashtagEntityType
)

func TestAdministrator(t *testing.T) {
	cases := []struct {
		by   By
		want bool
	}{
		{By{ID: 7, PersonType: constants.PersonTypeAdmin}, true},
		{By{ID: 7, PersonType: constants.PersonTypeSuperAdmin}, true},
		{By{ID: 7, PersonType: constants.PersonTypeRegistered}, false},
		{By{ID: 0, PersonType: constants.PersonTypeAdmin}, false},
	}
	for _, c := range cases {
		if got := c.by.Administrator(); got != c.want {
			t.Errorf("%+v: got %v, want %v", c.by, got, c.want)
		}
	}
}

// Without an edges repository the admin edge is not asked: what is left is
// whose it is.
func TestModerating(t *testing.T) {
	const admin = 7
	cases := []struct {
		name   string
		target entities.AnahitaNode
		want   bool
	}{
		{"themselves", entities.AnahitaNode{ID: admin, Type: person}, false},
		{"somebody", entities.AnahitaNode{ID: 20, Type: person, CreatedBy: 20}, true},
		{"a group they made", entities.AnahitaNode{ID: 30, Type: group, CreatedBy: admin}, false},
		{"somebody's group", entities.AnahitaNode{ID: 30, Type: group, CreatedBy: 20}, true},
		{"their post", entities.AnahitaNode{ID: 40, Type: note, CreatedBy: admin, OwnerID: admin}, false},
		{"a reply on their profile", entities.AnahitaNode{ID: 41, Type: note, CreatedBy: 20, OwnerID: admin}, false},
		{"somebody's post", entities.AnahitaNode{ID: 42, Type: note, CreatedBy: 20, OwnerID: 20}, true},
		{"a hashtag they made", entities.AnahitaNode{ID: 50, Type: hashtag, CreatedBy: admin}, true},
	}
	for _, c := range cases {
		if got := Moderating(nil, admin, &c.target); got != c.want {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}

func TestSubjectOf(t *testing.T) {
	cases := []struct {
		target entities.AnahitaNode
		want   int64
	}{
		{entities.AnahitaNode{ID: 20, Type: person, CreatedBy: 5}, 20},
		{entities.AnahitaNode{ID: 30, Type: group, CreatedBy: 20}, 20},
		{entities.AnahitaNode{ID: 42, Type: note, CreatedBy: 20, OwnerID: 30}, 20},
		{entities.AnahitaNode{ID: 50, Type: hashtag, CreatedBy: 20}, 0},
	}
	for _, c := range cases {
		if got := SubjectOf(&c.target); got != c.want {
			t.Errorf("%s %d: got %d, want %d", c.target.Type, c.target.ID, got, c.want)
		}
	}
}
