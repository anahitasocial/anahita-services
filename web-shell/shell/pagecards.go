package shell

import (
	"encoding/hex"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"anahita-libs/data/entities"
	"webshell/shell/cards"
)

// Cards for pages that are not a profile or a post (roadmap row 227 of
// anahita-web): a hashtag's, a location's, a shared feed's and the
// directory pages, each its icon in a circle, its name, and a plain line
// saying what it is (cards/page.go). The line names the server, filled in
// where the shell knows its name: siteMark stands for it until then.
// English, as the pages the shell describes are (index.html's lang).

const siteMark = "{site}"

// The directory pages, at their own addresses: their icon, their name and
// their line.
var directoryPath = regexp.MustCompile(`^/(explore|recommendations|people|groups|events|channels|hashtags|locations|feeds)/?$`)

var directories = map[string]cards.Page{
	"explore":         {Icon: "explore", Title: "Explore", Line: "What is being posted on " + siteMark},
	"recommendations": {Icon: "recommendations", Title: "Recommendations", Line: "People and posts suggested on " + siteMark},
	"people":          {Icon: "people", Title: "People", Line: "People on " + siteMark},
	"groups":          {Icon: "groups", Title: "Groups", Line: "Groups on " + siteMark},
	"events":          {Icon: "events", Title: "Events", Line: "Events on " + siteMark},
	"channels":        {Icon: "channels", Title: "Channels", Line: "Channels on " + siteMark},
	"hashtags":        {Icon: "hashtag", Title: "Hashtags", Line: "Hashtags in use on " + siteMark},
	"locations":       {Icon: "location", Title: "Locations", Line: "Locations on " + siteMark},
	"feeds":           {Icon: "feeds", Title: "Feeds", Line: "Custom feeds shared on " + siteMark},
}

// The names a page's card is asked for by, under ImagePath.
var pageImageName = regexp.MustCompile(`^(hashtag|location|feed|page)-(.+)$`)

// cardFolder is where a page's card is kept.
func cardFolder(kind, name string) string {
	return fmt.Sprintf("%sweb-shell/cards/%s/%s", entities.AssetsPrefix, kind, name)
}

// directory is a directory page: its name, its line, and its card.
func directory(name string) *Subject {
	page, ok := directories[name]
	if !ok {
		return nil
	}
	return &Subject{
		Tags:       Tags{Title: page.Title, Description: page.Line, Type: "website"},
		Page:       &page,
		ImageName:  "page-" + name,
		CardFolder: cardFolder("pages", name),
	}
}

// tag is a hashtag's page.
func tag(name string) *Subject {
	title := "#" + name
	return &Subject{
		Tags:     Tags{Title: title, Type: "website"},
		FeedPath: "/hashtags/" + name + feedSuffix,
		Page: &cards.Page{
			Icon: "hashtag", Title: title, Line: "Posts tagged " + title + " on " + siteMark,
		},
		ImageName: "hashtag-" + url.PathEscape(name),
		// Named by its letters, whatever script they are in.
		CardFolder: cardFolder("hashtags", hex.EncodeToString([]byte(strings.ToLower(name)))),
	}
}

// resolvePageImage is the page whose card is asked for by this name, by the
// same rules as the page; nil for none.
func resolvePageImage(reader Reader, name string) *Subject {
	found := pageImageName.FindStringSubmatch(name)
	if found == nil {
		return nil
	}
	switch found[1] {
	case "hashtag":
		tagName, err := url.PathUnescape(found[2])
		if err != nil || tagName == "" || strings.ContainsAny(tagName, "/ ") {
			return nil
		}
		return tag(tagName)
	case "location":
		id, err := strconv.ParseInt(found[2], 10, 64)
		if err != nil {
			return nil
		}
		return location(reader, id)
	case "feed":
		id, err := strconv.ParseInt(found[2], 10, 64)
		if err != nil {
			return nil
		}
		return feed(reader, id)
	case "page":
		return directory(found[2])
	}
	return nil
}

// pageCardFor is a page's card with its server's name in it, or nil where
// it has none or its words cannot be drawn: it keeps the server's own card.
func pageCardFor(subject *Subject, siteName string) *cards.Page {
	if subject == nil || subject.Page == nil {
		return nil
	}
	page := *subject.Page
	site := strings.TrimSpace(siteName)
	if site == "" {
		site = "this server"
	}
	page.Line = strings.ReplaceAll(page.Line, siteMark, site)
	if !cards.CanDraw(page) {
		return nil
	}
	return &page
}
