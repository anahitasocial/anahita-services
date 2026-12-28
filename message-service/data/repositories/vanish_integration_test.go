package repositories

import (
	"context"
	"testing"
	"time"

	"message/constants"
	"message/data/entities"
)

// Vanishing messages (roadmap row 132 of anahita-web), against MySQL as
// the other tests here are: a message takes the chat's timer when it is
// added, a notice lasts, one past its time is shown to nobody, and the
// sweep finds it.
func TestVanishingMessages(t *testing.T) {
	ctx := context.Background()
	db := realDB(t)
	r := NewChats(db)

	cid, before := begin(t, r, naomi, map[int64]string{
		naomi: constants.StateAccepted, amos: constants.StateAccepted,
	}, "before the timer")

	// A day. What was sent before keeps no time.
	if err := r.EditVanish(ctx, cid, 86400); err != nil {
		t.Fatal(err)
	}
	c, err := r.Read(ctx, cid)
	if err != nil || c.VanishAfter != 86400 {
		t.Fatalf("timer %+v %v", c, err)
	}
	if m, err := r.Message(ctx, before); err != nil || !m.VanishAt.IsZero() {
		t.Fatalf("the message before: %+v %v", m, err)
	}

	at := time.Now().UTC().Truncate(time.Second)
	sent := &entities.Message{ChatID: cid, AuthorID: amos, Seal: constants.SealChat, Body: []byte("goes"), CreatedAt: at}
	if _, err := r.AddMessage(ctx, sent); err != nil {
		t.Fatal(err)
	}
	if !sent.VanishAt.Equal(at.Add(24 * time.Hour)) {
		t.Errorf("vanishes at %v, want a day after %v", sent.VanishAt, at)
	}
	notice := &entities.Message{ChatID: cid, AuthorID: naomi, Seal: constants.SealChat, Body: []byte("notice"), Lasting: true}
	if _, err := r.AddMessage(ctx, notice); err != nil || !notice.VanishAt.IsZero() {
		t.Fatalf("a notice vanishes: %v %v", notice.VanishAt, err)
	}

	// Turned off, what was sent while it was on keeps its time.
	if err := r.EditVanish(ctx, cid, 0); err != nil {
		t.Fatal(err)
	}
	if m, err := r.Message(ctx, sent.ID); err != nil || m.VanishAt.IsZero() {
		t.Fatalf("turned off, it lost its time: %+v %v", m, err)
	}

	// Its time come: shown to nobody, in a page, by itself or as the
	// newest; Amos's unread is gone with it.
	if _, err := db.Exec(`UPDATE messages SET vanish_at = UTC_TIMESTAMP() - INTERVAL 1 MINUTE WHERE id = ?`, sent.ID); err != nil {
		t.Fatal(err)
	}
	page, err := r.Messages(ctx, cid, 0, time.Time{}, 10)
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range page {
		if m.ID == sent.ID {
			t.Error("shown in the page past its time")
		}
	}
	if _, err := r.Message(ctx, sent.ID); err == nil {
		t.Error("read past its time")
	}
	if in, _ := r.MessagesIn(ctx, 0, cid, []int64{sent.ID}); len(in) != 0 {
		t.Error("read by id past its time")
	}

	// The sweep finds it, and only it.
	gone, err := r.Vanished(ctx, time.Now(), 10)
	if err != nil || len(gone) != 1 || gone[0].ID != sent.ID {
		t.Fatalf("vanished: %v %v", gone, err)
	}
	if err := r.DeleteMessage(ctx, gone[0]); err != nil {
		t.Fatal(err)
	}
	if gone, _ := r.Vanished(ctx, time.Now(), 10); len(gone) != 0 {
		t.Errorf("still there: %v", gone)
	}
}
