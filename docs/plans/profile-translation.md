# Translating profiles, and detecting a language

Asked for by the user on 2026-12-27, once posts were translated (row 62,
[Translating posts](done/translation.md)): a profile's About text in
another language translated as a post is. Roadmap row 255 of anahita-web,
after row 250. Not built.

## Status

| Item | What | Where it stands |
| --- | --- | --- |
| 1 | Choosing how a language is detected | ⬜ |
| 2 | translation-service: a profile's About text, its language known or detected | ⬜ |
| 3 | The web app: Translate and Show original under a profile's About text | ⬜ |

## Why detection

A profile from another server says no language. Mastodon and the servers
like it send a profile's `summary` without a `summaryMap`, and Bluesky's
profile record has no `langs`. On banu.io a person from `legal.social`
writes her About text in German, and the profile has `language` empty. Only
a person on this server has one, the language they post in (`language` on
their node, [On a person](../post-language.md#on-a-person)), and they may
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

## Open

1. **How to detect:** a Go library in translation-service, such as
   lingua-go, limited to the languages the providers translate, which keeps
   it small; or the model Firefox detects with, fetched as Bergamot's are,
   its licence checked first. Measured on short About texts and posts in
   the languages Bergamot has.
2. **Posts that say no language,** many from other servers: detected the
   same way, so that Translate is offered under them too, and kept on the
   post or detected each time.
3. **Messages** (row 254) take their language the same way where none is
   known.

## Phases

| Phase | What | Sessions |
| --- | --- | --- |
| 1 | Detection chosen and measured; translation-service takes a profile, and posts with no language | 1–2 |
| 2 | The web app: Translate under a profile's About text; the docs | 1 |

## Depends on

Row 62 (translating posts, done).
