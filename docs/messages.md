# Messages

[Documentation](README.md) › Messages

Stays on this server: messages are between people here, for now. With the
fediverse and Bluesky they come later (roadmap row 123, phases 2 and 3).

Direct messages between two people, or a few, in conversations of their own.
Who may write to somebody is their own choice; anybody else's message waits
as a request. Every message is kept encrypted, under a key of its
conversation's own. This page covers who may message whom, conversations
and requests, what a message holds, how it is kept, reading and leaving,
blocks, a server without messages, the settings, and where the code is.

The routes are in the API reference:
[message-service](api/index.html#message-service). The plan is
[Direct messages](plans/direct-messages.md) (roadmap row 123).

## Contents

1. [Who may message whom](#who-may-message-whom)
2. [Conversations and requests](#conversations-and-requests)
3. [What a message holds](#what-a-message-holds)
4. [Kept encrypted](#kept-encrypted)
5. [Reading, leaving and deleting](#reading-leaving-and-deleting)
6. [Blocks](#blocks)
7. [Reports](#reports)
8. [Downloads and purging](#downloads-and-purging)
9. [A server without messages](#a-server-without-messages)
10. [Limits and settings](#limits-and-settings)
11. [Where the code is](#where-the-code-is)

## Who may message whom

Each person chooses who may write to them, in Settings › Privacy
(`PUT /messages/settings`):

| Choice | `allow` | Who may write to them |
| --- | --- | --- |
| 1. People I follow | `following` | The default |
| 2. People I follow and my followers | `following_followers` | Their followers too, once they choose it |
| 3. Anyone | `anyone` | Anybody here |
| 4. Nobody | `nobody` | Nobody: no requests either |

Following somebody never lets one write to them: nobody can follow a person
and then message them. A message from anybody else the choice leaves out
waits as a request. A choice changed later leaves the conversations there
are as they are.

## Conversations and requests

A conversation is between the person who begins it and one to nine others
here: ten people at most, a conversation, not a community, which a group
is. Nobody is added after it begins.

1. **Beginning one** (`POST /messages/conversations`) names the people and
   says the first message. Each of them is in it, or asked, by their own
   choice. If any of them takes no messages from the writer, or either
   blocks the other, the whole is refused (403 `cannot_message`), without
   saying which or why.
2. **The same people again** write in the conversation there is with
   exactly them, unless the writer left it: then a new one begins.
3. **A request** is listed apart (`state=request`). Its messages can be
   read; whoever wrote is not told they were. Accepting puts the person in
   the conversation; answering it does too. Declining takes it from their
   list, and nothing more of it reaches them; whoever wrote is not told.
4. **Somebody who left a conversation of two** is asked again, or is in it,
   by their choice, when the other writes again. One who declined is not.

## What a message holds

Words, up to 1,000 characters, a post shared, or both: text and links only,
and kept that way. No pictures, videos or sounds; a link is a link, with no
preview, which would have the server visit what a private message holds.

A **shared post** is named by its id. The writer must be able to see it; it
is kept as its id and its kind, and each reader reads it through the post's
own route, as they may: somebody who may not see it does not, and a deleted
post is gone from the message too. Nothing of the post is copied.

## Kept encrypted

Every message is sealed before it is stored, so that a backup or a copy of
the database cannot be read:

1. **A key for each conversation,** made when it begins, seals its
   messages with AES-256-GCM. The key is kept in the conversation's row,
   sealed under the server's key, `CRYPT_LOCAL_KEY` or KMS
   ([Configuration](configuration.md#oauth-signing-and-encryption)), with
   the version of the server's key that sealed it (`key_version`: `local:`
   and 16 digits of a hash of the key, or `kms:` and the key's id).
2. **Each message is bound** to its conversation and its author as it is
   sealed: nobody's words can be moved under another's name.
3. **Once nobody is in a conversation,** it is deleted with its key and its
   messages. A backup taken before then holds its messages, but not the
   key to them unless it holds the server's key too: keep `CRYPT_LOCAL_KEY`
   out of the database's backups.
4. **What a message says is never searched,** and never in the logs. Each
   message's `seal` says what sealed it, `conversation` for all of them;
   one encrypted end to end would be another, beside it
   ([the plan, Part 5](plans/direct-messages.md#part-5-encryption)).

The server can read the messages while it runs: this keeps them from a
stolen disk or backup, not from the server's administrators.

## Reading, leaving and deleting

1. **What is unread** is the viewer's alone (`POST
   /messages/conversations/{id}/read`); nobody is told that a message was
   read. `GET /messages/unread` counts the conversations with something
   unread and the requests waiting. That count is how somebody is told
   of a new message: it makes no notification, and is never emailed.
2. **Leaving** takes somebody out of a conversation; the others no longer
   see them in it. Nobody is told.
3. **Deleting a message** deletes one's own, for everybody.

## Blocks

A block either way, or of the server the other is on, stops a conversation
from beginning. In a conversation of two it stops anybody writing in it. In
one of more, what the person blocked writes is left out of what the one who
blocked reads.

## Reports

Somebody in a conversation, a request included, reports another person's
messages by picking them, at most 10, all that person's: `POST
/abuse-reports` with the person's id and `"messages": { "conversation_id",
"ids" }` ([Abuse reports](abuse-reports.md#reporting-something)).

1. **What goes in the report:** the messages picked, the five before the
   first of them, and those between the first and the last, up to 20, as
   the reporter reads them. abuse-report-service asks message-service for
   them on port 8443, never routed by the gateway
   (`servicecalls.MessagesPath`).
2. **Kept as a copy,** sealed under the server's key, in the report
   (`abuse_reports.messages`): what was reported stays when the messages
   are deleted.
3. **Only the administrators read it,** in the case, with who wrote each
   message and which were picked. That is all anybody sees of a
   conversation: nobody browses conversations.
4. **The person reported is not told,** as with any report.

## Downloads and purging

1. **In a download** ([Download your data](data-export.md)): each
   conversation somebody took part in, a request never answered left out,
   with their own messages always. Somebody else's go in only where that
   person allows it, with `in_downloads` in their settings: **off by
   default**, set once, for every conversation. Nobody is asked when they
   join one. Where messages are left out, the download keeps their place
   and says whose they were: "Not included: 2 messages from Dax, who
   chose not to". The import-export worker asks message-service for them
   on port 8443 (`servicecalls.ConversationsPath`,
   `ConversationMessagesPath`); they are opened there, and are not
   encrypted in the archive, which is the person's own copy.
2. **Purging an account** ([Account lifecycle](account-lifecycle.md))
   deletes every message it wrote, for everybody, takes it out of every
   conversation, and deletes its settings. A conversation with nobody left
   in it goes, with its key. message-service hears the purge
   (`node.actor.person-service.person.purged.v1`). A copy of its messages
   in a report stays, as a case outlives what it was about.
3. **No archive, and no deletion by age.** Leaving a conversation takes it
   out of one's list. Messages are not deleted for being old.

## A server without messages

message-service is optional. A server without it scales it to none and says
so in `instance.json` ([What a server offers](instance-features.md)):

```json
{ "service": "message-service", "enabled": false }
```

NodeInfo then says `"messages": false` in `metadata.offers`, and the web app
shows nothing of messages. It shows them only where that says `true`, so
that it shows none on a server older than them.

## Limits and settings

| What | How much |
| --- | --- |
| People in a conversation begun here | 10, the writer among them |
| A message | 1,000 characters |
| Conversations begun | 20 an hour, for each person |
| Messages written | 30 a minute, for each person |

Each person's settings, `GET` and `PUT /messages/settings`: `allow`, who
may message them ([Who may message whom](#who-may-message-whom)), and
`in_downloads`, whether their messages go in other people's downloads,
false unless they say so.

message-service reads `DSN`, Valkey's settings (for the counts), the
graph's and the file service's addresses, and the server's key:
`CRYPT_BACKEND`, `CRYPT_LOCAL_KEY`, `AWS_KMS_KEY_ID` and `CRYPT_KMS_REGION`,
the same as auth-service's. It refuses to start without the key.

Every route needs a token with `messages:read` or `messages:write`
([OAuth](oauth.md#scopes)): no app given anything else reads or sends
messages.

## Where the code is

| What | Where |
| --- | --- |
| The routes | `message-service/cmd/api/routes.go` |
| Who may message whom | `message-service/cmd/api/handlers/consent.go` |
| Conversations, requests, messages | `message-service/cmd/api/handlers/` |
| Sealing and the keys kept open | `message-service/seal/seal.go`; `anahita-libs/crypt/keys.go` |
| The tables | `migration-job/migrations/20261225000001_messages.sql` |
| The scopes | `anahita-libs/constants/oauth_scopes.go`; `migration-job/migrations/20261225000002_messages_scopes.sql` |
| Downloads | `message-service/cmd/api/handlers/internal.go` (`conversationMessages`); `import-export-service/archive/messages.go`, `import-export-service/worker/messages.go` |
| Purging | `message-service/cmd/api/handlers/events.go`; `message-service/data/repositories/conversations.go` (`Purge`) |
| Reports | `message-service/cmd/api/handlers/internal.go`; `abuse-report-service/cmd/api/handlers/reports.go` (`reportedMessages`) |
| Whether a server has messages | `graph-grpc-service/data/actor_features/instance.go` (`ServicesOff`), `auth-service/cmd/api/handlers/node_info.go` |
