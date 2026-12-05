# Refusing servers from a file

anahita-web roadmap row 108. Asked for by the user on 2026-10-27; built
2026-12-05, as [Servers that are refused](../../federation.md#servers-that-are-refused)
describes it.

## Why

A super administrator refuses a fediverse server one at a time today, in
Server settings under Federated (`POST /activitypub/blocks`;
[Servers that are refused](../../federation.md#servers-that-are-refused)). A new
server starts with nobody refused, while the fediverse has servers known for
spam and abuse, and communities keep shared lists of them, in hundreds or
thousands. Typing those in one by one is not a thing anybody will do.

## What is read

A CSV file, in either of two shapes:

| Shape | Looks like | From |
| --- | --- | --- |
| Mastodon's | `#domain,#severity,#reject_media,#reject_reports,#public_comment,#obfuscate`, one server a line | Mastodon's own export, and the shared lists made for it |
| One name a line | `spam.example` | Anything else; a first line `domain` is taken as a heading |

1. **Mastodon's severity:** `suspend` is a refusal, which is all Anahita has.
   `silence` (hidden, not refused) and `noop` have no match here: they are
   left out and counted, never taken as refusals without being asked.
2. **The reason** is `#public_comment` where it is given, and otherwise "From
   `<file name>`, `<date>`", so that the super administrators who come after
   can tell an imported refusal from one typed in.
3. **Names** are taken as `POST /activitypub/blocks` takes them, a name, an
   address or a handle; one that is not a name is left out and counted. A name
   obfuscated with `*` (`#obfuscate`) cannot be refused and is left out.
4. **Already refused:** left as it was, its reason kept.
5. **At most** 10,000 lines and 1 MB a file.

## How

1. **`POST /activitypub/blocks/import`**, the file in a form (`file`),
   super administrators only, as the single refusal is, which asks for no
   step-up either.
2. **Looked at before it is done.** Without `apply=true` it changes nothing
   and answers what it would do: how many are new, already refused, left out
   for their severity, and not names, with a few of each.
   With it, it refuses the new ones in one transaction and answers the same
   counts.
3. **`GET /activitypub/blocks/export`**: the list as Mastodon's CSV, every
   refusal `suspend` with its reason as `#public_comment`, so that a list made
   here can be shared or moved.
4. **Nothing is sent** to the servers refused, as now; a refusal takes hold in
   every copy of the service within half a minute.

## In the web app

In Server settings, under Federated, beside the dialog to refuse one server:

- **Import:** choose a file; a dialog says what it would do ("312 servers
  to refuse", "40 are refused already", "18 are left out", "2 are not
  servers' names"), with a few of the new ones, then Cancel or **Refuse 312**.
- **Download:** the list as a CSV.

Both in the ⋮ of the card's header, since the card keeps one main action,
Refuse a server.

## Tests

1. Both shapes read; a heading taken as one; blank lines and `#` comments
   skipped.
2. `suspend` refused; `silence` and `noop` left out and counted; an obfuscated
   name left out.
3. Looking changes nothing; applying refuses the new ones and leaves the
   existing ones' reasons.
4. Too many lines, or too large, refused whole with a plain answer.
5. The export read back by the import changes nothing.
6. Not a super administrator, an administrator included: `403`.

## Documentation

- `docs/federation.md`, "Servers that are refused": the import, the two
  shapes, what is left out and why, and the export.
- The API reference, from the code.
- anahita-web's `docs/architecture.md`: the two buttons in Server settings.

## Status

| Item | |
| --- | --- |
| Plan, written 2026-10-27 | ✅ |
| Reading both shapes, the import and the export (anahita-libs/federation, activitypub-service) | ✅ |
| Import and Download in Server settings (anahita-web) | ✅ |
| Docs | ✅ |
