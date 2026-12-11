package permissions

import (
	"testing"

	"anahita-libs/constants"
	"anahita-libs/data/entities"
)

// A group of another server that somebody here may post in: followed, and not
// for its moderators alone (roadmap row 73, phase 2).
func remoteGroup(restricted bool) *entities.AnahitaNode {
	group := entities.NewAnahitaNode()
	group.ID = 990
	group.Type = constants.NodeActorActivityPubGroupEntityType
	group.URI = "https://lemmy.example/c/rust"
	group.Alias = "rust@lemmy.example"
	group.Access = "public"
	group.Enabled = true
	if restricted {
		group.Meta = entities.RemoteGroupMeta(true)
	}
	return group
}

func TestSomebodyWhoFollowsAGroupMayPostInIt(t *testing.T) {
	viewer := entities.NewViewer()
	viewer.ID = 7
	follows := &entities.ActorRelation{IsLeading: true}

	cases := map[string]struct {
		viewer *entities.Viewer
		group  *entities.AnahitaNode
		rel    *entities.ActorRelation
		want   bool
	}{
		"a follower":                                {viewer, remoteGroup(false), follows, true},
		"somebody who does not follow":              {viewer, remoteGroup(false), &entities.ActorRelation{}, false},
		"nobody signed in":                          {entities.NewViewer(), remoteGroup(false), follows, false},
		"a group for its moderators":                {viewer, remoteGroup(true), follows, false},
		"an administrator here who does not follow": {adminViewer(), remoteGroup(false), nil, false},
	}
	for name, c := range cases {
		got, err := CanPostTo(c.viewer, c.group, c.rel, constants.TextService, constants.NodeMediumNoteEntityType)
		if got != c.want {
			t.Errorf("%s: %v (%v), want %v", name, got, err, c.want)
		}
	}
}

// A group of another server takes public posts alone.
func TestAGroupOfAnotherServerTakesOnlyPublicPosts(t *testing.T) {
	viewer := entities.NewViewer()
	viewer.ID = 7
	medium := entities.NewAnahitaNode()
	medium.Owner = remoteGroup(false)
	ctx := &MediumAccessContext{Viewer: viewer, Medium: medium}

	audiences := MediumAudiences(ctx)
	if len(audiences) != 1 || audiences[0] != constants.AnahitaAccessPublic {
		t.Errorf("audiences %v, want public alone", audiences)
	}
}

func adminViewer() *entities.Viewer {
	viewer := entities.NewViewer()
	viewer.ID = 1
	viewer.PersonType = constants.PersonTypeSuperAdmin
	return viewer
}
