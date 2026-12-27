package repositories

import (
	"context"
	"database/sql"
	"os"
	"strings"
	"testing"
	"time"

	"message/constants"
	"message/data/entities"

	_ "github.com/go-sql-driver/mysql"
)

// Against a real MySQL with the schema of migration-job/schema/init.sql:
//
//	MESSAGE_TEST_DSN='root@tcp(127.0.0.1:13309)/fresh?parseTime=true' go test ./data/repositories/ -v
func realDB(t *testing.T) *sql.DB {
	t.Helper()
	dsn := os.Getenv("MESSAGE_TEST_DSN")
	if dsn == "" {
		t.Skip("MESSAGE_TEST_DSN is not set")
	}
	db, err := sql.Open("mysql", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	for _, table := range []string{"message_removals", "messages", "chat_followers", "chats", "message_settings"} {
		if _, err := db.Exec("DELETE FROM " + table); err != nil {
			t.Fatalf("empty %s: %v", table, err)
		}
	}
	return db
}

// People named, as the dev seed's are, from five shows.
const (
	naomi = int64(21)
	amos  = int64(22)
	alex  = int64(23)
	jen   = int64(24)
)

func begin(t *testing.T, r ChatsInterface, by int64, followers map[int64]string, text string) (int64, int64) {
	t.Helper()
	c := &entities.Chat{
		Network:    constants.NetworkActivityPub,
		SealedKey:  "sealed",
		KeyVersion: "local:0123456789abcdef",
		StartedBy:  by,
		Direct:     len(followers) == 2,
	}
	for id, state := range followers {
		role := constants.RoleFollower
		if id == by {
			role = constants.RoleAdmin
		}
		c.Followers = append(c.Followers, &entities.Follower{PersonID: id, Role: role, State: state})
	}
	cid, mid, err := r.Add(context.Background(), c, func(int64) (*entities.Message, error) {
		return &entities.Message{AuthorID: by, Seal: constants.SealChat, Body: []byte(text)}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return cid, mid
}

func TestChats(t *testing.T) {
	ctx := context.Background()
	r := NewChats(realDB(t))

	// Naomi writes to Amos, who follows her, and to Alex, who does not.
	cid, first := begin(t, r, naomi, map[int64]string{
		naomi: constants.StateAccepted, amos: constants.StateAccepted, alex: constants.StateRequest,
	}, "one")

	c, err := r.Read(ctx, cid)
	if err != nil || len(c.Followers) != 3 || c.LastMessageID != first || c.Follower(alex).State != constants.StateRequest {
		t.Fatalf("read %+v: %v", c, err)
	}

	// Whoever began it is its admin; the others its followers. A chat of
	// three is not a chat of two between any of them.
	if !c.IsAdmin(naomi) || c.IsAdmin(amos) || c.Direct {
		t.Fatalf("roles %+v", c.Followers)
	}
	if found, _ := r.Direct(ctx, constants.NetworkActivityPub, naomi, amos); found != nil {
		t.Fatalf("direct found %d", found.ID)
	}

	// Amos has one unread; Naomi wrote it, so none for her; Alex has a
	// request.
	for _, want := range []struct {
		who             int64
		chats, requests uint64
	}{{amos, 1, 0}, {naomi, 0, 0}, {alex, 0, 1}} {
		got, requests, _, err := r.Unread(ctx, want.who)
		if err != nil || got != want.chats || requests != want.requests {
			t.Fatalf("unread for %d: %d, %d, %v", want.who, got, requests, err)
		}
	}

	// A name, and an invite link that Jen opens and asks to join by: the
	// admin is told; Jen is in it once accepted.
	if err := r.Rename(ctx, cid, "Rocinante"); err != nil {
		t.Fatal(err)
	}
	if err := r.EditInvite(ctx, cid, "c0de", naomi); err != nil {
		t.Fatal(err)
	}
	if found, _ := r.ByInvite(ctx, "c0de"); found == nil || found.ID != cid || found.Name != "Rocinante" || found.InviteBy != naomi {
		t.Fatalf("by invite %+v", found)
	}
	if err := r.Put(ctx, cid, jen, constants.StateAsking, false); err != nil {
		t.Fatal(err)
	}
	if _, _, asking, _ := r.Unread(ctx, naomi); asking != 1 {
		t.Fatalf("naomi sees %d asking", asking)
	}
	if _, _, asking, _ := r.Unread(ctx, amos); asking != 0 {
		t.Fatalf("amos sees %d asking", asking)
	}
	_ = r.EditState(ctx, cid, jen, constants.StateRemoved)
	if c, _ := r.Read(ctx, cid); c.Present() != 3 || c.Follower(jen).State != constants.StateRemoved {
		t.Fatalf("after taking jen out %+v", c.Followers)
	}
	_ = r.EditInvite(ctx, cid, "", 0)
	if found, _ := r.ByInvite(ctx, "c0de"); found != nil {
		t.Fatal("the old link still opens it")
	}

	// The last admin leaving makes the follower there longest one.
	if made, _ := r.KeepAnAdmin(ctx, cid); made != 0 {
		t.Fatalf("made %d an admin with naomi one", made)
	}
	_ = r.EditRole(ctx, cid, naomi, constants.RoleFollower)
	if made, err := r.KeepAnAdmin(ctx, cid); err != nil || (made != naomi && made != amos) {
		t.Fatalf("made %d: %v", made, err)
	}

	// Amos answers; Naomi has one unread, Amos reads it all.
	second, err := r.AddMessage(ctx, &entities.Message{ChatID: cid, AuthorID: amos, Seal: constants.SealChat, Body: []byte("two")})
	if err != nil {
		t.Fatal(err)
	}
	if n, _, _, _ := r.Unread(ctx, naomi); n != 1 {
		t.Fatalf("naomi's unread: %d", n)
	}
	if err := r.MarkRead(ctx, cid, naomi, second); err != nil {
		t.Fatal(err)
	}
	// Reading never goes back.
	if err := r.MarkRead(ctx, cid, naomi, first); err != nil {
		t.Fatal(err)
	}
	if c, _ := r.Read(ctx, cid); c.Follower(naomi).LastReadID != second {
		t.Fatalf("naomi read up to %d", c.Follower(naomi).LastReadID)
	}

	// Newest first, a page at a time.
	page, _ := r.Messages(ctx, cid, 0, time.Time{}, 1)
	if len(page) != 1 || page[0].ID != second || string(page[0].Body) != "two" {
		t.Fatalf("first page %+v", page)
	}
	page, _ = r.Messages(ctx, cid, second, time.Time{}, 10)
	if len(page) != 1 || page[0].ID != first {
		t.Fatalf("next page %+v", page)
	}

	// Deleting the newest makes the one before it the newest.
	m, _ := r.Message(ctx, second)
	if err := r.DeleteMessage(ctx, m); err != nil {
		t.Fatal(err)
	}
	if c, _ := r.Read(ctx, cid); c.LastMessageID != first {
		t.Fatalf("newest is %d", c.LastMessageID)
	}

	// Listed for those in it, by state.
	list, _ := r.Browse(ctx, amos, constants.StateAccepted, 10, 0)
	if len(list) != 1 || len(list[0].Followers) != 4 {
		t.Fatalf("amos's list %+v", list)
	}
	if n, _ := r.Count(ctx, alex, constants.StateRequest); n != 1 {
		t.Fatalf("alex's requests: %d", n)
	}

	// Kept while anybody is in it; gone, messages and all, once nobody is.
	_ = r.EditState(ctx, cid, alex, constants.StateDeclined)
	_ = r.EditState(ctx, cid, amos, constants.StateLeft)
	if gone, _ := r.DeleteIfEmpty(ctx, cid); gone {
		t.Fatal("deleted with naomi in it")
	}
	_ = r.EditState(ctx, cid, naomi, constants.StateLeft)
	if gone, err := r.DeleteIfEmpty(ctx, cid); !gone || err != nil {
		t.Fatalf("not deleted: %v", err)
	}
	if _, err := r.Read(ctx, cid); err != sql.ErrNoRows {
		t.Fatalf("still there: %v", err)
	}
	if page, _ := r.Messages(ctx, cid, 0, time.Time{}, 10); len(page) != 0 {
		t.Fatal("its messages are still there")
	}
}

// A chat of two is found again between its two people, either way round,
// and only on its network.
func TestDirect(t *testing.T) {
	ctx := context.Background()
	r := NewChats(realDB(t))
	cid, _ := begin(t, r, naomi, map[int64]string{naomi: constants.StateAccepted, amos: constants.StateAccepted}, "hi")
	for _, pair := range [][2]int64{{naomi, amos}, {amos, naomi}} {
		if found, _ := r.Direct(ctx, constants.NetworkActivityPub, pair[0], pair[1]); found == nil || found.ID != cid || !found.Direct {
			t.Fatalf("direct %v: %+v", pair, found)
		}
	}
	if found, _ := r.Direct(ctx, constants.NetworkActivityPub, naomi, jen); found != nil {
		t.Fatal("found with jen")
	}
	if found, _ := r.Direct(ctx, constants.NetworkATProto, naomi, amos); found != nil {
		t.Fatal("found on the other network")
	}
}

// Newest message first; a chat's place moves with its messages.
func TestChatsOrder(t *testing.T) {
	ctx := context.Background()
	r := NewChats(realDB(t))
	older, _ := begin(t, r, naomi, map[int64]string{naomi: constants.StateAccepted, amos: constants.StateAccepted}, "a")
	newer, _ := begin(t, r, naomi, map[int64]string{naomi: constants.StateAccepted, jen: constants.StateAccepted}, "b")
	_, _ = r.AddMessage(ctx, &entities.Message{ChatID: older, AuthorID: amos, Seal: constants.SealChat,
		Body: []byte("c"), CreatedAt: time.Now().UTC().Add(time.Minute)})

	list, _ := r.Browse(ctx, naomi, constants.StateAccepted, 10, 0)
	if len(list) != 2 || list[0].ID != older || list[1].ID != newer {
		t.Fatalf("order %d, %d", list[0].ID, list[1].ID)
	}
}

func TestSettings(t *testing.T) {
	ctx := context.Background()
	r := NewSettings(realDB(t))
	if allow, _ := r.Allow(ctx, naomi); allow != constants.AllowFollowing {
		t.Fatalf("default %q", allow)
	}
	if in, _ := r.InDownloads(ctx, []int64{naomi}); in[naomi] {
		t.Fatal("in other people's downloads by default")
	}
	if err := r.Edit(ctx, naomi, Setting{Allow: constants.AllowNobody}); err != nil {
		t.Fatal(err)
	}
	_ = r.Edit(ctx, naomi, Setting{Allow: constants.AllowAnyone, InDownloads: true})
	allows, err := r.Allows(ctx, []int64{naomi, amos})
	if err != nil || allows[naomi] != constants.AllowAnyone || allows[amos] != constants.AllowFollowing {
		t.Fatalf("allows %v: %v", allows, err)
	}
	if in, _ := r.InDownloads(ctx, []int64{naomi, amos}); !in[naomi] || in[amos] {
		t.Fatalf("in downloads %v", in)
	}
	_ = r.Delete(ctx, naomi)
	if allow, _ := r.Allow(ctx, naomi); allow != constants.AllowFollowing {
		t.Fatalf("after delete %q", allow)
	}
}

// THE RULE THIS GUARDS: a photo is sent with one message alone, all of a
// message's or none; and what is nobody's any more is found to sweep:
// never sent within a day, or whose message or chat is gone.
func TestPhotos(t *testing.T) {
	ctx := context.Background()
	db := realDB(t)
	if _, err := db.Exec("DELETE FROM message_photos"); err != nil {
		t.Fatal(err)
	}
	chats := NewChats(db)
	photos := NewPhotos(db)
	cid, first := begin(t, chats, naomi, map[int64]string{naomi: constants.StateAccepted, amos: constants.StateAccepted}, "one")

	add := func(by int64, at time.Time) int64 {
		t.Helper()
		id, err := photos.Add(ctx, &entities.Photo{ChatID: cid, AddedBy: by, Name: "abc", Mimetype: "image/jpeg",
			Width: 800, Height: 600, CreatedAt: at})
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	now := time.Now().UTC().Truncate(time.Second)
	a, b, amosOwn := add(naomi, now), add(naomi, now), add(amos, now)
	old := add(naomi, now.Add(-48*time.Hour))

	unsent, err := photos.Unsent(ctx, cid, naomi, []int64{a, b, amosOwn})
	if err != nil || len(unsent) != 2 {
		t.Fatalf("unsent %d: %v", len(unsent), err)
	}
	if err := photos.Attach(ctx, cid, naomi, first, []int64{a, amosOwn}); err != ErrPhotoTaken {
		t.Errorf("with Amos's: %v", err)
	}
	if p, _ := photos.Read(ctx, a); p.MessageID != 0 {
		t.Error("attached in part")
	}
	if err := photos.Attach(ctx, cid, naomi, first, []int64{a, b}); err != nil {
		t.Fatal(err)
	}
	if err := photos.Attach(ctx, cid, naomi, first, []int64{a}); err != ErrPhotoTaken {
		t.Errorf("sent twice: %v", err)
	}
	of, err := photos.Of(ctx, cid, []int64{first})
	if err != nil || len(of) != 2 || of[0].Width != 800 {
		t.Errorf("of the message: %d %v", len(of), err)
	}

	// The token other servers fetch it by: given once, the first kept.
	token := strings.Repeat("ab", 32)
	if err := photos.EditToken(ctx, a, token); err != nil {
		t.Fatal(err)
	}
	if err := photos.EditToken(ctx, a, strings.Repeat("cd", 32)); err != nil {
		t.Fatal(err)
	}
	if p, err := photos.ByToken(ctx, token); err != nil || p.ID != a || p.Token != token {
		t.Errorf("by its token: %+v %v", p, err)
	}
	if _, err := photos.ByToken(ctx, strings.Repeat("cd", 32)); err != sql.ErrNoRows {
		t.Errorf("the second token: %v", err)
	}

	// A message sealed again: its body, as given.
	if err := chats.EditBody(ctx, first, []byte("sealed again")); err != nil {
		t.Fatal(err)
	}
	if m, err := chats.Message(ctx, first); err != nil || string(m.Body) != "sealed again" {
		t.Errorf("sealed again: %v", err)
	}

	stale, err := photos.Stale(ctx, now.Add(-24*time.Hour), 100)
	if err != nil || len(stale) != 1 || stale[0].ID != old {
		t.Errorf("stale before: %v %v", stale, err)
	}
	m, err := chats.Message(ctx, first)
	if err != nil {
		t.Fatal(err)
	}
	if err := chats.DeleteMessage(ctx, m); err != nil {
		t.Fatal(err)
	}
	stale, _ = photos.Stale(ctx, now.Add(-24*time.Hour), 100)
	if len(stale) != 3 {
		t.Errorf("stale once the message is gone: %d, want 3", len(stale))
	}
	if err := chats.Delete(ctx, cid); err != nil {
		t.Fatal(err)
	}
	stale, _ = photos.Stale(ctx, now.Add(-24*time.Hour), 100)
	if len(stale) != 4 {
		t.Errorf("stale once the chat is gone: %d, want 4", len(stale))
	}
	for _, p := range stale {
		if err := photos.Delete(ctx, p.ID); err != nil {
			t.Fatal(err)
		}
	}
}
