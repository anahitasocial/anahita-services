# HTTP Message Signatures (roadmap row 196)

anahita-web roadmap row 196, asked for by the user on 2026-12-05 after
reading Evan Prodromou's
[Upgrading Fediverse cryptography](https://ghost.evanp.me/upgrading-fediverse-cryptography/)
(the same day): "Let's do it now, I want our PQC to be done tonight".

## Status

| # | What | Status |
| --- | --- | --- |
| 1 | Incoming: RFC 9421 checked, with RSA, Ed25519 and ML-DSA-44 keys, from `publicKey` and FEP-521a's `assertionMethod` and `authentication` | ✅ |
| 2 | Outgoing: draft-cavage first, RFC 9421 on a 400 or 401; `ACTIVITYPUB_HTTP_SIGNATURES=rfc9421` for RFC 9421 alone | ✅ |
| 3 | Our own ML-DSA-44 key for each profile, published as a Multikey | ✅ |
| 4 | Signing with the ML-DSA-44 key | ➡️ |

1. Rows 1–3 built on 2026-12-05: `httpsig/rfc9421.go` and `sf.go` (the
   signature base, RFC 8941's dictionaries, Content-Digest), checked
   against RFC 9421's own Ed25519 example (appendix B.2.6) and RFC 9530's
   digest; `httpsig.Incoming` reads either form; `multikey` (checked
   against FEP-521a's example); `remote.Actor.Multikeys` and `Key`;
   `remote.KeyOwner` reads `controller`; the inbox verifies with whichever
   key is named; `fetch` knocks twice, tried against a stand-in server that
   reads RFC 9421 alone; `keys.GenerateOf` and `actor_keys` with one key of
   each kind (migration 20261205000007, tried up and down on MySQL 9.6;
   first numbered 20261205000002, a version taken already, which stopped
   v1.12.0's migrations, fixed in v1.12.1);
   `assertionMethod` in every description, the installation's too.
2. Row 4 waits for other servers: Mastodon reads ML-DSA-44 keys from
   `assertionMethod`, but few servers run that yet, and a signature they
   cannot read would be refused. A setting then, as the double knock is.
3. Released in v1.12.0, its migration renumbered in v1.12.1; on banu.io
   since 2026-12-06. Tried there: a follow from a Mastodon 5.0 server
   accepted and answered, and Mastodon servers' second knock, RFC 9421,
   read at the shared inbox. Row 4 is kept for later, the row closed.
4. The setting is `ACTIVITYPUB_HTTP_SIGNATURES`, not `AP_HTTP_SIGNATURES`,
   as activitypub-service's other settings are named.

## Contents

1. [Why](#why)
2. [What there is](#what-there-is)
3. [Proposed](#proposed)
4. [Left as it is](#left-as-it-is)
5. [Phases](#phases)

## Why

The connections are post-quantum already (rows 194 and 195, and
[Post-quantum encryption](../../post-quantum.md)). What proves who sent an
activity is not: `activitypub-service/httpsig` speaks draft-cavage-12 alone,
with RSA and SHA-256, and a profile has one key. Evan's article, for
developers:

1. "Support RFC 9421 for incoming requests": draft-cavage "doesn't support
   newer algorithms".
2. "Make sure your code is agile enough to support 2 or more algorithms
   here."
3. RFC 9421 for outgoing requests too, keeping draft-cavage, which "almost
   every server on the Fediverse supports", with a double knock; and a
   server-wide switch for RFC 9421 alone.
4. Several keys for a profile: `authentication` for HTTP signatures,
   `assertionMethod` for object proofs, "just support both".
5. Not removing old signature code: "this is not a good time for
   panicking".

A signature made today cannot be forged later in a way that matters, as a
recorded key exchange can be read later: this is readiness, so that when
other servers sign with post-quantum keys, or RSA is deprecated, Anahita
already reads them.

## What there is

1. **Incoming:** `httpsig.Parse` and `Verify`, draft-cavage, `rsa-sha256`
   and `hs2019`, over `(request-target)`, `host`, `date` and `digest`; the
   key is the one kept in `activitypub_actors`, or read again from the
   sender's description (`remote.KeyOwner`, `remote.Fetch`), from
   `publicKey` alone.
2. **Outgoing:** `fetch.Client` signs every POST and signed GET with
   draft-cavage and the profile's RSA key (`actor_keys`, one active key a
   profile, made the first time it is needed).
3. **Mastodon** (read-only clone, 2026-12-04): reads RFC 9421 when a request
   has `Signature-Input`, needs `created`, `keyid`, `@method` and
   `@target-uri`, and `content-digest` on a POST; verifies with RSA, Ed25519
   and ML-DSA-44 keys, read from FEP-521a `assertionMethod` Multikeys
   (multicodec `ed25519-pub`, `mldsa-44-pub`, `rsa-pub`); sends draft-cavage
   first and RFC 9421 (`@method`, `@target-uri`, `content-digest`) after a
   400 or 401. It makes RSA keys alone for its own accounts.
4. **Go 1.27** has `crypto/mldsa` (FIPS 204), `crypto/ed25519` and RSA-PSS
   in its standard library: no new dependency.

## Proposed

1. **Incoming, `httpsig/rfc9421.go`:** a request with `Signature-Input` is
   read as RFC 9421, and one without as draft-cavage, as before. The
   signature base is built from what the request covers (`@method`,
   `@target-uri`, `@authority`, `@scheme`, `@path`, `@query`,
   `@request-target` and header fields); a component with parameters is
   refused. Required, as Mastodon requires: `created` and `keyid`;
   `@method` and `@target-uri`; `content-digest` on a request with a body,
   checked against it (SHA-256 or SHA-512). `created` within 15 minutes
   either way, as `Date` is now; past `expires`, refused.
2. **Algorithms by key,** the `alg` parameter checked against it when
   given: RSA (`rsa-v1_5-sha256`, `rsa-pss-sha512`), ECDSA P-256
   (`ecdsa-p256-sha256`), Ed25519 (`ed25519`), ML-DSA-44 (`ml-dsa-44`).
3. **Keys:** a profile's `publicKey`, and its Multikeys in
   `assertionMethod` and `authentication`, controlled by it and named on its
   own server. A signature by the kept RSA key is checked against the kept
   key, as now; any other key is read from the profile's description when
   it signs. No new table until somebody signs with such keys often enough
   to need one.
4. **Outgoing, `fetch`:** draft-cavage first; on a 400 or 401, the same
   request again with RFC 9421 (`@method`, `@target-uri`, `content-digest`,
   `created`, `keyid`), with the profile's RSA key.
   `ACTIVITYPUB_HTTP_SIGNATURES=rfc9421` sends RFC 9421 alone; `cavage`,
   the default, knocks twice.
5. **Our own ML-DSA-44 key** (phase 3): made the first time it is needed, as
   the RSA key is, kept encrypted beside it, published in
   `assertionMethod` as a Multikey (`mldsa-44-pub`), and offered for RFC
   9421 by a setting, once other servers read it (row 4 of the status).

## Left as it is

1. Draft-cavage, in and out: until the SocialCG says otherwise.
2. Object proofs (FEP-8b32), LD Signatures: Anahita neither makes nor
   checks either; a row of its own if they are wanted.
3. Accept-Signature negotiation (RFC 9421 section 5): not used on the
   fediverse.

## Phases

1. **Incoming** (about 1 session): the parser and the base, checked
   against RFC 9421's own examples (appendix B) and against requests signed
   by hand with each algorithm; the inbox and signed fetches read both.
2. **Outgoing** (about ½ session): the double knock and the setting, tried
   against a stand-in inbox that refuses draft-cavage.
3. **Our own ML-DSA-44 key** (about 1 session): the key, its column or
   table, the Multikey, and signing with it.
