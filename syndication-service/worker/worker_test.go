package worker

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"syndication/data/repositories"
	"syndication/feeds"

	an_const "anahita-libs/constants"
	"anahita-libs/data/entities"
	"anahita-libs/domains"
	"anahita-libs/linkpreviews"
)

var start = time.Date(2026, 10, 16, 12, 0, 0, 0, time.UTC)

type memChannels struct {
	repositories.ChannelsInterface
	due      *repositories.Due
	read     *repositories.Read
	failures int
	nextAt   time.Time
	paused   string
	resumed  []int64
	pausedOn []int64
	hub      string
	hubAgain time.Time
	// The channels reading a feed, whose proof may be a file.
	withFeed map[int64]bool
}

func (m *memChannels) Of(_ context.Context, id int64) (*repositories.Shown, error) {
	if m.withFeed[id] {
		return &repositories.Shown{State: repositories.StateActive}, nil
	}
	return nil, repositories.ErrNotFound
}

func (m *memChannels) Claim(context.Context) (*repositories.Due, error) {
	due := m.due
	m.due = nil
	return due, nil
}
func (m *memChannels) Read(_ context.Context, _ int64, r repositories.Read) error {
	m.read = &r
	return nil
}
func (m *memChannels) Failed(_ context.Context, _ int64, failures int, next time.Time, _ string) error {
	m.failures, m.nextAt = failures, next
	return nil
}
func (m *memChannels) Pause(_ context.Context, _ int64, why string) error {
	m.paused = why
	return nil
}
func (m *memChannels) PauseForProof(_ context.Context, id int64) error {
	m.pausedOn = append(m.pausedOn, id)
	return nil
}
func (m *memChannels) PausedFor(context.Context, string, int) ([]int64, error) {
	return []int64{900}, nil
}
func (m *memChannels) Resume(_ context.Context, id int64) error {
	m.resumed = append(m.resumed, id)
	return nil
}
func (m *memChannels) Hub(_ context.Context, _ int64, hub string, again time.Time) error {
	m.hub, m.hubAgain = hub, again
	return nil
}
func (m *memChannels) ResumeAfterProof(_ context.Context, id int64) error {
	m.resumed = append(m.resumed, id)
	return nil
}

type memItems struct {
	repositories.ItemsInterface
	kept map[string]repositories.Known
}

func (m *memItems) Known(_ context.Context, _ int64, keys []string) (map[string]repositories.Known, error) {
	known := map[string]repositories.Known{}
	for _, key := range keys {
		if item, ok := m.kept[key]; ok {
			known[key] = item
		}
	}
	return known, nil
}
func (m *memItems) AddWaiting(_ context.Context, _ int64, items []repositories.ItemSeenAs) error {
	for _, item := range items {
		if _, ok := m.kept[item.Key]; !ok {
			m.kept[item.Key] = repositories.Known{State: repositories.ItemWaiting, ContentHash: item.ContentHash}
		}
	}
	return nil
}
func (m *memItems) Posted(_ context.Context, _ int64, key string, nodeID int64) error {
	item := m.kept[key]
	item.State, item.NodeID = repositories.ItemPosted, nodeID
	m.kept[key] = item
	return nil
}
func (m *memItems) Waiting(context.Context, int64) (int, error) {
	n := 0
	for _, item := range m.kept {
		if item.State == repositories.ItemWaiting {
			n++
		}
	}
	return n, nil
}
func (m *memItems) Changed(_ context.Context, _ int64, key, hash string) error {
	item := m.kept[key]
	item.ContentHash = hash
	m.kept[key] = item
	return nil
}

type memFeed struct {
	items []feeds.Item
	err   error
	hub   string
	// The feed's ETag: a read sending it is answered "not changed".
	etag string
}

func (m *memFeed) Read(_ context.Context, _ string, etag, _ string) (*feeds.Read, error) {
	if m.err != nil {
		return nil, m.err
	}
	if m.etag != "" && etag == m.etag {
		return &feeds.Read{NotModified: true, ETag: etag}, nil
	}
	return &feeds.Read{ETag: `"v2"`, Items: m.items, Hub: m.hub, Self: "https://example.com/feed/"}, nil
}

