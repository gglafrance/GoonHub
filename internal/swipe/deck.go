package swipe

import (
	"context"
	"math"
	"math/rand/v2"

	"goonhub/internal/apperrors"
	"goonhub/internal/core"
	"goonhub/internal/data"
)

const (
	// oversample: scenes drawn for one card wanted, before the near-identical copies go
	oversample = 2
	// minDurationSpan: a maximum duration leaves at least this many seconds to choose from
	minDurationSpan = 60
	maxDuration     = 24 * 3600
	// mixTasteShare: share of a mixed deck that comes from the tastes of the members
	mixTasteShare = 0.6
	// tasteSpread: candidates read for one taste card wanted, the cards are drawn among them
	tasteSpread    = 4
	maxCandidateDB = 400
	maxSearchIDs   = 2000
)

var tasteLimits = data.TasteLimits{Scenes: 100, Tags: 25, Actors: 25, MinRating: 4}

// Searcher runs a scene search (core.SearchService).
type Searcher interface {
	SearchIDs(params data.SceneSearchParams) (*core.SearchIDsResult, error)
}

// SavedSearches reads a saved search of its owner (core.SavedSearchService).
type SavedSearches interface {
	GetByUUID(userID uint, uuid string) (*data.SavedSearch, error)
}

// Playlists reads a playlist the viewer can see (core.PlaylistService).
type Playlists interface {
	GetByUUID(viewer *core.UserAccess, uuid string) (*core.PlaylistDetail, error)
}

// Tastes reads what the members like (data.RouletteRepository, the Goon2gether roulette).
type Tastes interface {
	TasteProfiles(userIDs []uint, limits data.TasteLimits) ([]data.TasteProfile, int, error)
	Candidates(q data.RouletteQuery) ([]data.RouletteCandidate, error)
}

// DeckBuilder draws the scenes of the decks. A search or a playlist is read with the rights of
// the creator; every source only gives scenes everybody with scenes:view can open.
type DeckBuilder struct {
	repo      data.SwipeRepository
	search    Searcher
	tags      core.ProfileTagResolver
	saved     SavedSearches
	playlists Playlists
	tastes    Tastes
	privacy   Privacy
}

// NewDeckBuilder creates the builder.
func NewDeckBuilder(repo data.SwipeRepository, search Searcher, tags core.ProfileTagResolver, saved SavedSearches, playlists Playlists, tastes Tastes, privacy Privacy) *DeckBuilder {
	return &DeckBuilder{repo: repo, search: search, tags: tags, saved: saved, playlists: playlists, tastes: tastes, privacy: privacy}
}

// Resolve checks the source asked for and gives the one stored on the session.
func (b *DeckBuilder) Resolve(a Actor, in SourceInput, st *data.SwipeSettings) (*data.SwipeSource, error) {
	out := &data.SwipeSource{Kind: in.Kind, MaxDuration: in.MaxDuration}
	switch in.Kind {
	case "":
		out.Kind = data.SwipeSourceMix
		out.MinDuration = st.DefaultMinDuration
	case data.SwipeSourceLibrary, data.SwipeSourceUnwatched, data.SwipeSourceMix:
		out.MinDuration = st.DefaultMinDuration
	case data.SwipeSourceSearch:
		filters := in.Filters
		if in.SavedSearchUUID != "" {
			saved, err := b.saved.GetByUUID(a.ID, in.SavedSearchUUID)
			if err != nil {
				return nil, err
			}
			filters, out.Label = &saved.Filters, saved.Name
		}
		if filters == nil {
			return nil, apperrors.NewValidationErrorWithField("source.filters", "choose a saved search or give search filters")
		}
		f := *filters
		f.Sort = "random"
		f, err := core.ValidateSceneFilters(f, a.Access)
		if err != nil {
			return nil, err
		}
		out.Filters = &f
	case data.SwipeSourcePlaylist:
		detail, err := b.playlists.GetByUUID(a.Access, in.PlaylistUUID)
		if err != nil {
			return nil, err
		}
		if len(detail.Scenes) == 0 {
			return nil, apperrors.ErrSwipeEmptyDeck
		}
		out.PlaylistUUID, out.Label = in.PlaylistUUID, detail.Name
	default:
		return nil, apperrors.NewValidationErrorWithField("source.kind", "unknown source")
	}
	if in.MinDuration != nil {
		out.MinDuration = *in.MinDuration
	} else if out.MaxDuration > 0 && out.MinDuration > out.MaxDuration-minDurationSpan {
		out.MinDuration = 0 // the default minimum does not fit under the maximum asked for
	}
	if out.MinDuration < 0 || out.MinDuration > maxDuration || out.MaxDuration < 0 || out.MaxDuration > maxDuration {
		return nil, apperrors.NewValidationErrorWithField("source.min_duration", "a duration is between 0 and 24 hours")
	}
	if out.MaxDuration > 0 && out.MaxDuration < out.MinDuration+minDurationSpan {
		return nil, apperrors.NewValidationErrorWithField("source.max_duration", "the maximum duration must be at least one minute above the minimum")
	}
	return out, nil
}

