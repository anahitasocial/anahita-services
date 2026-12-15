package services

import (
	"anahita-libs/data/entities"
	"log"
)

// Signing gathers the pictures of a whole answer (avatars, covers,
// portraits, a photo's images) and signs them together: one call to
// file-grpc-service for those anybody may see and one for the rest, where a
// feed made one or two for each kind, one after another (banu.io's speed
// plan, item 9: about half of a profile's feed was these calls).
//
// Each kind added is a group, and whether a picture is public is decided
// within its group, as it was when each kind was signed alone: an owner's
// avatar is signed for the hour even when the same file, as an author's, is
// not.
type Signing struct {
	waiting []waitingPicture
}

type waitingPicture struct {
	path   string
	public bool
	apply  func(url string)
}

// group adds one kind's pictures, deciding which are public among them.
func (s *Signing) group(paths []string, owners []any, applies []func(string)) {
	flags := publicFlags(paths, owners)
	for i, path := range paths {
		s.waiting = append(s.waiting, waitingPicture{path: path, public: flags[i], apply: applies[i]})
	}
}

// Avatars adds the profile photos of these items.
func (s *Signing) Avatars(items []entities.AnahitaNodeAvatarInterface) {
	var paths []string
	var owners []any
	var applies []func(string)
	for _, item := range items {
		avatars, err := item.GetAvatars()
		if err != nil {
			log.Println(err)
			continue
		}
		for size, avatar := range avatars {
			if avatar.Url == "" {
				continue
			}
			item, size, avatar := item, size, avatar
			paths = append(paths, avatar.Url)
			owners = append(owners, item)
			applies = append(applies, func(url string) {
				avatar.Url = url
				if err := item.SetAvatar(avatar, size); err != nil {
					log.Println("Error setting avatar:", err)
				}
			})
		}
	}
	s.group(paths, owners, applies)
}

// Covers adds the cover photos of these items.
func (s *Signing) Covers(items []entities.AnahitaNodeCoverInterface) {
	var paths []string
	var owners []any
	var applies []func(string)
	for _, item := range items {
		covers, err := item.GetCovers()
		if err != nil {
			log.Println(err)
			continue
		}
		for size, cover := range covers {
			if cover.Url == "" {
				continue
			}
			item, size, cover := item, size, cover
			paths = append(paths, cover.Url)
			owners = append(owners, item)
			applies = append(applies, func(url string) {
				cover.Url = url
				if err := item.SetCover(cover, size); err != nil {
					log.Println("Error setting cover:", err)
				}
			})
		}
	}
	s.group(paths, owners, applies)
}

// Portraits adds the pictures of these posts.
func (s *Signing) Portraits(items []entities.AnahitaNodePortraitInterface) {
	var paths []string
	var owners []any
	var applies []func(string)
	for _, item := range items {
		portraits, err := item.GetPortraits()
		if err != nil {
			log.Println(err)
			continue
		}
		for size, portrait := range portraits {
			if portrait.Url == "" {
				continue
			}
			item, size, portrait := item, size, portrait
			paths = append(paths, portrait.Url)
			owners = append(owners, item)
			applies = append(applies, func(url string) {
				portrait.Url = url
				if err := item.SetPortrait(portrait, size); err != nil {
					log.Println("Error setting portrait:", err)
				}
			})
		}
	}
	s.group(paths, owners, applies)
}

// PhotoFiles adds every image of these photo posts.
func (s *Signing) PhotoFiles(nodes []*entities.AnahitaNode) {
	var paths []string
	var owners []any
	var applies []func(string)
	for _, node := range nodes {
		if node == nil {
			continue
		}
		for _, file := range node.Files {
			for size, image := range file.Portrait {
				if image.Url == "" {
					continue
				}
				file, size := file, size
				paths = append(paths, image.Url)
				owners = append(owners, node)
				applies = append(applies, func(url string) {
					image := file.Portrait[size]
					image.Url = url
					file.Portrait[size] = image
				})
			}
		}
	}
	s.group(paths, owners, applies)
}

// Sign signs everything added, each path once for each way it is signed,
// and puts the addresses in place. On a failure it is logged and the
// pictures keep their paths, as when each kind was signed alone.
func (s *Signing) Sign(srv FilesGRPCInterface) {
	if len(s.waiting) == 0 {
		return
	}

	type key struct {
		path   string
		public bool
	}
	index := map[key]int{}
	var paths []string
	var flags []bool
	at := make([]int, len(s.waiting))
	for i, w := range s.waiting {
		k := key{w.path, w.public}
		n, seen := index[k]
		if !seen {
			n = len(paths)
			index[k] = n
			paths = append(paths, w.path)
			flags = append(flags, w.public)
		}
		at[i] = n
	}

	urls, err := presignInOrder(srv, paths, flags)
	if err != nil {
		log.Println(err)
		return
	}
	for i, w := range s.waiting {
		if at[i] < len(urls) {
			w.apply(urls[at[i]])
		}
	}
	s.waiting = nil
}
