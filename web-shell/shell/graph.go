package shell

import (
	"anahita-libs/constants"
	"anahita-libs/data/entities"
	"anahita-libs/data/services"
	"anahita-libs/feeds"
	"anahita-libs/posts"
)

// GraphReader reads through the graph, as a visitor.
type GraphReader struct {
	Nodes      services.GraphNodeGRPCInterface
	Actors     services.ActorsGRPCInterface
	Media      services.MediaGRPCInterface
	FeedActor  services.FeedActorGRPCInterface
	FeedCustom services.FeedCustomGRPCInterface
}

// CustomPosts is the newest posts a custom feed's definition selects, as
// somebody not signed in may see them (roadmap row 186 of anahita-web).
func (g *GraphReader) CustomPosts(def *feeds.Definition, ownerID int64, limit uint64) ([]*entities.AnahitaNode, error) {
	if g.FeedCustom == nil {
		return nil, nil
	}
	return g.FeedCustom.Browse(def, ownerID, feeds.Cursor{}, limit, entities.NewViewer(), "")
}

// Location reads a location as it is kept: a location is the site's, and
// whether it is there is asked of it (rss.go).
func (g *GraphReader) Location(id int64) (*entities.AnahitaNode, error) {
	return g.Nodes.Read(id)
}

// Posts is a profile's newest posts, as somebody not signed in may see
// them: what was posted on it, of every kind, and not what its owner
// reposted or replied elsewhere (roadmap row 186 of anahita-web).
func (g *GraphReader) Posts(actorID int64, limit uint64) ([]*entities.AnahitaNode, error) {
	if g.FeedActor == nil {
		return nil, nil
	}
	req := services.NewFeedActorRequest().Browse
	req.ActorID = actorID
	req.Filter = constants.FeedFilterPosts
	req.IncludeReposts = false
	req.Limit = limit
	for _, kind := range posts.Kinds {
		req.MediumEntityTypes = append(req.MediumEntityTypes, kind.Type)
	}
	return g.FeedActor.Browse(req, entities.NewViewer())
}

func (g *GraphReader) Person(alias string) (*entities.AnahitaNode, error) {
	return g.ActorByAlias(alias, constants.NodeActorPersonEntityType)
}

// ActorByAlias reads a profile of one kind by its alias.
func (g *GraphReader) ActorByAlias(alias, nodeType string) (*entities.AnahitaNode, error) {
	req := services.NewGraphNodeRequest().ReadByAlias
	req.Alias = alias
	req.NodeType = nodeType

	// The alias gives the id and nothing more: the lookup takes no viewer,
	// so what it returns is not used.
	node, err := g.Nodes.ReadByAlias(req)
	if err != nil || node == nil || node.ID == 0 {
		return nil, err
	}

	return g.Actor(node.ID, nodeType)
}

func (g *GraphReader) Actor(id int64, nodeType string) (*entities.AnahitaNode, error) {
	return g.Actors.ReadOfType(id, nodeType, entities.NewViewer())
}

// Feed reads a node as it is kept, which is not access-checked: whether a
// feed may be described is asked of it (pages.go).
func (g *GraphReader) Feed(id int64) (*entities.AnahitaNode, error) {
	return g.Nodes.Read(id)
}

// PhotoFiles is the pictures of these photo posts, each post's in order.
func (g *GraphReader) PhotoFiles(postIDs []int64) ([]*entities.PhotoFile, error) {
	return g.Media.BrowsePhotoFiles(postIDs)
}

func (g *GraphReader) Medium(id int64) (*entities.AnahitaNode, error) {
	return g.Media.Read(id, entities.NewViewer())
}

// FileSigner signs through file-grpc-service.
type FileSigner struct {
	Files services.FilesGRPCInterface
}

func (f *FileSigner) Sign(key string) (string, error) {
	req := services.NewFileRequest().Presign
	req.Path = key
	return f.Files.Presign(req)
}

// CardFiles is where profiles' link cards are read from and kept,
// file-grpc-service (package cards).
type CardFiles struct {
	Files services.FilesGRPCInterface
}

func (f *CardFiles) Read(key string) ([]byte, error) {
	file, err := f.Files.Read(&services.FileReadRequest{Path: key})
	if err != nil {
		return nil, err
	}
	return file.Content, nil
}

func (f *CardFiles) Exists(key string) (bool, error) {
	return f.Files.Exists(&services.FileExistsRequest{Path: key})
}

func (f *CardFiles) Add(key string, content []byte, mimetype string) error {
	_, err := f.Files.Add(&services.FileAddRequest{
		Path:     key,
		Content:  content,
		Mimetype: mimetype,
		Size:     int64(len(content)),
	})
	return err
}

func (f *CardFiles) Delete(key string) error {
	return f.Files.Delete(&services.FileDeleteRequest{Path: key})
}