// Draw picks n scenes of the source that are not in the deck yet, in a random order, at most
// one of each set of near-identical copies. Fewer when the source has no more.
func (b *DeckBuilder) Draw(ctx context.Context, a Actor, src *data.SwipeSource, memberIDs, deck []uint, n int) ([]uint, error) {
	q := data.SwipePoolQuery{MinDuration: src.MinDuration, MaxDuration: src.MaxDuration, Exclude: deck}
	want := n * oversample
	var pool []uint
	var err error
	switch src.Kind {
	case data.SwipeSourceUnwatched:
		q.UnwatchedBy = memberIDs
		pool, err = b.random(q, want)
	case data.SwipeSourceMix:
		pool, err = b.mixed(ctx, a, q, memberIDs, n)
	case data.SwipeSourceSearch:
		pool, err = b.searched(a, src, q)
	case data.SwipeSourcePlaylist:
		pool, err = b.fromPlaylist(a, src, q)
	default:
		pool, err = b.random(q, want)
	}
	if err != nil {
		return nil, err
	}
	links, err := b.repo.IdenticalLinks(append(append([]uint{}, pool...), deck...))
	if err != nil {
		return nil, internalErr("failed to look for duplicates", err)
	}
	pool = dropTwins(pool, deck, links)
	return pool[:min(n, len(pool))], nil
}

func (b *DeckBuilder) random(q data.SwipePoolQuery, n int) ([]uint, error) {
	ids, err := b.repo.RandomScenes(q, n)
	if err != nil {
		return nil, internalErr("failed to draw the deck", err)
	}
	return ids, nil
}

// keepLive keeps the scenes that can be watched and match the durations, shuffled.
func (b *DeckBuilder) keepLive(ids []uint, q data.SwipePoolQuery) ([]uint, error) {
	kept, err := b.repo.FilterScenes(ids, q)
	if err != nil {
		return nil, internalErr("failed to draw the deck", err)
	}
	shuffle(kept)
	return kept, nil
}

func shuffle(ids []uint) {
	rand.Shuffle(len(ids), func(i, j int) { ids[i], ids[j] = ids[j], ids[i] })
}

func (b *DeckBuilder) searched(a Actor, src *data.SwipeSource, q data.SwipePoolQuery) ([]uint, error) {
	if src.Filters == nil {
		return nil, apperrors.ErrSwipeEmptyDeck
	}
	params, ok, err := core.SceneFilterSearch(*src.Filters, a.Access, b.tags, maxSearchIDs)
	if err != nil {
		return nil, internalErr("failed to read the search", err)
	}
	if !ok {
		return nil, nil
	}
	// The durations of the deck narrow those of the search
	params.MinDuration = max(params.MinDuration, q.MinDuration)
	if q.MaxDuration > 0 && (params.MaxDuration == 0 || q.MaxDuration < params.MaxDuration) {
		params.MaxDuration = q.MaxDuration
	}
	params.Sort, params.Seed = "random", rand.Int64N(math.MaxInt32)+1
	res, err := b.search.SearchIDs(params)
	if err != nil {
		return nil, internalErr("failed to run the search", err)
	}
	return b.keepLive(res.IDs, q)
}

func (b *DeckBuilder) fromPlaylist(a Actor, src *data.SwipeSource, q data.SwipePoolQuery) ([]uint, error) {
	detail, err := b.playlists.GetByUUID(a.Access, src.PlaylistUUID)
	if err != nil {
		return nil, err
	}
	ids := make([]uint, len(detail.Scenes))
	for i, e := range detail.Scenes {
		ids[i] = e.Scene.ID
	}
	return b.keepLive(ids, q)
}

