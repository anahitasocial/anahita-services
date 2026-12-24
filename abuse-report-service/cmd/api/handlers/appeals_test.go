package handlers

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"abusereport/constants"
	"abusereport/data/entities"
	"abusereport/data/repositories"
	"abusereport/responses"

	libs_constants "anahita-libs/constants"
	libs_entities "anahita-libs/data/entities"
	libs_services "anahita-libs/data/services"
	"anahita-libs/event"
	"anahita-libs/moderation"
	libs_responses "anahita-libs/responses"
)

// fakeAppeals keeps decisions and appeals in memory, one appeal a decision.
type fakeAppeals struct {
	decisions map[int64]*entities.Decision
	appeals   map[int64]*entities.Appeal
	admins    int
}

func newFakeAppeals() *fakeAppeals {
	return &fakeAppeals{decisions: map[int64]*entities.Decision{}, appeals: map[int64]*entities.Appeal{}, admins: 1}
}

func (f *fakeAppeals) decide(id, by int64, action, targetType string, targetID, subjectID int64, at time.Time) {
	f.decisions[id] = &entities.Decision{
		ID: id, ActorID: by, Action: action, TargetType: targetType, TargetID: targetID,
		TargetName: "it", SubjectID: subjectID, Details: `{"reason":"Off topic","rule":"Be kind"}`,
		CreatedAt: at,
	}
}

func (f *fakeAppeals) withAppeal(d *entities.Decision) *entities.Decision {
	copied := *d
	for _, a := range f.appeals {
		if a.LogID == d.ID {
			kept := *a
			copied.Appeal = &kept
		}
	}
	return &copied
}

func (f *fakeAppeals) Decision(logID int64) (*entities.Decision, error) {
	d, ok := f.decisions[logID]
	if !ok || !moderation.Appealable(d.Action) {
		return nil, sql.ErrNoRows
	}
	return f.withAppeal(d), nil
}

func (f *fakeAppeals) Decisions(personID int64, profileIDs []int64, limit, offset uint64) ([]*entities.Decision, uint64, error) {
	var list []*entities.Decision
	for _, d := range f.decisions {
		mine := d.SubjectID == personID && !isProfile(d.TargetType)
		if mine || slices.Contains(profileIDs, d.TargetID) {
			list = append(list, f.withAppeal(d))
		}
	}
	slices.SortFunc(list, func(a, b *entities.Decision) int { return int(b.ID - a.ID) })
	return list, uint64(len(list)), nil
}

func (f *fakeAppeals) DecidedProfiles() ([]int64, error) {
	var ids []int64
	for _, d := range f.decisions {
		if isProfile(d.TargetType) {
			ids = append(ids, d.TargetID)
		}
	}
	return ids, nil
}

func (f *fakeAppeals) Add(appeal entities.Appeal) (int64, error) {
	for _, a := range f.appeals {
		if a.LogID == appeal.LogID {
			return 0, repositories.ErrAppealed
		}
	}
	appeal.ID = int64(len(f.appeals) + 1)
	appeal.Status = constants.AppealStatusOpen
	appeal.CreatedAt = time.Now()
	f.appeals[appeal.ID] = &appeal
	return appeal.ID, nil
}

func (f *fakeAppeals) Browse(status string, limit, offset uint64) ([]*entities.Appeal, error) {
	var list []*entities.Appeal
	for _, a := range f.appeals {
		if a.Status == status {
			list = append(list, f.read(a))
		}
	}
	return list, nil
}

func (f *fakeAppeals) Count(status string) (uint64, error) {
	list, _ := f.Browse(status, 0, 0)
	return uint64(len(list)), nil
}

func (f *fakeAppeals) read(a *entities.Appeal) *entities.Appeal {
	kept := *a
	d := *f.decisions[a.LogID]
	kept.Decision = &d
	return &kept
}

func (f *fakeAppeals) Read(id int64) (*entities.Appeal, error) {
	a, ok := f.appeals[id]
	if !ok {
		return nil, sql.ErrNoRows
	}
	return f.read(a), nil
}

func (f *fakeAppeals) Reject(id, decidedBy int64, note string) (bool, error) {
	a, ok := f.appeals[id]
	if !ok || a.Status != constants.AppealStatusOpen {
		return false, nil
	}
	now := time.Now()
	a.Status, a.DecidedBy, a.DecidedAt, a.Note = constants.AppealStatusRejected, decidedBy, &now, note
	return true, nil
}

