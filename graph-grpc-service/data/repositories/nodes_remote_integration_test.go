package repositories

import (
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	"anahita-libs/constants"
	"anahita-libs/data/entities"
)

// Run as the other integration tests here are, with ACCESS_TEST_DSN.
//
// THE RULE THIS GUARDS: what is kept from another server is a person there
// or a note of theirs, once each, and nothing sent from outside can write
// over, or pass as, what was made here.
func TestWhatIsKeptFromAnotherServer(t *testing.T) {
	t.Setenv("ENV", "prod")
	t.Setenv("DOMAIN_NAME", "example.org")

	db := accessTestDB(t)
	for _, statement := range []string{
		`DELETE FROM edges`,
		`DELETE FROM nodes`,
		`INSERT INTO nodes (id,type,service,name,alias,access,enabled,created_at,updated_at) VALUES
			(1,'node.actor.person-service.person.v1','person-service','Ana','ana','public',1,NOW(),NOW())`,
		`INSERT INTO nodes (id,type,service,body,access,enabled,owner_id,owner_type,created_by,created_at,updated_at) VALUES
			(10,'node.medium.text-service.note.v1','text-service','Ana''s own note','public',1,1,'node.actor.person-service.person.v1',1,NOW(),NOW())`,
	} {
		if _, err := db.Exec(statement); err != nil {
			t.Fatalf("seed: %v\n%s", err, statement)
		}
	}

	repo := NewNodesRepo(db)

	alice := func() *entities.AnahitaNode {
		return &entities.AnahitaNode{
			Type:         constants.NodeActorActivityPubPersonEntityType,
			URI:          "https://mastodon.example/users/alice",
			OriginDomain: "Mastodon.Example",
			Name:         "Alice",
			Alias:        "Alice@mastodon.example",
			Body:         "Grows things.",
		}
	}

	// Somebody new is added, tidied, and open to read.
	saved, created, err := repo.UpsertRemote(alice())
	if err != nil || !created {
		t.Fatalf("adding alice: %v (created %v)", err, created)
	}
	if saved.Alias != "alice@mastodon.example" || saved.OriginDomain != "mastodon.example" ||
		saved.Access != "public" || !saved.Enabled || saved.UUID == "" || !saved.IsRemote() || !saved.IsPerson() {
		t.Errorf("alice was kept as %+v", saved)
	}
	if saved.Service != "activitypub-service" {
		t.Errorf("service %q", saved.Service)
	}

	// Heard of again, she is the same node, brought up to date.
	renamed := alice()
	renamed.Name, renamed.Body, renamed.Alias = "Alice B.", "Grows more things.", "alice_b@mastodon.example"
	again, created, err := repo.UpsertRemote(renamed)
	if err != nil || created || again.ID != saved.ID {
		t.Fatalf("alice again: %+v (created %v, %v)", again, created, err)
	}
	if again.Name != "Alice B." || again.Body != "Grows more things." || again.Alias != "alice_b@mastodon.example" || again.UUID != saved.UUID {
		t.Errorf("alice was brought up to date as %+v", again)
	}

	// Found by what she is called there, and nothing made here is.
	if found, err := repo.ReadByURI("https://mastodon.example/users/alice"); err != nil || found == nil || found.ID != saved.ID {
		t.Errorf("alice by her address: %+v (%v)", found, err)
	}
	if found, _ := repo.ReadByURI(""); found != nil {
		t.Errorf("no address found node %d", found.ID)
	}

	// A note of hers, dated when she wrote it.
	written := time.Date(2026, 9, 1, 12, 0, 0, 0, time.UTC)
	note := func() *entities.AnahitaNode {
		return &entities.AnahitaNode{
			Type:         constants.NodeMediumNoteEntityType,
			URI:          "https://mastodon.example/users/alice/statuses/1",
			OriginDomain: "mastodon.example",
			OwnerID:      saved.ID,
			Body:         "First beans.",
			Language:     "en",
			CreatedAt:    written,
		}
	}
	kept, created, err := repo.UpsertRemote(note())
	if err != nil || !created {
		t.Fatalf("adding her note: %v", err)
	}
	if kept.OwnerID != saved.ID || kept.CreatedBy != saved.ID || kept.OwnerType != constants.NodeActorActivityPubPersonEntityType ||
		!kept.CreatedAt.Equal(written) || kept.Access != "public" {
		t.Errorf("her note was kept as %+v", kept)
	}

	edited := note()
	edited.Body = "First beans, at last."
	if again, created, err := repo.UpsertRemote(edited); err != nil || created || again.ID != kept.ID || again.Body != "First beans, at last." || !again.CreatedAt.Equal(written) {
		t.Errorf("her note edited: %+v (created %v, %v)", again, created, err)
	}

	// A quote of Ana's note, approved: it says what it quotes, and her note
	// is counted as quoted (roadmap row 156); taken out there, it is out here.
	quoting := note()
	quoting.URI, quoting.QuoteID = "https://mastodon.example/users/alice/statuses/3", 10
	quote, _, err := repo.UpsertRemote(quoting)
	if err != nil || quote.QuoteID != 10 {
		t.Fatalf("her quote: %+v (%v)", quote, err)
	}
	if ana, _ := repo.Read(10); ana == nil || ana.QuoteCount != 1 {
		t.Errorf("Ana's note quoted %v times", ana)
	}
	quoting.QuoteID = 0
	if unquoted, _, err := repo.UpsertRemote(quoting); err != nil || unquoted.QuoteID != 0 {
		t.Errorf("her quote, its quote taken out: %+v (%v)", unquoted, err)
	}

	// A note that says it is from the future is from now.
	early := note()
	early.URI, early.CreatedAt = "https://mastodon.example/users/alice/statuses/2", time.Now().Add(48*time.Hour)
	if kept, _, err := repo.UpsertRemote(early); err != nil || kept.CreatedAt.After(time.Now().Add(time.Minute)) {
		t.Errorf("a note from the future was dated %v (%v)", kept.CreatedAt, err)
	}

	// What is refused, and why.
	refused := map[string]struct {
		change func(*entities.AnahitaNode)
		of     func() *entities.AnahitaNode
		want   error
	}{
		"no address":                 {func(n *entities.AnahitaNode) { n.URI = "" }, alice, ErrRemoteURI},
		"an address of ours":         {func(n *entities.AnahitaNode) { n.URI = "https://api.example.org/ap/users/1" }, alice, ErrRemoteURI},
		"an address on our web host": {func(n *entities.AnahitaNode) { n.URI = "https://example.org/people/ana" }, alice, ErrRemoteURI},
		"an address in the clear":    {func(n *entities.AnahitaNode) { n.URI = "http://mastodon.example/users/eve" }, alice, ErrRemoteURI},
		"an address with a space":    {func(n *entities.AnahitaNode) { n.URI = "https://mastodon.example/users/e ve" }, alice, ErrRemoteURI},
		"no server":                  {func(n *entities.AnahitaNode) { n.URI, n.OriginDomain = "https://mastodon.example/users/eve", "" }, alice, ErrRemoteDomain},
		"a person here": {func(n *entities.AnahitaNode) {
			n.URI, n.Type = "https://mastodon.example/users/eve", constants.NodeActorPersonEntityType
		}, alice, ErrRemoteType},
		"a group": {func(n *entities.AnahitaNode) {
			n.URI, n.Type = "https://mastodon.example/users/eve", "node.actor.group-service.group.v1"
		}, alice, ErrRemoteType},
		"a name like one of ours": {func(n *entities.AnahitaNode) { n.URI, n.Alias = "https://mastodon.example/users/eve", "ana" }, alice, ErrRemoteAlias},
		"a name somebody has": {func(n *entities.AnahitaNode) {
			n.URI, n.Alias = "https://mastodon.example/users/eve", "alice_b@mastodon.example"
		}, alice, ErrRemoteAlias},
		"a person become a note":     {func(n *entities.AnahitaNode) { n.URI = "https://mastodon.example/users/alice" }, note, ErrRemoteMismatch},
		"a note on a profile here":   {func(n *entities.AnahitaNode) { n.URI, n.OwnerID = "https://mastodon.example/x/3", 1 }, note, ErrRemoteOwner},
		"a note on nobody's profile": {func(n *entities.AnahitaNode) { n.URI, n.OwnerID = "https://mastodon.example/x/4", 999 }, note, ErrRemoteOwner},
		"a note on a note":           {func(n *entities.AnahitaNode) { n.URI, n.OwnerID = "https://mastodon.example/x/5", kept.ID }, note, ErrRemoteOwner},
	}
	for name, c := range refused {
		node := c.of()
		c.change(node)
		if _, _, err := repo.UpsertRemote(node); !errors.Is(err, c.want) {
			t.Errorf("%s: got %v, want %v", name, err, c.want)
		}
	}

	// A note cannot be moved to somebody else by sending it again as theirs.
	bob := alice()
	bob.URI, bob.Alias, bob.Name = "https://mastodon.example/users/bob", "bob@mastodon.example", "Bob"
	bobSaved, _, err := repo.UpsertRemote(bob)
	if err != nil {
		t.Fatal(err)
	}
	stolen := note()
	stolen.OwnerID = bobSaved.ID
	if _, _, err := repo.UpsertRemote(stolen); !errors.Is(err, ErrRemoteMismatch) {
		t.Errorf("a note was taken by somebody else: %v", err)
	}

	// Through all of it, what was made here is as it was.
	var (
		name, body string
		remote     int
	)
	if err := db.QueryRow(`SELECT (SELECT name FROM nodes WHERE id = 1), (SELECT body FROM nodes WHERE id = 10), (SELECT COUNT(*) FROM nodes WHERE id IN (1, 10) AND uri IS NOT NULL)`).Scan(&name, &body, &remote); err != nil {
		t.Fatal(err)
	}
	if name != "Ana" || body != "Ana's own note" || remote != 0 {
		t.Errorf("what was made here changed: %q, %q, %d", name, body, remote)
	}

	// A note of hers that answers Ana's: a reply in Ana's thread, seen by
	// whoever may see Ana's note and saying nothing of its own about who.
	answer := func(uri string, parent int64) *entities.AnahitaNode {
		reply := note()
		reply.URI = uri
		reply.Body = "Mine are up too."
		reply.ParentID = parent
		// Whatever is sent for the thread it is in is not believed.
		reply.RootID = 999
		return reply
	}
	first, created, err := repo.UpsertRemote(answer("https://mastodon.example/users/alice/statuses/21", 10))
	if err != nil || !created || first.ParentID != 10 || first.RootID != 10 || first.Access != "" || first.OwnerID != saved.ID {
		t.Fatalf("her reply was kept as %+v (%v)", first, err)
	}
	// And one that answers her own reply: in the same thread, under hers.
	second, _, err := repo.UpsertRemote(answer("https://mastodon.example/users/alice/statuses/22", first.ID))
	if err != nil || second.ParentID != first.ID || second.RootID != 10 {
		t.Fatalf("her reply to her reply was kept as %+v (%v)", second, err)
	}
	said := func(id int64) (count int) {
		t.Helper()
		if err := db.QueryRow(`SELECT COALESCE(comment_count, 0) FROM nodes WHERE id = ?`, id).Scan(&count); err != nil {
			t.Fatal(err)
		}
		return count
	}
	if said(10) != 2 || said(first.ID) != 1 {
		t.Errorf("counted %d under Ana's note and %d under the reply, want 2 and 1", said(10), said(first.ID))
	}

	// Sent again as an answer to something else, it stays where it is.
	moved := answer(second.URI, 10)
	moved.Body = "Mine are up too, at last."
	if again, created, err := repo.UpsertRemote(moved); err != nil || created || again.ParentID != first.ID || again.Body != "Mine are up too, at last." {
		t.Errorf("a reply sent again: %+v (created %v, %v)", again, created, err)
	}

	// What cannot be answered: nothing, a person, a post that is disabled.
	if _, err := db.Exec(`INSERT INTO nodes (id,type,service,body,access,enabled,owner_id,owner_type,created_by,created_at,updated_at) VALUES
		(911,'node.medium.text-service.note.v1','text-service','Put away','public',0,1,'node.actor.person-service.person.v1',1,NOW(),NOW())`); err != nil {
		t.Fatal(err)
	}
	for name, parent := range map[string]int64{"nothing there": 424242, "a person": 1, "a post that is disabled": 911} {
		if _, _, err := repo.UpsertRemote(answer("https://mastodon.example/users/alice/statuses/29", parent)); !errors.Is(err, ErrRemoteParent) {
			t.Errorf("answering %s: %v", name, err)
		}
	}

	// Somebody here answers her reply, and then she takes hers away: what
	// she said goes, and what was said under it is still there, under the
	// place where hers was.
	if _, err := db.Exec(`INSERT INTO nodes (id,type,service,body,access,enabled,owner_id,owner_type,created_by,parent_id,root_id,created_at,updated_at) VALUES
		(100920,'node.medium.text-service.note.v1','text-service','Ana answers','',1,1,'node.actor.person-service.person.v1',1,?,10,NOW(),NOW())`, second.ID); err != nil {
		t.Fatal(err)
	}
	if gone, err := repo.DeleteRemote(second.URI, saved.ID); err != nil || !gone {
		t.Fatalf("her answered reply taken away: %v (%v)", gone, err)
	}
	var (
		emptied  string
		removed  bool
		answerIs string
	)
	if err := db.QueryRow(`SELECT (SELECT body FROM nodes WHERE id = ?), (SELECT deleted_at IS NOT NULL FROM nodes WHERE id = ?), (SELECT body FROM nodes WHERE id = 100920)`, second.ID, second.ID).Scan(&emptied, &removed, &answerIs); err != nil {
		t.Fatal(err)
	}
	if emptied != "" || !removed || answerIs != "Ana answers" {
		t.Errorf("after: hers %q (removed %v), Ana's %q", emptied, removed, answerIs)
	}
	// It cannot be answered again, and Ana's answer going lets it go too.
	if _, _, err := repo.UpsertRemote(answer("https://mastodon.example/users/alice/statuses/30", second.ID)); !errors.Is(err, ErrRemoteParent) {
		t.Errorf("answering what was taken away: %v", err)
	}
	if _, err := db.Exec(`DELETE FROM nodes WHERE id = 100920`); err != nil {
		t.Fatal(err)
	}

	// Taken away there, a reply is one fewer said here.
	if gone, err := repo.DeleteRemote(second.URI, saved.ID); err != nil || !gone || said(10) != 1 || said(first.ID) != 0 {
		t.Errorf("her reply taken away: %v (%v), counted %d and %d", gone, err, said(10), said(first.ID))
	}
	if gone, err := repo.DeleteRemote(first.URI, saved.ID); err != nil || !gone || said(10) != 0 {
		t.Errorf("her other reply taken away: %v (%v), counted %d", gone, err, said(10))
	}

	// A post of hers that came with pictures is a photo post here, and its
	// list of pictures goes when it does.
	withPictures := note()
	withPictures.Type = constants.NodeMediumPhotoEntityType
	withPictures.URI = "https://mastodon.example/users/alice/statuses/40"
	withPictures.Body = ""
	photo, created, err := repo.UpsertRemote(withPictures)
	if err != nil || !created || photo.Type != constants.NodeMediumPhotoEntityType || photo.Service != "photo-service" || photo.OwnerID != saved.ID {
		t.Fatalf("her photo post was kept as %+v (%v)", photo, err)
	}
	if _, err := db.Exec(`INSERT INTO photo_files (node_id, position, filename, mimetype) VALUES (?, 0, 'one.png', 'image/png'), (?, 1, 'two.png', 'image/png')`, photo.ID, photo.ID); err != nil {
		t.Fatal(err)
	}
	if gone, err := repo.DeleteRemote(photo.URI, saved.ID); err != nil || !gone {
		t.Fatalf("her photo post taken away: %v (%v)", gone, err)
	}
	var listed int
	if err := db.QueryRow(`SELECT COUNT(*) FROM photo_files WHERE node_id = ?`, photo.ID).Scan(&listed); err != nil || listed != 0 {
		t.Errorf("its pictures are still listed: %d (%v)", listed, err)
	}
	// Nothing else is kept from another server: not an article, say.
	article := note()
	article.Type = "node.medium.text-service.article.v1"
	article.URI = "https://mastodon.example/users/alice/statuses/41"
	if _, _, err := repo.UpsertRemote(article); !errors.Is(err, ErrRemoteType) {
		t.Errorf("an article from another server: %v", err)
	}

	// Taken away where it was written, it is taken away here: by its
	// author, and nobody else, and never something that was made here.
	if _, err := db.Exec(`INSERT INTO edges (type, node_a_id, node_a_type, node_b_id, node_b_type, created_by, modified_by, created_at, updated_at) VALUES ('edge.base.voteup.v1', 1, 'node.actor.person-service.person.v1', ?, 'node.medium.text-service.note.v1', 1, 1, NOW(), NOW())`, kept.ID); err != nil {
		t.Fatal(err)
	}
	for name, try := range map[string]struct {
		uri   string
		owner int64
	}{
		"by somebody else":         {kept.URI, bobSaved.ID},
		"a person":                 {saved.URI, saved.ID},
		"something made here":      {"", 1},
		"an address nothing is at": {"https://mastodon.example/nothing", saved.ID},
	} {
		if gone, err := repo.DeleteRemote(try.uri, try.owner); err != nil || gone {
			t.Errorf("%s: deleted %v (%v)", name, gone, err)
		}
	}
	if gone, err := repo.DeleteRemote(kept.URI, saved.ID); err != nil || !gone {
		t.Errorf("by its author: %v (%v)", gone, err)
	}
	var left, likes int
	if err := db.QueryRow(`SELECT (SELECT COUNT(*) FROM nodes WHERE id = ?), (SELECT COUNT(*) FROM edges WHERE node_b_id = ?)`, kept.ID, kept.ID).Scan(&left, &likes); err != nil || left != 0 || likes != 0 {
		t.Errorf("after: %d node, %d likes (%v)", left, likes, err)
	}
	if again, _ := repo.DeleteRemote(kept.URI, saved.ID); again {
		t.Error("deleted twice")
	}
	if err := db.QueryRow(`SELECT COUNT(*) FROM nodes WHERE id IN (1, 10)`).Scan(&left); err != nil || left != 2 {
		t.Errorf("what was made here: %d left", left)
	}

	// Her account closed there: she goes, with what she posted and every
	// follow that touched her. Nobody made here goes with her.
	if _, _, err := repo.UpsertRemote(note()); err != nil {
		t.Fatal(err)
	}
	for _, edge := range []string{
		`INSERT INTO edges (type, node_a_id, node_a_type, node_b_id, node_b_type, created_by, modified_by, created_at, updated_at) VALUES ('edge.actor.follow.v1', 1, 'p', ?, 'p', 1, 1, NOW(), NOW())`,
		`INSERT INTO edges (type, node_a_id, node_a_type, node_b_id, node_b_type, created_by, modified_by, created_at, updated_at) VALUES ('edge.actor.follow.v1', ?, 'p', 1, 'p', 1, 1, NOW(), NOW())`,
	} {
		if _, err := db.Exec(edge, saved.ID); err != nil {
			t.Fatal(err)
		}
	}
	for _, not := range []string{"", "https://mastodon.example/nobody", note().URI} {
		if gone, _, err := repo.DeleteRemoteActor(not); err != nil || gone {
			t.Errorf("%q: deleted %v (%v)", not, gone, err)
		}
	}
	gone, neighbours, err := repo.DeleteRemoteActor(saved.URI)
	if err != nil || !gone || len(neighbours) != 1 || neighbours[0] != 1 {
		t.Errorf("alice: deleted %v, neighbours %v (%v)", gone, neighbours, err)
	}
	var hers, edges, ours int
	if err := db.QueryRow(`SELECT (SELECT COUNT(*) FROM nodes WHERE id = ? OR owner_id = ?), (SELECT COUNT(*) FROM edges WHERE node_a_id = ? OR node_b_id = ?), (SELECT COUNT(*) FROM nodes WHERE id IN (1, 10))`, saved.ID, saved.ID, saved.ID, saved.ID).Scan(&hers, &edges, &ours); err != nil || hers != 0 || edges != 0 || ours != 2 {
		t.Errorf("after: %d of hers, %d edges, %d of ours (%v)", hers, edges, ours, err)
	}
	// Bob, on the same server, is untouched.
	if still, _ := repo.ReadByURI(bobSaved.URI); still == nil {
		t.Error("somebody else from her server went with her")
	}

	// Somebody on Bluesky, under an at:// URI.
	carol, created, err := repo.UpsertRemote(&entities.AnahitaNode{
		Type:         constants.NodeActorATProtoPersonEntityType,
		URI:          "at://did:plc:ewvi7nxzyoun6zhxrhs64oiz",
		OriginDomain: "bsky.social",
		Name:         "Carol",
		Alias:        "carol.bsky.social",
	})
	if err != nil || !created || carol.Service != "atproto-service" {
		t.Errorf("carol: %+v (%v)", carol, err)
	}
}

