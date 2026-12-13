package requests

import "testing"

// The featured list is ordered by when each actor was featured, and the only
// way the graph applies that is by being asked for no other ordering. The
// updated_at default is set before binding, so it has to be dropped here —
// but only when the caller did not choose it.
func TestGraphOrderingLeavesTheFeaturedListToItsOwnOrder(t *testing.T) {
	for _, tc := range []struct {
		name          string
		featured      bool
		orderingGiven bool
		want          string
	}{
		{"featured, no ordering asked for", true, false, ""},
		{"featured, ordering asked for", true, true, "created_at"},
		{"not featured, default ordering", false, false, "created_at"},
		{"not featured, ordering asked for", false, true, "created_at"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := &ActorBrowseRequest{Ordering: "created_at", Featured: tc.featured}

			if got := req.GraphOrdering(tc.orderingGiven); got != tc.want {
				t.Errorf("GraphOrdering(%v) = %q, want %q", tc.orderingGiven, got, tc.want)
			}
		})
	}
}

// A person's Administering tab lists what they look after, and nothing
// else narrows it: the web app sent `filter` and `oid`, and they were not
// read, so the tab listed every group and channel (the user, 2026-12-12).
func TestAdministeringNarrowsToWhatAPersonLooksAfter(t *testing.T) {
	for _, tc := range []struct {
		name   string
		filter string
		owner  int64
		want   int64
	}{
		{"administering, with whose", FilterAdministering, 7, 7},
		{"administering, nobody named", FilterAdministering, 0, 0},
		{"following, not narrowed here", "following", 7, 0},
		{"no filter", "", 7, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := &GroupBrowseRequest{Filter: tc.filter, OwnerID: tc.owner}
			if got := req.AdministeredBy(); got != tc.want {
				t.Errorf("AdministeredBy() = %d, want %d", got, tc.want)
			}
		})
	}
}

// A person's Following tab is theirs alone: asked with somebody else's id,
// it is every group the viewer may see, as if no filter were sent.
func TestFollowedByIsTheViewersOwn(t *testing.T) {
	for _, tc := range []struct {
		name   string
		filter string
		owner  int64
		viewer int64
		want   int64
	}{
		{"their own", FilterFollowing, 7, 7, 7},
		{"somebody else's", FilterFollowing, 8, 7, 0},
		{"a visitor", FilterFollowing, 7, 0, 0},
		{"another filter", FilterAdministering, 7, 7, 0},
		{"no owner", FilterFollowing, 0, 0, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := &GroupBrowseRequest{OwnerID: tc.owner, Filter: tc.filter}

			if got := req.FollowedBy(tc.viewer); got != tc.want {
				t.Errorf("FollowedBy(%d) = %d, want %d", tc.viewer, got, tc.want)
			}
		})
	}
}