func (f *fakeAppeals) Accept(id, decidedBy int64, note string) (bool, error) {
	a, ok := f.appeals[id]
	if !ok || a.Status != constants.AppealStatusOpen {
		return false, nil
	}
	now := time.Now()
	a.Status, a.DecidedBy, a.DecidedAt, a.Note = constants.AppealStatusAccepted, decidedBy, &now, note
	return true, nil
}

// fakeMedia shows held posts again and takes warnings off.
type fakeMedia struct {
	libs_services.MediaGRPCInterface
	nodes  map[int64]*libs_entities.AnahitaNode
	gone   map[int64]bool
	undone []string
}

func (f *fakeMedia) Release(id int64, viewer *libs_entities.Viewer) (bool, error) {
	if f.gone[id] {
		return false, nil
	}
	f.undone = append(f.undone, fmt.Sprintf("released %d", id))
	return true, nil
}

func (f *fakeMedia) Read(id int64, viewer *libs_entities.Viewer) (*libs_entities.AnahitaNode, error) {
	if f.gone[id] {
		return nil, sql.ErrNoRows
	}
	return f.nodes[id], nil
}

func (f *fakeMedia) Edit(item *libs_entities.AnahitaNode, viewer *libs_entities.Viewer) (*libs_entities.AnahitaNode, error) {
	f.undone = append(f.undone, fmt.Sprintf("warning %q on %d", item.Warning, item.ID))
	return item, nil
}

func (f *fakeAppeals) OtherAdministrators(exceptID int64) (int, error) {
	return f.admins, nil
}

// toldOf keeps the events published.
type toldOf struct {
	events []*event.EventPayload
}

func (t *toldOf) Publish(payload *event.EventPayload, routingKey string) error {
	t.events = append(t.events, payload)
	return nil
}

const (
	person    = libs_constants.NodeActorPersonEntityType
	groupType = "node.actor.group-service.group.v1"
	note      = "node.medium.text-service.note.v1"
)

// otherModeratorID is a second administrator.
const otherModeratorID = int64(10)

func (f *fixture) appeal(viewer *libs_entities.Viewer, logID int64, text string) int {
	f.t.Helper()
	body, _ := json.Marshal(map[string]any{"log_id": logID, "text": text})
	return f.call(http.MethodPost, "/abuse-reports/appeals", string(body), viewer, nil, f.h.Appeals.Add).Code
}

func (f *fixture) refusal(viewer *libs_entities.Viewer, logID int64, text string) string {
	f.t.Helper()
	body, _ := json.Marshal(map[string]any{"log_id": logID, "text": text})
	rec := f.call(http.MethodPost, "/abuse-reports/appeals", string(body), viewer, nil, f.h.Appeals.Add)
	var refusal libs_responses.Refusal
	_ = json.Unmarshal(rec.Body.Bytes(), &refusal)
	return fmt.Sprintf("%d %s", rec.Code, refusal.Error)
}

// The person a decision is about appeals it, once, in time; nobody else
// can, and an action that is not a decision cannot be.
func TestAppealingADecision(t *testing.T) {
	f := newFixture(t)
	now := time.Now()
	f.appeals.decide(1, moderatorID, moderation.PostDeleted, note, noteID, adaID, now)
	f.appeals.decide(2, moderatorID, moderation.WarningSet, note, noteID, adaID, now.AddDate(0, 0, -21))
	f.appeals.decide(3, moderatorID, moderation.RemovedAsSpam, person, adaID, adaID, now)

	if got := f.refusal(member(graceID), 1, "Not mine to lose"); got != "404 " {
		t.Errorf("somebody else: %s", got)
	}
	if got := f.refusal(member(adaID), 3, "Not spam"); got != "404 " {
		t.Errorf("removal as spam: %s", got)
	}
	if got := f.refusal(member(adaID), 2, "Too late?"); got != "400 appeal_closed" {
		t.Errorf("past APPEAL_DAYS: %s", got)
	}
	if got := f.refusal(member(adaID), 1, "   "); got != "400 " {
		t.Errorf("no words: %s", got)
	}
	if got := f.refusal(member(adaID), 1, strings.Repeat("a", 1001)); got != "400 " {
		t.Errorf("too long: %s", got)
	}
	if got := f.appeal(member(adaID), 1, "It was on topic"); got != http.StatusCreated {
		t.Fatalf("appeal: %d", got)
	}
	if got := f.refusal(member(adaID), 1, "Again"); got != "409 appealed_already" {
		t.Errorf("twice: %s", got)
	}
}

