# Cards for public pages (roadmap row 227 of anahita-web)

A link to a hashtag, a location, a shared feed or a directory page of a
server (Explore, Recommendations, People, Groups, Events, Channels,
Hashtags, Locations, Feeds) is shown elsewhere with a picture of its own,
drawn by the web shell, in place of the server's general card. Raised by
the user on 2026-12-19, after redrawing banu.io's own card.

## What exists

1. **The web shell** describes a page shared elsewhere: its title, its
   description and its picture ([Web shell](../../web-shell.md)). A profile's
   picture is a card it draws (`web-shell/shell/cards`): its cover, its
   photo in a circle and its handle, kept in storage once drawn. A post's
   is its own picture.
2. **A hashtag, a location and a shared feed** have their own title and
   description, and the server's general card for a picture
   (`/statics/media/ogimage.jpg`, its theme's; banu.io's is drawn in
   `web/theme/media/og/card.html`).
3. **A directory page** has the server's title and card.

## Decided

Settled with the user on 2026-12-19.

1. **Every public page that is not a profile or a post** has a card:
   1. **A hashtag's page,** `/hashtags/caturday`.
   2. **A location's page,** `/locations/12`.
   3. **A shared feed's page,** `/feeds/12-arts-design`.
   4. **The directory pages:** Explore, Recommendations, People, Groups,
      Events, Channels, Hashtags, Locations and Feeds.
2. **The layout of the server's own card:** a circle on the left, the
   page's name large, a short rule, and one plain line under it.
3. **The circle holds the page's icon,** the one the app's menu gives it:
   a hashtag, a location's pin, Explore's globe. Material icons (Apache
   2.0), their paths drawn by the shell.
4. **Greyscale, in Material UI's neutrals** (its `grey` palette, the
   user's): the card `grey[800]` (#424242), the icon white in a
   `grey[900]` circle (#212121), the page's name white, the plain line
   `grey[300]` (#E0E0E0), the rule `grey[500]` (#9E9E9E). One look on
   every server; no colour settings.
5. **The plain line says what the page is,** with no counts: "Posts tagged
   #caturday on banu.io", "Posts from Vancouver on banu.io", "A feed by
   Rastin Mehr on banu.io", "People on banu.io".
6. **Drawn once and kept,** as a profile's card is, drawn again when what
   it says changes (a feed renamed). A page not public keeps no card: the
   same rules as its description.
7. **In English,** as the pages the shell describes are (`index.html`'s
   `lang`): servers have no language of their own to write the lines in,
   and link previews are fetched by servers, not by readers. Planned as
   translated; changed while building it, 2026-12-19. A page whose name the
   card's font cannot write, a hashtag in Persian, keeps the server's own
   card.

## Phases

1. **Drawing:** the card in the shell's `cards` package, the icons' paths
   drawn with `golang.org/x/image/vector`, tested against pictures. About
   1 session.
2. **Pages:** each page given its card, its plain line in the languages
   the app has, the docs. About 1.

## Status

| Phase | | Notes |
| --- | --- | --- |
| 1. Drawing | ✅ | 2026-12-19: `cards/page.go` and `cards/icons.go`, nine icons from their paths, tested against the pictures |
| 2. Pages | ✅ | 2026-12-19: `pagecards.go`, a hashtag's, a location's, a shared feed's and the nine directory pages, each with its card at `/_shell/image/…`; the docs |

Planned and done 2026-12-19.
