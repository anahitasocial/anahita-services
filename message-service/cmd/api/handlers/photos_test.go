package handlers

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	an_constants "anahita-libs/constants"
	"anahita-libs/crypt"
	an_entities "anahita-libs/data/entities"
	libs_services "anahita-libs/data/services"
	"anahita-libs/images"
	"anahita-libs/servicecalls"
	"anahita-libs/validators"
	"message/constants"
	"message/data/entities"
	"message/data/repositories"
	"message/data/services"
	"message/seal"

	"github.com/go-playground/validator/v10"
	"github.com/labstack/echo/v4"
)

// files is the file service, kept in memory.
type files struct {
	libs_services.FilesGRPCInterface
	kept map[string][]byte
}

func (f *files) Add(req *libs_services.FileAddRequest) (*an_entities.File, error) {
	f.kept[req.Path] = req.Content
	return &an_entities.File{Path: req.Path}, nil
}

func (f *files) Read(req *libs_services.FileReadRequest) (*an_entities.File, error) {
	content, ok := f.kept[req.Path]
	if !ok {
		return nil, sql.ErrNoRows
	}
	return &an_entities.File{Path: req.Path, Content: content}, nil
}

func (f *files) Delete(req *libs_services.FileDeleteRequest) error {
	delete(f.kept, req.Path)
	return nil
}

// photoRows is message_photos, kept in memory.
type photoRows struct {
	repositories.PhotosInterface
	rows map[int64]*entities.Photo
	next int64
}

func (r *photoRows) Add(_ context.Context, p *entities.Photo) (int64, error) {
	r.next++
	p.ID = r.next
	p.CreatedAt = time.Now()
	r.rows[p.ID] = p
	return p.ID, nil
}

func (r *photoRows) Read(_ context.Context, id int64) (*entities.Photo, error) {
	if p, ok := r.rows[id]; ok {
		return p, nil
	}
	return nil, sql.ErrNoRows
}

func (r *photoRows) Unsent(_ context.Context, chatID, by int64, ids []int64) ([]*entities.Photo, error) {
	list := []*entities.Photo{}
	for _, id := range ids {
		if p, ok := r.rows[id]; ok && p.ChatID == chatID && p.AddedBy == by && p.MessageID == 0 {
			list = append(list, p)
		}
	}
	return list, nil
}

func (r *photoRows) Of(_ context.Context, chatID int64, messageIDs []int64) ([]*entities.Photo, error) {
	list := []*entities.Photo{}
	for _, p := range r.rows {
		for _, id := range messageIDs {
			if p.ChatID == chatID && p.MessageID == id {
				list = append(list, p)
			}
		}
	}
	return list, nil
}

func (r *photoRows) Delete(_ context.Context, id int64) error {
	delete(r.rows, id)
	return nil
}

// removable is a chat kept in memory, whose messages one may remove.
type removable struct {
	*stored
	removed map[int64]bool
}

func (s *removable) MessagesIn(_ context.Context, personID, chatID int64, ids []int64) ([]*entities.Message, error) {
	list := []*entities.Message{}
	for _, m := range s.messages {
		for _, id := range ids {
			if m.ID == id && m.ChatID == chatID && !s.removed[m.ID] {
				list = append(list, m)
			}
		}
	}
	return list, nil
}

