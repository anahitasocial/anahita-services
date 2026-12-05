package handlers

import (
	"anahita-libs/apidoc"
	"anahita-libs/federation"
	"bytes"
	"fmt"
	"io"
	"log"
	"net/http"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"activitypub/data/repositories"

	"github.com/labstack/echo/v4"
)

// Refusing servers from a file, and the list as one (roadmap row 108 of
// anahita-web; docs/federation.md, "Refusing servers from a file"). A
// community's shared list, or another server's own, refuses hundreds at
// once; nobody types those in one by one.
//
// The file is looked at first: without `apply` nothing changes, and the
// answer says what would. Sent again with it, the new ones are refused in
// one transaction. Nothing is sent to the servers refused, as with one.

// BlocksImportRequest describes the form a file is sent in.
type BlocksImportRequest struct {
	// The file: Mastodon's CSV (`#domain,#severity,…`) or one name a line.
	File apidoc.File `form:"file" validate:"required"`
	// "true" to refuse them; otherwise nothing changes, and the answer
	// says what would.
	Apply string `form:"apply"`
}

// BlocksImportGroup is how many of the file are of one kind, and the first
// few of them.
type BlocksImportGroup struct {
	Count int      `json:"count"`
	Some  []string `json:"some"`
}

// BlocksImport is what a file does, or would do.
type BlocksImport struct {
	// Whether it was done.
	Applied bool `json:"applied"`
	// Refused by it, or to be: not refused yet.
	New BlocksImportGroup `json:"new"`
	// Refused already, by name or by a name they are under; left as they are.
	Already BlocksImportGroup `json:"already"`
	// Left out for their severity, `silence` or `noop`: not a refusal.
	Severity BlocksImportGroup `json:"severity"`
	// Left out for not being a server's name, or for being this one.
	Unreadable BlocksImportGroup `json:"unreadable"`
}

// How many of each are named in the answer.
const blocksImportSome = 5

func (g *BlocksImportGroup) add(name string) {
	g.Count++
	if len(g.Some) < blocksImportSome {
		g.Some = append(g.Some, name)
	}
}

// ImportBlocks looks at a file of servers to refuse, and refuses the new
// ones when asked to.
func (h *Handlers) ImportBlocks(c echo.Context) error {
	viewer := getViewer(c)
	if !viewer.IsSuperAdmin() {
		return c.NoContent(http.StatusForbidden)
	}

	header, err := c.FormFile("file")
	if err != nil {
		return refuse(c, http.StatusBadRequest, federation.ErrBlocklistEmpty.Error())
	}
	if header.Size > federation.BlocklistMaxBytes {
		return refuse(c, http.StatusBadRequest, federation.ErrBlocklistTooLarge.Error())
	}
	file, err := header.Open()
	if err != nil {
		return refuse(c, http.StatusBadRequest, federation.ErrBlocklistEmpty.Error())
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, federation.BlocklistMaxBytes+1))
	if err != nil {
		return refuse(c, http.StatusBadRequest, federation.ErrBlocklistEmpty.Error())
	}

	list, err := federation.ReadBlocklist(data)
	if err != nil {
		return refuse(c, http.StatusBadRequest, err.Error())
	}

	refused, err := h.Blocks.All()
	if err != nil {
		log.Println("activitypub blocks import:", err)
		return refuse(c, http.StatusInternalServerError, "unavailable")
	}
	already := map[string]bool{}
	for _, block := range refused {
		already[block.Domain] = true
	}

	answer := &BlocksImport{
		New:        BlocksImportGroup{Some: []string{}},
		Already:    BlocksImportGroup{Some: []string{}},
		Severity:   BlocksImportGroup{Some: []string{}},
		Unreadable: BlocksImportGroup{Some: []string{}},
	}
	for _, name := range list.Severity {
		answer.Severity.add(name)
	}
	for _, name := range list.Unreadable {
		answer.Unreadable.add(name)
	}

	// Why, for the super administrators who come after, where the file
	// says nothing: which file, and when.
	source := fmt.Sprintf("From %s, %s", filepath.Base(header.Filename), time.Now().UTC().Format("2006-01-02"))

	var toAdd []*repositories.DomainBlock
	for _, entry := range list.Refuse {
		switch {
		case h.isOurDomain(entry.Domain):
			answer.Unreadable.add(entry.Domain)
		case coveredBy(already, entry.Domain):
			answer.Already.add(entry.Domain)
		default:
			answer.New.add(entry.Domain)
			reason := entry.Reason
			if reason == "" {
				reason = source
			}
			toAdd = append(toAdd, &repositories.DomainBlock{Domain: entry.Domain, Reason: cut(reason, 500), CreatedBy: viewer.ID})
		}
	}

	if c.FormValue("apply") != "true" || len(toAdd) == 0 {
		return c.JSON(http.StatusOK, answer)
	}

	added, err := h.Blocks.AddMany(toAdd)
	if err != nil {
		log.Println("activitypub blocks import:", err)
		return refuse(c, http.StatusInternalServerError, "unavailable")
	}
	// Refused by somebody else in the moment between: already, then.
	if lost := answer.New.Count - added; lost > 0 {
		answer.New.Count = added
		answer.Already.Count += lost
	}
	answer.Applied = true
	return c.JSON(http.StatusOK, answer)
}

// coveredBy says whether a server is refused already, by its own name or
// by one it is under.
func coveredBy(refused map[string]bool, domain string) bool {
	for domain != "" {
		if refused[domain] {
			return true
		}
		_, rest, found := strings.Cut(domain, ".")
		if !found {
			return false
		}
		domain = rest
	}
	return false
}

// cut is text at most n letters long.
func cut(text string, n int) string {
	if utf8.RuneCountInString(text) <= n {
		return text
	}
	return string([]rune(text)[:n])
}

// ExportBlocks is the servers refused, as Mastodon's CSV.
func (h *Handlers) ExportBlocks(c echo.Context) error {
	if !getViewer(c).IsSuperAdmin() {
		return c.NoContent(http.StatusForbidden)
	}
	blocks, err := h.Blocks.All()
	if err != nil {
		log.Println("activitypub blocks export:", err)
		return refuse(c, http.StatusInternalServerError, "unavailable")
	}
	var out bytes.Buffer
	if err := federation.WriteBlocklist(&out, blocks); err != nil {
		log.Println("activitypub blocks export:", err)
		return refuse(c, http.StatusInternalServerError, "unavailable")
	}
	c.Response().Header().Set("Content-Disposition", `attachment; filename="refused-servers.csv"`)
	return c.Blob(http.StatusOK, "text/csv; charset=utf-8", out.Bytes())
}
