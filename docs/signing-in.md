# Signing in

[Documentation](README.md) › Signing in

Stays on this server.

The ways a person proves who they are, and the limits around them. Everything
here is in auth-service, whose pages the web app sends people to.

Its routes are in the API reference: [auth-service](api/index.html#auth-service).

## Contents

1. [The ways in](#the-ways-in)
2. [Signing in with a code](#signing-in-with-a-code)
3. [What a code can and cannot do](#what-a-code-can-and-cannot-do)
4. [Limits](#limits)
5. [How codes are kept](#how-codes-are-kept)
6. [Resetting a forgotten password](#resetting-a-forgotten-password)
7. [Changing an email address](#changing-an-email-address)
8. [Adding text messages later](#adding-text-messages-later)
9. [Staying signed in](#staying-signed-in)
10. [Where the code is](#where-the-code-is)

## The ways in

| Way | Page | Then |
| --- | --- | --- |
| Password | `/oauth/login` | Two-factor, if the account has it |
| Passkey | `/oauth/login`, the passkey button | Nothing more: a passkey is both factors |
| Emailed code | `/oauth/login/code` | Two-factor, if the account has it |

All three end the same way, and all three apply the same rules to the account
once it has been proved, in this order (`barredBy`):

| The account | What the page does |
| --- | --- |
| Disabled, deleted or archived by an administrator, the decision standing | Says so, with the reason and the rule, and offers an appeal ([Appealing at sign-in](#appealing-at-sign-in)) |
| Deleted by its owner | Offers to restore it |
| Archived otherwise | Says it was archived |
| Disabled otherwise | "Invalid email or password.", as for a wrong password |

None of them is told anything before the password, the code or the passkey
is right.

### Appealing at sign-in

Somebody whose account an administrator disabled, deleted or archived
cannot sign in, and so cannot appeal from their settings as others do. The
sign-in page does it instead (`/oauth/login/appeal`), with no session made:

1. **The decision stands** when it is the latest of its kind and its undoing
   in the moderation log: `profile-disabled` with no `profile-enabled`
   since, `profile-deleted` with no `profile-restored` since. A deletion or
   an archiving must also be as recent as the one the account carries.
2. **The page** shows the decision, its reason and rule, and one box, until
   `APPEAL_DAYS` after the decision. Once there is an appeal, it shows the
   appeal, then the administrators' answer. A deleted account's page says
   when it will be erased; nothing is erased while its appeal is open.
3. **The appeal** goes to abuse-report-service on its internal port
   (`servicecalls.AppealsPath`), which keeps it as any appeal, by the same
   rules ([Appeals](appeals.md)).
4. **A code** is sent to an account an administrator disabled, so that it
   can reach the page too. An account disabled otherwise gets none.
5. **A passkey** is sent to the same page, or to the restore form.
6. **The password reset pages** say which waits at sign-in, a restore or an
   appeal.

**Where a passkey is accepted.** A passkey belongs to the server's domain (its
relying party: `DOMAIN_NAME` in production, `localhost` on a dev stack), and
is accepted only from the pages that use one, each named whole:

| Page | Address, in production |
| --- | --- |
| The web app, where a passkey is made | `https://DOMAIN_NAME` (`FRONTEND_URL`) |
| The sign-in page, on the auth host | `https://auth.DOMAIN_NAME` (`AUTH_URL`) |
| The sign-in page, on the API's host, where the web app sends people to sign in | `https://api.DOMAIN_NAME` (`API_URL`) |

A passkey used anywhere else is refused, and the log says `Error validating
origin` (`auth-service/cmd/api/handlers/web_authn_helper.go`, `webAuthnOrigins`).
The domain is permanent once anybody has made a passkey: changing it makes
every passkey useless.

## Signing in with a code

1. The person follows **Sign in with a code instead** and enters their email
   address or username.
2. If the account exists, it is emailed a 6-digit code. The code is in the
   subject as well, so it can be read from a notification.
3. They type the code on the page that is waiting for it.

The email carries no link. The page that wants the code is already open, and
a link is what mail scanners follow.

The pages never say whether an account exists. An address with no account
gets the same pages and wording, and the same five tries, as a real one. It
is just never sent anything. A username is never answered with its address.

A code sent to an account whose address was never confirmed confirms it: the
code arriving and coming back is what the confirmation link proves.

## What a code can and cannot do

1. It replaces the **password**, not the second factor. An account with
   two-factor turned on is still asked for its authenticator code.
2. It works **once**, for **10 minutes**, and only in the browser that asked
   for it: the browser's session holds which code it is waiting for.
3. A **new code retires the old one.**
4. It is checked against the account **as it is when the code is typed**, not
   when it was sent.
5. A code is issued for one purpose and refused for any other.

## Limits

| What | Limit | Then |
| --- | --- | --- |
| Tries at one code | 5 | The code is dead; ask for another |
| Codes requested for one address or username | 5 an hour | Nothing more is sent. The pages look the same |
| Codes requested from one network address | 20 an hour | The same |
| Password tries for one address or username | 10 in 15 minutes | Refused until the time has passed |
| Password tries from one network address | 50 in 15 minutes | The same |

Something that is not six digits is not counted as a try. Every limit is
counted before the account is looked up, so reaching one says nothing about
whether the account exists. A successful sign-in clears that address's count.

Somebody guessing at an account's password can use up its ten tries and lock
password sign-in for a quarter of an hour. A code or a passkey still works.

The counts are kept in Valkey. If Valkey cannot be reached they are not
enforced, and the log says so.

The sign-in forms carry a token tied to the browser's session, so another
site cannot submit them on somebody's behalf.

## How codes are kept

The six digits are never stored. The `tokens` row holds an HMAC of them,
keyed with a value derived from `SECURE_COOKIE_KEY` and salted with the
token's own random identifier. Reading the database does not reveal a code,
and trying all million possibilities against it is not possible without the
key. Changing `SECURE_COOKIE_KEY` invalidates the codes outstanding at that
moment.

Counting a try and using a code up are each a single statement in the
database, so guesses arriving at the same moment cannot share a try, and only
one of two correct submissions signs in.

## Resetting a forgotten password

1. At `/password/forgot` the person enters their email address.
2. If it has an account, it is emailed a 6-digit code, valid for 15 minutes
   and five tries.
3. They type the code on the page that is waiting for it, and only then are
   shown the form for a new password.

The code is used up when the password is set, so a mistake on the password
form can be corrected without a new code. Asking for a new code retires the
earlier one, including in a browser that had already entered it.

Setting the password this way removes every passkey and signs out every
session, and the account is told by email. It does not sign the person in.

At most three codes an hour are sent to one address, and the pages do not say
whether the address has an account.

One link remains: the set-password link for the
[first super administrator](registration.md#the-first-super-administrator),
which is read from a log with no page open to type a code into.

## Changing an email address

Done from the app's settings, signed in. The address is what password reset
delivers to, so moving it takes two proofs:

1. **It is you.** `PATCH /email/change` with the new address needs a recent
   step-up (a passkey, or the password and two-factor). One step-up buys one
   request.
2. **You hold the current inbox.** A 6-digit code is mailed to the *current*
   address, naming the new one. The person types it into the same settings
   screen, which calls `POST /email/change/confirm` with `{ "code": "…" }`.

| Answer | Meaning |
| --- | --- |
| 204 | Changed. Every passkey is removed and every session is signed out, this one included. Both addresses are told |
| 400 | Not six digits. Nothing was counted |
| 409 | The new address was taken in the meantime |
| 410 | Nothing is pending, or the code expired (15 minutes), was replaced by a newer request, or ran out of its five tries |
| 422 | Wrong code. The body is `{ "remaining": n }` |

The code is found by whose it is, never by its digits, so one person cannot
use or wear out another's.

## Adding text messages later

The flow has a step for choosing how the code is sent, which is skipped while
email is the only way. Text messages need a verified phone number on the
account, a sender, and `sms` added to the list of channels in
`auth-service/cmd/api/handlers/oauth_login_code.go`. The pages, the limits and
the storage do not change.

## Staying signed in

Signed in, the web app holds no token itself: auth-service keeps its pair in
the session, in Valkey, behind a cookie. Every request through the gateway asks
`/oauth/validate`, which answers with the access token for the services.

| Token | Lasts | |
| --- | --- | --- |
| Access token | 15 minutes | `AccessTokenLifetime` |
| Refresh token | 30 days | `RefreshTokenLifetime` |

When the access token has under a minute left, or has expired,
`/oauth/validate` renews the pair with the refresh token, so that a token
forwarded to a service does not run out on its way there. If an early renewal
fails, the current token, still valid, goes on. Renewing: the old refresh
token is revoked as **rotated**, and the new pair goes into the session. A
page asks for several things at once, so one of its requests renews and the
others wait for it, up to two seconds, and take up the new access token. A
session is ended only when its refresh token is over: spent, revoked, expired,
unknown, or its account refused.

**A renewed pair carries the app's scopes as they are now,** for Anahita's
own apps, the ones that skip the consent screen (first-party with
`skip_consent`: anahita-web and anahita-mobile): the client's scopes, less
what the person may not hold, as signing in gives them. A release that adds
a scope reaches everybody within 15 minutes, with nobody signing in again;
and somebody who is no longer an administrator loses the administrators'
scopes at the same renewal. Any other app's pair keeps the scopes the
person agreed to: nobody agreed to more (anahita-web roadmap row 249).

What the session holds, in its cookie or in Valkey, is sealed with
`SECURE_COOKIE_KEY` by AES-GCM: it cannot be read, and one changed by so much
as a bit is refused and taken as no session at all, so its holder signs in
again (`anahita-libs/crypt/encryption.go`). Before v1.0.17 it was AES-CFB,
which hid it and noticed nothing; a session sealed then is refused the same
way, so everybody signed in at the upgrade signs in once more. An access
token is taken, by the gateway and by auth-service, only with an expiry
(`exp`): every token auth-service mints has one.

A refresh token revoked as rotated and presented again more than a minute
later is a copy: whoever holds it is not the session it was given to. Every
refresh token that person holds for that client is revoked
(`ErrRefreshTokenReuse`). One revoked any other way, by signing out, by its
client's deactivation or by that revocation, is a session that has ended, and
is refused and no more (`ErrRefreshTokenRevoked`). Treating those as copies
too set off a revocation each time one of them came back, and signed people
out of every device every fifteen minutes (banu.io, 2026-11-02).

Once the old refresh token is claimed, the renewal is finished whatever
becomes of the request that asked for it, within 15 seconds: a request
cancelled half way would otherwise leave the old token spent and no new
one, and the retries would end as a copy, signing the person out of that
client everywhere.

**The "New sign-in" email.** A person is emailed when they sign in: with a
password, a code or a passkey. A browser whose sign-in session is still
alive is given new tokens without being asked for anything, and is not a
sign-in, so it is sent no email. Each sign-in leaves a mark in Valkey for
ten minutes (`auth:fresh_signin:<person>`), and the exchange of the code that
follows sends the email only if the mark is there, and removes it. The same
browser carrying on in a session it already had, its session row reused, is
sent none either.

## Where the code is

| What | Where |
| --- | --- |
| Staying signed in: renewing, rotation, copies of a refresh token | `auth-service/cmd/api/handlers/oauth_session.go` (`ReadValidate`, `validateRefreshAhead`, `refreshSessionTokens`, `awaitRenewal`), `auth-service/data/services/oauth_token.go` (`RefreshTokenPair`, `rotationContext`), table `oauth_refresh_tokens` (`rotated`) |
| The "New sign-in" email | `auth-service/cmd/api/handlers/oauth_fresh_signin.go` (`markFreshSignIn`, `consumeFreshSignIn`), `oauth_token.go` (`recordAuthLogAfterIssuance`, `loginEmailDue`) |
| Sealing what a session holds | `anahita-libs/crypt/encryption.go`, `anahita-libs/sessions/cookie.go` and `valkey.go` (`Read`); setting `SECURE_COOKIE_KEY` |
| Checking a token's expiry | `anahita-libs/middleware/oauth.go` (`authenticateOAuth`), `auth-service/data/services/jwt.go` (`ValidateAccessToken`) |
| Signing in with a password, then two-factor | `auth-service/cmd/api/handlers/oauth_login.go` (`AddCredentials`, `AddTotp`) |
| Signing in with a passkey | `auth-service/cmd/api/handlers/oauth_web_authn.go`, table `webauthn_credentials` |
| Signing in with a code | `auth-service/cmd/api/handlers/oauth_login_code.go` (`loginCodeChannels`), `oauth_login_code_test.go` |
| Issuing and checking codes | `auth-service/cmd/api/handlers/otp.go` (`issueCode`, `verifyCode`, `consumeCode`), `auth-service/data/repositories/tokens.go` (`SpendCodeAttempt`, `ConsumeCode`), table `tokens` |
| How codes are kept | `auth-service/data/entities/token.go` (`hashCode`), `auth-service/config/config.go` (`GetCodeKey`); setting `SECURE_COOKIE_KEY` |
| Code lifetimes | `auth-service/constants/token.go` (`TokenExpiryTimeOTP`, `TokenExpiryTimeCode`) |
| Limits | `auth-service/cmd/api/handlers/rate_limit.go` (`rateLimits`) |
| The form token | `auth-service/cmd/api/handlers/form_csrf.go` |
| What an account that cannot be used is shown | `auth-service/cmd/api/handlers/oauth_appeal.go` (`barredBy`, `answerBarred`), `auth-service/data/repositories/moderation_log.go` (`Standing`) |
| A deleted account offered its restore | `auth-service/cmd/api/handlers/oauth_restore.go` |
| Appealing at sign-in | `auth-service/cmd/api/handlers/oauth_appeal.go` (`ReadAppeal`, `AddAppeal`), `web/templates/account_appeal.html`; in abuse-report-service, `cmd/api/handlers/internal.go` (`addAppeal`) |
| Resetting a forgotten password | `auth-service/cmd/api/handlers/password_reset_code.go`, `password_reset_code_test.go` |
| Changing an email address | `auth-service/cmd/api/handlers/email_change.go`, `email_change_test.go` |
