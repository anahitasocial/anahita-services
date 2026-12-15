package handlers

import (
	an_entities "anahita-libs/data/entities"
	"anahita-libs/data/services"
	an_mw "anahita-libs/middleware"

	"github.com/labstack/echo/v4"
)

// getViewer returns the Viewer the OAuth middleware built from the
// access token claims. Returns a non-nil unauthenticated Viewer when no
// token was present, so callers never need a nil check.
func getViewer(c echo.Context) *an_entities.Viewer {
	return an_mw.GetViewer(c)
}

// batchPresignPaths makes every picture of a page of posts an address a
// browser can load: each post's and the post it reposts or answers, their
// owners', authors' and editors' profile photos, and the same of the next
// note of a thread a post opens (thread_next). All are signed together.
func batchPresignPaths(env *Env, items []*an_entities.AnahitaNode) {
	// The next note of a thread is one more post of the page.
	all := items
	for _, item := range items {
		if item != nil && item.ThreadNext != nil {
			all = append(all, item.ThreadNext)
		}
	}

	var authorAvatarNodes []an_entities.AnahitaNodeAvatarInterface
	var ownerAvatarNodes []an_entities.AnahitaNodeAvatarInterface
	var editorAvatarNodes []an_entities.AnahitaNodeAvatarInterface
	var parentPortraitNodes []an_entities.AnahitaNodePortraitInterface
	var parentCoverNodes []an_entities.AnahitaNodeCoverInterface
	var parentOwnerAvatarNodes []an_entities.AnahitaNodeAvatarInterface
	var parentAuthorAvatarNodes []an_entities.AnahitaNodeAvatarInterface
	var coverNodes []an_entities.AnahitaNodeCoverInterface
	var portraitNodes []an_entities.AnahitaNodePortraitInterface

	for _, item := range all {
		if item == nil {
			continue
		}
		if item.Author != nil {
			authorAvatarNodes = append(authorAvatarNodes, item.Author)
		}
		if item.Owner != nil {
			ownerAvatarNodes = append(ownerAvatarNodes, item.Owner)
		}
		if item.Editor != nil && item.Editor.ID > 0 {
			editorAvatarNodes = append(editorAvatarNodes, item.Editor)
		}
		if item.Parent != nil {
			if item.Parent.Filename != "" {
				parentPortraitNodes = append(parentPortraitNodes, item.Parent)
			}
			if item.Parent.CoverFilename != "" {
				parentCoverNodes = append(parentCoverNodes, item.Parent)
			}
			if item.Parent.Owner != nil {
				parentOwnerAvatarNodes = append(parentOwnerAvatarNodes, item.Parent.Owner)
			}
			if item.Parent.Author != nil {
				parentAuthorAvatarNodes = append(parentAuthorAvatarNodes, item.Parent.Author)
			}
		}
		if item.Filename != "" {
			portraitNodes = append(portraitNodes, item)
		}
		if item.CoverFilename != "" {
			coverNodes = append(coverNodes, item)
		}
	}

	// Every image of each photo post, and of each photo that was reposted,
	// read with one call for the whole page.
	photos := make([]*an_entities.AnahitaNode, 0, len(all)*2)
	for _, item := range all {
		if item != nil {
			photos = append(photos, item, item.Parent)
		}
	}
	services.AttachPhotoFiles(env.Srv.MediaGRPC, photos)

	// Every picture of the page, signed together.
	var signing services.Signing
	signing.PhotoFiles(photos)
	signing.Avatars(authorAvatarNodes)
	signing.Avatars(ownerAvatarNodes)
	signing.Avatars(editorAvatarNodes)
	signing.Portraits(portraitNodes)
	signing.Covers(coverNodes)
	signing.Portraits(parentPortraitNodes)
	signing.Covers(parentCoverNodes)
	signing.Avatars(parentOwnerAvatarNodes)
	signing.Avatars(parentAuthorAvatarNodes)
	signing.Sign(env.Srv.FilesGRPC)
}
