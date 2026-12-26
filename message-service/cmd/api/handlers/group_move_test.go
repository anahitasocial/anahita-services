package handlers

import (
	"testing"
	"time"

	an_constants "anahita-libs/constants"
	an_entities "anahita-libs/data/entities"
	"anahita-libs/permissions"
	"anahita-libs/posts"
	"message/data/entities"
)

func TestSuited(t *testing.T) {
	asked := time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)
	chat := &entities.Chat{ID: 1, GroupAskedBy: 7, GroupAskedAt: asked}
	viewer := &an_entities.Viewer{ID: 7}
	group := func() *an_entities.AnahitaNode {
		g := an_entities.NewAnahitaNode()
		g.Meta = permissions.WithFromChat(nil)
		g.Access = an_constants.AnahitaAccessFollowers
		g.CreatedBy = 7
		g.CreatedAt = asked.Add(25 * time.Hour)
		g.FollowerCount = 1
		return g
	}
	if !suited(chat, group(), viewer) {
		t.Fatal("a group made for the chat is refused")
	}
	for name, spoil := range map[string]func(*an_entities.AnahitaNode){
		"not from a chat": func(g *an_entities.AnahitaNode) { g.Meta = nil },
		"public":          func(g *an_entities.AnahitaNode) { g.Access = an_constants.AnahitaAccessPublic },
		"somebody else's": func(g *an_entities.AnahitaNode) { g.CreatedBy = 8 },
		"made before":     func(g *an_entities.AnahitaNode) { g.CreatedAt = asked.Add(-time.Hour) },
		"followed":        func(g *an_entities.AnahitaNode) { g.FollowerCount = 2 },
	} {
		g := group()
		spoil(g)
		if suited(chat, g, viewer) {
			t.Errorf("%s: taken", name)
		}
	}
}

func TestArchived(t *testing.T) {
	group := an_entities.NewAnahitaNode()
	group.ID = 40
	group.Name = "Deep Space Nine"
	group.Type = an_constants.NodeActorGroupEntityType
	sent := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	m := &entities.Message{ID: 3, AuthorID: 9, CreatedAt: sent}

	topic := archived(group, m, "Opening", true)
	if topic.Type != posts.TopicType || topic.OwnerID != 40 || topic.Name != group.Name {
		t.Errorf("topic: %s owned by %d named %q", topic.Type, topic.OwnerID, topic.Name)
	}
	if topic.Access != an_constants.AnahitaAccessFollowers || topic.ReplyAccess != an_constants.ReplyAccessNobody || topic.CommentStatus {
		t.Errorf("topic: access %q, replies %q, open %v", topic.Access, topic.ReplyAccess, topic.CommentStatus)
	}
	if !permissions.FromChat(topic.Meta) || topic.CreatedBy != 9 || !topic.CreatedAt.Equal(sent) {
		t.Errorf("topic: from chat %v, by %d, at %v", permissions.FromChat(topic.Meta), topic.CreatedBy, topic.CreatedAt)
	}

	reply := archived(group, m, "Then", false)
	if reply.Type != an_constants.NodeMediumNoteEntityType || reply.OwnerID != 9 || reply.CreatedBy != 9 || !reply.CreatedAt.Equal(sent) {
		t.Errorf("reply: %s owned by %d, by %d, at %v", reply.Type, reply.OwnerID, reply.CreatedBy, reply.CreatedAt)
	}
}

func TestKeptBody(t *testing.T) {
	web := func(path string) string { return "https://social.example" + path }
	photo := &entities.SharedPost{ID: 12, Type: an_constants.NodeMediumPhotoEntityType}
	cases := []struct {
		name  string
		words string
		post  *entities.SharedPost
		want  string
	}{
		{"words alone", " Morning. ", nil, "Morning."},
		{"a post alone", "", photo, "https://social.example/photos/12"},
		{"words and a post", "The parade.", photo, "The parade.\n\nhttps://social.example/photos/12"},
		{"nothing", "", nil, ""},
	}
	for _, c := range cases {
		if got := keptBody(c.words, c.post, web); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}
