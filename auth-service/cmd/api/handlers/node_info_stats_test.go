package handlers

import (
	"testing"
	"time"

	"anahita-libs/data/services"
	"anahita-libs/policy"
)

// graph, when set, is the graph NodeInfo asks (nodeInfoMetadata).
var graph services.GraphGRPCInterface

type countingGraph struct {
	services.GraphGRPCInterface
	stats *services.ServerStats
}

func (g countingGraph) ReadInstance() (*services.Offered, error) { return nil, nil }

func (g countingGraph) ReadServerStats() (*services.ServerStats, error) { return g.stats, nil }

// WHAT THIS GUARDS (roadmap row 233 of anahita-web): NodeInfo says the
// server's numbers under metadata.stats, as the graph counted them, but not
// on a server closed to anybody not signed in, nor before the first count.
func TestNodeInfoSaysTheServersNumbers(t *testing.T) {
	counted := &services.ServerStats{PeopleLocal: 9, PeopleFediverse: 1200, PeopleBluesky: 40,
		ActiveMonthElsewhere: 380, Nodes: 29224, LastMonthItems: 30000,
		CountedAt: time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)}
	graph = countingGraph{stats: counted}
	defer func() { graph = nil }()

	stats, _ := nodeInfoMetadata(t)["stats"].(map[string]any)
	people, _ := stats["people"].(map[string]any)
	active, _ := stats["activeMonth"].(map[string]any)
	if people["local"] != 9.0 || people["fediverse"] != 1200.0 || people["bluesky"] != 40.0 ||
		active["elsewhere"] != 380.0 || stats["nodes"] != 29224.0 || stats["countedAt"] != "2026-12-24T10:00:00Z" {
		t.Errorf("stats: %v", stats)
	}

	for _, readAccess := range []string{policy.ReadPreview, policy.ReadRegistered} {
		restore := policy.SetReadAccessForTest(readAccess)
		_, said := nodeInfoMetadata(t)["stats"]
		restore()
		if said != (readAccess == policy.ReadPreview) {
			t.Errorf("readAccess %s: stats said %v", readAccess, said)
		}
	}

	graph = countingGraph{}
	if _, said := nodeInfoMetadata(t)["stats"]; said {
		t.Error("stats said before the first count")
	}
}
