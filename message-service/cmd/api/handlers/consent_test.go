package handlers

import (
	"testing"

	"anahita-libs/data/entities"
	"message/constants"
)

func TestAdmit(t *testing.T) {
	follows := Between{TheyFollow: true}
	follower := Between{FollowsThem: true}
	stranger := Between{}
	blocked := Between{TheyFollow: true, Blocked: true}

	for _, c := range []struct {
		name    string
		allow   string
		between Between
		state   string
		ok      bool
	}{
		// The default: those they follow, in; anybody else, a request.
		// Following them is not enough (the user, 2026-12-25).
		{"default, they follow", constants.AllowFollowing, follows, constants.StateAccepted, true},
		{"default, a follower", constants.AllowFollowing, follower, constants.StateRequest, true},
		{"default, a stranger", constants.AllowFollowing, stranger, constants.StateRequest, true},
		{"followers too", constants.AllowFollowingFollowers, follower, constants.StateAccepted, true},
		{"followers too, a stranger", constants.AllowFollowingFollowers, stranger, constants.StateRequest, true},
		{"anyone", constants.AllowAnyone, stranger, constants.StateAccepted, true},
		{"nobody, not even those they follow", constants.AllowNobody, follows, "", false},
		{"a block, whatever the choice", constants.AllowAnyone, blocked, "", false},
		{"unknown is the default", "", follower, constants.StateRequest, true},
	} {
		state, ok := Admit(c.allow, c.between)
		if state != c.state || ok != c.ok {
			t.Errorf("%s: %q %v, want %q %v", c.name, state, ok, c.state, c.ok)
		}
	}
}

// The graph's relation of A to B: IsFollowing is A following B,
// IsLeading B following A, IsBlocking A blocking B.
func TestBetweenOf(t *testing.T) {
	recipient := &entities.ActorRelation{IsFollowing: true, IsLeading: true}
	if b := BetweenOf(recipient, nil); !b.TheyFollow || !b.FollowsThem || b.Blocked {
		t.Fatalf("%+v", b)
	}
	if b := BetweenOf(nil, &entities.ActorRelation{IsBlocking: true}); !b.Blocked {
		t.Fatal("the writer's block is a block")
	}
	if b := BetweenOf(&entities.ActorRelation{IsServerBlocked: true}, nil); !b.Blocked {
		t.Fatal("a server's block is a block")
	}
}
