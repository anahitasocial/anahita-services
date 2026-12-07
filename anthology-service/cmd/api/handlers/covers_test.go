package handlers

import (
	"strings"
	"testing"

	"anahita-libs/data/entities"
	"anahita-libs/data/services"
	anthology "anthology/data/services"
)

// Storage that signs whatever it is asked to.
type signingFiles struct {
	services.FilesGRPCInterface
}

func (signingFiles) BatchPresign(paths []string) ([]string, error) {
	signed := make([]string, len(paths))
	for i, path := range paths {
		signed[i] = "https://storage.example/" + path + "?signed"
	}
	return signed, nil
}

// THE RULE THIS GUARDS: a collection's cover, and an article's in it, are
// given at addresses a browser can load, signed as every other picture is.
func TestACollectionsCoverIsSigned(t *testing.T) {
	collection := node(walks, "node.medium.anthology-service.collection.v1", naomi, naomi)
	collection.CoverFilename = "walks.png"
	bare := node(amosNote, note, amos, amos)
	env := &Env{Srv: &anthology.Services{MediaGRPC: &fakeMedia{}, FilesGRPC: signingFiles{}}}

	batchPresignPaths(env, []*entities.AnahitaNode{collection, bare})

	for _, size := range []string{entities.CoverSizeMedium, entities.CoverSizeLarge} {
		url := collection.Cover[size].Url
		if !strings.HasPrefix(url, "https://storage.example/") || !strings.Contains(url, "walks") {
			t.Errorf("its %s cover is at %q", size, url)
		}
	}
	if len(bare.Cover) != 0 {
		t.Errorf("a post with no cover was given one: %+v", bare.Cover)
	}
}
