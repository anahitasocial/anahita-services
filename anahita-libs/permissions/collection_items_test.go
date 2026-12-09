package permissions

import (
	"testing"

	"anahita-libs/constants"
	"anahita-libs/data/entities"
)

// profileAdding is a public person whose collections and timelines take
// posts from the given level.
func profileAdding(access string) *entities.AnahitaNode {
	owner := profileWith("public")
	_ = owner.SetFeatures([]*entities.AnahitaNodeFeature{{
		Service:   constants.CurationService,
		Enabled:   true,
		Composers: []string{"collection", "timeline"},
		AddPermissions: []entities.AnahitaNodeAddPermission{
			perm("collection", access),
			perm("timeline", access),
		},
	}})
	return owner
}

// THE RULE THIS GUARDS (roadmap row 66, decision 60, the user, 2026-12-08):
// nothing goes in a profile's collections without its consent. The profile
// and its admins put posts in at once; its followers, where it lets them,
// ask, and each post waits for approval; nobody else may. Nobody but the
// profile and its admins makes a collection there.
func TestNothingGoesInACollectionWithoutConsent(t *testing.T) {
	media := constants.OAuthScopeMediaWrite
	follower := &entities.ActorRelation{IsLeading: true}
	stranger := &entities.ActorRelation{}
	admin := &entities.ActorRelation{HasAdmin: true}

	cases := []struct {
		name             string
		access           string
		viewer           *entities.Viewer
		rel              *entities.ActorRelation
		allowed, pending bool
	}{
		{"the profile itself, at once", constants.ItemAccessOwner, viewerAs(ownerID, media), nil, true, false},
		{"an admin, at once", constants.ItemAccessOwner, viewerAs(100, media), admin, true, false},
		{"a follower, by default, not at all", constants.ItemAccessOwner, viewerAs(100, media), follower, false, false},
		{"a follower, where it lets them, approved first", constants.ItemAccessApprove, viewerAs(100, media), follower, true, true},
		{"followers saved before approval, approved first", constants.AnahitaAccessFollowers, viewerAs(100, media), follower, true, true},
		{"somebody who does not follow it, not at all", constants.ItemAccessApprove, viewerAs(100, media), stranger, false, false},
		{"a follower it blocks, not at all", constants.ItemAccessApprove, viewerAs(100, media), &entities.ActorRelation{IsLeading: true, IsBlocking: true}, false, false},
		{"nobody signed out", constants.ItemAccessApprove, entities.NewViewer(), follower, false, false},
	}
	for _, c := range cases {
		allowed, pending := ItemDecision(c.viewer, profileAdding(c.access), c.rel, "timeline")
		if allowed != c.allowed || pending != c.pending {
			t.Errorf("%s: allowed %v pending %v; want %v %v", c.name, allowed, pending, c.allowed, c.pending)
		}
	}

	owner := profileAdding(constants.ItemAccessApprove)
	for _, entity := range []string{"collection", "timeline"} {
		if ok, _ := CanPostTo(viewerAs(100, media), owner, follower, constants.CurationService, entity); ok {
			t.Errorf("a follower may make a %s on somebody else's profile", entity)
		}
		if ok, _ := CanPostTo(viewerAs(100, media), owner, admin, constants.CurationService, entity); !ok {
			t.Errorf("an admin may not make a %s", entity)
		}
	}
}

// THE RULE THIS GUARDS: a profile tells a follower which of its kinds of
// collection they may ask to add to, so that Add to collection offers them
// there; nobody else, and not where it lets nobody ask.
func TestAProfileSaysWhereAFollowerMayAsk(t *testing.T) {
	media := constants.OAuthScopeMediaWrite
	follower := &entities.ActorRelation{IsLeading: true}
	if got := Asks(viewerAs(100, media), profileAdding(constants.ItemAccessApprove), follower); len(got) != 2 {
		t.Errorf("a follower may ask for %v; want collection and timeline", got)
	}
	if got := Asks(viewerAs(100, media), profileAdding(constants.ItemAccessOwner), follower); len(got) != 0 {
		t.Errorf("where only the profile adds, a follower may ask for %v", got)
	}
	if got := Asks(viewerAs(100, media), profileAdding(constants.ItemAccessApprove), &entities.ActorRelation{}); len(got) != 0 {
		t.Errorf("somebody who does not follow may ask for %v", got)
	}
	if got := Asks(viewerAs(ownerID, media), profileAdding(constants.ItemAccessApprove), nil); len(got) != 0 {
		t.Errorf("the profile itself asks for %v; it adds at once", got)
	}
}
