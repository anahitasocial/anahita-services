package entities

import (
	"encoding/json"

	"anahita-libs/constants"
)

// A group of another server (roadmap row 73), as the node keeps it: its
// Meta says what its server allows, which is the one thing about it that is
// not a person's.

// remoteGroupMeta is what a group's Meta holds.
type remoteGroupMeta struct {
	// Only its moderators post in it (`postingRestrictedToMods`, Lemmy's
	// and Pixelfed's).
	PostingRestrictedToMods bool `json:"postingRestrictedToMods,omitempty"`
}

// IsRemoteGroup says whether the node is a group of another server.
func (a *AnahitaNode) IsRemoteGroup() bool {
	return a.IsRemote() && a.Type == constants.NodeActorActivityPubGroupEntityType
}

// PostingRestrictedToMods says whether a group of another server allows
// posting only to its moderators, which nobody here is.
func (a *AnahitaNode) PostingRestrictedToMods() bool {
	var meta remoteGroupMeta
	return len(a.Meta) > 0 && json.Unmarshal(a.Meta, &meta) == nil && meta.PostingRestrictedToMods
}

// RemoteGroupMeta is the Meta a group of another server is kept with.
func RemoteGroupMeta(restrictedToMods bool) json.RawMessage {
	raw, _ := json.Marshal(remoteGroupMeta{PostingRestrictedToMods: restrictedToMods})
	return raw
}
