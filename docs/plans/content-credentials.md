# Content Credentials (roadmap row 131)

Asked for on 2026-11-07, after asking how to tell AI images and
videos apart: "let's definitely implement C2PA checking". Planned the same
day, and checked again on 2026-12-06. Not built. **After groups, events and
collections** (rows 73, 200, 66), decided 2026-12-06, while we are the
only ones posting on banu.io. Moved up on 2026-12-27, next after row 132.
Part 2, signing the files posted here so that a copy says where it came
from and who made it, joined the row the same day: gathered, not yet
settled.

## Status

| # | What | Status |
| --- | --- | --- |
| 1 | The service, with the library, the wrapper and the trust list | ⬜ |
| 2 | Photos and videos asking it on upload | ⬜ |
| 3 | The mark and what it proves, in the web app | ⬜ |
| 4 | The docs and the changelogs | ⬜ |
| 5 | Part 2, signing the files posted here: its questions settled | ⬜ |

1. Checked again on 2026-12-06, and nothing in the plan changed: the
   library is still published for glibc on both platforms
   (`c2pa-v0.92.5-x86_64-unknown-linux-gnu.zip` and
   `aarch64-unknown-linux-gnu.zip`, 2026-12-03), not for musl; `c2patool`
   still for x86_64 Linux alone (v0.27.23); there is still no Go library
   of the C2PA project's own (`duggaraju/c2pa-go` as before;
   `richardwooding/c2pa` v0.2.0 does not check signatures; Encypher's
   `encypher-c2pa` checks them, built from a snapshot of the Rust library,
   and is not the project's own); Mastodon and Bluesky still remove the
   credentials of what is uploaded to them (Mastodon issue 35100, Bluesky
   social-app issue 7415, both open).
2. Before it is built: the library's newest version then, and its checksums.

## Contents

