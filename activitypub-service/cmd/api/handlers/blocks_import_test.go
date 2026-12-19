package handlers

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"anahita-libs/constants"
	"anahita-libs/data/entities"

	"github.com/labstack/echo/v4"
)

// importAs sends a file as somebody of a given standing, looked at or
// applied.
func (w *world) importAs(personType, file string, apply bool) (int, *BlocksImport) {
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	part, _ := form.CreateFormFile("file", "shared-list.csv")
	_, _ = part.Write([]byte(file))
	if apply {
		_ = form.WriteField("apply", "true")
	}
	_ = form.Close()

	req := httptest.NewRequest(http.MethodPost, "/", &body)
	req.Header.Set(echo.HeaderContentType, form.FormDataContentType())
	rec := httptest.NewRecorder()
	c := echo.New().NewContext(req, rec)
	v := entities.NewViewer()
	v.ID = 2
	v.PersonType = personType
	c.Set(constants.ViewerContextKey, v)
	_ = w.h.ImportBlocks(c)

	answer := &BlocksImport{}
	_ = json.Unmarshal(rec.Body.Bytes(), answer)
	return rec.Code, answer
}

const sharedList = `#domain,#severity,#reject_media,#reject_reports,#public_comment,#obfuscate
spam.example,suspend,false,false,Spam,false
new.example,suspend,false,false,,false
sub.refused.example,suspend,false,false,,false
quiet.example,silence,false,false,Too loud,false
nothing.example,noop,false,false,,false
bad*.example,suspend,false,false,,true
example.org,suspend,false,false,,false
`

func TestRefusingServersFromAFile(t *testing.T) {
	w := newInboxWorld()
	w.blocks.domains["spam.example"] = "Typed in"
	w.blocks.domains["refused.example"] = ""

	// Only a super administrator.
	for _, who := range []string{"registered", "administrator"} {
		if code, _ := w.importAs(who, sharedList, true); code != http.StatusForbidden {
			t.Errorf("%s: %d", who, code)
		}
	}

	// Looked at: nothing changes.
	code, looked := w.importAs("super-administrator", sharedList, false)
	if code != http.StatusOK || looked.Applied || len(w.blocks.domains) != 2 {
		t.Fatalf("looked: %d %+v %v", code, looked, w.blocks.domains)
	}
	for name, got := range map[string]BlocksImportGroup{
		"new": looked.New, "limit": looked.Limit, "already": looked.Already, "severity": looked.Severity, "unreadable": looked.Unreadable,
	} {
		want := map[string][]string{
			"new":        {"new.example"},
			"limit":      {"quiet.example"},
			"already":    {"spam.example", "sub.refused.example"},
			"severity":   {"nothing.example"},
			"unreadable": {"bad*.example", "example.org"},
		}[name]
		if got.Count != len(want) || strings.Join(got.Some, " ") != strings.Join(want, " ") {
			t.Errorf("%s: %+v, want %v", name, got, want)
		}
	}

	// Applied: the new one refused, with the file's name and the day as
	// why; `silence` limited, with the file's comment; one refused already
	// keeps its reason.
	code, applied := w.importAs("super-administrator", sharedList, true)
	if code != http.StatusOK || !applied.Applied || applied.New.Count != 1 || applied.Limit.Count != 1 {
		t.Fatalf("applied: %d %+v", code, applied)
	}
	if reason, limited := w.blocks.limited["quiet.example"]; !limited || reason != "Too loud" {
		t.Errorf("quiet.example: %v", w.blocks.limited)
	}
	if reason := w.blocks.domains["new.example"]; !strings.HasPrefix(reason, "From shared-list.csv, ") {
		t.Errorf("new.example's reason: %q", reason)
	}
	if w.blocks.domains["spam.example"] != "Typed in" || len(w.blocks.domains) != 3 {
		t.Errorf("kept: %v", w.blocks.domains)
	}

	// The same again changes nothing.
	if _, again := w.importAs("super-administrator", sharedList, true); again.New.Count != 0 || again.Limit.Count != 0 || len(w.blocks.domains) != 3 {
		t.Errorf("again: %+v", again)
	}

	// Refused whole, with a plain answer.
	for file, want := range map[string]string{
		"":                                   "file_empty",
		strings.Repeat("a.example\n", 10001): "too_many_lines",
	} {
		code, _ := w.importAs("super-administrator", file, false)
		if code != http.StatusBadRequest {
			t.Errorf("%s: %d", want, code)
		}
	}
}

// The list downloaded, read back by the import, changes nothing.
func TestTheListDownloadedReadsBack(t *testing.T) {
	w := newInboxWorld()
	w.blocks.domains["a.example"] = "Spam, and worse"
	w.blocks.domains["b.example"] = ""
	w.blocks.limited = map[string]string{"c.example": "Loud"}

	if rec := w.callAs("administrator", w.h.ExportBlocks, http.MethodGet, ""); rec.Code != http.StatusForbidden {
		t.Errorf("an administrator: %d", rec.Code)
	}
	rec := w.callAs("super-administrator", w.h.ExportBlocks, http.MethodGet, "")
	if rec.Code != http.StatusOK || !strings.HasPrefix(rec.Header().Get(echo.HeaderContentType), "text/csv") ||
		!strings.Contains(rec.Body.String(), `a.example,suspend,false,false,"Spam, and worse",false`) ||
		!strings.Contains(rec.Body.String(), `c.example,silence,false,false,Loud,false`) {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	_, back := w.importAs("super-administrator", rec.Body.String(), true)
	if back.New.Count != 0 || back.Limit.Count != 0 || back.Already.Count != 3 {
		t.Errorf("read back: %+v", back)
	}
}
