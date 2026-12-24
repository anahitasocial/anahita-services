package handlers

import (
	"strings"
	"testing"

	"anahita-libs/constants"
	"anahita-libs/data/entities"
)

func TestTakeModeration(t *testing.T) {
	admin := entities.NewViewer()
	admin.PersonType = constants.PersonTypeAdmin
	if !TakeModeration(admin, entities.Moderation{Reason: " Spam "}) || admin.Moderation.Reason != "Spam" {
		t.Fatalf("an administrator's reason is not kept: %+v", admin.Moderation)
	}

	member := entities.NewViewer()
	member.PersonType = constants.PersonTypeRegistered
	if !TakeModeration(member, entities.Moderation{Reason: "Mine"}) || member.Moderation.Reason != "" {
		t.Fatalf("a member's reason is kept: %+v", member.Moderation)
	}

	if TakeModeration(admin, entities.Moderation{Reason: strings.Repeat("a", 1001)}) {
		t.Fatal("a reason too long is taken")
	}
	if !TakeModeration(nil, entities.Moderation{}) {
		t.Fatal("no viewer is refused")
	}
}
