package constants

// How long what people write may be, the same in every service and in the
// web app (anahita-web src/constants/limits.js), and fit for the networks
// it goes to (the user, 2026-10-17). Counted in characters (runes); a
// browser counts an emoji as two, so it is the stricter of the two.
//
// The validate tags of the requests carry these numbers too, as Go's struct
// tags cannot name a constant; requests/limits_test.go holds them to these.
const (
	// A display name: a person's, a group's, an event's. Bluesky's
	// (64 graphemes); Mastodon writes 40 and takes up to 2,048 from
	// elsewhere.
	DisplayNameMax = 64
	// A person's username, and so their handle: Mastodon's.
	UsernameMin = 3
	UsernameMax = 30
	// What a person or a group says of itself: Mastodon's. Bluesky's is
	// 256, but a profile here is never written there.
	BioMax = 500
	// A post's title: an article's, a topic's, a photo's, a video's.
	TitleMax = 100
	// The most any post may say: an article or a topic, and an event's
	// details. A short post (a note, a reply, a photo's, a video's or a
	// sound's words) holds posts.MaxLength, 500 (roadmap row 144).
	PostBodyMax = 8000

	// ThreadPartsMax is how many posts a thread written in one go may have
	// (the user, 2026-10-19; roadmap row 101).
	ThreadPartsMax = 10
	// ArchivePartsMax is how many posts one quiet thread may have: a
	// chat's messages kept as it becomes a group, sent a few hundred at a
	// time (anahita-web roadmap row 123).
	ArchivePartsMax = 500

	// A place's name.
	PlaceNameMax = 100
	// An image's description, as written here: what Bluesky's own app
	// takes. One from elsewhere is kept up to AltTextKeptMax, Mastodon's.
	AltTextMax     = 2000
	AltTextKeptMax = 10000
)
