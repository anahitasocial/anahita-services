# Translating posts (item 43)

Asked for by the user on 2026-10-12, once posts from the fediverse were being
read here: a **Translate** button under a post that is in another language,
as Mastodon has. Planned, not built: roadmap row 62 of anahita-web. It takes
the place of the "Translate item" sketched at the end of
[content-language.md](done/content-language.md).

Settled by the user on 2026-12-20: translation is done on the server, by a
`translation-service` of its own, with DeepL and LibreTranslate behind one
interface.

## What other servers do

| Server | Where it translates | How |
| --- | --- | --- |
| **Mastodon** | On the server | DeepL or LibreTranslate, whichever the administrator configured. `POST /api/v1/statuses/:id/translate`, for signed-in people; the post, its content warning, its poll's options and its pictures' descriptions in one call; kept by language and a hash of the text. Translate is offered for public and unlisted posts in another language than the reader's |
| **Pixelfed** | In the reader's browser, since `v0.16.0-beta1` (2026-12-09) | Bergamot, the engine of Firefox's translations, in WebAssembly, with Mozilla's models. The server keeps a copy of the models and serves them to its readers, or the browser fetches them from Mozilla. A model is downloaded once for each pair of languages, tens of megabytes, after the reader agrees |

The two services Mastodon uses:

| Service | What it is | How a server uses it |
| --- | --- | --- |
| **DeepL** | A company in Germany. The better translations of the two, for the languages it has (about thirty). Paid by the character, with a free tier | An API key |
| **LibreTranslate** | Open source, on models that are open too. Rougher translations, more languages, and nothing leaves the server when the server runs it | The address of a LibreTranslate, the server's own or somebody else's, and a key when it asks for one |

## Why on the server

Pixelfed's way needs no service and sends nothing anywhere, but it serves
only a browser. Anahita has more clients to come: `anahita-cli` (row 67)
and `anahita-mobile`. One API serves them all, and a translation is made
once for everybody who reads the post, not once in each reader's browser.
Translating in the browser stays possible later, as an extra for the web
app on top of this.

## Which service

1. **DeepL** is what the documentation leads with. It needs no more than a
   key: nothing more to run, and the better translations. It is the
   lighter choice for most servers.
2. **LibreTranslate** is the option for digital sovereignty: open source,
   run by the server's operator, and nothing sent to a company. It needs a
   machine with 2 to 4 GB of memory to spare for its models.
3. **Both,** one after the other: the second is used for a language the
   first does not have, or while the first is down or out of quota.

The recipes use DeepL by default (the user, 2026-12-20): each comes with
`TRANSLATION_PROVIDERS=deepl`, and its README asks for a DeepL key. With no
key, the button is not shown. No recipe runs a LibreTranslate. It is for an
operator who is technically confident: the docs say how to run one and how
to set the recipe to use it.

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
       Name() string                                   // "deepl", "libretranslate"
       Languages(ctx context.Context) ([]Pair, error)  // kept for a day
       Translate(ctx context.Context, texts []string, from, to string) ([]Result, error)
       Local() bool                                    // run by the server itself
   }
   ```

   Errors have kinds of their own: a pair it does not have, a quota used
   up, too many requests. On any of them the next provider is tried, and
   when there is none, the answer is a 503 with a plain message. Another
   provider later (Bergamot on the server, or the model of Anahita AI,
   row 117) is a file of its own, with nothing else changed.
5. **Kept:** a translation is stored by post, language and the post's
   `updated_at`, so a changed post is translated again and an unchanged one
   never twice.
6. **Only what the reader can already read.** A provider whose `Local()` is
   false, as DeepL is, gets only what is open to everybody: a post for
   followers is not sent to a company. A LibreTranslate the server runs
   itself is `Local()`, which the setting `LIBRETRANSLATE_LOCAL` says.
7. **Limits** for each reader, with the shared limiter.
8. **The web app:** "Translate" under a post or a reply whose language
   (kept since item 20, and sent by other servers with their posts) is not
   the reader's; "Show original" to go back. The CLI gets the same from
   the same request.

## Settings

| Setting | What it does | Default |
| --- | --- | --- |
| `TRANSLATION_PROVIDERS` | The providers to use, in the order they are tried: `deepl`, `libretranslate`, or both separated by a comma | empty: no translation |
| `DEEPL_API_KEY` | The DeepL key, from a secret. A free key and a paid one both work: the key says which | empty |
| `LIBRETRANSLATE_URL` | The address of the LibreTranslate | empty |
| `LIBRETRANSLATE_API_KEY` | Its key, when it asks for one | empty |
| `LIBRETRANSLATE_LOCAL` | `true` when the server runs it itself, so posts for followers may go to it | `false` |

## To decide when it is built

1. Whether a post from another server is sent to a translation service at
   all without the server's operator saying so, since it was written
   elsewhere.
2. Whether a server may offer both services and let each reader choose,
   beyond one being tried after the other.

## Depends on

Language on posts (item 20, done). Nothing else.
