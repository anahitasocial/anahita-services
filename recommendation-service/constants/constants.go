// Package constants holds what the recommendation service is tuned by.
//
// Constants, and not settings: they are the service's own judgement of what
// makes a good suggestion, and an installation that wants another judgement
// runs another service behind the same contract. See docs/recommendations.md.
package constants

import (
	"time"

	an_const "anahita-libs/constants"
)

// The kinds of actor that are suggested, as a request names them, and the
// types they stand for. An event is suggested while it is still to come or
// on, and has not been called off. A channel, a site's feed to follow
// (anahita-web roadmap row 111), for the reasons that fit a site: who
// follows it, what of it was liked, cited or shared hashtags with, whether
// it is featured or popular; a quiet one is put last, as a group is.
const (
	KindPerson  = "person"
	KindGroup   = "group"
	KindEvent   = "event"
	KindChannel = "channel"

	PersonType  = "node.actor.person-service.person.v1"
	GroupType   = "node.actor.group-service.group.v1"
	EventType   = "node.actor.actor-service.event.v1"
	ChannelType = an_const.NodeActorChannelEntityType
)

// Where a suggestion is asked for from. Somebody who has just joined
// follows nobody, so what is asked for there leaves out everything that is
// worked out from who they follow.
const (
	ContextHome       = "home"
	ContextOnboarding = "onboarding"
)

// Why a profile is suggested, as the answer names it, but for
// ReasonSharesAChat, which is never sent.
const (
	ReasonFollowsYou        = "follows_you"
	ReasonFollowedByLeaders = "followed_by_leaders"
	ReasonInviter           = "inviter"
	ReasonHostedByLeader    = "hosted_by_leader"
	ReasonSharedInterest    = "shared_interest"
	ReasonYouEngaged        = "you_engaged"
	ReasonPopular           = "popular"
	ReasonFeatured          = "featured"
	// In public photos or videos with the viewer: tagged together, or one
	// in a photo the other posted (roadmap row 104).
	ReasonPicturedWithYou = "pictured_with_you"
	// In public photos or videos with people the viewer follows, or in ones
	// they posted. `ids` are those people (roadmap row 104).
	ReasonPicturedWithLeaders = "pictured_with_leaders"
	// Others have cited them: their profile, or posts of theirs, shown
	// within an article or a topic (the user, 2026-10-16).
	ReasonCited = "cited"
	// People the viewer follows have cited them.
	ReasonCitedByLeaders = "cited_by_leaders"
	// In a chat with the viewer, both having taken it. It counts, and is
	// never said: a suggestion is never explained by a chat (decision 16 of
	// plans/done/direct-messages.md). Not one of the weights somebody
	// adjusts either.
	ReasonSharesAChat        = "shares_a_chat"
	MaxIDsInAReason          = 3
	MaxCandidatesFromASignal = 200
)

// How much each reason counts for, and the most it may count: a profile ten
// of your leaders follow is not ten times the suggestion one of five is.
type Weight struct {
	Each float64
	Most float64
}

var Weights = map[string]Weight{
	ReasonFollowsYou:        {Each: 4, Most: 4},
	ReasonFollowedByLeaders: {Each: 3, Most: 15},
	ReasonInviter:           {Each: 3, Most: 3},
	ReasonHostedByLeader:    {Each: 3, Most: 3},
	ReasonSharedInterest:    {Each: 2, Most: 8},
	ReasonYouEngaged:        {Each: 2, Most: 8},
	// By the ten who followed lately, up to four tens: a profile thirty
	// people followed is more of a suggestion than one three did, and
	// still less than one somebody the viewer follows follows (the user,
	// 2026-10-29). See PopularStep.
	ReasonPopular:        {Each: 0.5, Most: 2},
	ReasonCited:          {Each: 1, Most: 4},
	ReasonCitedByLeaders: {Each: 3, Most: 9},
	ReasonFeatured:       {Each: 0.5, Most: 0.5},
	// As an invitation, and as a shared interest (the user, 2026-10-20).
	ReasonPicturedWithYou:     {Each: 3, Most: 6},
	ReasonPicturedWithLeaders: {Each: 2, Most: 8},
}

// What a reason that is never said counts for, by chat shared: as an
// invitation, and two chats at most.
var UnsaidWeights = map[string]Weight{
	ReasonSharesAChat: {Each: 3, Most: 6},
}

// IsUnsaid says whether a reason counts without being sent.
func IsUnsaid(reason string) bool {
	_, unsaid := UnsaidWeights[reason]
	return unsaid
}

