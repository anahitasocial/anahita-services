# People

On the fediverse and Bluesky: on the fediverse once a person turns it on, on Bluesky through the account they connect.

A person is somebody with an account: a profile at their username, made when
they sign up. What every profile has, a person has too
([Profiles](profiles.md)). This page is what only a person has, and where
each is described.

## Contents

1. [Their account](#their-account)
2. [What only a person has](#what-only-a-person-has)
3. [The API](#the-api)
4. [Where the code is](#where-the-code-is)

## Their account

A person's profile is made by signing up, in auth-service, never by
actor-service: [Registration](registration.md). They sign in with a
password, a passkey or a code by email ([Signing in](signing-in.md)), and
look after their own profile, with no admins. A person who deletes their
account has thirty days to come back by signing in
([Account lifecycle](account-lifecycle.md#deleting-and-the-30-days)).

## What only a person has

| What | Said in |
| --- | --- |
| An account type: registered, administrator or super administrator | [Permissions](permissions.md#account-types) |
| Pronouns, and the language they usually post in | [Registration](registration.md#onboarding), [The language of a post](post-language.md) |
| Being tagged in photos and videos, approved by them first unless they say otherwise | [Permissions](permissions.md#people-in-pictures-and-videos) |
| Who may mention them | [Permissions](permissions.md#mentions) |
| Who may quote their posts | [Permissions](permissions.md#quotes) |
| Whether their reposts are among their posts | [Permissions](permissions.md#reposts) |
| Being on other servers, which each person turns on for themselves | [Federation](federation.md#who-is-on-the-fediverse) |
| Their notifications, saved posts, custom feeds and suggestions | [Notifications](notifications.md), [Custom feeds](feeds.md), [Recommendations](recommendations.md) |
| Downloading everything of theirs | [Download your data](data-export.md) |

## The API

Under `/people/`: listing people and reading one (`GET /people/`,
`GET /people/:username`; `GET /people/?from=all` for those that chose to
be discovered, people here and profiles from the fediverse and Bluesky
this server has met in one list, those here first, as Explore and the
People page list them, or `from=local` or `from=remote` for one of the
two: see
[Listed and found](federation.md#listed-and-found); with `unfollowed=1`, as
Explore asks for somebody signed in, not the viewer, nor whoever they
follow, asked to follow or muted, nor anybody on a server they blocked for
themselves, as for groups and channels too; with `explore=1`, only those
filled in, as Explore lists them: a profile photo, and a bio or a cover
photo, and for somebody here at least `EXPLORE_PROFILES_MIN_FOLLOWERS`
followers, 3 unless set, while a profile from another server is asked for
no count, since only its followers here are known; groups and channels
take it too), changing their profile, their quote policy and
whether reposts are among their posts, tags in photos and videos
(`/people/:id/tags/:post_id`, `GET /people/tagged-in/:post_id`), removing
one as spam, and purging many at once. What every profile has is there too,
at `/people/:id/…` ([Profiles](profiles.md#the-api)). Each is sent as
`actor.PersonNode`. Their account type is sent only to themselves and to the
server's administrators.

## Where the code is

| What | Where |
| --- | --- |
| The routes | `actor-service/cmd/api/routes_people.go` |
| The handlers | `actor-service/cmd/api/handlers/person*.go` |
| What a person is sent as | `actor-service/responses/person.go` |
| Signing up and in | `auth-service` ([Registration](registration.md), [Signing in](signing-in.md)) |
