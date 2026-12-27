# Translating messages

Asked for by the user on 2026-12-27, once posts were translated (row 62,
[Translating posts](translation.md)): people who write in different
languages talk to each other in a chat, each reading the other in their
own. Roadmap row 254 of anahita-web. Built on 2026-12-27, after row 255
gave the server a way to detect a language. How it works is in
[Translation](../../translation.md#messages).

## Status

| Item | What | Where it stands |
| --- | --- | --- |
| 1 | Each message says its language | ✅ detected, as row 255 detects a profile's, not kept |
| 2 | message-service asks translation-service, Bergamot alone | ✅ over servicecalls, not gRPC |
| 3 | The web app: Translate and Show original under a message | ✅ |

## What is settled

1. **Bergamot alone, never DeepL.** A message is private, and DeepL is given
   only what anybody may read. A server with DeepL alone does not translate
   messages, and the web app offers no Translate in a chat there.
2. **message-service asks, not the web app's post route.** Messages are
   kept sealed under each chat's key ([Kept encrypted](../../messages.md#kept-encrypted)),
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

## What was decided

1. **Each message's language is detected,** with the detector row 255
   built (lingua-go, among the languages a provider here translates from,
   only when sure), not said by its writer nor taken from `contentMap` or
   `langs`: nothing new to keep, to federate or to ask in the message box.
   message-service asks once for each of the others' messages, and keeps
   the answer in its memory alone; translation-service keeps nothing of a
   message. A short message has none, and no Translate.
2. **Not kept at all,** a translation made each time it is asked for.
3. **A route of message-service's own,**
   `POST /messages/chats/{id}/messages/{message_id}/translation`, 20 a
   minute for each person, counted apart from posts'.
4. **Over servicecalls, not gRPC:** translation-service answers on port
   8443, as the other services answer one another, with a certificate of
   its own (`anahita-grpc-translation`).
5. **A reply's words alone** are translated: the quote is the other
   message, named by its id.

## Later: chats the server cannot read

Asked by the user on 2026-12-27: does this still work once messages are
encrypted end to end, or the server knows nothing of them? No. The server
translates a message because it can open it; one it cannot read it can
neither tell the language of nor translate. Those chats are translated on
the reader's own device, and the server never offers to:

1. **On the device, with Bergamot** (the user, 2026-12-27): the message is
   opened there anyway, and the words never leave it. The same engine and
   models as translation-service, so a message reads the same translated
   in an encrypted chat as in any other. In the mobile app (row 138), as
   WebAssembly in its web view or as a native plugin of Mozilla's C++
   engine, chosen by measuring on a real phone: the engine held about
   600 MB on the server with a few pairs loaded. In the CLI (row 67), the
   same WebAssembly run by wazero inside the Go program (the user,
   2026-12-27).
2. **Its language told there too,** on the device: the system's own
   (Apple's NaturalLanguage, ML Kit's language identification), or a
   detector shipped with the app. The server sends no `language` for such
   a message, for it would have to read it.
3. **The models' fetching tells which languages somebody reads:** the
   common ones come with the app, or are fetched from this server with no
   account named.
4. **No translating without opening:** translating encrypted words as they
   are is not practical today.

The line stays: chats the server keeps sealed (every chat in the web app,
whose browsers hold no keys, and chats with other servers, whose servers
read them) are translated by translation-service; chats encrypted end to
end (after the mobile app, row 138) on the device or in the CLI.

## Phases

| Phase | What | Sessions |
| --- | --- | --- |
| 1 | message-service: each message's language, the route, a call to translation-service for local providers only | ✅ 1 |
| 2 | The web app: Translate and Show original under a message; the docs | ✅ with phase 1 |

## Depends on

Row 62 (translating posts, done) and row 123 (messages, done).