// RankingWeightsFor is what suggestions are ranked by for somebody: their
// weights (WeightsFor), and the ones nobody adjusts (UnsaidWeights).
func RankingWeightsFor(own map[string]float64) map[string]Weight {
	weights := WeightsFor(own)
	for reason, weight := range UnsaidWeights {
		weights[reason] = weight
	}
	return weights
}

// The most somebody may set a reason to count for, each time it is found.
// Set to nothing, a reason is not used for them at all.
const MaxWeight = 10

// WeightsFor is the weights to rank for somebody by: the service's own,
// with theirs in place of each they have set. What a reason may count for
// at most keeps its proportion to what it counts for each time.
func WeightsFor(own map[string]float64) map[string]Weight {
	return weightsFrom(Weights, own)
}

// weightsFrom is WeightsFor over any set of weights: suggestions', or
// related posts' (RelatedWeightsFor).
func weightsFrom(defaults map[string]Weight, own map[string]float64) map[string]Weight {
	weights := make(map[string]Weight, len(defaults))

	for reason, weight := range defaults {
		each, set := own[reason]
		if set && each >= 0 && each <= MaxWeight && weight.Each > 0 {
			weight = Weight{Each: each, Most: each * weight.Most / weight.Each}
		}
		weights[reason] = weight
	}

	return weights
}

// The order reasons are given in when two count the same: the more
// personal first.
var ReasonOrder = []string{
	ReasonFollowsYou,
	ReasonPicturedWithYou,
	ReasonFollowedByLeaders,
	ReasonCitedByLeaders,
	ReasonPicturedWithLeaders,
	ReasonInviter,
	ReasonHostedByLeader,
	ReasonYouEngaged,
	ReasonSharedInterest,
	ReasonCited,
	ReasonFeatured,
	ReasonPopular,
}

// RankingOrder is ReasonOrder with the reasons never said, each where it
// belongs: what suggestions are ranked by. ReasonOrder alone is what
// somebody adjusts.
var RankingOrder = rankingOrder()

func rankingOrder() []string {
	order := make([]string, 0, len(ReasonOrder)+len(UnsaidWeights))
	for _, reason := range ReasonOrder {
		order = append(order, reason)
		// As personal as an invitation.
		if reason == ReasonInviter {
			order = append(order, ReasonSharesAChat)
		}
	}
	return order
}

// How many people following a profile lately count as one, for `popular`:
// 1 to 10 are 1, 11 to 20 are 2.
const PopularStep = 10

// How far back each signal looks.
const (
	InterestWindow = 365 * 24 * time.Hour
	EngagedWindow  = 90 * 24 * time.Hour
	PopularWindow  = 30 * 24 * time.Hour
)

// A profile quiet for three months counts for half, and one nobody has been
// on or posted to for a year for a tenth: it comes after every profile that
// is alive. That is as far as it goes for a group, which is still there
// when nothing else is. A person quiet for longer than the reader chose
// (ActiveWithinChoices) is left out altogether.
const (
	ActiveWithin  = 90 * 24 * time.Hour
	DormantAfter  = 365 * 24 * time.Hour
	QuietFactor   = 0.5
	DormantFactor = 0.1
)

// How lately somebody must have been here, or posted, to be suggested: the
// reader's to choose, in days, from these. Nothing is no limit, which on an
// installation brought over from an older one may be the only way anybody
// is suggested at all.
var ActiveWithinChoices = []int{30, 90, 180, 365, 730, 1825, 0}

// What it is for somebody who has not chosen: a year.
const ActiveWithinDefault = 365

// IsActiveWithinChoice says whether a number of days is one of them.
func IsActiveWithinChoice(days int) bool {
	for _, choice := range ActiveWithinChoices {
		if choice == days {
			return true
		}
	}
	return false
}

// How many suggestions an answer holds, and how many of the best are put to
// the graph to ask which of them the viewer may see.
const (
	DefaultLimit = 10
	MaxLimit     = 50
	GateSize     = 100
)

// How long what the signals found for one viewer is kept, and when each
// was last active: Home asks for it on every visit, and working it out
// takes a second or more on a server of some size (banu.io, 2026-12-13).
// Ranked again on each asking, by the viewer's weights as they are, and
// whom they followed, muted, blocked or turned down since is taken out
// then too.
const (
	SuggestionsKeptFor  = 10 * time.Minute
	SuggestionsKeptMost = 5000
)

// Somebody in a chat, as message-service keeps it in chat_followers.state:
// not a request waiting, nor asking to join, turned down, left or taken
// out.
const ChatAccepted = "accepted"
