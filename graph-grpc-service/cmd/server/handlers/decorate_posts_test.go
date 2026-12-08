package handlers

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"sort"
	"strings"
	"testing"

	"anahita-libs/constants"
	"anahita-libs/data/entities"
)

// notPostLists are the handlers that send nodes but are no list of posts
// for a viewer, each with why. Every other handler that sends nodes
// finishes them with decoratePosts.
var notPostLists = map[string]string{
	"actorHandler.Add":                    "a profile",
	"actorHandler.BatchRead":              "profiles",
	"actorHandler.Browse":                 "profiles",
	"actorHandler.Edit":                   "a profile",
	"actorHandler.Read":                   "a profile",
	"nodeHandler.Add":                     "any node, for the services, by id",
	"nodeHandler.BatchAdd":                "any node, for the services",
	"nodeHandler.BatchEdit":               "any node, for the services",
	"nodeHandler.BatchRead":               "any node, for the services, by id",
	"nodeHandler.BatchReadByAliases":      "any node, for the services",
	"nodeHandler.Browse":                  "any node, for the services",
	"nodeHandler.BrowseMutualConnections": "profiles",
	"nodeHandler.Edit":                    "any node, for the services",
	"nodeHandler.Read":                    "any node, for the services, by id",
	"nodeHandler.ReadByAlias":             "any node, for the services",
	"nodeHandler.ReadByURI":               "any node, for the services",
	"nodeHandler.ReadByUUID":              "any node, for the services",
	"nodeHandler.UpsertRemote":            "a node from elsewhere, as kept",
	"repostHandler.Add":                   "the repost just made",
	"repostHandler.Browse":                "the reposts themselves, for the services",
	"repostHandler.BrowseAuthors":         "profiles",
	"repostHandler.Read":                  "a repost, for its author",
	"mediumHandler.Add":                   "the post just made",
	"mediumHandler.AddThread":             "the thread just made",
	"mediumHandler.BrowseAuthored":        "a person's own copy of what they wrote",
	"graphHandler.BrowseNeighbours":       "ids, read again by BatchRead",
	"graphHandler.BrowseOrderedByDegree":  "profiles and tags by how connected",
	"graphHandler.Trending":               "hashtags",
}

// TestEveryListOfPostsIsDecorated reads this package's handlers and names
// any that sends nodes without finishing them with decoratePosts and is not
// in notPostLists: a new list of posts cannot leave out the viewer's marks
// or the tags (roadmap row 204 of anahita-web).
func TestEveryListOfPostsIsDecorated(t *testing.T) {
	files, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}

	fset := token.NewFileSet()
	decorated := []string{}
	for _, file := range files {
		name := file.Name()
		if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		parsed, err := parser.ParseFile(fset, name, nil, 0)
		if err != nil {
			t.Fatal(err)
		}

		for _, decl := range parsed.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Recv == nil || fn.Body == nil {
				continue
			}
			handler := receiverName(fn) + "." + fn.Name.Name
			sends, decorates := false, false
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				call, ok := n.(*ast.CallExpr)
				if !ok {
					return true
				}
				switch callee := call.Fun.(type) {
				case *ast.SelectorExpr:
					if callee.Sel.Name == "NodesToGrpc" || callee.Sel.Name == "NodeToGrpc" {
						sends = true
					}
				case *ast.Ident:
					if callee.Name == "decoratePosts" {
						decorates = true
					}
				}
				return true
			})

			_, excused := notPostLists[handler]
			switch {
			case sends && !decorates && !excused:
				t.Errorf("%s sends nodes without decoratePosts: call it, or say in notPostLists why it is no list of posts", handler)
			case decorates && excused:
				t.Errorf("%s calls decoratePosts but is in notPostLists", handler)
			case decorates:
				decorated = append(decorated, handler)
			}
		}
	}

	sort.Strings(decorated)
	want := []string{
		"feedActorHandler.Browse",
		"feedCustomHandler.Browse",
		"feedLeadersHandler.Browse",
		"graphHandler.BrowseConnectionNodes",
		"mediumHandler.BatchRead",
		"mediumHandler.Browse",
		"mediumHandler.BrowseCitedBy",
		"mediumHandler.BrowseQuotes",
		"mediumHandler.BrowseSaved",
		"mediumHandler.Edit",
		"mediumHandler.Read",
		"mediumHandler.Thread",
		"searchHandler.Browse",
	}
	if strings.Join(decorated, "\n") != strings.Join(want, "\n") {
		t.Errorf("the lists of posts are\n%s\nwant\n%s", strings.Join(decorated, "\n"), strings.Join(want, "\n"))
	}
}

func receiverName(fn *ast.FuncDecl) string {
	switch recv := fn.Recv.List[0].Type.(type) {
	case *ast.StarExpr:
		if ident, ok := recv.X.(*ast.Ident); ok {
			return ident.Name
		}
	case *ast.Ident:
		return recv.Name
	}
	return "?"
}

// The handles a text names, as nodes.alias keeps them.
func TestMentionedHandles(t *testing.T) {
	got := mentionedHandles("@Moss and @worf@DS9.example, @amos.bsky.social, @roy@here.example. Again @moss.", "here.example")
	want := "moss,worf@ds9.example,amos.bsky.social,roy"
	if strings.Join(got, ",") != want {
		t.Errorf("got %v; want %s", got, want)
	}
}

// What a list shows: a repost's post in its place; no profile, no tag, no
// repost whose post is not there.
func TestShownPosts(t *testing.T) {
	node := func(id int64, kind string) *entities.AnahitaNode {
		n := entities.NewAnahitaNode()
		n.ID = id
		n.Type = kind
		return n
	}
	note := "node.medium.text-service.note.v1"
	repost := node(3, constants.NodeBaseRepostType)
	repost.Parent = node(4, note)
	gone := node(5, constants.NodeBaseRepostType)
	gone.Parent = nil

	got := []int64{}
	for _, post := range shownPosts([]*entities.AnahitaNode{
		node(1, note),
		node(2, "node.actor.person-service.person.v1"),
		repost,
		gone,
		node(6, constants.NodeBaseHashtagEntityType),
		nil,
	}) {
		got = append(got, post.ID)
	}
	if len(got) != 2 || got[0] != 1 || got[1] != 4 {
		t.Errorf("shown %v; want [1 4]", got)
	}
}