func jpegPicture(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for x := 0; x < w; x++ {
		img.Set(x, x%h, color.RGBA{R: 200, G: 90, A: 255})
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, nil); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

type photoChat struct {
	env   *Env
	files *files
	rows  *photoRows
	chats *removable
	key   *crypt.DataKey
}

// The people in these tests, from five shows.
const (
	bobbie = int64(31)
	chrisj = int64(32)
	moss   = int64(33)
)

func newPhotoChat(t *testing.T, network string) *photoChat {
	t.Helper()
	server, err := crypt.NewLocalCrypt(strings.Repeat("p", 32))
	if err != nil {
		t.Fatal(err)
	}
	keys := seal.NewKeyring(server)
	sealed, version, key, err := keys.New()
	if err != nil {
		t.Fatal(err)
	}
	c := &entities.Chat{ID: 5, Direct: true, Network: network, SealedKey: sealed, KeyVersion: version,
		Followers: []*entities.Follower{
			{PersonID: bobbie, State: constants.StateAccepted},
			{PersonID: chrisj, State: constants.StateAccepted},
		}}
	f := &files{kept: map[string][]byte{}}
	rows := &photoRows{rows: map[int64]*entities.Photo{}}
	chats := &removable{stored: &stored{c: c}, removed: map[int64]bool{}}
	env := &Env{Chats: chats, Photos: rows, Keys: keys, Srv: &services.Services{FilesGRPC: f},
		API: "https://api.social.example"}
	return &photoChat{env: env, files: f, rows: rows, chats: chats, key: key}
}

func (p *photoChat) add(t *testing.T, by int64, picture []byte) *httptest.ResponseRecorder {
	t.Helper()
	var form bytes.Buffer
	w := multipart.NewWriter(&form)
	part, _ := w.CreateFormFile("photo", "rocinante.jpg")
	_, _ = part.Write(picture)
	_ = w.Close()
	req := httptest.NewRequest(http.MethodPost, "/", &form)
	req.Header.Set("Content-Type", w.FormDataContentType())
	return p.call(by, req, []string{"id"}, []string{"5"}, (&PhotoHandler{Env: p.env}).Add)
}

func (p *photoChat) read(t *testing.T, by, photoID int64, size string) *httptest.ResponseRecorder {
	t.Helper()
	return p.call(by, httptest.NewRequest(http.MethodGet, "/", nil),
		[]string{"id", "photo_id", "size"}, []string{"5", fmt.Sprint(photoID), size}, (&PhotoHandler{Env: p.env}).Read)
}

func (p *photoChat) call(by int64, req *http.Request, names, values []string, handle echo.HandlerFunc) *httptest.ResponseRecorder {
	e := echo.New()
	e.Validator = validators.NewRequestValidator(validator.New())
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)
	c.SetParamNames(names...)
	c.SetParamValues(values...)
	viewer := an_entities.NewViewer()
	viewer.ID = by
	c.Set(an_constants.ViewerContextKey, viewer)
	_ = handle(c)
	return rec
}

// send is the message a photo goes with, kept as MessageHandler.Add
// keeps it.
func (p *photoChat) send(t *testing.T, by, messageID, photoID int64) {
	t.Helper()
	body, err := seal.Seal(p.key, 5, by, entities.Body{Photos: []entities.PhotoRef{{ID: photoID, Description: "Tycho Station"}}})
	if err != nil {
		t.Fatal(err)
	}
	p.chats.messages = append(p.chats.messages, &entities.Message{
		ID: messageID, ChatID: 5, AuthorID: by, Body: body, CreatedAt: time.Now()})
	p.rows.rows[photoID].MessageID = messageID
}

