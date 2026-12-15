# Sign-ups when many come at once (roadmap row 190)

*Asked for by the user on 2026-11-30: "Let's say we open up registrations
tomorrow and thousands of people start signing up, does our system and
ux/ui scale for that?" Wanted by the end of December 2026. Begun 2026-12-05. See
anahita-web's
[roadmap](https://github.com/anahitasocial/anahita-web/blob/main/docs/plans/roadmap.md)
for order.*

## Contents

1. [Why](#why)
2. [What there is](#what-there-is)
3. [Decided by the user](#decided-by-the-user)
4. [Proposed](#proposed)
5. [Phases](#phases)
6. [Documentation](#documentation)
7. [Status](#status)

## Why

A server that opens its sign-ups, or is talked about somewhere, may be
asked for thousands of accounts in a day, some by people, many by scripts.
Mastodon was hit so in 2024; its advice then was sign-ups by approval and
throwaway email domains blocked, and since 4.2.9 open sign-ups turn to
approval by themselves when no moderator has been about. A few thousand
sign-ups a day is a few a minute, which the services take easily; what
does not hold up is around them:

1. **Mail:** a code for each sign-up, and in approval mode an email to
   every administrator for each request: thousands of them.
2. **The approval queue,** one request at a time, with nothing to judge a
   request by.
3. **Throwaway addresses,** which nothing refuses.
4. **Nothing to slow a flood** but the limits for each address and network.

## What there is

[Registration](../../registration.md): `REGISTRATION_MODE` (`open`,
`approval`, `invite`, `closed`; `closed` unless set), an email confirmed by
a code, a hidden field, a form refused when sent in under two seconds, a
CSRF token, and limits for each source: 3 accounts an hour from one
address, 10 from one network, 3 confirmation emails an hour to one
address. The services' production overlays (`k3s`, `generic`, `aws`)
start `closed`; the recipes start in `approval`.

## Decided by the user

On 2026-11-30:

1. **New installations start closed, or by invitation.**
2. **No CAPTCHA, and no proof of work** (ALTCHA): bots made with AI solve
   them, and people pay for them.
3. **A firewall at the cloud provider** in front of the server, for
   floods: the operator's, documented here, not built into Anahita.
4. **Email domains blocked, and administrators' rules for addresses,**
   kept in this plan.
5. **By the end of December 2026.**

On 2026-12-05, when it was begun:

6. **All nine pieces** under [Proposed](#proposed), in its three phases.
7. **Email domains:** the open `disposable-email-domains` list shipped,
   the administrators' own list, and a domain with no mail server refused,
   with one whose mail goes to a refused domain's mail server.
8. **The daily cap** is 200 unless set.
9. **"Why do you want to join?"** is asked on the form when the server
   takes requests for approval: optional unless the operator makes it
   required, up to 500 letters.
10. **Domain rules, like address rules, refuse or send to approval:**
    what costs nothing and helps is done.

## Proposed

Claude Code's, on 2026-11-30; confirmed by the user on 2026-12-05.

### What stops most

An address a connection comes from cannot be forged in any way that
matters here: a sign-up is an HTTPS request, and it needs an answer to come
back to that address. What can be forged is a header that claims an
address (`X-Forwarded-For`), which auth-service reads only from the proxies
it trusts (roadmap row 1b). The weakness of rules by address is otherwise:
scripts come from thousands of addresses, rented by the hour, and many
people share one (a school, a mobile network). So:

1. **A person decides, at the door:** `invite` and `approval` stop more
   than any rule, and the rest is there to make them bearable. An
   invitation says who vouched for whom.
2. **Email domains,** next: throwaway services are few and known.
3. **Caps,** so that whatever gets past is a trickle, and a flood turns
   into a queue on its own.
4. **Rules by address,** last: cheap, and useful against one network at a
   time.

### The pieces

1. **Email domains refused:** a list the administrators keep, a list of
   throwaway domains shipped and kept up to date (the open
   `disposable-email-domains` list, public domain), and a domain with no
   mail server refused (MX). A domain whose mail goes to a refused one's
   mail server is refused too, which catches a throwaway service under
   many names.
2. **Rules by address:** an address or a range (CIDR), to refuse sign-ups
   from or to send to approval, each with a note and an end date.
3. **A daily cap,** `SIGNUP_DAILY_MAX` (200): past it, an open server takes
   requests for approval until the next day, and its administrators are
   told once.
4. **Approval when nobody is about:** an open server takes requests for
   approval when no administrator has signed in for a week, as Mastodon's.
5. **Administrators' mail:** one email when the queue stops being empty,
   then a daily summary, never one for each request.
6. **The queue:** approved and refused in bulk; each request with its
   email domain, its network and how many came from it that day, and in
   approval mode its answer to "Why do you want to join?", asked on the
   form.
7. **New installations:** the recipes start by invitation, `invite`, the
   first super administrator inviting the next people; the overlays stay
   `closed`.
8. **The firewall:** how to put one in front, in
   [Deploying](../../deploying.md): a limit on requests for the sign-up page
   from one address, and the provider's own bot rules, with AWS WAF and a
   provider-neutral one as examples.
9. **Tried before opening:** a load test of sign-ups and of the first
   hours of many new people (follows, home feed, notifications), the part
   of row 141 a server opening its doors needs.

## Phases

1. **Domains and addresses:** the pieces 1 and 2, with their pages in the
   administration area. About a session.
2. **Floods and the queue:** pieces 3 to 6. About a session.
3. **Defaults, the firewall and a load test:** pieces 7 to 9. About a
   session.

## Documentation

1. `docs/registration.md`: what refuses, caps and queues a sign-up.
2. `docs/configuration.md`: the new settings.
3. `docs/deploying.md`: a firewall in front.
4. anahita-web: the administration area's new pages; the recipes'
   READMEs: starting by invitation.

## Status

| Phase | | Notes |
| --- | --- | --- |
| 1. Domains and addresses | ✅ | Done 2026-12-05: [Who may sign up](../../registration.md#who-may-sign-up) |
| 2. Floods and the queue | ✅ | Done 2026-12-05: [When many come at once](../../registration.md#when-many-come-at-once) |
| 3. Defaults, the firewall and a load test | ✅ | Done 2026-12-05: recipes start `invite`, [A firewall in front](../../deploying.md#a-firewall-in-front), [The load test](../../load-test.md#results), which found a repeat follow answered 500 (fixed) |

Planned 2026-11-30. Done 2026-12-05.
