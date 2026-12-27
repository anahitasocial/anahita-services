# Translating posts (item 43)

Asked for by the user on 2026-10-12, once posts from the fediverse were being
read here: a **Translate** button under a post that is in another language,
as Mastodon has. Roadmap row 62 of anahita-web: done 2026-12-27, every
phase. It takes
the place of the "Translate item" sketched at the end of
[content-language.md](content-language.md).

Settled by the user on 2026-12-20: translation is done on the server, by a
`translation-service` of its own, in Go, with **Bergamot**, run by the
server itself, and **DeepL** behind one interface. Bergamot took the place
of LibreTranslate the same day.

## What other servers do

| Server | Where it translates | How |
| --- | --- | --- |
| **Mastodon** | On the server | DeepL or LibreTranslate, whichever the administrator configured. `POST /api/v1/statuses/:id/translate`, for signed-in people; the post, its content warning, its poll's options and its pictures' descriptions in one call; kept by language and a hash of the text. Translate is offered for public and unlisted posts in another language than the reader's |
| **Pixelfed** | In the reader's browser, since `v0.16.0-beta1` (2026-12-09) | Bergamot in WebAssembly, with Mozilla's models. The server keeps a copy of the models and serves them to its readers, or the browser fetches them from Mozilla. A model is downloaded once for each pair of languages, tens of megabytes, after the reader agrees |

## Why on the server

Pixelfed's way needs no service and sends nothing anywhere, but it serves
only a browser. Anahita has more clients: `anahita-cli` (row 67), one Go
program that cannot easily carry Bergamot's C++ or its WebAssembly, and
`anahita-mobile`. One API serves them all, a translation is made once for
everybody who reads the post, and nobody downloads models on mobile data.

## The providers

| Provider | What it is | What the operator does |
| --- | --- | --- |
| **Bergamot** | The engine of Firefox's translations (Marian, MPL-2.0), with Mozilla's models: small, quantised, for ordinary processors. Runs in `translation-service`'s own image; nothing leaves the server, and it works offline once a pair's model is kept | Turns it on. Models are fetched the first time a pair is asked for |
| **DeepL** | A company in Germany. Better translations, and languages Mozilla does not have. Paid by the character, with a free tier | Gives a key |

1. **The recipes run Bergamot by default** (the user, 2026-12-20), with no
   key: every server translates from its first day. A DeepL key may be
   added, as the first to try or as the one after Bergamot.
2. **Both, one after the other:** the second is used for a pair the first
   does not have, or while the first is down or out of quota.
3. **LibreTranslate** was the self-hosted provider until 2026-12-20, and was
   left out for Bergamot: a container of its own with 2 to 4 GB of memory,
   for operators who are technically confident. The interface leaves room
   to add it again if somebody asks.

## How Bergamot runs

Bergamot is C++. Building it natively for each architecture Anahita is
released for, from a library whose browsermt repository has seen no change
since 2024-05, is more to keep than it is worth. Mozilla builds the engine
Firefox uses from its `translations` repository, as WebAssembly, and that
build is the one used here.

1. **A small Node helper** in `translation-service`'s image runs Mozilla's
   WebAssembly engine. Go starts it, sends it texts and a pair of
   languages, and reads back the translations. The rest of the service is
   Go, with `anahita-libs`, as every other service.
2. **Models** are read from Mozilla's list, fetched when first needed,
   checked against their hashes, unpacked and kept in storage, so that a
   second replica, or the service after a restart, does not fetch them
   again.
3. **Through English** for two languages with no model between them, as
   Firefox and Pixelfed do.
4. **A post's own words only:** mentions, hashtags and links are kept
   apart, not translated, and put back where they were.
5. **A few workers, and memory kept in hand:** a model nobody has used for
   a while is let go.

Pixelfed's model list (`TranslationModelService.php`) and its handling of
the engine and of a post's pieces (`bergamot.ts`, `segments.ts`) show the
way; Pixelfed and anahita-services are both AGPL-3.0, so what is taken is
taken with credit.

## Sketch

1. **A `translation-service`,** optional like the recommendation and
   ActivityPub services: where it is not running, or has no provider set,
   the web app shows no button and the API answers 404.
2. **One request:** `POST /translations` with the post and the language
   wanted. The answer is the text in that language, the language it was
   taken to be in, and the provider that made it, which the web app says
   under the translation as Mastodon does.
3. **What is translated with the post:** its body, an article's title and
   summary, and its pictures' descriptions, in one call to the provider.