type memGraph struct {
	channel *entities.AnahitaNode
	posted  []*entities.AnahitaNode
	edited  []*entities.AnahitaNode
	poster  int64
	// Each change of a profile's mark: "<id> <domain> <reason>".
	marks []string
}

func (m *memGraph) ProofLooked(id int64, domain, reason string) error {
	m.marks = append(m.marks, fmt.Sprintf("%d %s %s", id, domain, reason))
	return nil
}

func (m *memGraph) Channel(int64) (*entities.AnahitaNode, error) { return m.channel, nil }
func (m *memGraph) FirstAdmin(int64) (int64, error)              { return 7, nil }
func (m *memGraph) Post(a *entities.AnahitaNode, v *entities.Viewer) (*entities.AnahitaNode, error) {
	a.ID = int64(1000 + len(m.posted))
	m.posted = append(m.posted, a)
	m.poster = v.ID
	return a, nil
}
func (m *memGraph) Read(id int64, _ *entities.Viewer) (*entities.AnahitaNode, error) {
	for _, a := range m.posted {
		if a.ID == id {
			copied := *a
			return &copied, nil
		}
	}
	return nil, errors.New("not found")
}
func (m *memGraph) Edit(a *entities.AnahitaNode, _ *entities.Viewer) (*entities.AnahitaNode, error) {
	m.edited = append(m.edited, a)
	return a, nil
}

type memCards struct{}

func (memCards) Preview(_ context.Context, address string) *linkpreviews.Preview {
	return &linkpreviews.Preview{URL: address, Title: "The original", Status: linkpreviews.StatusOK}
}

type fixture struct {
	w        *Worker
	channels *memChannels
	items    *memItems
	feed     *memFeed
	graph    *memGraph
	clock    time.Time
}

func newFixture() *fixture {
	channel := entities.NewAnahitaNode()
	channel.ID, channel.Type, channel.Enabled = 900, an_const.NodeActorChannelEntityType, true
	f := &fixture{
		channels: &memChannels{},
		items:    &memItems{kept: map[string]repositories.Known{}},
		feed:     &memFeed{},
		graph:    &memGraph{channel: channel},
		clock:    start,
	}
	f.w = &Worker{
		Channels: f.channels, Items: f.items, Feeds: f.feed, Graph: f.graph, Cards: memCards{},
		Now: func() time.Time { return f.clock },
	}
	return f
}

// round reads the feed once, as it would be when due, carrying over what
// the last round kept of the hour.
func (f *fixture) round(t *testing.T) {
	t.Helper()
	due := &repositories.Due{NodeID: 900, FeedURL: "https://example.com/feed.xml"}
	if f.channels.read != nil {
		due.HourPosts, due.HourBeganAt = f.channels.read.HourPosts, f.channels.read.HourBeganAt
	}
	f.channels.due = due
	if did, err := f.w.Once(context.Background()); !did || err != nil {
		t.Fatalf("a round: %v, %v", did, err)
	}
}

func item(n int) feeds.Item {
	return feeds.Item{
		Key:       fmt.Sprintf("key-%d", n),
		Title:     fmt.Sprintf("Post %d", n),
		Excerpt:   fmt.Sprintf("What post %d says.", n),
		Link:      fmt.Sprintf("https://example.com/%d", n),
		Tags:      []string{"Gardens", "OpenScience"},
		Published: start.Add(time.Duration(-n) * time.Hour),
	}
}

