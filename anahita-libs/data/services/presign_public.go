package services

import (
	"anahita-libs/constants"
	"anahita-libs/data/entities"
)

// Pictures anybody may see are signed for the hour (file-grpc-service,
// PresignPublic): one address for every request in it, which a browser
// keeps, so that the next page does not download them again. Everything
// else is signed for fifteen minutes, as before. A picture counts as public
// only when what it belongs to plainly is: an access of "public", read from
// the database. An access that was not read, as an author's, is empty, and
// empty is never taken for public here.

// publicPresigner is a files service that signs for the hour.
type publicPresigner interface {
	BatchPresignPublic(paths []string) ([]string, error)
}

// seenByAnybody says a profile, or a post on its own, may be seen by anybody.
func seenByAnybody(node *entities.AnahitaNode) bool {
	return node != nil && node.Access == constants.AnahitaAccessPublic
}

// pictureSeenByAnybody says the pictures of a node may be seen by anybody:
// a profile that is public; a post that is public, on a profile that is too.
func pictureSeenByAnybody(item any) bool {
	node, ok := item.(*entities.AnahitaNode)
	if !ok || !seenByAnybody(node) {
		return false
	}
	if node.IsActor() {
		return true
	}
	owner := node.Owner
	return owner == nil || owner.ID == 0 || seenByAnybody(owner)
}

// presignInOrder signs paths, keeping their order: the ones whose flag says
// anybody may see them for the hour, when the service can, and the rest for
// fifteen minutes.
func presignInOrder(srv FilesGRPCInterface, paths []string, public []bool) ([]string, error) {
	hourly, ok := srv.(publicPresigner)
	if !ok {
		return srv.BatchPresign(paths)
	}

	var open, closed []string
	for i, path := range paths {
		if public[i] {
			open = append(open, path)
		} else {
			closed = append(closed, path)
		}
	}

	var openURLs, closedURLs []string
	var err error
	if len(open) > 0 {
		if openURLs, err = hourly.BatchPresignPublic(open); err != nil {
			return nil, err
		}
	}
	if len(closed) > 0 {
		if closedURLs, err = srv.BatchPresign(closed); err != nil {
			return nil, err
		}
	}

	urls := make([]string, len(paths))
	o, c := 0, 0
	for i := range paths {
		if public[i] {
			if o < len(openURLs) {
				urls[i] = openURLs[o]
			}
			o++
		} else {
			if c < len(closedURLs) {
				urls[i] = closedURLs[c]
			}
			c++
		}
	}
	return urls, nil
}

// publicFlags is, for each path, whether every item it was collected for may
// be seen by anybody: one that may not makes the path private.
func publicFlags(paths []string, items []any) []bool {
	byPath := map[string]bool{}
	for i, path := range paths {
		open := pictureSeenByAnybody(items[i])
		if was, seen := byPath[path]; seen {
			open = open && was
		}
		byPath[path] = open
	}
	flags := make([]bool, len(paths))
	for i, path := range paths {
		flags[i] = byPath[path]
	}
	return flags
}
