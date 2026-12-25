package repositories

import (
	"context"
	"database/sql"
	"os"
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
	for _, table := range []string{"messages", "conversation_members", "conversations", "message_settings"} {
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

func begin(t *testing.T, r ConversationsInterface, by int64, members map[int64]string, text string) (int64, int64) {
	t.Helper()
	c := &entities.Conversation{
		Network:    constants.NetworkActivityPub,
		SealedKey:  "sealed",
		KeyVersion: "local:0123456789abcdef",
		StartedBy:  by,
	}
	for id, state := range members {
		c.Members = append(c.Members, &entities.Member{PersonID: id, State: state})
	}
	cid, mid, err := r.Add(context.Background(), c, func(int64) (*entities.Message, error) {
		return &entities.Message{AuthorID: by, Seal: constants.SealConversation, Body: []byte(text)}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return cid, mid
}

func TestConversations(t *testing.T) {
	ctx := context.Background()
	r := NewConversations(realDB(t))

	// Naomi writes to Amos, who follows her, and to Alex, who does not.
	cid, first := begin(t, r, naomi, map[int64]string{
		naomi: constants.StateAccepted, amos: constants.StateAccepted, alex: constants.StateRequest,
	}, "one")

	c, err := r.Read(ctx, cid)
	if err != nil || len(c.Members) != 3 || c.LastMessageID != first || c.Member(alex).State != constants.StateRequest {
		t.Fatalf("read %+v: %v", c, err)
	}

	// The same three, in any order, are the same conversation; two of
	// them, or another three, are not.
	if found, _ := r.Exact(ctx, constants.NetworkActivityPub, []int64{alex, naomi, amos}); found == nil || found.ID != cid {
		t.Fatalf("exact: %+v", found)
	}
	for _, people := range [][]int64{{naomi, amos}, {naomi, amos, jen}, {naomi, amos, alex, jen}} {
		if found, _ := r.Exact(ctx, constants.NetworkActivityPub, people); found != nil {
			t.Fatalf("exact %v found %d", people, found.ID)
		}
	}
	if found, _ := r.Exact(ctx, constants.NetworkATProto, []int64{alex, naomi, amos}); found != nil {
		t.Fatal("found on the other network")
	}

	// Amos has one unread; Naomi wrote it, so none for her; Alex has a
	// request.
	for _, want := range []struct {
		who                     int64
		conversations, requests uint64
	}{{amos, 1, 0}, {naomi, 0, 0}, {alex, 0, 1}} {
		got, requests, err := r.Unread(ctx, want.who)
		if err != nil || got != want.conversations || requests != want.requests {
			t.Fatalf("unread for %d: %d, %d, %v", want.who, got, requests, err)
		}
	}

	// Amos answers; Naomi has one unread, Amos reads it all.
	second, err := r.AddMessage(ctx, &entities.Message{ConversationID: cid, AuthorID: amos, Seal: constants.SealConversation, Body: []byte("two")})
	if err != nil {
		t.Fatal(err)
	}
	if n, _, _ := r.Unread(ctx, naomi); n != 1 {
		t.Fatalf("naomi's unread: %d", n)
	}
	if err := r.MarkRead(ctx, cid, naomi, second); err != nil {
		t.Fatal(err)
	}
	// Reading never goes back.
	if err := r.MarkRead(ctx, cid, naomi, first); err != nil {
		t.Fatal(err)
	}
	if c, _ := r.Read(ctx, cid); c.Member(naomi).LastReadID != second {
		t.Fatalf("naomi read up to %d", c.Member(naomi).LastReadID)
	}

	// Newest first, a page at a time.
	page, _ := r.Messages(ctx, cid, 0, 1)
	if len(page) != 1 || page[0].ID != second || string(page[0].Body) != "two" {
		t.Fatalf("first page %+v", page)
	}
	page, _ = r.Messages(ctx, cid, second, 10)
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
	if len(list) != 1 || len(list[0].Members) != 3 {
		t.Fatalf("amos's list %+v", list)
	}
	if n, _ := r.Count(ctx, alex, constants.StateRequest); n != 1 {
		t.Fatalf("alex's requests: %d", n)
	}

	// Kept while anybody is in it; gone, messages and all, once nobody is.
	_ = r.SetState(ctx, cid, alex, constants.StateDeclined)
	_ = r.SetState(ctx, cid, amos, constants.StateLeft)
	if gone, _ := r.DeleteIfEmpty(ctx, cid); gone {
		t.Fatal("deleted with naomi in it")
	}
	_ = r.SetState(ctx, cid, naomi, constants.StateLeft)
	if gone, err := r.DeleteIfEmpty(ctx, cid); !gone || err != nil {
		t.Fatalf("not deleted: %v", err)
	}
	if _, err := r.Read(ctx, cid); err != sql.ErrNoRows {
		t.Fatalf("still there: %v", err)
	}
	if page, _ := r.Messages(ctx, cid, 0, 10); len(page) != 0 {
		t.Fatal("its messages are still there")
	}
}

// Newest message first; a conversation's place moves with its messages.
func TestConversationsOrder(t *testing.T) {
	ctx := context.Background()
	r := NewConversations(realDB(t))
	older, _ := begin(t, r, naomi, map[int64]string{naomi: constants.StateAccepted, amos: constants.StateAccepted}, "a")
	newer, _ := begin(t, r, naomi, map[int64]string{naomi: constants.StateAccepted, jen: constants.StateAccepted}, "b")
	_, _ = r.AddMessage(ctx, &entities.Message{ConversationID: older, AuthorID: amos, Seal: constants.SealConversation,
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