// THE RULE THIS GUARDS: a photo in a message is stored sealed, in every
// size a post's photo has, under its chat's own place: nothing of it in
// the clear in the store.
func TestAPhotoIsStoredSealedInEverySize(t *testing.T) {
	p := newPhotoChat(t, constants.NetworkActivityPub)
	rec := p.add(t, bobbie, jpegPicture(t, 1600, 900))
	if rec.Code != http.StatusCreated {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	var got PhotoResponse
	_ = json.Unmarshal(rec.Body.Bytes(), &got)
	if got.ID != 1 || got.Width != 1600 || got.Height != 900 {
		t.Errorf("answered %+v", got)
	}
	if got.URLs["medium"] != "https://api.social.example/messages/chats/5/photos/1/medium" {
		t.Errorf("medium at %q", got.URLs["medium"])
	}
	if len(p.files.kept) != len(constants.PhotoSizes) {
		t.Fatalf("stored %d files", len(p.files.kept))
	}
	for path, content := range p.files.kept {
		if !strings.HasPrefix(path, "assets/v1/message-service/photos/5/") || !strings.HasSuffix(path, ".sealed") {
			t.Errorf("stored at %s", path)
		}
		if bytes.HasPrefix(content, []byte{0xff, 0xd8}) || bytes.Contains(content, []byte("JFIF")) {
			t.Errorf("%s is in the clear", path)
		}
	}
}

// THE RULE THIS GUARDS: a photo is seen by its sender alone until it is
// sent; then by whoever reads its message, and by nobody who removed it.
func TestAPhotoIsSeenOnlyByWhoMayReadItsMessage(t *testing.T) {
	p := newPhotoChat(t, constants.NetworkActivityPub)
	if rec := p.add(t, bobbie, jpegPicture(t, 800, 600)); rec.Code != http.StatusCreated {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}

	if rec := p.read(t, bobbie, 1, "small"); rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "image/jpeg" ||
		!bytes.HasPrefix(rec.Body.Bytes(), []byte{0xff, 0xd8}) {
		t.Errorf("its sender, before it is sent: %d %q", rec.Code, rec.Header().Get("Content-Type"))
	}
	if rec := p.read(t, chrisj, 1, "small"); rec.Code != http.StatusNotFound {
		t.Errorf("the other, before it is sent: %d", rec.Code)
	}
	if rec := p.read(t, moss, 1, "small"); rec.Code != http.StatusNotFound {
		t.Errorf("somebody not in the chat: %d", rec.Code)
	}

	p.send(t, bobbie, 11, 1)
	rec := p.read(t, chrisj, 1, "large")
	if rec.Code != http.StatusOK || rec.Header().Get("Cache-Control") != "private, max-age=86400" {
		t.Errorf("the other, once sent: %d %q", rec.Code, rec.Header().Get("Cache-Control"))
	}
	if rec := p.read(t, chrisj, 1, "huge"); rec.Code != http.StatusBadRequest {
		t.Errorf("a size there is not: %d", rec.Code)
	}

	p.chats.removed[11] = true
	if rec := p.read(t, chrisj, 1, "large"); rec.Code != http.StatusNotFound {
		t.Errorf("removed by the reader: %d", rec.Code)
	}
}

// THE RULE THIS GUARDS: Bluesky takes no photos in a chat, so none is
// added to one there.
func TestAChatOnBlueskyTakesNoPhotos(t *testing.T) {
	p := newPhotoChat(t, constants.NetworkATProto)
	if rec := p.add(t, bobbie, jpegPicture(t, 400, 300)); rec.Code != http.StatusConflict {
		t.Errorf("%d %s", rec.Code, rec.Body.String())
	}
	if len(p.files.kept) != 0 {
		t.Errorf("stored %d files", len(p.files.kept))
	}
}

// THE RULE THIS GUARDS: a message sends up to four photos, each its
// writer's in that chat and not yet sent, each description at most 1,500
// characters.
func TestAMessageSendsOnlyItsWritersUnsentPhotos(t *testing.T) {
	p := newPhotoChat(t, constants.NetworkActivityPub)
	for i := 0; i < 6; i++ {
		by := bobbie
		if i == 5 {
			by = chrisj
		}
		if rec := p.add(t, by, jpegPicture(t, 200, 100)); rec.Code != http.StatusCreated {
			t.Fatalf("%d %s", rec.Code, rec.Body.String())
		}
	}
	p.send(t, bobbie, 11, 4)
	viewer := an_entities.NewViewer()
	viewer.ID = bobbie
	chat := p.chats.c
	ctx := context.Background()

	refs, refused, err := p.env.photosFor(ctx, chat, viewer, []PhotoField{{ID: 1, Description: "Ceres"}, {ID: 2}})
	if err != nil || refused != "" || len(refs) != 2 || refs[0].Description != "Ceres" {
		t.Errorf("two of hers: %v %q %v", refs, refused, err)
	}
	for name, asked := range map[string][]PhotoField{
		"five":                 {{ID: 1}, {ID: 2}, {ID: 3}, {ID: 5}, {ID: 1}},
		"the same one twice":   {{ID: 1}, {ID: 1}},
		"one sent already":     {{ID: 4}},
		"somebody else's":      {{ID: 6}},
		"one there is not":     {{ID: 99}},
		"too long to describe": {{ID: 1, Description: strings.Repeat("a", 1501)}},
	} {
		if _, refused, _ := p.env.photosFor(ctx, chat, viewer, asked); refused != RefusedPhotos {
			t.Errorf("%s: %q", name, refused)
		}
	}
}

// THE RULE THIS GUARDS: what is nobody's any more is swept, files first:
// a photo whose files could not be removed is kept, to try again.
func TestStalePhotosAreSweptFilesFirst(t *testing.T) {
	p := newPhotoChat(t, constants.NetworkActivityPub)
	for i := 0; i < 2; i++ {
		if rec := p.add(t, bobbie, jpegPicture(t, 200, 100)); rec.Code != http.StatusCreated {
			t.Fatalf("%d", rec.Code)
		}
	}
	stale := &staleRows{photoRows: p.rows}
	failing := map[int64]bool{2: true}
	sweepPhotos(context.Background(), stale, func(photo *entities.Photo) error {
		if failing[photo.ID] {
			return fmt.Errorf("the store did not answer")
		}
		return p.env.deletePhotoFiles(photo)
	})
	if _, ok := p.rows.rows[1]; ok {
		t.Error("photo 1 is still kept")
	}
	if _, ok := p.rows.rows[2]; !ok {
		t.Error("photo 2 was forgotten with its files still there")
	}
	if len(p.files.kept) != len(constants.PhotoSizes) {
		t.Errorf("%d files left, want photo 2's alone", len(p.files.kept))
	}
}

// staleRows calls every photo stale.
type staleRows struct {
	*photoRows
}

func (s *staleRows) Stale(_ context.Context, _ time.Time, limit int) ([]*entities.Photo, error) {
	list := []*entities.Photo{}
	for _, photo := range s.rows {
		list = append(list, photo)
	}
	return list, nil
}

// THE RULE THIS GUARDS: a report keeps its own copy of the photos of the
// messages picked, medium, sealed with a key the server's key opens, so
// that it outlasts the message; the photos around them are only counted.
func TestAReportCopiesThePickedMessagesPhotos(t *testing.T) {
	p := newPhotoChat(t, constants.NetworkActivityPub)
	for i := 0; i < 2; i++ {
		if rec := p.add(t, bobbie, jpegPicture(t, 1600, 1200)); rec.Code != http.StatusCreated {
			t.Fatalf("%d", rec.Code)
		}
	}
	p.send(t, bobbie, 10, 1)
	p.send(t, bobbie, 11, 2)

	h := &InternalHandler{Env: p.env}
	excerpt, status, _ := h.excerpt(context.Background(), servicecalls.MessagesAsked{ReporterID: chrisj, ChatID: 5, MessageIDs: []int64{11}})
	if status != http.StatusOK || len(excerpt.Messages) != 2 {
		t.Fatalf("answered %d, %d messages", status, len(excerpt.Messages))
	}
	before, reported := excerpt.Messages[0], excerpt.Messages[1]
	if len(before.Photos) != 1 || before.Photos[0].Path != "" {
		t.Errorf("the message before: %+v", before.Photos)
	}
	if len(reported.Photos) != 1 || reported.Photos[0].Path == "" || reported.Photos[0].Description != "Tycho Station" {
		t.Fatalf("the message picked: %+v", reported.Photos)
	}
	copied := reported.Photos[0]
	if !strings.HasPrefix(copied.Path, servicecalls.ReportedPhotosPrefix) {
		t.Errorf("copied to %s", copied.Path)
	}

	// Its message and chat gone, the copy is still there, and opens with
	// the server's key alone.
	for path := range p.files.kept {
		if strings.HasPrefix(path, "assets/v1/message-service/") {
			delete(p.files.kept, path)
		}
	}
	server, _ := crypt.NewLocalCrypt(strings.Repeat("p", 32))
	key, err := crypt.OpenDataKey(server, copied.Key)
	if err != nil {
		t.Fatal(err)
	}
	plain, err := key.Open(p.files.kept[copied.Path], servicecalls.ReportedPhotoBound(copied.Path))
	if err != nil || !bytes.HasPrefix(plain, []byte{0xff, 0xd8}) {
		t.Fatalf("opened %d bytes: %v", len(plain), err)
	}
	if w, _, _ := images.Dimensions(plain); w != 1080 {
		t.Errorf("kept %d wide, want the medium size, 1080", w)
	}
	if _, err := key.Open(p.files.kept[copied.Path], servicecalls.ReportedPhotoBound(copied.Path+"x")); err == nil {
		t.Error("opened as another report's")
	}
}

// THE RULE THIS GUARDS: a download holds the photos of one's own
// messages, and of somebody else's only by their choice, as their words;
// never of a message one removed.
func TestADownloadHoldsPhotosByTheMessagesRules(t *testing.T) {
	p := newPhotoChat(t, constants.NetworkActivityPub)
	for _, by := range []int64{bobbie, chrisj} {
		if rec := p.add(t, by, jpegPicture(t, 400, 300)); rec.Code != http.StatusCreated {
			t.Fatalf("%d", rec.Code)
		}
	}
	p.send(t, bobbie, 10, 1)
	p.send(t, chrisj, 11, 2)
	settings := &choices{in: map[int64]bool{}}
	p.env.Settings = settings
	h := &InternalHandler{Env: p.env}
	ask := func(person, photo int64) int {
		rec := httptest.NewRecorder()
		h.chatPhoto(rec, httptest.NewRequest(http.MethodGet,
			fmt.Sprintf("%s?person_id=%d&chat_id=5&photo_id=%d", servicecalls.ChatPhotoPath, person, photo), nil))
		if rec.Code == http.StatusOK && !bytes.HasPrefix(rec.Body.Bytes(), []byte{0xff, 0xd8}) {
			t.Errorf("photo %d for %d: not the photo", photo, person)
		}
		return rec.Code
	}

	if code := ask(bobbie, 1); code != http.StatusOK {
		t.Errorf("her own: %d", code)
	}
	if code := ask(bobbie, 2); code != http.StatusNotFound {
		t.Errorf("Chrisjen's, who did not say so: %d", code)
	}
	settings.in[chrisj] = true
	if code := ask(bobbie, 2); code != http.StatusOK {
		t.Errorf("Chrisjen's, who lets them go: %d", code)
	}
	p.chats.removed[11] = true
	if code := ask(bobbie, 2); code != http.StatusNotFound {
		t.Errorf("one she removed: %d", code)
	}
	if code := ask(moss, 1); code != http.StatusNotFound {
		t.Errorf("somebody not in the chat: %d", code)
	}
}

// THE RULES THIS GUARDS: as a chat becomes a group, a message kept with
// photos is a photo post of its author's, its photos stored opened in
// every size, where photo-service keeps a post's; the topic holds none, so
// a first message's photos are a reply under it; and a photo gone is left
// out.
func TestAKeptMessagesPhotosBecomeAPhotoReply(t *testing.T) {
	p := newPhotoChat(t, constants.NetworkActivityPub)
	for _, by := range []int64{bobbie, chrisj, chrisj} {
		if rec := p.add(t, by, jpegPicture(t, 400, 300)); rec.Code != http.StatusCreated {
			t.Fatalf("%d", rec.Code)
		}
	}
	p.send(t, bobbie, 10, 1)
	p.send(t, chrisj, 11, 2)
	p.send(t, chrisj, 12, 3)
	delete(p.rows.rows, 3)
	at := func(id int64) *entities.Message {
		for _, m := range p.chats.messages {
			if m.ID == id {
				return m
			}
		}
		t.Fatalf("no message %d", id)
		return nil
	}
	list := []keptMessage{
		{message: at(10), photos: []PhotoResponse{{ID: 1, Description: "Tycho Station"}}},
		{message: at(11), body: "The docks", photos: []PhotoResponse{{ID: 2}}},
		{message: at(12), body: "Gone now", photos: []PhotoResponse{{ID: 3}}},
	}

	h := &ChatHandler{Env: p.env}
	photos, stored, err := h.keptPhotos(context.Background(), &entities.Chat{ID: 5, SealedKey: p.chats.stored.c.SealedKey, KeyVersion: p.chats.stored.c.KeyVersion}, list)
	if err != nil {
		t.Fatal(err)
	}
	if len(stored) != 2*len(constants.PhotoSizes) {
		t.Fatalf("%d files stored", len(stored))
	}
	for _, path := range stored {
		if !strings.HasPrefix(path, "assets/v1/photo-service/photo/31/") && !strings.HasPrefix(path, "assets/v1/photo-service/photo/32/") {
			t.Errorf("stored at %s", path)
		}
		if !bytes.HasPrefix(p.files.kept[path], []byte{0xff, 0xd8}) {
			t.Errorf("%s is not an opened JPEG", path)
		}
	}
	first := photos[10]
	if len(first) != 1 || first[0].AltText != "Tycho Station" || first[0].Width != 400 || first[0].Height != 300 || first[0].Mimetype != "image/jpeg" {
		t.Errorf("the first message's photo: %+v", first)
	}
	if len(photos[12]) != 0 {
		t.Error("a photo gone was kept")
	}

	group := &an_entities.AnahitaNode{ID: 90, Name: "Rocinante crew", Type: an_constants.NodeActorGroupEntityType}
	owners := map[int64]*an_entities.AnahitaNode{bobbie: {ID: bobbie, AllowDownload: true}}
	parts, files := keptParts(group, list, photos, owners)
	if len(parts) != 4 {
		t.Fatalf("%d parts", len(parts))
	}
	topic, under, docks, gone := parts[0], parts[1], parts[2], parts[3]
	if topic.Name != "Rocinante crew" || topic.Body != "" || topic.OwnerID != 90 {
		t.Errorf("the topic: %q %q %d", topic.Name, topic.Body, topic.OwnerID)
	}
	if under.Type != an_constants.NodeMediumPhotoEntityType || under.OwnerID != bobbie || !under.AllowDownload || under.Filename != first[0].Filename {
		t.Errorf("the first message's photos under the topic: %+v", under)
	}
	if docks.Type != an_constants.NodeMediumPhotoEntityType || docks.Body != "The docks" || docks.OwnerID != chrisj || docks.AllowDownload {
		t.Errorf("a reply with words and a photo: %+v", docks)
	}
	if gone.Type != an_constants.NodeMediumNoteEntityType || gone.Body != "Gone now" {
		t.Errorf("a message whose photo is gone keeps its words: %+v", gone)
	}
	if len(files) != 2 || len(files[1].Files) != 1 || len(files[2].Files) != 1 || files[0].Files != nil {
		t.Errorf("images by place: %+v", files)
	}

	// Words alone, as before photos: a topic and a note.
	plain, none := keptParts(group, []keptMessage{{message: at(10), body: "Hello"}, {message: at(11), body: "Hi"}}, nil, nil)
	if len(plain) != 2 || plain[0].Body != "Hello" || plain[1].Type != an_constants.NodeMediumNoteEntityType || len(none) != 0 {
		t.Errorf("words alone: %d parts, %d with images", len(plain), len(none))
	}
}

// What a message from the fediverse needs of the fakes: messages written,
// sealed again and deleted; photos named a message's, and their tokens.
func (s *removable) AddMessage(_ context.Context, m *entities.Message) (int64, error) {
	m.ID = int64(100 + len(s.messages))
	m.CreatedAt = time.Now()
	s.messages = append(s.messages, m)
	return m.ID, nil
}

func (s *removable) DeleteMessage(_ context.Context, m *entities.Message) error {
	for i, each := range s.messages {
		if each.ID == m.ID {
			s.messages = append(s.messages[:i], s.messages[i+1:]...)
			break
		}
	}
	return nil
}

func (s *removable) EditBody(_ context.Context, id int64, body []byte) error {
	for _, m := range s.messages {
		if m.ID == id {
			m.Body = body
		}
	}
	return nil
}

func (r *photoRows) Attach(_ context.Context, chatID, by, messageID int64, ids []int64) error {
	for _, id := range ids {
		p, ok := r.rows[id]
		if !ok || p.ChatID != chatID || p.AddedBy != by || p.MessageID != 0 {
			return repositories.ErrPhotoTaken
		}
	}
	for _, id := range ids {
		r.rows[id].MessageID = messageID
	}
	return nil
}

func (r *photoRows) EditToken(_ context.Context, id int64, token string) error {
	if p, ok := r.rows[id]; ok && p.Token == "" {
		p.Token = token
	}
	return nil
}

func (r *photoRows) ByToken(_ context.Context, token string) (*entities.Photo, error) {
	for _, p := range r.rows {
		if p.Token == token {
			return p, nil
		}
	}
	return nil, sql.ErrNoRows
}

// withSomebodyElsewhere makes Chrisjen somebody on another server, and the
// chat one of several, as a chat with the fediverse is.
func (p *photoChat) withSomebodyElsewhere() {
	p.chats.stored.c.Direct = false
	p.chats.stored.c.Network = constants.NetworkActivityPub
	p.chats.stored.c.Followers[1].Remote = true
}

// THE RULES THIS GUARDS: a photo of a message going to other servers is
// named there by a token made once; that token answers the photo, opened,
// while its message is, and nothing after.
func TestAMessageGoingOutNamesItsPhotosByAToken(t *testing.T) {
	p := newPhotoChat(t, constants.NetworkActivityPub)
	p.withSomebodyElsewhere()
	if rec := p.add(t, bobbie, jpegPicture(t, 400, 300)); rec.Code != http.StatusCreated {
		t.Fatalf("%d", rec.Code)
	}
	p.send(t, bobbie, 10, 1)
	h := &InternalHandler{Env: p.env}

	outgoing := func() servicecalls.OutgoingMessage {
		rec := httptest.NewRecorder()
		h.outgoing(rec, httptest.NewRequest(http.MethodGet, servicecalls.OutgoingMessagesPath+"?message=10", nil))
		var m servicecalls.OutgoingMessage
		if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &m) != nil {
			t.Fatalf("%d %s", rec.Code, rec.Body)
		}
		return m
	}
	first := outgoing()
	if len(first.Photos) != 1 || len(first.Photos[0].Token) != 64 || first.Photos[0].Description != "Tycho Station" ||
		first.Photos[0].Width != 400 || first.Photos[0].Mimetype != "image/jpeg" {
		t.Fatalf("photos %+v", first.Photos)
	}
	if again := outgoing(); again.Photos[0].Token != first.Photos[0].Token {
		t.Error("a new token each time")
	}

	ask := func(token string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		h.messagePhoto(rec, httptest.NewRequest(http.MethodGet, servicecalls.MessagePhotoPath+"?token="+token, nil))
		return rec
	}
	token := first.Photos[0].Token
	if rec := ask(token); rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "image/jpeg" ||
		!bytes.HasPrefix(rec.Body.Bytes(), []byte{0xff, 0xd8}) {
		t.Errorf("by its token: %d %q", rec.Code, rec.Header().Get("Content-Type"))
	}
	if rec := ask(strings.Repeat("a", 64)); rec.Code != http.StatusNotFound {
		t.Errorf("another token: %d", rec.Code)
	}
	p.chats.messages = nil
	if rec := ask(token); rec.Code != http.StatusNotFound {
		t.Errorf("its message gone: %d", rec.Code)
	}
}