// A group of another server owns what it repeats, and each post names who
// wrote it: a person of another server, never the group and never somebody
// here (roadmap row 73).
func TestAGroupOfAnotherServerOwnsWhatItRepeats(t *testing.T) {
	t.Setenv("ENV", "prod")
	t.Setenv("DOMAIN_NAME", "example.org")

	db := accessTestDB(t)
	for _, statement := range []string{
		`DELETE FROM edges`,
		`DELETE FROM nodes`,
		`INSERT INTO nodes (id,type,service,name,alias,access,enabled,created_at,updated_at) VALUES
			(1,'node.actor.person-service.person.v1','person-service','Ana','ana','public',1,NOW(),NOW())`,
	} {
		if _, err := db.Exec(statement); err != nil {
			t.Fatalf("seed: %v\n%s", err, statement)
		}
	}
	repo := NewNodesRepo(db)

	group, created, err := repo.UpsertRemote(&entities.AnahitaNode{
		Type:         constants.NodeActorActivityPubGroupEntityType,
		URI:          "https://lemmy.example/c/rust",
		OriginDomain: "lemmy.example",
		Name:         "Rust",
		Alias:        "rust@lemmy.example",
	})
	if err != nil || !created || group.Type != constants.NodeActorActivityPubGroupEntityType || !group.IsRemote() {
		t.Fatalf("keeping the group: %+v (created %v, %v)", group, created, err)
	}

	bob, _, err := repo.UpsertRemote(&entities.AnahitaNode{
		Type:         constants.NodeActorActivityPubPersonEntityType,
		URI:          "https://pixelfed.example/users/bob",
		OriginDomain: "pixelfed.example",
		Name:         "Bob",
		Alias:        "bob@pixelfed.example",
	})
	if err != nil {
		t.Fatalf("keeping bob: %v", err)
	}

	post := func(owner, author int64) *entities.AnahitaNode {
		return &entities.AnahitaNode{
			Type:         constants.NodeMediumNoteEntityType,
			URI:          "https://pixelfed.example/p/1",
			OriginDomain: "pixelfed.example",
			Body:         "Hello, the group.",
			OwnerID:      owner,
			CreatedBy:    author,
			CreatedAt:    time.Now(),
		}
	}

	// Kept on the group, written by bob.
	saved, created, err := repo.UpsertRemote(post(group.ID, bob.ID))
	if err != nil || !created {
		t.Fatalf("keeping the post: %+v (created %v, %v)", saved, created, err)
	}
	if saved.OwnerID != group.ID || saved.OwnerType != constants.NodeActorActivityPubGroupEntityType || saved.CreatedBy != bob.ID {
		t.Errorf("the post was kept as owned by %d (%s), written by %d; want the group, written by bob %d",
			saved.OwnerID, saved.OwnerType, saved.CreatedBy, bob.ID)
	}

	// Not written by the group, nor by nobody, nor by somebody here.
	for i, author := range []int64{0, group.ID, 1} {
		refused := post(group.ID, author)
		refused.URI = fmt.Sprintf("https://pixelfed.example/p/refused-%d", i)
		if _, _, err := repo.UpsertRemote(refused); !errors.Is(err, ErrRemoteAuthor) {
			t.Errorf("written by %d: got %v, want %v", author, err, ErrRemoteAuthor)
		}
	}

	// Taken away by the group that owns it, and by nobody else.
	if deleted, err := repo.DeleteRemote(saved.URI, bob.ID); err != nil || deleted {
		t.Errorf("bob took the group's post away: %v, %v", deleted, err)
	}
	if deleted, err := repo.DeleteRemote(saved.URI, group.ID); err != nil || !deleted {
		t.Errorf("the group took its post away: %v, %v", deleted, err)
	}
}