func TestANewItemIsPostedAsANoteOfTheChannel(t *testing.T) {
	f := newFixture()
	f.items.kept["key-1"] = repositories.Known{State: repositories.ItemSeen}
	f.feed.items = []feeds.Item{item(1), item(2)}

	f.round(t)

	if len(f.graph.posted) != 1 {
		t.Fatalf("posted %d: what was seen when the Channel was made is never posted", len(f.graph.posted))
	}
	a := f.graph.posted[0]
	if a.Type != an_const.NodeMediumNoteEntityType || a.Service != an_const.TextService ||
		a.OwnerID != 900 || a.OwnerType != an_const.NodeActorChannelEntityType ||
		a.CreatedBy != 900 || a.ModifiedBy != 7 || f.graph.poster != 7 || a.Access != an_const.AnahitaAccessPublic {
		t.Errorf("the note: %+v", a)
	}
	if a.Name != "" || a.Body != "**Post 2**\n\nWhat post 2 says.\n\nhttps://example.com/2\n\n#Gardens #OpenScience" {
		t.Errorf("it says %q: %q", a.Name, a.Body)
	}
	if !strings.Contains(string(a.Meta), `"link_preview"`) {
		t.Errorf("a note's one card: %s", a.Meta)
	}
	if !a.CreatedAt.Equal(start.Add(-2*time.Hour)) || !strings.Contains(string(a.Meta), "The original") || !strings.Contains(string(a.Meta), `"written_by":7`) {
		t.Errorf("its date %v, its card %s", a.CreatedAt, a.Meta)
	}
	if f.items.kept["key-2"].State != repositories.ItemPosted || f.items.kept["key-2"].NodeID != a.ID {
		t.Errorf("the item: %+v", f.items.kept["key-2"])
	}
	if f.channels.read == nil || f.channels.read.ETag != `"v2"` || !f.channels.read.NextReadAt.Equal(start.Add(DefaultReadEvery)) {
		t.Errorf("kept: %+v", f.channels.read)
	}

	f.round(t)
	if len(f.graph.posted) != 1 {
		t.Errorf("an item was posted twice")
	}
}

func TestNoMoreThanTheCapAreMadeInAnHour(t *testing.T) {
	f := newFixture()
	for n := 1; n <= 12; n++ {
		f.feed.items = append(f.feed.items, item(n))
	}

	f.round(t)
	if len(f.graph.posted) != DefaultHourlyCap {
		t.Fatalf("posted %d in the first hour", len(f.graph.posted))
	}
	if !strings.HasPrefix(f.graph.posted[0].Body, "**Post 12**") {
		t.Errorf("the oldest first: %s", f.graph.posted[0].Body)
	}

	f.clock = start.Add(30 * time.Minute)
	f.round(t)
	if len(f.graph.posted) != DefaultHourlyCap {
		t.Errorf("posted more in the same hour: %d", len(f.graph.posted))
	}

	f.clock = start.Add(61 * time.Minute)
	f.round(t)
	if len(f.graph.posted) != 12 {
		t.Errorf("what waited was not posted the next hour: %d", len(f.graph.posted))
	}
}

func TestAChangedItemChangesItsNote(t *testing.T) {
	f := newFixture()
	f.feed.items = []feeds.Item{item(1)}
	f.round(t)

	changed := item(1)
	changed.Title = "Post 1, corrected"
	f.feed.items = []feeds.Item{changed}
	f.round(t)

	if len(f.graph.posted) != 1 || len(f.graph.edited) != 1 || !strings.HasPrefix(f.graph.edited[0].Body, "**Post 1, corrected**") {
		t.Errorf("posted %d, edited %+v", len(f.graph.posted), f.graph.edited)
	}
}

func TestAFeedThatFailsIsAskedLessOften(t *testing.T) {
	f := newFixture()
	f.feed.err = errors.New("answered 503")

	f.channels.due = &repositories.Due{NodeID: 900, Failures: 2}
	_, _ = f.w.Once(context.Background())
	if f.channels.failures != 3 || !f.channels.nextAt.Equal(start.Add(time.Hour)) {
		t.Errorf("after the third failure: %d, next at %v", f.channels.failures, f.channels.nextAt)
	}

	f.channels.due = &repositories.Due{NodeID: 900, Failures: 20}
	_, _ = f.w.Once(context.Background())
	if !f.channels.nextAt.Equal(start.Add(longestWait)) {
		t.Errorf("never less than once a day: next at %v", f.channels.nextAt)
	}
}

