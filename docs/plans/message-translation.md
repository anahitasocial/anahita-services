# Translating messages

Asked for by the user on 2026-12-27, once posts were translated (row 62,
[Translating posts](done/translation.md)): people who write in different
languages talk to each other in a chat, each reading the other in their
own. Roadmap row 254 of anahita-web. Not built.

## Status

| Item | What | Where it stands |
| --- | --- | --- |
| 1 | Each message says its language | ⬜ |
| 2 | message-service asks translation-service, Bergamot alone | ⬜ |
| 3 | The web app: Translate and Show original under a message | ⬜ |

## What is settled

1. **Bergamot alone, never DeepL.** A message is private, and DeepL is given
   only what anybody may read. A server with DeepL alone does not translate
   messages, and the web app offers no Translate in a chat there.
2. **message-service asks, not the web app's post route.** Messages are
   kept sealed under each chat's key ([Kept encrypted](../messages.md#kept-encrypted)),
   and only message-service may open them. It checks that the reader is in
   the chat and may read the message, opens it, and sends its words to
   translation-service over gRPC, with the languages. translation-service
   reads nothing itself, and is told the text is private, so that only a
   provider that runs here is tried.
3. **Not kept in Valkey.** A post's translation is kept there in the clear
   for 30 days; a message's would be the message in the clear. It is made
   when asked for: Bergamot takes about a quarter of a second for a message
   once its pair is loaded.
4. **A shared post** in a message is translated as a post is, through its
   own route, as the reader may read it.
5. **The same line in the web app,** `TranslateLine`, under a message in
   another language than the reader's.

## Open

1. **Each message's language.** A message carries none today. Proposed:
   the writer's posting language when written here, with a way to change
   it in the message box as the composer has; from the fediverse, the
   language its `contentMap` names; from Bluesky, its `langs`. With none
   known, no Translate. Detecting the language is left out: Bergamot does
   not, and it would be a model of its own.
2. **Kept sealed, or not kept at all.** Not kept is the simplest. If the
   same message is translated often, in a large chat, a translation may be
   kept sealed under the chat's key beside the message, and gone with it.
3. **A route of message-service's own,** proposed
   `POST /messages/chats/{id}/messages/{message_id}/translation`, limited
   with posts' translations, 20 a minute for each person.

## Later

Once messages are encrypted end to end (after the mobile app, row 138), the
server cannot read them, and translating moves to the device: Bergamot in
WebAssembly, as Pixelfed runs it in the browser, with Mozilla's models
fetched once for each pair.

## Phases

| Phase | What | Sessions |
| --- | --- | --- |
| 1 | message-service: each message's language, the route, a gRPC call to translation-service for local providers only | 1 |
| 2 | The web app: Translate and Show original under a message; the docs | 1 |

## Depends on

Row 62 (translating posts, done) and row 123 (messages, done).