// A group here is posted in from elsewhere: the post is the group's, written
// by a person of another server, and taken away by the group's name, as its
// author takes it back. A person here owns nothing from elsewhere (roadmap
// row 73, phase 4).
func TestAGroupHereOwnsWhatIsPostedInItFromElsewhere(t *testing.T) {
	t.Setenv("ENV", "prod")
	t.Setenv("DOMAIN_NAME", "example.org")

	db := accessTestDB(t)
	for _, statement := range []string{
		`DELETE FROM edges`,
		`DELETE FROM nodes`,
		`INSERT INTO nodes (id,type,service,name,alias,access,enabled,created_at,updated_at) VALUES
			(1,'node.actor.person-service.person.v1','person-service','Kira','kira','public',1,NOW(),NOW()),
			(2,'node.actor.group-service.group.v1','group-service','Bajor','bajor','public',1,NOW(),NOW())`,
	} {
		if _, err := db.Exec(statement); err != nil {
			t.Fatalf("seed: %v\n%s", err, statement)
		}
	}
	repo := NewNodesRepo(db)

	amos, _, err := repo.UpsertRemote(&entities.AnahitaNode{
		Type:         constants.NodeActorActivityPubPersonEntityType,
		URI:          "https://lemmy.example/u/amos",
		OriginDomain: "lemmy.example",
		Name:         "Amos",
		Alias:        "amos@lemmy.example",
	})
	if err != nil {
		t.Fatalf("keeping amos: %v", err)
	}
	post := func(uri string, owner, author int64) *entities.AnahitaNode {
		return &entities.AnahitaNode{
			Type:         constants.NodeMediumNoteEntityType,
			URI:          uri,
			OriginDomain: "lemmy.example",
			Body:         "The Rocinante is in dock.",
			OwnerID:      owner,
			CreatedBy:    author,
			CreatedAt:    time.Now(),
		}
	}

	saved, created, err := repo.UpsertRemote(post("https://lemmy.example/post/1", 2, amos.ID))
	if err != nil || !created || saved.OwnerID != 2 || saved.OwnerType != constants.NodeActorGroupEntityType || saved.CreatedBy != amos.ID {
		t.Fatalf("kept as %+v (created %v, %v); want Bajor's, written by amos", saved, created, err)
	}
	// Not written by somebody here, and not on a person here.
	if _, _, err := repo.UpsertRemote(post("https://lemmy.example/post/2", 2, 1)); !errors.Is(err, ErrRemoteAuthor) {
		t.Errorf("written by kira: %v, want %v", err, ErrRemoteAuthor)
	}
	if _, _, err := repo.UpsertRemote(post("https://lemmy.example/post/3", 1, amos.ID)); !errors.Is(err, ErrRemoteOwner) {
		t.Errorf("on kira's profile: %v, want %v", err, ErrRemoteOwner)
	}

	if deleted, err := repo.DeleteRemote(saved.URI, 2); err != nil || !deleted {
		t.Errorf("taken away in the group's name: %v, %v", deleted, err)
	}
}