1. [Status](#status)
2. [Why](#why)
3. [What C2PA is](#what-c2pa-is)
4. [What is settled](#what-is-settled)
5. [Where the check runs](#where-the-check-runs)
6. [What is kept](#what-is-kept)
7. [What people see](#what-people-see)
8. [Part 2: signing the files posted here](#part-2-signing-the-files-posted-here)
9. [Out of scope](#out-of-scope)
10. [Phases](#phases)
11. [Documentation](#documentation)

## Why

A picture's camera details prove nothing: they are written in seconds, and
missing from most real photos. A **signed** record of where a picture came
from does: a camera that signs what it takes (recent Leica, Sony and Nikon
models, Google's Pixel phones), or a tool that signs what
it makes (OpenAI, Adobe Firefly, Google, Microsoft). Anahita can check that
signature on upload and say, quietly, what it proves.

What a file says it was made with AI, unsigned, is believed already, by row
122 ([content-warnings.md](done/content-warnings.md#made-with-ai)). This row is the
signed part.

## What C2PA is

The Coalition for Content Provenance and Authenticity's standard, called
Content Credentials where people see it. A file carries a manifest: what made
it, what was done to it, signed with a certificate. A manifest is believed
when its signature checks out, the file has not changed since it was signed,
and the signer's certificate is on a trust list (C2PA's own, of camera makers
and tool makers).

## What is settled

1. **Reading only.** Anahita checks what comes in; it does not sign what it
   makes. Its sizes of a photo are new files, so the original's signature does
   not hold for them, and Anahita says what it found instead
   ([Out of scope](#out-of-scope) for signing).
2. **Only where it proves something.** A picture with no manifest, or one
   that does not check out, looks like every other picture. A missing
   credential proves nothing, so it is never said.
3. **No Rust of our own.** The C2PA project's own library, built by them
   for each platform, through its C interface.

## Where the check runs

**The library.** The C2PA project publishes its library built for Linux on
both of our platforms (`c2pa-v<version>-x86_64-unknown-linux-gnu.zip` and
`aarch64-unknown-linux-gnu.zip`, from the `c2pa-rs` releases), with its C
header. Its command-line tool, `c2patool`, is published for x86_64 Linux only,
so it would not run on arm64 servers without building it from source, and
there is no image of it to use.

**A service of its own, `credentials-service`.** The library is built for
glibc; the photo and video services run on Alpine (musl) and are pure Go. So
the check is one small internal gRPC service on a glibc base
(`debian:stable-slim`), with cgo and the library, and nothing else:

1. **Asked with a file:** the photo service sends the uploaded original's
   bytes, before it makes its sizes; the video service sends the original's
   address in storage, before it is transcoded, and the service reads it from
   there. It answers with what the manifest proves, or nothing.
2. **Our own thin wrapper** over the library's C interface, reading only:
   about a hundred lines of Go, ours to keep. Of the Go bindings others have
   written, `duggaraju/c2pa-go` (cgo, the same library) could stand in for it,
   and `richardwooding/c2pa` (pure Go, JPEG and PNG only, young) could not
   yet; neither is the C2PA project's own.
3. **The trust list** is a file the service reads at start, from the
   image, refreshed with each release of it, and an operator may point it at
   their own (`C2PA_TRUST_LIST`).
4. **Updating** is changing the library's version and checksums in
   `dockerfiles/credentials-service.dockerfile`, as with any image.
5. **Off by default for a server that does not want it:** a server without the
   service running treats every file as having none. Its time is bounded
   (two seconds a photo); an upload never waits longer or fails because of it.

## What is kept

On the post's file, from the manifest's answer, only what is shown:

| Column | What it holds |
| --- | --- |
| `credential` | `captured` (a camera's), `generated` (made with AI), `edited` (changed by a tool after either), or empty |
| `credential_signer` | Whom the certificate names: "Leica Camera AG", "OpenAI" |
| `credential_tool` | The camera or tool the manifest names: "Leica M11-P", "DALL·E" |
| `credential_at` | When it was signed |

A `generated` answer also chooses row 122's Made with AI in the composer.

## What people see

On a photo or video with a credential, a small mark in a corner (the
Content Credentials "cr" sign, which C2PA asks to be used for it), and
pressed, a short dialog in plain words:

1. "Taken with a Leica M11-P. Signed by Leica Camera AG, November 7, 2026."
2. "Made with AI, with DALL·E. Signed by OpenAI."
3. "Taken with a Pixel 10, then edited. Signed by Google."

Then one line: "The original file's Content Credentials checked out when it
was posted here." A link to C2PA's own explanation.

## Part 2: signing the files posted here

Asked for on 2026-12-27: photos, audio and video posted here, and
documents once there are any, signed as they are uploaded, so that anybody
with a copy can tell it came from a server, banu.io say, and who made it.
For colleges, newsrooms and research groups whose media and papers are
copied far from where they were posted. Gathered on 2026-12-27 to go over
later; nothing here is settled.

### What could do it

1. **C2PA Content Credentials,** as part 1 reads them: the server embeds a
   manifest it signs, "published on banu.io, on this date, edited so". The
   C2PA project's library signs JPEG, PNG, WebP, MP4, MOV, M4A, MP3 and WAV;
   PDF it reads and does not sign
   ([supported formats](https://opensource.contentauthenticity.org/docs/c2pa-c/docs/supported-formats/)).
2. **The CAWG identity assertion,** inside the manifest: who made it, a
   profile here or a verified domain, signed for them. C2PA 2.4 recommends
   it for people and organisations; it names the creator, not who owns the
   work ([identity assertion](https://creator-assertions.github.io/identity/1.0+trust-model/),
   [C2PA's recommendation](https://spec.c2pa.org/specifications/specifications/2.4/identity/identity.html)).
3. **An invisible watermark, a "soft binding":** a manifest is stripped by
   other servers and by a screenshot; a mark hidden in the pixels or the
   sound outlasts both. TrustMark, under the MIT licence, hides 100 bits in
   an image, an identifier by which the server finds the manifest it kept
   ([TrustMark and C2PA](https://opensource.contentauthenticity.org/docs/trustmark/c2pa/)).
   AudioSeal and Video Seal, open too, do the same for sound and video.
4. **A hash with the federated post:** `digestMultibase` on an attachment
   on the fediverse, with the post itself signed by Object Integrity Proofs
   (FEP-8b32); AT Protocol already names each file by its content hash in a
   signed record. A public lookup by hash, "is this ours?", would complete
   it.
5. **Signatures in a PDF** (PAdES, with an X.509 certificate), which most
   readers check, for documents until C2PA signs PDF.
6. **A detached signature and a timestamp:** a `.sig` beside the file, by
   minisign or Sigstore, which also keeps a public log; RFC 3161 for when it
   existed. Simple, but the signature travels apart from the file and is
   lost.

### A first suggestion, in layers

1. A C2PA manifest signed by the server, with the author's identity
   assertion.
2. A watermark that leads back to the manifest the server keeps.
3. The file's hash in the federated post.

### To settle

1. **Each author opts in,** as federation is opted into; never profile
   photos or covers. The manifest carries no location or other private
   data.
2. **Where a file came from, never who received it.** A watermark of its
   own in each copy downloaded would tell who passed one on: that is
   tracking, which product principle 3 rules out.
3. **Trust costs.** A verifier shows a signer as trusted only with a
   certificate from an authority on C2PA's trust list, a yearly cost for
   each server; without one a file can still be checked, and shows an
   unknown signer. Whether a server's own key, published at its own
   address, is enough to begin with.
4. **Whether to watermark at all,** since it changes the pixels and the
   sound a little, and TrustMark cannot mark a file twice.
5. **Which kinds first:** photos, then audio and video; documents when
   Anahita has them.

## Out of scope

1. **Signing Anahita's own sizes of a picture in part 1:** part 2 takes it
   up ([Part 2](#part-2-signing-the-files-posted-here)). Mastodon and Bluesky
   remove credentials today, which is why a watermark is gathered there too.
2. **Pictures from other servers:** their credentials are removed before
   they reach us.
3. **Profile photos and covers.**
4. **Any judgement from a missing credential.**

## Phases

1. **The service:** the image for both platforms, the wrapper, the trust
   list, tests against C2PA's own sample files: about a session and a half.
2. **Photos and videos:** the photo and video services asking it, the
   columns and migration, the API's `credential`: half a session to a session.
3. **The web app:** the mark and its dialog, in every base language: half a
   session.

About three sessions in all, services and web.

## Documentation

1. anahita-services: `docs/photos.md` and `docs/videos.md` (what is read on
   upload), `docs/architecture.md` (the new service), `docs/deploying.md`
   (the service and `C2PA_TRUST_LIST`), the API reference, `CHANGELOG.md`.
2. anahita-web: `docs/architecture.md` (the mark), `CHANGELOG.md`.
