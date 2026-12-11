package repositories

import "testing"

// THE RULE THIS GUARDS: a post is repeated by one group, once, and is
// forgotten once (roadmap row 73, phase 3). Run as missedDB says.
func TestAPostIsRepeatedByOneGroupOnce(t *testing.T) {
	db := missedDB(t)
	if _, err := db.Exec("DELETE FROM activitypub_group_announces"); err != nil {
		t.Fatal(err)
	}
	repo := NewGroupAnnounces(db)

	if begun, err := repo.Begin(100, 17); err != nil || !begun {
		t.Fatalf("begun %v (%v)", begun, err)
	}
	if begun, err := repo.Begin(100, 18); err != nil || begun {
		t.Errorf("begun twice: %v (%v)", begun, err)
	}
	if kept, err := repo.Read(100); err != nil || kept == nil || kept.GroupID != 17 {
		t.Errorf("read %+v (%v); want group 17", kept, err)
	}
	if ended, err := repo.End(100); err != nil || !ended {
		t.Errorf("ended %v (%v)", ended, err)
	}
	if ended, _ := repo.End(100); ended {
		t.Error("ended twice")
	}
	if kept, err := repo.Read(100); err != nil || kept != nil {
		t.Errorf("read after its end: %+v (%v)", kept, err)
	}
}
