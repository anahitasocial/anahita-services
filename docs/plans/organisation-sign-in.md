# Signing in with an organisation's own accounts (roadmap row 159)

*Asked for by the user on 2026-11-17, then meant for 2027; widened on
2026-11-30 to OpenID Connect, CAS and LDAP, and SAML when an organisation
asks: all three in the first quarter of 2027, OpenID Connect first. Not
begun. See anahita-web's
[roadmap](https://github.com/anahitasocial/anahita-web/blob/main/docs/plans/roadmap.md)
for order.*

## Contents

1. [Why](#why)
2. [What it is and is not](#what-it-is-and-is-not)
3. [Decided by the user](#decided-by-the-user)
4. [Proposed](#proposed)
5. [Still open](#still-open)
6. [What exists today](#what-exists-today)
7. [Phases](#phases)
8. [How it would be checked](#how-it-would-be-checked)
9. [Documentation](#documentation)
10. [Status](#status)

## Why

The user's words, on 2026-11-30: "people from an organization can use their
existing creds and methods of authentication to log in their anahita
accounts."

Anahita can supply an identity today: auth-service is an OpenID Connect
provider, which apps sign in with. It cannot take one. A university or a
company has its accounts already, in a directory or a
provider of its own, and with several Anahita servers, one for each faculty
or team, wants one account for all of them: "one anahita server can be an
identity supplier and a number of other anahita servers can be consumers of
the anahita supplier" (the user, 2026-11-30).

## What it is and is not

1. **It is signing in.** Each server that takes an identity makes an
   account of its own, linked to it by the supplier's address and its name
   for the person (`iss` and `sub`).
2. **It is not one profile across servers.** @ana@arts.university.example and
   @ana@science.university.example are two profiles to the fediverse and the
   Atmosphere, each with its own followers and posts.
3. **It takes identities by the standards organisations use:** OpenID
   Connect, CAS and LDAP, and SAML 2.0 when an organisation asks for it. An
   Anahita server is one OpenID Connect supplier among any; nothing is made
   for Anahita alone.
4. **Anahita supplies OAuth 2.0 and OpenID Connect only.** It is not a SAML
   identity provider, a CAS server or a directory.

## Decided by the user

On 2026-11-17:

1. **OpenID Connect, set by environment variables:** each supplier's
   issuer, client and secret, and the label of its button.
2. **Optionally the only way in:** passwords, codes and signing up here
   turned off, everybody through the supplier.
3. **A first sign-in follows the server's registration** (`REGISTRATION_MODE`:
   open, invitation or approval).
4. **An account is linked by its email only when the supplier says it is
   verified** (`email_verified`). Only the operator chooses the suppliers, so
   none can vouch for an address it does not hold.
5. **Anahita's two-factor authentication stays optional** for each person.
6. **SAML when a client asks,** which stands (item 10). ~~CAS and LDAP
   through a bridge such as Keycloak, not built in~~: replaced on
   2026-11-30, below.

On 2026-11-30:

7. **Organisations sign in with what they have:** OpenID Connect, CAS and
   LDAP, each built in, with no bridge needed. Keycloak stays a way to
   reach anything else (Kerberos, RADIUS).
8. **Anahita takes identities, and supplies them by OAuth 2.0 and OpenID
   Connect alone.**
9. **OpenID Connect, CAS and LDAP in the first quarter of 2027,** OpenID
   Connect first. Wanted by the end of 2026 at first; moved the same day,
   since nobody would use it yet: no other fediverse software supplies
   identities to other servers, and banu.io is the one Anahita server.
10. **SAML when an organisation asks for it:** the most care to build and
    keep safe of them all, so built for one that will use it, and tried
    with its own identity provider. The documentation says it is there to
    be asked for; until then, an organisation with SAML alone can reach
    Anahita through Keycloak.

On 2026-12-26:

11. **Two ways for Anahita to supply identities to Anahita, each
    configured for what it is for:** this row for a cluster under one
    operator, a consumer making an account and a profile of its own; and
    row 252 for anybody from any Anahita server, signing in as their own
    profile ([Signing in with a fediverse or Bluesky account](sign-in-from-other-servers.md#anahita-servers)).

## Proposed

Claude Code's, on 2026-11-30, for the user to confirm when it is begun.

### For every kind

One core, each kind of identity a small part of auth-service beside it: a
table of linked identities (the supplier and its name for the person), a
first sign-in by the server's registration, linking by a verified email, and
the only-way-in switch. Then:

1. **The rest read from the supplier's discovery document**
   (`/.well-known/openid-configuration`): where to send people, where to
   ask for tokens, its keys.
2. **Linking by hand too,** from Settings, while signed in ("Connect your
   <supplier> account"), for an account whose email differs.
3. **Username and profile from the supplier at the first sign-in**
   (`preferred_username`, `name`, `picture`), the username confirmed or
   changed in onboarding, since it may be taken here; the server's rules and
   terms agreed to as for anybody.
4. **Proving oneself again,** for what asks for it (deleting an account and
   the like), by signing in at the supplier once more (`prompt=login`), for
   somebody with no password here.
5. **Somebody who leaves the organisation** cannot sign in again once the
   supplier stops them; a session they have ends when it is next renewed,
   which asks the supplier. Back-channel logout, the supplier saying so at
   once, later.
6. **Safety:** PKCE, `state` and `nonce`; the ID token's signature checked
   against the supplier's keys, with its issuer, audience and expiry;
   suppliers over HTTPS only, fetched through `safehttp`.
7. **On the supplier, when it is Anahita:** the consuming server is a
   confidential client, made as any client is (`POST /clients`), with its
   address to come back to. Nothing new to build there.

### Each kind

| Kind | How a person signs in | Anahita is | Of note |
| --- | --- | --- | --- |
| OpenID Connect | Sent to the supplier and back with a code | The relying party | Read from the supplier's discovery document. The simplest to make safe |
| SAML 2.0, when asked for | Sent to the identity provider and back with a signed assertion | The service provider, with metadata of its own to give the organisation | Checking an XML signature has a long history of grave mistakes, in Go's own SAML library too (`crewjam/saml`): the library kept current, and refusals tested (a signature moved, a second assertion, another audience, an old one) |
| CAS (protocol 3) | Sent to the CAS server and back with a ticket, checked there (`/p3/serviceValidate`) | The service | The smallest of them; common in universities (Apereo CAS) |
| LDAP | Types the directory's username and password on Anahita's own sign-in page; auth-service binds as them | A client of the directory | Anahita sees the password: only over LDAPS or StartTLS, never kept. auth-service has to reach the directory, often inside the organisation's network. A service account looks people up (`search` then `bind`). No resetting or changing a password here: the directory keeps it |

Email and the name, for an account and its linking, come from the claims
(OpenID Connect), the attributes (SAML), the attributes CAS releases, or the
entry (LDAP), each mapped by a setting where they are named otherwise.

## Still open

1. Whether a supplier set up is shown on the sign-in page to everybody, or
   only reached from an organisation's own address (`/oauth/login?via=`).
2. Whether the only-way-in mode is in the first phase or the next.

## What exists today

1. **auth-service as a supplier:** discovery, ID tokens, `/userinfo` with
   `email` and `email_verified`, confidential clients with secrets
   ([OAuth scopes and clients](../oauth.md)).
2. **Signing in** with a password, a passkey or an emailed code, each then
   through the same checks on the account ([Signing in](../signing-in.md)).
3. **Registration modes and onboarding** ([Registration](../registration.md)).

## Phases

1. **The core and OpenID Connect:** its settings, the button, the flow and
   its checks, the table of linked identities, a first sign-in by the
   server's registration, linking by a verified email. About a session.
2. **Linking by hand, onboarding and proving oneself again:** Settings,
   the username, signing in at the supplier again. About a session.
3. **The only way in, and two Anahita servers tried together** on the
   development stack, one supplying, one taking. About a session.
4. **CAS,** tried against Apereo CAS. About half a session to a session.
5. **LDAP,** tried against OpenLDAP and a directory shaped as Active
   Directory's. About a session to a session and a half. Phases 4 and 5 in
   the first quarter of 2027.
6. **SAML, when an organisation asks,** tried against its identity
   provider, and Keycloak's. About 2 sessions.

## How it would be checked

1. A person at the supplier signs in to a server that has never seen them,
   with registration open, and has an account; with registration by
   invitation, they are refused unless invited.
2. An account here whose email the supplier says is verified is linked; one
   the supplier does not say is verified is not.
3. An ID token signed by another key, for another audience, expired, or
   with another nonce, is refused.
4. With the only way in on, the password form and signing up are not
   offered, and their endpoints refuse.
5. A person the supplier has stopped cannot sign in, and their session ends
   when it is next renewed.
6. A SAML assertion with its signature moved, for another audience, or
   used twice, is refused; a CAS ticket is used once; an LDAP password goes
   only over TLS, and an account from the directory cannot reset or change
   its password here.

## Documentation

1. `docs/signing-in.md`: a way in, by a supplier.
2. `docs/configuration.md`: each kind's settings.
3. `docs/registration.md`: the first sign-in and the registration modes.
4. `docs/features.md`: "Sign in with an external provider", yes.
5. anahita-web's sign-in pages and Settings, and both changelogs.

## Status

| Phase | | Notes |
| --- | --- | --- |
| 1. The core and OpenID Connect | ⬜ | First quarter of 2027 |
| 2. Linking, onboarding, proving oneself again | ⬜ | First quarter of 2027 |
| 3. The only way in, two servers together | ⬜ | First quarter of 2027 |
| 4. CAS | ⬜ | First quarter of 2027 |
| 5. LDAP | ⬜ | First quarter of 2027 |
| 6. SAML | ➖ | When an organisation asks |

Planned 2026-11-30, from the user's decisions of 2026-11-17 and 2026-11-30.
