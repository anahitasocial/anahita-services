package constants

// A post somebody has asked to put in a collection or a timeline that is
// not theirs, waiting for its profile or an admin to approve it (roadmap
// row 66, decision 60): an edge from the collection to the post, of its
// own kind and not a citation, so that it is in no list of the
// collection's posts, counts as no citation and tells the post's author
// nothing. Seen by whoever asked and whoever may change the collection
// alone. Its meta, in a timeline, is the date and caption asked for.
// Approved, it becomes the collection's citation edge, made by whoever
// asked; declined or withdrawn, it is deleted.
const EdgeMediumItemRequestType = "edge.medium.item-request.v1"

// Who may add to a profile's collections and timelines, the `collection`
// and `timeline` permissions of curation-service: the profile itself and
// its admins alone, the default; or also its followers, each post they add
// waiting for approval first (the user, 2026-12-08). Nobody puts a post in
// somebody else's collection at once, and nobody but the profile and its
// admins makes one there.
const (
	ItemAccessOwner   = AnahitaAccessAdmins
	ItemAccessApprove = "approve"
)

// ItemRequestsMax is the most posts one collection has waiting.
const ItemRequestsMax = 100
