# Search

Stays on this server.

Search finds people, groups, events, posts and shared feeds by what they are
called or what they say. This page is about the order results come in, and
how an operator tunes it.

Its route is in the API reference: [search-service](api/index.html#search-service).

## Contents

1. [Two orders](#two-orders)
2. [Most relevant](#most-relevant)
3. [Old and useful counts as much as new](#old-and-useful-counts-as-much-as-new)
4. [Tuning it](#tuning-it)
5. [Each person's choices](#each-persons-choices)
6. [What is found at all](#what-is-found-at-all)
7. [Where the code is](#where-the-code-is)
8. [What is not built](#what-is-not-built)

## Two orders

The search page offers two: **Most relevant**, the default, and **Most
recent**, newest first. Most recent is only that. The rest of this page is
about Most relevant, which also orders a hashtag's and a location's posts
([hashtags.md](hashtags.md#a-hashtags-and-a-locations-posts)), without the
words.

## Most relevant

Results are ordered by three things, one after the other. The second only
decides between results the first puts level, and the third between those
the second puts level.

1. **Where the words are.**

   | Where | Points by default |
   | --- | --- |
   | The handle exactly (`rastin.example`, `ana`), with or without the `@` typed before it | 100 |
   | The name exactly | 90 |
   | The name begins with them | 70 |
   | A word in the name begins with them ("Jericho **Bea**ch") | 60 |
   | Somewhere inside the name, or inside the handle (`decaf`**`coffee`**`club`) | 50 |
   | A hashtag on the post, or, on a photo or a video, the name or the handle of somebody in it, their tag approved | 40 |
   | A whole word in the body, or in the alt text of any of a post's pictures | 20 |
   | Only inside a word in the body or the alt text ("**coffee**house") | 10 |

   The first that holds is the one counted. Only the order of the points
   matters: a profile called *Coffee* comes before a post that mentions
   coffee however much the post is liked.

2. **Its standing:** how useful people have found it, and whether the
   searcher follows it.

   ```
   standing = scale × ln(1 + like × likes + save × saves
                           + reply × (replies, reposts and quotes)
                           + follow × followers
                           + cite × citers)
            + following, when the searcher follows it or the profile it is on
            + pictured_with_followed, when somebody the searcher follows is
              in it, or it is a person in public photos or videos with them
   ```

   **Pictured with whom the searcher follows** (roadmap row 104): a photo
   or a video with somebody they follow in it, or a person in public
   photos or videos with them, tagged or as the one who posted it.
   Approved tags only. A person's own "following" step moves it with
   following, and "Profiles I follow first" puts it after what they follow
   themselves.

   The logarithm keeps one post liked a thousand times from burying
   everything: it comes first, not a hundred times first. Each like, save,
   reply or follow counts by when it happened (below).

   **Citers** are the people who show it within an article or a topic of
   their own, each once however many of their posts do, and never its own
   author; a profile's are those of its posts. Showing a profile is naming
   it, a mention, and not a citation: `nodes.citation_count`, kept in step by the
   graph (`repositories/citations.go`). Only a published post anybody may
   read counts as citing. A citation counts as it stands, not halved with
   time: citing is deliberate and lasting, and useful knowledge stays
   useful. `cite` starts at 3, above a like (1) and a save (2), since citing
   takes effort; it is a starting value, to be tuned once there are
   citations to look at.

3. **Its id,** the newest first, so that results level on everything keep
   their places from one page to the next.

With a distance chosen, the nearest come first among results level on the
first two.

## Old and useful counts as much as new

Anahita is for building knowledge as well as for news: a department's notes, a
library's guides, a research group's findings stay useful for years. So
nothing is pushed down for being old. What may fade is **interest**: each
like, save, reply or follow is counted by when it happened, halved every
`half_life_days`.

- A guide written years ago that people saved this month stands as high as
  a post from this week that was saved as often.
- A post nobody has touched in a long while weighs only its old interest.
- `half_life_days: 0` lets nothing fade: interest counts the same however
  old.

By default it is 365 days. A newsroom may want a month; a library, a
department or a research group a year or more, or 0.

## Tuning it

Every number above is the operator's, in
`graph-grpc-defaults/search_ranking.json`:

```json
{
  "match": {
    "handle": 100, "name": 90, "name_starts": 70, "word_starts": 60,
    "name_contains": 50, "hashtag": 40, "body_word": 20, "body_contains": 10
  },
  "following": 15,
  "pictured_with_followed": 8,
  "useful": { "scale": 5, "like": 1, "save": 2, "reply": 2, "follow": 1, "cite": 3 },
  "half_life_days": 365
}
```

1. graph-grpc-service reads it from `SEARCH_RANKING_PATH`, which is
   `/app/defaults/search_ranking.json` in the image. docker-compose mounts
   the working tree's copy there. On Kubernetes, mount a ConfigMap over that
   path to change it.
2. **It is read again when it changes,** without a restart.
3. **What it leaves out keeps its default,** so a file with only
   `{"half_life_days": 30}` changes that and nothing else.
4. **A file that cannot be read, or has a number below 0 or above 1000, is
   not taken:** the default weights are used, and the service says so in
   its log.

## Each person's choices

Two, off as they come, sent with a search as `followed_first=true` and
`recent_first=true` and only with "Most relevant":

- **Profiles I follow first:** what the searcher follows, or what
  is on a profile they follow, before everything else, however it matches.
  Nothing changes for a visitor, who follows nobody.
- **Newer results first:** among results that match alike, the newest first, and
  only then by standing. The match still comes first: a profile called
  *Coffee* is still above a post that mentions coffee.

The web app keeps them in the searcher's browser, per person.

### Their own weights

Each person who is signed in can also change how much each sign counts for
them, as they can for their suggestions ("Adjust ranking algorithm" in
the web app's search options, with "Most relevant"). There are six:
likes, saves, replies, followers, citations, and who or what they follow
(the people, groups and events, and what is posted on them). Each is set
to a step that multiplies the operator's weight:

| Step | Multiplies by |
|---|---|
| Off | 0 |
| Less | 0.5 |
| As is | 1 |
| More | 1.5 |
| Much more | 2 |

So with the default file, a citation set to Much more counts 6 for that
person, and a like set to Off counts nothing. The match always comes
first; the steps only change the order among results that match alike.

1. `GET /search/preferences` answers with the person's steps, which may be
   set (`adjustable`) and to what (`options`). A name not in `steps` is As
   is.
2. `PUT /search/preferences` with `{"steps": {"cite": 2, "like": 0}}`
   replaces them all. A name that may not be set, or a value that is not a
   step, is refused with 422 `invalid_weight`, and nothing changes.
3. They are kept on the server, in `search_preferences`, so they follow the
   person to any device. Only steps other than As is are stored, and the
   row is removed when the profile is purged.
4. The names and steps are `constants.SearchAdjustable` and
   `constants.SearchSteps` in anahita-libs. The graph applies them with
   `ranking.Weights.Adjusted`.

## What is found at all

The order does not change what is found. A result has the words in its
name, its handle (matched without a typed `@`), its body, or the alt text
of any of its pictures, the last as well as the first, or is a photo or a
video with somebody of that name or handle in it, and is one the searcher
may see; see [Permissions](permissions.md). An unlisted post from another
server is found only by somebody who follows its author or the profile it
is on ([Federation](federation.md#posts-coming-in)). What is written as a handle,
an `@` and no space (`@rastin`, `@amos@social.example`), is looked for in
handles alone, through their full-text index (`ft_alias`), and not read
from every post: somebody who types it is looking for a profile, and a
post that says `@rastin` is found by `rastin`. A photo post found is answered
with all its pictures, as a feed has it, and so are a hashtag's, a
location's and the liked posts. Each post found says, to the searcher
alone, whether they liked it, reposted it and saved it
(`is_liked_by_viewer`, `is_reposted_by_viewer`, `is_saved_by_viewer`), as a
feed's posts do, so that its Like and Repost show as they are
(`decoratePosts`, graph-grpc-service, as for every list of posts:
[Architecture](architecture.md#finishing-a-list-of-posts); since v1.13.1).

**Where it looks** (`scope` on `GET /search/`), Show in the web app's
search options:

| `scope` | Finds |
| --- | --- |
| `all` (the default) | Everything below |
| `posts` | Every kind of post: notes, articles, topics, photos and videos |
| `media` | Photos and videos alone, as other networks mean media (the user, 2026-10-20) |
| `actors` | Profiles: people, groups, events and channels, here and elsewhere |
| `feeds` | Custom feeds people have shared |

Until 2026-10-20 `media` was every kind of post; it is `posts` now.

**How many each scope finds** (`GET /search/counts`, with `term` and the
distance as `GET /search/` takes them): `{ all, actors, posts, media,
feeds }`, the totals `GET /search/` gives for each scope, counted in one
reading of the nodes (`Counts`, graph-grpc-service). The web app asks only
when a search found nothing, to offer the others. Until 2026-12-11 it had
tabs with a count beside each, asked apart: with the results, six
searches at once for one, and on banu.io some ran past their time and the
search failed.

**How long a search is given:** 10 seconds (`searchTimeout`), where other
reads of the graph are given 3 (`constants.DBTimeout`). The words may be
anywhere in a post, so a search reads every node: on a server with many,
it is slow before it fails.

**What may be searched for** (`search_query`, `anahita-libs/validators`):
letters, marks and numbers in any language ("Montréal", "Zürich", "東京"),
spaces, and what people type in a name, a handle or an address: `-` `_` `.`
`,` `+` `#` `@` `"` `'` `’` `:` `/` `?` `&` `=` `~` `!` `(` `)`. Up to 100
characters. It refused everything but unaccented Latin letters until
2026-10-19. A search among names (`name_search_query`, the lists of a
profile's followers) takes the same letters with `-` `_` `.` `+` `"` `'` `’`.
None of it is written into SQL: the words are bound parameters, `LIKE`'s
wildcards are taken out, and a regular expression made of them is quoted.

**Handles** are found through a full-text index (`ft_alias` on
`nodes.alias`, MySQL's `ngram` parser, two letters a piece), by any part
of them, as `LIKE '%…%'` found them: "isa" finds isabel, and
"social.example" everybody of that server. The index is made with no
stopwords (`innodb_ft_enable_stopword = OFF`, kept with it, and the
server's own setting, so that a rebuild of the table keeps it), or a piece
with one in it ("a", "i", "is") would be left out. A handle found by the
index is then checked with `LIKE`, so that a loose match never shows the
wrong profile. One letter, shorter than a
piece, is looked for with `LIKE` as before. Unlike `LIKE` it minds
accents: "ebe" does not find "ébène".

**Pictures and the people in them** are each a set found once for the
words (`node.id IN (…)`): asked of each node in turn, they took most of a
search's time. The nodes are read straight through, not by their index on
`deleted_at`, which is NULL for nearly all of them (`searchedNodes`).

## Where the code is

1. `graph-grpc-service/data/repositories/search.go`: what is found
   (`wordsMatch`, `aliasHas`), the two scores (`relevance`), the order,
   ranking the page's ids before reading their rows (`browseByRelevance`),
   and the scopes' counts (`Counts`).
2. `graph-grpc-service/ranking`: the weights, the file, reading it again, and
   each person's steps (`Adjusted`).
3. `graph-grpc-service/data/repositories/search_preferences.go` and
   `search-service/cmd/api/handlers/preferences.go`: each person's steps,
   kept and given.
4. `graph-grpc-service/data/repositories/search_ranking_integration_test.go`
   and `search_counts_integration_test.go`: the order, the counts and the
   handles checked against MySQL, with searches as people make them.

## What is not built

- **An index of words.** Search matches names and posts with `LIKE '%…%'`,
  which reads every row and knows nothing of words or languages. MySQL's
  `FULLTEXT` index with the `ngram` parser was tried on them and put off:
  it missed posts that `LIKE` finds (two-letter stopwords, text indexed
  before the index existed, Japanese). Handles have one since 2026-12-11,
  with no stopwords (above). A search engine beside the database is the
  likelier answer when reading every post is too slow.
- **Ranking by the citers' own standing,** as Google ranks the web, where
  a citation from what is itself much cited counts for more. Citations
  count today each as one (above); weighing them by who cites is for when
  there are enough to tune it against. See the web app's
  `docs/plans/done/search-improvements.md`.
