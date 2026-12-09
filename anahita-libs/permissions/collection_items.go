package permissions

import (
	"anahita-libs/constants"
	"anahita-libs/data/entities"
)

// ItemDecision says whether the viewer may put a post in a collection or a
// timeline (entity) on owner's profile, and whether it waits for approval
// first (roadmap row 66, decision 60). The profile itself, its admins and
// the server's administrators put posts in at once. Its followers ask,
// where its setting is `approve`, and the post waits until the profile or
// an admin approves it. Nobody else; not on a channel, nor on a profile on
// another server, nor where either has blocked the other.
//
// owner has to come from the actor read, which merges the actor_features
// defaults in; rel is owner's relationship to the viewer.
func ItemDecision(viewer *entities.Viewer, owner *entities.AnahitaNode, rel *entities.ActorRelation, entity string) (allowed, pending bool) {
	if viewer == nil || viewer.ID <= 0 || owner == nil || owner.GetID() == 0 || owner.IsRemote() {
		return false, false
	}
	if viewer.IsAdmin() || viewer.ID == owner.GetID() {
		return true, false
	}
	rel = relationOrEmpty(rel)
	if rel.HasAdmin {
		return true, false
	}
	if rel.IsBlocking || rel.IsServerBlocked || owner.GetType() == constants.NodeActorChannelEntityType {
		return false, false
	}
	if ItemAccess(owner, entity) != constants.ItemAccessApprove || !rel.IsLeading {
		return false, false
	}
	ok, err := NewActorPermissions().CanRead(&ActorAccessContext{
		Viewer:         viewer,
		Actor:          owner,
		ActorViewerRel: rel,
	})
	if err != nil || !ok {
		return false, false
	}
	return true, true
}

// ItemAccess is a profile's choice of who may add to its collections or
// timelines: `approve` for its followers, each post approved first, or
// the profile and its admins alone. `followers`, saved before approval
// existed, is read as `approve`: nothing goes in without consent.
func ItemAccess(owner *entities.AnahitaNode, entity string) string {
	switch owner.AddPermissionAccess(constants.CurationService, entity) {
	case constants.ItemAccessApprove, constants.AnahitaAccessFollowers:
		return constants.ItemAccessApprove
	default:
		return constants.ItemAccessOwner
	}
}

// Asks lists the kinds of collection on owner's profile (`collection`,
// `timeline`) whose collections the viewer may ask to add posts to, each
// approved first: what Add to collection offers beside the viewer's own.
// Not the ones the viewer may add to at once, which Composers names.
func Asks(viewer *entities.Viewer, owner *entities.AnahitaNode, rel *entities.ActorRelation) []string {
	asks := []string{}
	if viewer == nil || !viewer.HasScope(constants.OAuthScopeMediaWrite) || owner == nil {
		return asks
	}
	features, err := owner.GetFeatures()
	if err != nil {
		return asks
	}
	for _, feature := range features {
		if !feature.Enabled || feature.Service != constants.CurationService {
			continue
		}
		for _, entity := range feature.Composers {
			if allowed, pending := ItemDecision(viewer, owner, rel, entity); allowed && pending {
				asks = append(asks, entity)
			}
		}
	}
	return asks
}