// A group's decision is its admins' to appeal, not the person's who made
// it, and it is in the admins' list of decisions, not theirs.
func TestAGroupsDecisionIsItsAdmins(t *testing.T) {
	f := newFixture(t)
	f.appeals.decide(1, moderatorID, moderation.ProfileArchived, groupType, groupID, graceID, time.Now())

	if got := f.refusal(member(graceID), 1, "My group"); got != "404 " {
		t.Errorf("its maker, not an admin: %s", got)
	}

	decisions := func(viewer *libs_entities.Viewer, query string) libs_responses.List[responses.Decision] {
		rec := f.call(http.MethodGet, "/abuse-reports/decisions"+query, "", viewer, nil, f.h.Appeals.Decisions)
		wantStatus(t, rec, http.StatusOK)
		var list libs_responses.List[responses.Decision]
		_ = json.Unmarshal(rec.Body.Bytes(), &list)
		return list
	}
	if list := decisions(member(graceID), ""); len(list.Data) != 0 {
		t.Errorf("its maker sees %d", len(list.Data))
	}
	list := decisions(member(adaID), "?profile_id=40")
	if len(list.Data) != 1 || !list.Data[0].CanAppeal || list.Data[0].Reason != "Off topic" {
		t.Fatalf("its admin: %+v", list.Data)
	}

	rec := f.call(http.MethodGet, "/abuse-reports/decisions?profile_id=40", "", member(graceID), nil, f.h.Appeals.Decisions)
	wantStatus(t, rec, http.StatusForbidden)

	if got := f.appeal(member(adaID), 1, "We follow the rules"); got != http.StatusCreated {
		t.Fatalf("its admin appeals: %d", got)
	}
	list = decisions(member(adaID), "")
	if len(list.Data) != 1 || list.Data[0].CanAppeal || list.Data[0].Appeal == nil {
		t.Fatalf("once appealed: %+v", list.Data)
	}
}

// An administrator rejects an appeal, which is logged, counted no longer,
// and told of; not of their own decision while another could.
func TestRejectingAnAppeal(t *testing.T) {
	f := newFixture(t)
	f.appeals.decide(1, moderatorID, moderation.PostDeleted, note, noteID, adaID, time.Now())
	if got := f.appeal(member(adaID), 1, "It was on topic"); got != http.StatusCreated {
		t.Fatalf("appeal: %d", got)
	}

	summary := func() responses.CaseSummary {
		rec := f.call(http.MethodGet, "/abuse-reports/cases/summary", "", admin(), nil, f.h.Cases.Summary)
		var s responses.CaseSummary
		_ = json.Unmarshal(rec.Body.Bytes(), &s)
		return s
	}
	if s := summary(); s.Appeals != 1 {
		t.Errorf("summary: %+v", s)
	}

	reject := func(viewer *libs_entities.Viewer) int {
		return f.call(http.MethodPost, "/abuse-reports/appeals/1/reject", `{"note":"It was not"}`,
			viewer, map[string]string{"id": "1"}, f.h.Appeals.Reject).Code
	}
	if got := reject(member(graceID)); got != http.StatusForbidden {
		t.Errorf("a member: %d", got)
	}
	if got := reject(admin()); got != http.StatusForbidden {
		t.Errorf("who decided, with another administrator: %d", got)
	}

	other := admin()
	other.ID = otherModeratorID
	rec := f.call(http.MethodGet, "/abuse-reports/appeals/1", "", other, map[string]string{"id": "1"}, f.h.Appeals.Read)
	var read responses.Appeal
	_ = json.Unmarshal(rec.Body.Bytes(), &read)
	if !read.CanAnswer || read.Decision.ID != 1 || read.Person == nil {
		t.Errorf("read: %+v", read)
	}

	if got := reject(other); got != http.StatusNoContent {
		t.Fatalf("another administrator: %d", got)
	}
	if got := reject(other); got != http.StatusConflict {
		t.Errorf("twice: %d", got)
	}
	if s := summary(); s.Appeals != 0 {
		t.Errorf("summary after: %+v", s)
	}
	if len(f.told.events) != 1 || f.told.events[0].Name != event.EventAppealAnswered ||
		f.told.events[0].SubjectID != adaID || f.told.events[0].ModerationID != 1 {
		t.Errorf("told: %+v", f.told.events)
	}
}

