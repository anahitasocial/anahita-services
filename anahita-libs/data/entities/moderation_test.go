package entities

import (
	"strings"
	"testing"
)

func TestModerationClean(t *testing.T) {
	why, ok := Moderation{Reason: "  Spam links  ", Rule: " Be kind "}.Clean()
	if !ok || why.Reason != "Spam links" || why.Rule != "Be kind" {
		t.Fatalf("got %+v, %v", why, ok)
	}
	if _, ok := (Moderation{Reason: strings.Repeat("é", ModerationReasonMax)}).Clean(); !ok {
		t.Fatal("a reason of the most characters is refused")
	}
	if _, ok := (Moderation{Reason: strings.Repeat("a", ModerationReasonMax+1)}).Clean(); ok {
		t.Fatal("a reason too long is taken")
	}
	if _, ok := (Moderation{Rule: strings.Repeat("a", ModerationRuleMax+1)}).Clean(); ok {
		t.Fatal("a rule too long is taken")
	}
}

func TestModerationDetails(t *testing.T) {
	if got := (Moderation{}).Details(); len(got) != 0 {
		t.Fatalf("nothing said gave %v", got)
	}
	got := Moderation{Reason: "Spam", Rule: "No ads"}.Details()
	if got["reason"] != "Spam" || got["rule"] != "No ads" {
		t.Fatalf("got %v", got)
	}
}
