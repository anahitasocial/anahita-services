# Each person's weights for related posts (roadmap row 216)

*Planned 2026-12-13. See the [roadmap](https://github.com/anahitasocial/anahita-web/blob/main/docs/plans/roadmap.md) for order and dependencies.*

## Status

| Item | Done |
| --- | --- |
| 1. The service: related posts ranked with the viewer's own weights, what is found still kept for everybody | ✅ |
| 2. The preferences: the related posts' weights read, saved and reset | ✅ |
| 3. The web app: a Tune button in the Related posts header, opening the weights dialog with the related posts' reasons | ✅ |
| 4. Docs in both repositories | ✅ |

**Done 2026-12-13,** as designed, with these changes:

1. Save stays off while every reason is Off, and the dialog's help says to keep one on: with none, no post would have related posts, and the card with the button that opens the dialog would be gone too.
2. The cache is one type for both: a post's is kept as found, a profile's as ranked (`kept[T]` in `similar.go`).

## Why

Asked for by the user on 2026-12-13: a ranked list is one a person can shape (product principle 2), and Related posts (row 215) was the one ranked list nobody could. Suggestions already have each person's weights ([Each person's own weights](../../recommendations.md#each-persons-own-weights)), but their reasons are about people (followed by people you follow, you liked their posts) and say nothing about why two posts go together. Related posts get their own weights, for their own reasons.

## Design

1. **The reasons weighed** are five of related posts' six: collected together, cited together, citing the same posts, the same rare hashtags, the same location. The same author is not: it only breaks ties, and a slider for it would say little.
2. **What is found stays shared.** Today the service keeps each post's related posts ranked, for an hour (`keptRanks`, `post:<id>`). It will keep what was found before ranking, the hits of each reason, and rank them on each request with the viewer's weights, or the service's own for a visitor and for anybody who has set none. Ranking is a sum over a few hundred hits at most: nothing worth keeping per person. The floor of 2 applies to the viewer's own scores.
3. **The preferences** keep the related posts' weights beside the suggestions', in their own column (`recommendation_preferences.related_weights`, JSON, empty until set), since the two sets of reasons never meet. `GET /recommendations/preferences` sends them as `related_weights`, `default_related_weights` and `related_reasons`; `PUT` takes `related_weights`, from 0 to 10 as the others, 0 leaving a reason out, and `reset_related_weights: true` goes back to the service's own. Resetting one set leaves the other.
4. **In the web app,** the Related posts card's header has a Tune button, for somebody signed in, its words in the tooltip and the accessible name ("What counts"). It opens the dialog the Recommendations page's Tune button opens (`WeightsDialog.jsx`), given the related posts' reasons, their own title and no "active within" slider: the same dialog, not a new one. Saved, the card and See all are read again.
5. **Its words**, in the five base languages: each reason's label as the reason lines say it ("Also in a collection", "Cited together", "Cites the same posts", "Also about the same hashtags", "At the same location"), and a short How it works.

## Left out

1. Similar profiles keep the service's weights: they are the profile's own kind, and few enough to read. Weights for them wait until somebody asks.
2. Nothing about related posts is learned from what the viewer opens: the weights are what they set, and nothing else (product principle 3).
