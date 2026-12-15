package handlers

import (
	"strings"
	"testing"

	"anahita-libs/constants"
	"anahita-libs/data/entities"
	an_services "anahita-libs/data/services"
	"feed/data/services"
)

// signingFiles signs every path, so that one left unsigned shows.
type signingFiles struct {
	an_services.FilesGRPCInterface
}

func (signingFiles) BatchPresign(paths []string) ([]string, error) {
	out := make([]string, len(paths))
	for i, path := range paths {
		out[i] = "https://media.example/" + path + "?signed"
	}
	return out, nil
}

func profile(id int64, photo string) *entities.AnahitaNode {
	n := entities.NewAnahitaNode()
	n.ID = id
	n.Type = constants.NodeActorPersonEntityType
	n.AvatarFilename = photo
	return n
}

// Every picture a page of a feed sends can be loaded: the editors' too,
// and those of the next note of a thread, which were sent as bare paths.
func TestEveryPictureOfAPageIsSigned(t *testing.T) {
	note := entities.NewAnahitaNode()
	note.ID = 10
	note.Type = constants.NodeMediumNoteEntityType
	note.Owner = profile(7, "amos.jpg")
	note.Author = profile(7, "amos.jpg")
	note.Editor = profile(8, "naomi.jpg")

	next := entities.NewAnahitaNode()
	next.ID = 11
	next.Type = constants.NodeMediumNoteEntityType
	next.Owner = profile(7, "amos.jpg")
	next.Author = profile(7, "amos.jpg")
	next.Editor = profile(9, "alex.jpg")
	note.ThreadNext = next

	batchPresignPaths(&Env{Srv: &services.Services{FilesGRPC: signingFiles{}}}, []*entities.AnahitaNode{note})

	for name, who := range map[string]*entities.AnahitaNode{
		"owner": note.Owner, "author": note.Author, "editor": note.Editor,
		"next owner": next.Owner, "next author": next.Author, "next editor": next.Editor,
	} {
		if len(who.Avatar) == 0 {
			t.Errorf("%s: no profile photo", name)
		}
		for size, image := range who.Avatar {
			if !strings.HasSuffix(image.Url, "?signed") {
				t.Errorf("%s's %s profile photo unsigned: %s", name, size, image.Url)
			}
		}
	}
}