// A group of another server that somebody here posted in keeps its node when
// it goes, with their post on it; what came from it goes, and so does
// every follow of it. One nobody here posted in goes whole (roadmap row 73).
func TestAGroupPostedInHereKeepsItsNodeWhenItGoes(t *testing.T) {
	t.Setenv("ENV", "prod")
	t.Setenv("DOMAIN_NAME", "example.org")

	db := accessTestDB(t)
	for _, statement := range []string{
		`DELETE FROM edges`,
		`DELETE FROM nodes`,
		`INSERT INTO nodes (id,type,service,name,alias,access,enabled,created_at,updated_at) VALUES
			(1,'node.actor.person-service.person.v1','person-service','Ana','ana','public',1,NOW(),NOW())`,
	} {
		if _, err := db.Exec(statement); err != nil {
			t.Fatalf("seed: %v\n%s", err, statement)
		}
	}
	repo := NewNodesRepo(db)

	keepGroup := func(name string) *entities.AnahitaNode {
		group, _, err := repo.UpsertRemote(&entities.AnahitaNode{
			Type:         constants.NodeActorActivityPubGroupEntityType,
			URI:          "https://lemmy.example/c/" + name,
			OriginDomain: "lemmy.example",
			Name:         name,
			Alias:        name + "@lemmy.example",
		})
		if err != nil {
			t.Fatalf("keeping %s: %v", name, err)
		}
		if _, err := db.Exec(`INSERT INTO edges (type, node_a_id, node_a_type, node_b_id, node_b_type, created_at) VALUES (?, 1, ?, ?, ?, NOW())`,
			constants.EdgeFollowEntityType, constants.NodeActorPersonEntityType, group.ID, group.Type); err != nil {
			t.Fatal(err)
		}
		return group
	}
	rust, zig := keepGroup("rust"), keepGroup("zig")

	// Ana's post in rust, made here.
	if _, err := db.Exec(`INSERT INTO nodes (id,type,service,name,body,access,enabled,owner_id,owner_type,created_by,created_at,updated_at) VALUES
		(500,?,'text-service','','Hello','public',1,?,?,1,NOW(),NOW())`,
		constants.NodeMediumNoteEntityType, rust.ID, rust.Type); err != nil {
		t.Fatal(err)
	}

	for _, group := range []*entities.AnahitaNode{rust, zig} {
		if gone, _, err := repo.DeleteRemoteActor(group.URI); err != nil || !gone {
			t.Fatalf("removing %s: %v, %v", group.Name, gone, err)
		}
	}

	count := func(query string, args ...any) int {
		var n int
		if err := db.QueryRow(query, args...).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	if n := count(`SELECT COUNT(*) FROM nodes WHERE id IN (?, 500)`, rust.ID); n != 2 {
		t.Errorf("rust and ana's post in it: %d of 2 left", n)
	}
	if n := count(`SELECT COUNT(*) FROM nodes WHERE id = ?`, zig.ID); n != 0 {
		t.Error("zig, which nobody here posted in, is still kept")
	}
	if n := count(`SELECT COUNT(*) FROM edges WHERE node_b_id IN (?, ?)`, rust.ID, zig.ID); n != 0 {
		t.Errorf("%d follows of the groups are left", n)
	}
	// Somebody of another server who posted in a group here, and in rust,
	// kept on each and written by them: their posts go with them.
	bob, _, err := repo.UpsertRemote(&entities.AnahitaNode{
		Type:         constants.NodeActorActivityPubPersonEntityType,
		URI:          "https://pixelfed.example/users/bob",
		OriginDomain: "pixelfed.example",
		Name:         "Bob",
		Alias:        "bob@pixelfed.example",
	})
	if err != nil {
		t.Fatalf("keeping bob: %v", err)
	}
	if _, err := db.Exec(`INSERT INTO nodes (id,type,service,name,alias,access,enabled,created_at,updated_at) VALUES
		(600,'node.actor.group-service.group.v1','group-service','Ceres','ceres','public',1,NOW(),NOW())`); err != nil {
		t.Fatal(err)
	}
	for i, owner := range []*entities.AnahitaNode{{ID: 600, Type: constants.NodeActorGroupEntityType}, rust} {
		if _, err := db.Exec(`INSERT INTO nodes (id,type,service,name,body,uri,origin_domain,access,enabled,owner_id,owner_type,created_by,created_at,updated_at) VALUES
			(?,?,'text-service','','Bob here',?,'pixelfed.example','public',1,?,?,?,NOW(),NOW())`,
			601+i, constants.NodeMediumNoteEntityType, fmt.Sprintf("https://pixelfed.example/p/%d", i), owner.ID, owner.Type, bob.ID); err != nil {
			t.Fatal(err)
		}
	}
	if gone, _, err := repo.DeleteRemoteActor(bob.URI); err != nil || !gone {
		t.Fatalf("removing bob: %v, %v", gone, err)
	}
	if n := count(`SELECT COUNT(*) FROM nodes WHERE id IN (601, 602)`); n != 0 {
		t.Errorf("%d of bob's posts in groups are left", n)
	}
	if n := count(`SELECT COUNT(*) FROM nodes WHERE id IN (?, 500, 600)`, rust.ID); n != 3 {
		t.Errorf("rust, ana's post in it and the group here: %d of 3 left", n)
	}

	// Cy's post in the group here, which Ana answered, and Cy's reply
	// under it, and Cy's own post nobody answered: the answered one is
	// emptied and kept, with Cy, for Ana's answer; the rest go.
	cy, _, err := repo.UpsertRemote(&entities.AnahitaNode{
		Type:         constants.NodeActorActivityPubPersonEntityType,
		URI:          "https://pixelfed.example/users/cy",
		OriginDomain: "pixelfed.example",
		Name:         "Cy",
		Alias:        "cy@pixelfed.example",
	})
	if err != nil {
		t.Fatalf("keeping cy: %v", err)
	}
	for _, statement := range []string{
		fmt.Sprintf(`INSERT INTO nodes (id,type,service,name,body,uri,origin_domain,access,enabled,owner_id,owner_type,created_by,root_id,parent_id,created_at,updated_at) VALUES
			(700,'%[1]s','text-service','','Cy here','https://pixelfed.example/p/700','pixelfed.example','public',1,600,'%[2]s',%[3]d,NULL,NULL,NOW(),NOW()),
			(701,'%[1]s','text-service','','Ana answers',NULL,NULL,'public',1,1,'%[4]s',1,700,700,NOW(),NOW()),
			(702,'%[1]s','text-service','','Cy again','https://pixelfed.example/p/702','pixelfed.example','public',1,%[3]d,'%[5]s',%[3]d,700,700,NOW(),NOW()),
			(703,'%[1]s','text-service','','Cy alone','https://pixelfed.example/p/703','pixelfed.example','public',1,%[3]d,'%[5]s',%[3]d,NULL,NULL,NOW(),NOW())`,
			constants.NodeMediumNoteEntityType, constants.NodeActorGroupEntityType, cy.ID, constants.NodeActorPersonEntityType, cy.Type),
	} {
		if _, err := db.Exec(statement); err != nil {
			t.Fatalf("%v\n%s", err, statement)
		}
	}
	if gone, _, err := repo.DeleteRemoteActor(cy.URI); err != nil || !gone {
		t.Fatalf("removing cy: %v, %v", gone, err)
	}
	var body string
	var deleted bool
	if err := db.QueryRow(`SELECT body, deleted_at IS NOT NULL FROM nodes WHERE id = 700`).Scan(&body, &deleted); err != nil {
		t.Fatalf("cy's answered post is gone: %v", err)
	}
	if body != "" || !deleted {
		t.Errorf("cy's answered post kept as %q, deleted %v; want emptied", body, deleted)
	}
	if n := count(`SELECT COUNT(*) FROM nodes WHERE id IN (?, 701)`, cy.ID); n != 2 {
		t.Errorf("cy and ana's answer: %d of 2 left", n)
	}
	if n := count(`SELECT COUNT(*) FROM nodes WHERE id IN (702, 703)`); n != 0 {
		t.Errorf("%d of cy's unanswered posts are left", n)
	}

	// Ana's answer goes: asked again, Cy goes, with the emptied post.
	if _, err := db.Exec(`DELETE FROM nodes WHERE id = 701`); err != nil {
		t.Fatal(err)
	}
	if gone, _, err := repo.DeleteRemoteActor(cy.URI); err != nil || !gone {
		t.Fatalf("removing cy again: %v, %v", gone, err)
	}
	if n := count(`SELECT COUNT(*) FROM nodes WHERE id IN (?, 700)`, cy.ID); n != 0 {
		t.Errorf("cy and the emptied post: %d left", n)
	}
}

// THE RULE THIS GUARDS (roadmap row 200, phase 3): an event of another
// server is kept once, by its address, with when it is and no handle; its
// changes of time follow it; it is listed where events are, answered as
// one here is, and goes with its organiser's Delete.
func TestAnEventOfAnotherServer(t *testing.T) {
	t.Setenv("ENV", "prod")
	t.Setenv("DOMAIN_NAME", "example.org")

	db := accessTestDB(t)
	for _, statement := range []string{
		`DELETE FROM edges`,
		`DELETE FROM events`,
		`DELETE FROM nodes`,
		`INSERT INTO nodes (id,type,service,name,alias,access,enabled,created_at,updated_at) VALUES
			(1,'node.actor.person-service.person.v1','person-service','Ana','ana','public',1,NOW(),NOW())`,
	} {
		if _, err := db.Exec(statement); err != nil {
			t.Fatalf("seed: %v\n%s", err, statement)
		}
	}
	repo := NewNodesRepo(db)
	events := NewEventsRepo(db)

	starts := time.Now().UTC().Add(48 * time.Hour).Truncate(time.Second)
	sent := func(starts time.Time) *entities.AnahitaNode {
		return &entities.AnahitaNode{
			Type:         constants.NodeActorActivityPubEventEntityType,
			URI:          "https://friendica.example/objects/supper",
			OriginDomain: "friendica.example",
			Name:         "Winter supper",
			Alias:        "supper@friendica.example",
			StartsAt:     starts,
			EndsAt:       starts.Add(3 * time.Hour),
		}
	}

	kept, created, err := repo.UpsertRemote(sent(starts))
	if err != nil || !created || kept.Alias != "" || !kept.IsRemote() || !kept.StartsAt.Equal(starts) || !kept.EndsAt.Equal(starts.Add(3*time.Hour)) {
		t.Fatalf("keeping it: %+v (created %v, %v)", kept, created, err)
	}
	later := starts.Add(time.Hour)
	again, created, err := repo.UpsertRemote(sent(later))
	if err != nil || created || again.ID != kept.ID || !again.StartsAt.Equal(later) {
		t.Errorf("moved: %+v (created %v, %v)", again, created, err)
	}
	ends := sent(starts)
	ends.EndsAt = starts.Add(-time.Hour)
	if _, _, err := repo.UpsertRemote(ends); !errors.Is(err, ErrRemoteEvent) {
		t.Errorf("one that ends before it starts: %v", err)
	}

	if err := events.Save(&EventDetails{NodeID: kept.ID, TimezoneName: "Europe/Paris"}); err != nil {
		t.Fatal(err)
	}
	if got, err := events.Rsvp(kept.ID, 1, constants.EventRsvpGoing); err != nil || got != constants.EventRsvpSaved {
		t.Fatalf("answering it: %q (%v)", got, err)
	}
	open, _, err := events.BrowseOpen(replyViewer(0), entities.EventDiscoverFilter{}, 20, 0)
	if err != nil || len(open) != 1 || open[0] != kept.ID {
		t.Errorf("what is on: %v (%v)", open, err)
	}
	mine, _, err := events.BrowseFor(1, constants.EventListUpcoming, 20, 0)
	if err != nil || len(mine) != 1 || mine[0] != kept.ID {
		t.Errorf("Ana's upcoming: %v (%v)", mine, err)
	}

	if removed, _, err := repo.DeleteRemoteActor(kept.URI); err != nil || !removed {
		t.Fatalf("its Delete: %v (%v)", removed, err)
	}
	if mine, _, _ := events.BrowseFor(1, constants.EventListUpcoming, 20, 0); len(mine) != 0 {
		t.Errorf("Ana's upcoming after its Delete: %v", mine)
	}

	// Its organiser removed (refused here, say): their events go with
	// them, and Ana, who answered one, is among those to put right.
	naomi, _, err := repo.UpsertRemote(&entities.AnahitaNode{
		Type: constants.NodeActorActivityPubPersonEntityType, URI: "https://friendica.example/profile/naomi",
		OriginDomain: "friendica.example", Name: "Naomi", Alias: "naomi@friendica.example",
	})
	if err != nil {
		t.Fatal(err)
	}
	dinner, _, err := repo.UpsertRemote(sent(starts))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO edges (type,node_a_id,node_a_type,node_b_id,node_b_type,created_at,updated_at)
		VALUES (?,?,?,?,?,NOW(),NOW())`, constants.EdgeActorHostEntityType, naomi.ID, naomi.Type, dinner.ID, dinner.Type); err != nil {
		t.Fatal(err)
	}
	if err := events.Save(&EventDetails{NodeID: dinner.ID}); err != nil {
		t.Fatal(err)
	}
	if _, err := events.Rsvp(dinner.ID, 1, constants.EventRsvpGoing); err != nil {
		t.Fatal(err)
	}
	removed, neighbours, err := repo.DeleteRemoteActor(naomi.URI)
	if err != nil || !removed {
		t.Fatalf("removing the organiser: %v (%v)", removed, err)
	}
	var left int
	if err := db.QueryRow(`SELECT COUNT(*) FROM nodes WHERE id IN (?, ?)`, naomi.ID, dinner.ID).Scan(&left); err != nil || left != 0 {
		t.Errorf("%d of the organiser and their event left (%v)", left, err)
	}
	if !slices.Contains(neighbours, int64(1)) {
		t.Errorf("Ana is not among those to put right: %v", neighbours)
	}
}