func TestAChannelSwitchedOffOrDeletedIsPaused(t *testing.T) {
	deleted := start
	for why, change := range map[string]func(*entities.AnahitaNode){
		"switched off": func(p *entities.AnahitaNode) { p.Enabled = false },
		"deleted":      func(p *entities.AnahitaNode) { p.DeletedAt = &deleted },
		"archived":     func(p *entities.AnahitaNode) { p.ArchivedAt = &deleted },
	} {
		f := newFixture()
		change(f.graph.channel)
		f.feed.items = []feeds.Item{item(1)}
		f.round(t)
		if f.channels.paused != repositories.PausedProfileGone || len(f.graph.posted) != 0 {
			t.Errorf("%s: paused %q, posted %d", why, f.channels.paused, len(f.graph.posted))
		}
	}
}

type memDomains struct {
	repositories.DomainsInterface
	due     []*repositories.Domain
	since   time.Time
	proved  []int64
	failing []int64
}

func (m *memDomains) Due(context.Context, int) ([]*repositories.Domain, error) { return m.due, nil }
func (m *memDomains) Proved(_ context.Context, id int64, _ string) error {
	m.proved = append(m.proved, id)
	return nil
}
func (m *memDomains) Failing(_ context.Context, id int64) (time.Time, error) {
	m.failing = append(m.failing, id)
	return m.since, nil
}

// tokens is where each domain's token is: "dns", "file", or nowhere.
type tokens map[string]string

func (t tokens) Check(_ context.Context, site domains.Site, _ string) (string, error) {
	if t[site.Domain] != "" {
		return t[site.Domain], nil
	}
	return "", domains.ErrNotFound
}

func (t tokens) CheckRecord(_ context.Context, site domains.Site, _ string) error {
	if t[site.Domain] == domains.MethodDNS {
		return nil
	}
	return domains.ErrNotFound
}

func TestAProofGoneAWeekPausesItsChannels(t *testing.T) {
	f := newFixture()
	failed := start.Add(-2 * 24 * time.Hour)
	d := &memDomains{
		due: []*repositories.Domain{
			{ID: 1, Domain: "kept.example"},
			{ID: 2, Domain: "back.example", FailingSince: &failed},
			{ID: 3, Domain: "gone.example"},
		},
		since: start.Add(-8 * 24 * time.Hour),
	}
	f.w.Domains, f.w.Checker = d, tokens{"kept.example": "dns", "back.example": "dns"}

	f.w.CheckProofs(context.Background())

	if fmt.Sprint(d.proved) != "[1 2]" || fmt.Sprint(d.failing) != "[3]" {
		t.Errorf("proved %v, failing %v", d.proved, d.failing)
	}
	if fmt.Sprint(f.channels.resumed) != "[2]" || fmt.Sprint(f.channels.pausedOn) != "[3]" {
		t.Errorf("resumed %v, paused %v", f.channels.resumed, f.channels.pausedOn)
	}

	d.since, f.channels.pausedOn = start.Add(-3*24*time.Hour), nil
	d.due = d.due[2:]
	f.w.CheckProofs(context.Background())
	if len(f.channels.pausedOn) != 0 {
		t.Errorf("paused after three days")
	}
}

func TestAFeedsHubIsAskedToCallBack(t *testing.T) {
	f := newFixture()
	f.feed.hub = "https://hub.example/"
	var asked []string
	f.w.Subscribe = func(_ context.Context, hub, topic, callback string) error {
		asked = append(asked, hub+" "+topic+" "+callback)
		return nil
	}
	f.w.Callback = func(id int64) string { return fmt.Sprintf("https://api.example.org/channels/_websub/%d/sig", id) }

	f.round(t)
	if len(asked) != 1 || asked[0] != "https://hub.example/ https://example.com/feed/ https://api.example.org/channels/_websub/900/sig" {
		t.Fatalf("asked %v", asked)
	}
	if f.channels.hub != "https://hub.example/" || !f.channels.hubAgain.Equal(start.Add(48*time.Hour)) {
		t.Errorf("kept %q until %v", f.channels.hub, f.channels.hubAgain)
	}

	// Asked, and checked until ten days on: not asked again for nine.
	until := start.Add(10 * 24 * time.Hour)
	f.channels.due = &repositories.Due{NodeID: 900, HubURL: "https://hub.example/", HubUntil: &until}
	_, _ = f.w.Once(context.Background())
	if len(asked) != 1 {
		t.Errorf("asked again: %v", asked)
	}

	// Where no hub could call back, none is asked.
	f.w.Callback = nil
	f.channels.due = &repositories.Due{NodeID: 900}
	_, _ = f.w.Once(context.Background())
	if len(asked) != 1 {
		t.Errorf("asked with nowhere to call back")
	}
}

