package handlers

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	libconstants "anahita-libs/constants"
	"anahita-libs/data/entities"

	"github.com/labstack/echo/v4"
)

// jsonRequest is a PATCH as the web app sends one, by a signed-in person.
func jsonRequest(t *testing.T, id, viewer int64, body string) (echo.Context, *httptest.ResponseRecorder) {
	t.Helper()

	req := httptest.NewRequest(http.MethodPatch, "/x/", strings.NewReader(body))
	req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	rec := httptest.NewRecorder()
	c := echo.New().NewContext(req, rec)
	c.SetParamNames("node_id")
	c.SetParamValues(strconv.FormatInt(id, 10))

	who := entities.NewViewer()
	who.ID = viewer
	who.PersonType = "registered"
	who.Scopes = []string{libconstants.OAuthScopeActorsWrite, libconstants.OAuthScopeMediaWrite}
	c.Set(libconstants.ViewerContextKey, who)

	return c, rec
}

// Where a profile photo's subject is moves without the photo being
// uploaded again, and comes back with each size (roadmap row 136 of
// anahita-web).
func TestMovingAnAvatarsFocalPointKeepsThePicture(t *testing.T) {
	w := newWorld(personType)
	w.node.AvatarFilename = "kept.jpg"
	h := handlerFor(w)

	c, rec := jsonRequest(t, ada, ada, `{"focal_point":[0.25,-0.5]}`)
	if err := h.FocusAvatar(c); err != nil {
		t.Fatal(err)
	}
	answers.Handler(h.FocusAvatar, rec)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, %s", rec.Code, rec.Body)
	}
	if w.node.AvatarFocalPoint != "0.25,-0.5" || w.node.AvatarFilename != "kept.jpg" {
		t.Errorf("node = %q %q", w.node.AvatarFilename, w.node.AvatarFocalPoint)
	}
	if len(w.stored) != 0 || len(w.deleted) != 0 {
		t.Errorf("nothing is stored or deleted: %v %v", keys(w.stored), w.deleted)
	}

	var sizes map[string]struct {
		FocalPoint []float64 `json:"focal_point"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &sizes); err != nil {
		t.Fatal(err)
	}
	if got := sizes["large"].FocalPoint; len(got) != 2 || got[0] != 0.25 || got[1] != -0.5 {
		t.Errorf("large = %v", got)
	}
}

func TestAFocalPointIsRefusedBeyondTheEdgesOrWithNoPicture(t *testing.T) {
	w := newWorld(personType)
	w.node.CoverFilename = "kept.jpg"
	h := handlerFor(w)

	for _, body := range []string{`{"focal_point":[2,0]}`, `{"focal_point":[0.5]}`, `{}`} {
		c, rec := jsonRequest(t, ada, ada, body)
		if err := h.FocusCover(c); err != nil {
			t.Fatal(err)
		}
		answers.Handler(h.FocusCover, rec)
		if rec.Code != http.StatusBadRequest {
			t.Errorf("%s: status = %d", body, rec.Code)
		}
	}

	c, rec := jsonRequest(t, ada, ada, `{"focal_point":[0,0]}`)
	if err := h.FocusAvatar(c); err != nil {
		t.Fatal(err)
	}
	answers.Handler(h.FocusAvatar, rec)
	if rec.Code != http.StatusConflict {
		t.Errorf("no avatar: status = %d", rec.Code)
	}

	c, rec = jsonRequest(t, ada, grace, `{"focal_point":[0.1,0.1]}`)
	if err := h.FocusCover(c); err != nil {
		t.Fatal(err)
	}
	if rec.Code != http.StatusForbidden && rec.Code != http.StatusNotFound {
		t.Errorf("somebody else: status = %d", rec.Code)
	}
	if w.node.CoverFocalPoint != "" {
		t.Errorf("nothing moved: %q", w.node.CoverFocalPoint)
	}
}

// A new picture is cut around the point its form names, or its middle: a
// point kept for the picture before it is not kept for the new one.
func TestANewPictureHasThePointItsFormNames(t *testing.T) {
	for _, tc := range []struct{ form, want string }{
		{"-0.4,0.3", "-0.4,0.3"},
		{"", ""},
	} {
		w := newWorld(personType)
		w.node.AvatarFilename = "old.jpg"
		w.node.AvatarFocalPoint = "0.9,0.9"
		h := handlerFor(w)

		var body bytes.Buffer
		form := multipart.NewWriter(&body)
		part, _ := form.CreateFormFile("avatar", "upload.jpg")
		part.Write(picture(t, 300, 200))
		if tc.form != "" {
			form.WriteField("focal_point", tc.form)
		}
		form.Close()

		c, rec := request(t, http.MethodPost, ada, ada, "avatar", nil)
		c.Request().Body = httptest.NewRequest(http.MethodPost, "/x/", &body).Body
		c.Request().Header.Set(echo.HeaderContentType, form.FormDataContentType())

		if err := h.EditAvatar(c); err != nil {
			t.Fatal(err)
		}
		if rec.Code != http.StatusCreated {
			t.Fatalf("status = %d", rec.Code)
		}
		if w.node.AvatarFocalPoint != tc.want {
			t.Errorf("form %q: kept %q", tc.form, w.node.AvatarFocalPoint)
		}
	}

	w := newWorld(personType)
	h := handlerFor(w)
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	part, _ := form.CreateFormFile("avatar", "upload.jpg")
	part.Write(picture(t, 300, 200))
	form.WriteField("focal_point", "left")
	form.Close()
	c, rec := request(t, http.MethodPost, ada, ada, "avatar", nil)
	c.Request().Body = httptest.NewRequest(http.MethodPost, "/x/", &body).Body
	c.Request().Header.Set(echo.HeaderContentType, form.FormDataContentType())
	if err := h.EditAvatar(c); err != nil {
		t.Fatal(err)
	}
	if rec.Code != http.StatusBadRequest || len(w.stored) != 0 {
		t.Errorf("a point that is not one: status %d, stored %v", rec.Code, keys(w.stored))
	}
}
