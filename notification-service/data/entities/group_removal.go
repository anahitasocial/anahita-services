package entities

import "time"

// GroupRemoval is a group's admins having removed what the reader wrote in
// it (roadmap row 158 of anahita-web, item 9), as removed_by_group tells:
// read from group_removals, which graph-grpc-service writes.
type GroupRemoval struct {
	// ID is the removal's, the notification's object.
	ID int64
	// TargetName is the post's opening words, as it was.
	TargetName string
	// Reason is why, as a group of another server said it, or empty.
	Reason    string
	CreatedAt time.Time
}