func TestAChannelBackIsStartedAgain(t *testing.T) {
	f := newFixture()
	f.graph.channel.Enabled = false
	f.w.CheckProfiles(context.Background())
	if len(f.channels.resumed) != 0 {
		t.Fatal("started again while still switched off")
	}
	f.graph.channel.Enabled = true
	f.w.CheckProfiles(context.Background())
	if fmt.Sprint(f.channels.resumed) != "[900]" {
		t.Errorf("resumed %v", f.channels.resumed)
	}
}

func TestWhatASiteWritesIsKeptAsWritten(t *testing.T) {
	it := item(1)
	it.Title = "Notes on *bold* claims_and #tags"
	it.Excerpt = "See [this] `code`"
	got := ContentOf(it)
	if !strings.HasPrefix(got, `**Notes on \*bold\* claims\_and \#tags**`) || !strings.Contains(got, "See \\[this] \\`code\\`") {
		t.Errorf("content %q", got)
	}
}

func TestWhatWaitsIsPostedThoughTheFeedHasNotChanged(t *testing.T) {
	f := newFixture()
	for n := 1; n <= 12; n++ {
		f.feed.items = append(f.feed.items, item(n))
	}
	f.feed.etag = `"v2"`
	f.round(t)

	// The next hour, the feed unchanged: the two held back are posted all
	// the same.
	f.clock = start.Add(61 * time.Minute)
	due := &repositories.Due{NodeID: 900, ETag: `"v2"`, HourPosts: f.channels.read.HourPosts, HourBeganAt: f.channels.read.HourBeganAt}
	f.channels.due = due
	if _, err := f.w.Once(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(f.graph.posted) != 12 {
		t.Errorf("posted %d: what waited stayed waiting while the feed was unchanged", len(f.graph.posted))
	}
}

func TestAProfilesMarkLapsesAndComesBack(t *testing.T) {
	f := newFixture()
	failed := start.Add(-2 * 24 * time.Hour)
	f.channels.withFeed = map[int64]bool{900: true}
	d := &memDomains{
		due: []*repositories.Domain{
			// A person's, gone a week: the mark comes off.
			{ID: 1, Domain: "tycho.example", ProfileID: 5},
			// A person's, found again: the mark comes back.
			{ID: 2, Domain: "ceres.example", ProfileID: 6, FailingSince: &failed},
			// A person's by a file: not a profile's proof.
			{ID: 3, Domain: "eros.example", ProfileID: 7},
			// A channel's feed's site, by a file: holds.
			{ID: 4, Domain: "example.com", ProfileID: 900},
		},
		since: start.Add(-8 * 24 * time.Hour),
	}
	f.w.Domains = d
	f.w.Checker = tokens{"ceres.example": "dns", "eros.example": "file", "example.com": "file"}

	f.w.CheckProofs(context.Background())

	if fmt.Sprint(d.proved) != "[2 4]" || fmt.Sprint(d.failing) != "[1 3]" {
		t.Errorf("proved %v, failing %v", d.proved, d.failing)
	}
	want := "[5 tycho.example lapsed 6 ceres.example found_again 7 eros.example lapsed]"
	if fmt.Sprint(f.graph.marks) != want {
		t.Errorf("marks %v, want %v", f.graph.marks, want)
	}
}
