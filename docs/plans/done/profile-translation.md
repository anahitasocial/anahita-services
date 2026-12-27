# Translating profiles, and detecting a language

Asked for by the user on 2026-12-27, once posts were translated (row 62,
[Translating posts](translation.md)): a profile's About text in
another language translated as a post is. Roadmap row 255 of anahita-web,
after row 250. Built on 2026-12-27, out of order at the user's asking, with
lingua-go, the user's choice. How it works now is in
[Translating posts and profiles](../../translation.md).

## Status

| Item | What | Where it stands |
| --- | --- | --- |
| 1 | Choosing how a language is detected | ✅ lingua-go, measured |
| 2 | translation-service: a profile's About text, its language known or detected | ✅ |
| 3 | The web app: Translate and Show original under a profile's About text | ✅ the About card and profile cards |
| 4 | Posts that say no language, detected the same way | ✅ |
| 5 | Messages (row 254) | ➡️ row 254 takes the detector as it is |

## Why detection

A profile from another server says no language. Mastodon and the servers
like it send a profile's `summary` without a `summaryMap`, and Bluesky's
profile record has no `langs`. On banu.io a person from another server
writes her About text in German, and the profile has `language` empty. Only
a person on this server has one, the language they post in (`language` on
their node, [On a person](../../post-language.md#on-a-person)), and they may
write their About text in another.

So a profile is translated only once its language is detected. Bergamot
translates; it does not detect.

## What is settled

1. **The same service and the same rules** as posts: translation-service,
   the operator's order, DeepL given only what anybody may read, which a
   profile on a server open to visitors is; kept 30 days in Valkey, by the
   profile and when it last changed.
2. **Every kind of profile** with About text: people, groups, events and
   channels, from here and from other servers.
3. **Detected, then trusted only when sure.** Short text is where detection
   errs most. With no sure answer, no Translate; with a person's own
   language and a sure detection that differ, the detection.
4. **The same line in the web app,** `TranslateLine`, under the About card's
   text.

## What was built

1. **lingua-go** (Apache-2.0) in translation-service (`detect`), among the
   languages the providers translate from, in its low accuracy mode.
2. **Measured** on 400 About texts from the development stack, nearly all
   in English, and 34 short ones written in 25 other languages:

   | Setting | Memory | English told wrong | Others told, and right |
   | --- | --- | --- | --- |
   | Low accuracy, every language, from 0.75 | 50 MB | 17 | 29, 28 right |
   | Low accuracy, without Latin and Esperanto, from 0.95 | 50 MB | 4 | 26, 26 right |
   | The same, and 3 words in the Latin alphabet | 50 MB | 3 | 26, 26 right |
   | High accuracy, without Latin and Esperanto, from 0.95 | 905 MB | 1 | 15, 15 right |

   The last row's memory ruled it out. Most errors at first were short
   English in academic titles taken for Latin.
3. **Kept apart from the node,** in Valkey for 30 days by the node and when
   it last changed: what a post says is never changed, and nothing is
   hidden by a guess ([The language of a post](../../post-language.md)).
4. **`GET /translations/detections?ids=`,** at most 50, so that a page of
   cards is one request; the web app gathers the cards drawn at once
   (`src/components/detectedLanguages.js`).
5. **`POST /translations/profiles`,** as `POST /translations` is for a
   post, its answer's `content` as a post's.
6. **Posts that say no language** are detected each time they are asked
   about, and the answer kept, not written on the post.

## Phases

| Phase | What | Sessions |
| --- | --- | --- |
| 1 | Detection chosen and measured; translation-service takes a profile, and posts with no language | ✅ 1 |
| 2 | The web app: Translate under a profile's About text; the docs | ✅ with phase 1 |

## Depends on

Row 62 (translating posts, done).
