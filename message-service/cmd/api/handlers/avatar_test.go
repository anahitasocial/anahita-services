package handlers

import "testing"

// A chat's photo is stored in a folder of the chat's own, in a profile
// photo's sizes; a chat with none, or a name with no extension, has none.
func TestAvatarPaths(t *testing.T) {
	paths := avatarPaths(7, "abc123.jpg")
	want := map[string]string{
		"small":  "assets/v1/message-service/chats/7/abc123_small.jpg",
		"medium": "assets/v1/message-service/chats/7/abc123_medium.jpg",
		"large":  "assets/v1/message-service/chats/7/abc123_large.jpg",
		"square": "assets/v1/message-service/chats/7/abc123_square.jpg",
	}
	if len(paths) != len(want) {
		t.Fatalf("paths %v", paths)
	}
	for size, path := range want {
		if paths[size] != path {
			t.Errorf("%s: %q, want %q", size, paths[size], path)
		}
	}
	for _, none := range []string{"", "noextension"} {
		if got := avatarPaths(7, none); len(got) != 0 {
			t.Errorf("%q gave %v", none, got)
		}
	}
}