4. **Providers behind one interface,** as the geocoders are
   (`anahita-libs/geocoding`):

   ```go
   type Provider interface {
       Name() string                                   // "bergamot", "deepl"
       Languages(ctx context.Context) ([]Pair, error)  // kept for a day
       Translate(ctx context.Context, texts []string, from, to string) ([]Result, error)
       Local() bool                                    // run by the server itself
   }
   ```

   Errors have kinds of their own: a pair it does not have, a quota used
   up, too many requests. On any of them the next provider is tried, and
   when there is none, the answer is a 503 with a plain message. Another
   provider later (LibreTranslate, or the model of Anahita AI, row 117) is
   a file of its own, with nothing else changed.
5. **Kept:** a translation is stored by post, language and the post's
   `updated_at`, so a changed post is translated again and an unchanged one
   never twice.
6. **Only what the reader can already read.** Bergamot is `Local()`: a post
   for followers may be translated by it, since nothing leaves the server.
   DeepL is not, and gets only what is open to everybody.
7. **Limits** for each reader, with the shared limiter.
8. **The web app:** "Translate" under a post or a reply whose language
   (kept since item 20, and sent by other servers with their posts) is not
   the reader's; "Show original" to go back. The CLI gets the same from
   the same request.

## Settings

| Setting | What it does | Default |
| --- | --- | --- |
| `TRANSLATION_PROVIDERS` | The providers to use, in the order they are tried: `bergamot`, `deepl`, or both separated by a comma | `bergamot` in the recipes; empty, no translation, otherwise |
| `DEEPL_API_KEY` | The DeepL key, from a secret. A free key and a paid one both work: the key says which | empty |
| `BERGAMOT_MODELS_URL` | Where Mozilla's list of models is read | Mozilla's |
| `BERGAMOT_WORKERS` | How many translations run at once, each an engine of its own, about 600 MB | 1 |

## Measured, 2026-12-26

Phase 1, before the rest is built. Mozilla's engine (`bergamot-translator`
v0.6.0, from Remote Settings' `translations-wasm-v2`) and models
(`translations-models-v2`, the `base-memory` kind), run by Node 22 in a
Linux container held to 2 processors and 1 GB, as banu.io's machine has 2
(arm64, 8 GB). The texts were written for it: a post of 252 characters and
an article of 431 words, in French.

| What | Measured |
| --- | --- |
| The catalogue | 115 pairs: 57 languages from English, 58 into it; two others go through English |
| A pair | About 25 MB to fetch, 37 MB unpacked (model 32 MB, lexicon, vocabulary) |
| Memory, the engine alone | 62 MB |
| Memory, pairs loaded and not yet used | 125 MB for one, 240 MB for three, 327 MB for six |
| Memory, pairs used | 287 MB after a post with one pair; 364 MB after an article; 489 MB with two pairs used, 583 MB with three; 599 MB after 20 more articles. It levels off, and never comes back down: WebAssembly's memory only grows |
| A post | 0.12 s; through English (French to German) 0.21 s |
| An article of 431 words | 1.6 s |
| Loading a pair | 0.1 s |
| Quality | Good: "The neighborhood library opens its doors on Saturday for a day dedicated to old cards" (*cartes*, here maps), and good German through English |

The processors were a Mac's; banu.io's Graviton cores are slower, perhaps by
half, so a post there is near a quarter of a second and a long article a few
seconds. One engine translates one text at a time, on one processor.

What follows from it:

1. **`BERGAMOT_WORKERS` is 1** unless said: each worker is an engine of its
   own and as much memory again. A queue is enough, since a post is
   translated once for everybody.
2. **Memory is let go by restarting the helper,** not by dropping a model:
   the helper starts again after a while unused, or past a size, and the
   models it keeps on disk load again in a tenth of a second.
3. **About 700 MB** for the service at most, with a few pairs in use. banu.io
   has room for it. A recipe for the smallest machines (café, forum) may
   leave it off; to settle with the recipes, in phase 4.
4. **The licence:** the engine and the models are both MPL-2.0, checked in
   their records and in the models' repository
   (`mozilla/firefox-translations-models`, archived in 2025: the models are
   now delivered through Remote Settings). MPL-2.0 is file by file, and
   goes with AGPL-3.0: the image carries the engine's JavaScript with its
   licence; the models are fetched by each server, not shipped.

## Settled when it was built

By the user, 2026-12-26:

1. **A post from another server goes to DeepL** as one from here does:
   when it is open to everybody, with no setting. It is public already,
   and Mastodon does the same.
2. **The operator's order decides,** not the reader:
   `TRANSLATION_PROVIDERS` sets which provider is tried first, and the
   translation says which one made it.