// An administrator who appealed, as a group's admin, does not answer
// their own appeal.
func TestNobodyAnswersTheirOwnAppeal(t *testing.T) {
	f := newFixture(t)
	f.appeals.decide(1, otherModeratorID, moderation.ProfileArchived, groupType, groupID, graceID, time.Now())
	ada := member(adaID)
	if got := f.appeal(ada, 1, "Bring it back"); got != http.StatusCreated {
		t.Fatalf("appeal: %d", got)
	}
	ada.PersonType = libs_constants.PersonTypeAdmin
	rec := f.call(http.MethodPost, "/abuse-reports/appeals/1/accept", `{}`, ada, map[string]string{"id": "1"}, f.h.Appeals.Accept)
	wantStatus(t, rec, http.StatusForbidden)
	if !strings.Contains(rec.Body.String(), "own_appeal") {
		t.Errorf("body %s", rec.Body.String())
	}
}

// The only administrator answers appeals of their own decisions: nobody
// else could.
func TestTheOnlyAdministratorAnswersTheirOwn(t *testing.T) {
	f := newFixture(t)
	f.appeals.admins = 0
	f.appeals.decide(1, moderatorID, moderation.PostDeleted, note, noteID, adaID, time.Now())
	f.appeal(member(adaID), 1, "It was on topic")

	rec := f.call(http.MethodPost, "/abuse-reports/appeals/1/reject", `{}`,
		admin(), map[string]string{"id": "1"}, f.h.Appeals.Reject)
	wantStatus(t, rec, http.StatusNoContent)
}

// Accepting undoes each decision through the service that owns it, then
// records the appeal accepted, logs and tells it; what is gone cannot be
// brought back, and the appeal stays open.
func TestAcceptingAnAppealUndoesTheDecision(t *testing.T) {
	f := newFixture(t)
	now := time.Now()
	warned := f.graph.nodes[noteID]
	warned.Warning, warned.WarningByModerator = "graphic", true
	f.appeals.decide(1, moderatorID, moderation.PostDeleted, note, hiddenID, adaID, now)
	f.appeals.decide(2, moderatorID, moderation.WarningSet, note, noteID, adaID, now)
	f.appeals.decide(3, moderatorID, moderation.ProfileDisabled, person, adaID, adaID, now)
	f.appeals.decide(4, moderatorID, moderation.ProfileDeleted, person, graceID, graceID, now)
	f.appeals.decide(5, moderatorID, moderation.ProfileArchived, groupType, groupID, graceID, now)
	for id := int64(1); id <= 5; id++ {
		who := member(adaID)
		if id == 4 {
			who = member(graceID)
		}
		if got := f.appeal(who, id, "Please look again"); got != http.StatusCreated {
			t.Fatalf("appeal of %d: %d", id, got)
		}
	}

	other := admin()
	other.ID = otherModeratorID
	accept := func(id int64) *httptest.ResponseRecorder {
		return f.call(http.MethodPost, fmt.Sprintf("/abuse-reports/appeals/%d/accept", id), `{"note":"You were right."}`,
			other, map[string]string{"id": fmt.Sprint(id)}, f.h.Appeals.Accept)
	}

	f.actors.gone[graceID] = true
	f.graph.nodes[graceID].Enabled = false
	rec := accept(4)
	wantStatus(t, rec, http.StatusConflict)
	if !strings.Contains(rec.Body.String(), "gone") || f.appeals.appeals[4].Status != constants.AppealStatusOpen {
		t.Fatalf("a profile purged: %s, %s", rec.Body.String(), f.appeals.appeals[4].Status)
	}
	f.actors.gone[graceID] = false

	for id := int64(1); id <= 5; id++ {
		wantStatus(t, accept(id), http.StatusNoContent)
		if f.appeals.appeals[id].Status != constants.AppealStatusAccepted {
			t.Errorf("appeal %d: %s", id, f.appeals.appeals[id].Status)
		}
	}
	undone := append(f.media.undone, f.actors.undone...)
	want := []string{
		fmt.Sprintf("released %d", hiddenID), fmt.Sprintf("warning \"\" on %d", noteID),
		fmt.Sprintf("enabled %d", adaID), fmt.Sprintf("restored %d", graceID), fmt.Sprintf("unarchived %d", groupID),
	}
	if strings.Join(undone, ", ") != strings.Join(want, ", ") {
		t.Errorf("undone %v, want %v", undone, want)
	}
	if len(f.told.events) != 5 {
		t.Errorf("told %d", len(f.told.events))
	}
	wantStatus(t, accept(1), http.StatusConflict)
}
