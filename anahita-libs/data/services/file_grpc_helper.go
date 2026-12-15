package services

import (
	"anahita-libs/data/entities"
	"log"
)

// PresignAvatar pre-signs the avatar URLs
func PresignAvatar(srv FilesGRPCInterface, item entities.AnahitaNodeAvatarInterface) {
	var (
		reqFile = NewFileRequest().Presign
	)

	avatars, err := item.GetAvatars()
	if err != nil {
		log.Println(err)
		return
	}

	for size, avatar := range avatars {
		if avatar.Url != "" {
			reqFile.Path = avatar.Url
			avatar.Url, err = srv.Presign(reqFile)
			if err != nil {
				log.Println(err)
			}

			// Update the avatar in the map using SetAvatar
			if err := item.SetAvatar(avatar, size); err != nil {
				log.Println("Error setting avatar:", err)
			}
		}
	}
}

// BatchPresignAvatar pre-signs the avatar URLs for a batch of items
func BatchPresignAvatar(srv FilesGRPCInterface, items []entities.AnahitaNodeAvatarInterface) {
	var s Signing
	s.Avatars(items)
	s.Sign(srv)
}

// PresignCover pre-signs the cover URLs
func PresignCover(srv FilesGRPCInterface, item entities.AnahitaNodeCoverInterface) {
	var (
		reqFile = NewFileRequest().Presign
	)

	covers, err := item.GetCovers()
	if err != nil {
		log.Println(err)
		return
	}

	for size, cover := range covers {
		if cover.Url != "" {
			reqFile.Path = cover.Url
			cover.Url, err = srv.Presign(reqFile)
			if err != nil {
				log.Println(err)
			}

			// Update the cover in the map using SetCover
			if err := item.SetCover(cover, size); err != nil {
				log.Println("Error setting cover:", err)
			}
		}
	}
}

// BatchPresignCover pre-signs the cover URLs for a batch of items
func BatchPresignCover(srv FilesGRPCInterface, items []entities.AnahitaNodeCoverInterface) {
	var s Signing
	s.Covers(items)
	s.Sign(srv)
}

// BatchPresignPortrait pre-signs the portrait URLs for a batch of items
func BatchPresignPortrait(srv FilesGRPCInterface, items []entities.AnahitaNodePortraitInterface) {
	var s Signing
	s.Portraits(items)
	s.Sign(srv)
}

// BatchPresignNodes signs, for each node in a list, its avatar if it is an
// actor, its portrait if it is a medium, its cover, and its owner's,
// author's and editor's avatars, all in one Signing. Nil entries are skipped. A service whose lists hold more
// (a post's parent, notifications, photo files) signs those itself.
func BatchPresignNodes(srv FilesGRPCInterface, items []*entities.AnahitaNode) {
	var avatarNodes []entities.AnahitaNodeAvatarInterface
	var coverNodes []entities.AnahitaNodeCoverInterface
	var portraitNodes []entities.AnahitaNodePortraitInterface
	var ownerAvatarNodes []entities.AnahitaNodeAvatarInterface
	var authorAvatarNodes []entities.AnahitaNodeAvatarInterface
	var editorAvatarNodes []entities.AnahitaNodeAvatarInterface
	for _, item := range items {
		if item == nil {
			continue
		}
		if item.AvatarFilename != "" && item.IsActor() {
			avatarNodes = append(avatarNodes, item)
		}
		if item.Filename != "" && item.IsMedium() {
			portraitNodes = append(portraitNodes, item)
		}
		if item.CoverFilename != "" {
			coverNodes = append(coverNodes, item)
		}
		if item.Owner != nil {
			ownerAvatarNodes = append(ownerAvatarNodes, item.Owner)
		}
		if item.Author != nil {
			authorAvatarNodes = append(authorAvatarNodes, item.Author)
		}
		if item.Editor != nil && item.Editor.ID > 0 {
			editorAvatarNodes = append(editorAvatarNodes, item.Editor)
		}
	}

	// One kind after another, as before, but signed together.
	var s Signing
	s.Avatars(avatarNodes)
	s.Avatars(ownerAvatarNodes)
	s.Avatars(authorAvatarNodes)
	s.Avatars(editorAvatarNodes)
	s.Covers(coverNodes)
	s.Portraits(portraitNodes)
	s.Sign(srv)
}
