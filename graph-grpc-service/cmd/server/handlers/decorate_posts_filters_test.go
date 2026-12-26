package handlers

import (
	"testing"

	"anahita-libs/constants"
	"anahita-libs/data/entities"
	"graph/data/repositories"
)

type fakeWordFilterRepo struct {
	filters []entities.WordFilter
	reads   int
}

func (f *fakeWordFilterRepo) Read(personID int64) ([]entities.WordFilter, error) {
	f.reads++
	return f.filters, nil
}

func (f *fakeWordFilterRepo) Edit(personID int64, filters []entities.WordFilter) ([]entities.WordFilter, error) {
	return filters, nil
}

type fakeDescriptions struct {
	repositories.PhotoFilesRepoInterface
	files []*entities.PhotoFile
}

func (f *fakeDescriptions) Browse(nodeIDs []int64) ([]*entities.PhotoFile, error) {
	return f.files, nil
}

// THE RULE THIS GUARDS (roadmap row 211 of anahita-web; decoratePosts'
// third step): a list of posts
// is marked with the viewer's filters for the place it is read in, a
// post's pictures' descriptions and a repost's post counted; the viewer's
// own posts never; a list read in no place, or by nobody signed in, not
// at all; and the filters are read once for the list.
func TestPostsAreMarkedWithTheViewersFilters(t *testing.T) {
	const amos = 5
	repo := &fakeWordFilterRepo{filters: []entities.WordFilter{
		{ID: 1, Name: "Spoilers", Action: entities.FilterActionHide, Places: []string{entities.FilterPlaceFeeds},
			Words: []entities.FilterWord{{Text: "finale"}}, Posts: []int64{}},
		{ID: 2, Name: "Cats", Action: entities.FilterActionBlur, Places: []string{entities.FilterPlaceFeeds},
			Words: []entities.FilterWord{{Text: "cat", WholeWord: true}}, Posts: []int64{}},
	}}
	env := &Env{Repos: &repositories.Repositories{
		WordFilters: repo,
		PhotoFiles:  &fakeDescriptions{files: []*entities.PhotoFile{{NodeID: 11, AltText: "A cat on a crate"}}},
	}}

	post := func(id, by int64, body string) *entities.AnahitaNode {
		node := entities.NewAnahitaNode()
		node.ID, node.CreatedBy, node.OwnerID, node.Body = id, by, by, body
		node.Type = constants.NodeMediumNoteEntityType
		return node
	}
	spoiler := post(10, 2, "Talking about the finale")
	pictured := post(11, 2, "Look at this")
	own := post(12, amos, "My own finale")
	reposted := post(13, 3, "The finale again")
	repost := entities.NewAnahitaNode()
	repost.ID, repost.Type, repost.Parent = 14, constants.NodeBaseRepostType, reposted

	list := []*entities.AnahitaNode{spoiler, pictured, own, repost}
	markFiltered(env, amos, shownPosts(list), entities.FilterPlaceFeeds)

	if len(spoiler.Filtered) != 1 || spoiler.Filtered[0].Action != entities.FilterActionHide || !entities.HiddenByFilter(spoiler) {
		t.Errorf("the spoiler: %+v", spoiler.Filtered)
	}
	if len(pictured.Filtered) != 1 || pictured.Filtered[0].Name != "Cats" || entities.HiddenByFilter(pictured) {
		t.Errorf("a picture's description: %+v", pictured.Filtered)
	}
	if own.Filtered != nil {
		t.Errorf("her own post: %+v", own.Filtered)
	}
	if !entities.HiddenByFilter(repost) {
		t.Error("a repost of a hidden post was not hidden")
	}
	if repo.reads != 1 {
		t.Errorf("filters read %d times for one list", repo.reads)
	}

	fresh := post(20, 2, "The finale")
	markFiltered(env, amos, []*entities.AnahitaNode{fresh}, "")
	markFiltered(env, 0, []*entities.AnahitaNode{fresh}, entities.FilterPlaceFeeds)
	markFiltered(env, amos, []*entities.AnahitaNode{fresh}, entities.FilterPlaceThreads)
	if fresh.Filtered != nil {
		t.Errorf("marked where no filter applies: %+v", fresh.Filtered)
	}
}