// THE RULES THIS GUARDS: the photos of a message from elsewhere are made
// and sealed in its chat as one sent here, sent with it, in their order,
// with their descriptions; a message of photos alone is taken; one that
// is not a photo is left out.
func TestAMessageFromElsewhereKeepsItsPhotos(t *testing.T) {
	p := newPhotoChat(t, constants.NetworkActivityPub)
	p.withSomebodyElsewhere()
	h := &InternalHandler{Env: p.env}
	message := servicecalls.RemoteMessage{AuthorID: chrisj, ChatID: 5, Photos: []servicecalls.RemotePhoto{
		{Content: jpegPicture(t, 600, 400), Description: "Ceres"},
		{Content: []byte("not a picture")},
		{Content: jpegPicture(t, 300, 600)},
	}}
	body, _ := json.Marshal(message)
	rec := httptest.NewRecorder()
	h.remoteAdd(rec, httptest.NewRequest(http.MethodPost, servicecalls.RemoteMessagesPath, bytes.NewReader(body)))
	var received servicecalls.ReceivedMessage
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &received) != nil {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	m, _ := p.chats.Message(context.Background(), received.ID)
	opened, err := seal.Open(p.key, m)
	if err != nil {
		t.Fatal(err)
	}
	if opened.Text != "" || len(opened.Photos) != 2 || opened.Photos[0].Description != "Ceres" {
		t.Fatalf("the message: %+v", opened)
	}
	for i, ref := range opened.Photos {
		photo := p.rows.rows[ref.ID]
		if photo == nil || photo.MessageID != received.ID || photo.AddedBy != chrisj {
			t.Errorf("photo %d: %+v", i, photo)
		}
	}
	if p.rows.rows[opened.Photos[1].ID].Height != 600 {
		t.Error("not in their order")
	}
	if len(p.files.kept) != 2*len(constants.PhotoSizes) {
		t.Errorf("%d files stored", len(p.files.kept))
	}
}

// A chat begun from elsewhere has its first message's photos once it is
// there: the message is sealed again, with them.
func TestTheFirstMessageOfAChatBegunElsewhereHasItsPhotos(t *testing.T) {
	p := newPhotoChat(t, constants.NetworkActivityPub)
	p.withSomebodyElsewhere()
	h := &InternalHandler{Env: p.env}
	id, err := h.write(context.Background(), p.chats.stored.c, chrisj, entities.Body{Text: "From Tycho"})
	if err != nil {
		t.Fatal(err)
	}
	h.photosOfFirst(context.Background(), servicecalls.ReceivedMessage{ID: id, ChatID: 5}, chrisj, "From Tycho",
		[]servicecalls.RemotePhoto{{Content: jpegPicture(t, 400, 300), Description: "The ring"}}, nil)
	m, _ := p.chats.Message(context.Background(), id)
	opened, err := seal.Open(p.key, m)
	if err != nil {
		t.Fatal(err)
	}
	if opened.Text != "From Tycho" || len(opened.Photos) != 1 || opened.Photos[0].Description != "The ring" ||
		p.rows.rows[opened.Photos[0].ID].MessageID != id {
		t.Errorf("the first message: %+v", opened)
	}
}