// mixed takes about 60 % of the cards from what the members like, the rest at random among
// what nobody watched (then among everything when the library is well watched).
func (b *DeckBuilder) mixed(ctx context.Context, a Actor, q data.SwipePoolQuery, memberIDs []uint, n int) ([]uint, error) {
	liked, err := b.tasteScenes(ctx, a, q, memberIDs, int(math.Ceil(float64(n)*mixTasteShare)))
	if err != nil {
		return nil, err
	}
	fresh := q
	fresh.UnwatchedBy = memberIDs
	fresh.Exclude = append(append([]uint{}, q.Exclude...), liked...)
	want := n*oversample - len(liked)
	rest, err := b.random(fresh, want)
	if err != nil {
		return nil, err
	}
	pool := append(liked, rest...)
	if missing := n*oversample - len(pool); missing > 0 {
		watched := q
		watched.Exclude = append(append([]uint{}, q.Exclude...), pool...)
		more, err := b.random(watched, missing)
		if err != nil {
			return nil, err
		}
		pool = append(pool, more...)
	}
	// The tastes come first: Draw keeps the first n, and each member has their own order
	return pool, nil
}

// tasteScenes draws n scenes close to what the members like. Only the tastes the creator may
// see (likes and ratings, their privacy settings) are used: the deck of a session would
// otherwise tell what somebody keeps private.
func (b *DeckBuilder) tasteScenes(ctx context.Context, a Actor, q data.SwipePoolQuery, memberIDs []uint, n int) ([]uint, error) {
	visible := make([]uint, 0, len(memberIDs))
	for _, id := range memberIDs {
		ok := id == a.ID
		if !ok {
			var err error
			if ok, err = b.privacy.CanViewAll(ctx, a.ID, id, core.PrivacyLiked, core.PrivacyRatings); err != nil {
				return nil, internalErr("failed to read the privacy settings", err)
			}
		}
		if ok {
			visible = append(visible, id)
		}
	}
	profiles, live, err := b.tastes.TasteProfiles(visible, tasteLimits)
	if err != nil {
		return nil, internalErr("failed to read the tastes", err)
	}
	tags, actors := sharedWeights(profiles, live)
	if len(tags) == 0 && len(actors) == 0 {
		return []uint{}, nil
	}
	found, err := b.tastes.Candidates(data.RouletteQuery{
		UserIDs: memberIDs, Tags: tags, Actors: actors, Exclude: q.Exclude,
		Filters: data.RouletteFilters{MinDuration: q.MinDuration, MaxDuration: q.MaxDuration, Watched: data.RouletteWatchedNotAll},
		Limit:   min(n*tasteSpread, maxCandidateDB),
	})
	if err != nil {
		return nil, internalErr("failed to draw the deck", err)
	}
	ids := make([]uint, len(found))
	for i, c := range found {
		ids[i] = c.SceneID
	}
	shuffle(ids)
	return ids[:min(n, len(ids))], nil
}

// sharedWeights adds up the tastes of the members: each one counts as much as the others,
// whatever how many scenes they liked, and a tag counts less when it is on many scenes of the
// library.
func sharedWeights(profiles []data.TasteProfile, live int) (tags, actors []data.TasteItem) {
	add := func(sum map[uint]*data.TasteItem, items []data.TasteItem, factor func(data.TasteItem) float64) {
		var top float64
		for _, it := range items {
			top = max(top, it.Weight*factor(it))
		}
		if top <= 0 {
			return
		}
		for _, it := range items {
			w := it.Weight * factor(it) / top
			if cur := sum[it.ID]; cur != nil {
				cur.Weight += w
			} else {
				it.Weight = w
				sum[it.ID] = &it
			}
		}
	}
	tagSum, actorSum := map[uint]*data.TasteItem{}, map[uint]*data.TasteItem{}
	for _, p := range profiles {
		add(tagSum, p.Tags, func(it data.TasteItem) float64 { return math.Log(1 + float64(live)/float64(max(it.DF, 1))) })
		add(actorSum, p.Actors, func(data.TasteItem) float64 { return 1 })
	}
	return itemsOf(tagSum), itemsOf(actorSum)
}

func itemsOf(sum map[uint]*data.TasteItem) []data.TasteItem {
	out := make([]data.TasteItem, 0, len(sum))
	for _, it := range sum {
		out = append(out, *it)
	}
	return out
}