## Built, phase 2

What was settled while it was built, 2026-12-26:

1. **A post's own words only came with phase 2,** not 3: DeepL needs it as
   much as Bergamot. `translation-service/pieces` gives every provider the
   same marked-up texts.
2. **Kept in Valkey for 30 days,** as link previews are, not in a table:
   a translation can be made again, and Mastodon keeps its translations
   in its cache too.
3. **Open to everybody** is what somebody not signed in may read, asked of
   the graph (`FilterVisible`) as the reader's own reading is; on a
   members-only server, nothing.
4. **What is offered** is `from` and `to`, not pairs: DeepL translates any
   of its languages into any other, and Bergamot will through English.
5. **In the Kubernetes base from phase 2,** not phase 4: the gateway names
   it, and nginx does not start with a name it cannot find. With no
   provider it answers 404, so a server that sets nothing loses nothing.

## Built, phase 3

What was settled while it was built, 2026-12-26:

1. **Mozilla's own glue,** `bergamot-translator.js` from Firefox's
   source, the same file Pixelfed carries, unchanged, with its MPL-2.0
   licence in the image and in `NOTICE`. The engine is fetched like the
   models, from `translations-wasm-v2`, major version 4.
2. **Placeholders filled for Bergamot alone,** `<x i="0">0</x>`: in HTML,
   Bergamot moved the spaces around an empty one ("you  <x></x>for"), and
   DeepL put a filled one in quotation marks. Package pieces makes them
   empty, and the Bergamot provider fills them. Through English, Bergamot
   may put a link's end a word early (`[das](…) Programm`): it lines words
   up between the languages, and does not always find the right one.
3. **Models on the service's own disk,** a volume with Docker Compose and
   an `emptyDir` on Kubernetes, not the server's storage: a pair is 25 MB
   from Mozilla's CDN, and a new pod fetches what it needs again. Sharing
   them through storage is left for when somebody runs more than one
   replica.
4. **No setting for the helper's memory:** it starts again after 15
   minutes unused or past 1,000 MB, constants in `providers/bergamot.go`.
5. **Measured on the development stack** (Docker on a Mac): a post into
   English in 2.0 s the first time, the engine and the pair fetched with
   it; into German through English in 1.6 s; 531 MB held with two pairs.

## Built, phase 4

What was settled while it was built, 2026-12-27:

1. **The answer's fields are the post's,** `title` and `content`, so that a
   client puts a translation where the post's words were. The kept
   translations' key has a version, raised with the change, so none in the
   older shape is read.
2. **Translate is offered** under a feed's card, a card in a list, a post's
   page, the light box and a reply, to whoever is signed in, when the
   post's language and the reader's differ and both are offered here. An
   article or a topic is translated on its own page, not on its card; a
   video from elsewhere is not translated. "by DeepL" is said when DeepL
   made it. Translated descriptions of pictures are in the answer, and not
   shown yet.
3. **The recipes take it with the first release that has it,** as they
   took `curation-service`: they run released images, and this one is in
   none yet. Every recipe runs Bergamot, café and forum included: their
   machines have 4 GB, and they run no video.
4. **The k3d overlay runs Bergamot,** as Docker Compose does.
5. **Tried on k3d,** 2026-12-27: a French post into English by Bergamot in
   4.7 s the first time, the engine and the pair fetched with it, into
   German through English in 2.2 s, and 6 ms once kept; 75 MB of models on
   the pod's disk.

## Phases

| Phase | What | Days |
| --- | --- | --- |
| 1 | Measuring Bergamot, and its models' licence | ½ |
| 2 | `translation-service`: the request, translations kept, limits, DeepL | 2–3 |
| 3 | Bergamot: the Node helper, models, through English, a post's pieces | 2–3 |
| 4 | The web app: Translate and Show original; the recipes | 1 |

## Depends on

Language on posts (item 20, done). Nothing else.

## Status

| Item | What | Where it stands |
| --- | --- | --- |
| 1 | Measuring Bergamot, and its models' licence | ✅ 2026-12-26: [Measured](#measured-2026-12-26) |
| 2 | `translation-service`: the request, translations kept, limits, DeepL | ✅ 2026-12-26: [Translating posts](../../translation.md) |
| 3 | Bergamot: the Node helper, models, through English, a post's pieces | ✅ 2026-12-26: [How Bergamot runs](../../translation.md#how-bergamot-runs) |
| 4 | The web app: Translate and Show original; the recipes | ✅ 2026-12-27: [Built, phase 4](#built-phase-4); the recipes take it with the first release that has it |
