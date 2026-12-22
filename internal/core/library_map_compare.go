package core

import (
	"context"
	"time"

	"goonhub/internal/apperrors"
	"goonhub/internal/data"

	"golang.org/x/time/rate"
)

// Comparison of the map with a friend's (docs/LIBRARY_MAP.md, "Friends"). A friend's exploration
// is never sent as numbers: only a level per zone, coarse enough not to tell which scenes they
// watched. A zone with fewer than CompareMinScenes scenes has no level at all, and a level above
// "little" needs at least libraryMapLevelMinScenes scenes watched, so "watched nothing" and
// "watched one or two of them" look the same.

// LibraryMapLevel is how well someone knows a zone.
type LibraryMapLevel string

const (
	LibraryMapLevelLittle LibraryMapLevel = "little"
	LibraryMapLevelSome   LibraryMapLevel = "some"
	LibraryMapLevelPart   LibraryMapLevel = "part"
	LibraryMapLevelMuch   LibraryMapLevel = "much"
	LibraryMapLevelMost   LibraryMapLevel = "most"
)

const libraryMapLevelMinScenes = 5

// libraryMapLevelOf gives the level of a count; ok is false when the zone is too small to tell.
func libraryMapLevelOf(watched, scenes int64, minScenes int) (level LibraryMapLevel, ok bool) {
	if scenes < int64(minScenes) || scenes <= 0 {
		return "", false
	}
	share := watched * 100 / scenes
	switch {
	case watched < libraryMapLevelMinScenes || share < 2:
		return LibraryMapLevelLittle, true
	case share < 10:
		return LibraryMapLevelSome, true
	case share < 30:
		return LibraryMapLevelPart, true
	case share < 60:
		return LibraryMapLevelMuch, true
	default:
		return LibraryMapLevelMost, true
	}
}

// LibraryMapPerson is a user whose exploration the viewer may compare with.
type LibraryMapPerson struct {
	User   data.SocialUser
	Friend bool
}

// People lists the friends and followed users who share their exploration with the viewer.
func (s *LibraryMapService) People(ctx context.Context, viewerID uint) ([]LibraryMapPerson, error) {
	if _, err := s.enabled(); err != nil {
		return nil, err
	}
	const most = 500
	friends, _, err := s.social.ListFriends(ctx, viewerID, 1, most)
	if err != nil {
		return nil, err
	}
	following, _, err := s.social.ListFollowing(ctx, viewerID, 1, most)
	if err != nil {
		return nil, err
	}
	seen := map[uint]bool{viewerID: true}
	var people []LibraryMapPerson
	var ids []uint
	add := func(users []data.SocialUser, friend bool) {
		for _, u := range users {
			if !seen[u.ID] {
				seen[u.ID] = true
				people = append(people, LibraryMapPerson{User: u, Friend: friend})
				ids = append(ids, u.ID)
			}
		}
	}
	add(friends, true)
	add(following, false)
	visible, err := s.privacy.VisibleTo(ctx, viewerID, ids, PrivacyExploration)
	if err != nil {
		return nil, err
	}
	out := make([]LibraryMapPerson, 0, len(people))
	for _, p := range people {
		if visible[p.User.ID] {
			out = append(out, p)
		}
	}
	return out, nil
}

// canCompare checks that the viewer sees the other user's exploration. Unknown users and users
// who do not share it answer the same.
func (s *LibraryMapService) canCompare(ctx context.Context, viewerID, otherID uint) error {
	if otherID == 0 || otherID == viewerID {
		return apperrors.NewValidationErrorWithField("user_id", "pick a friend to compare with")
	}
	ok, err := s.privacy.CanView(ctx, viewerID, otherID, PrivacyExploration)
	if err != nil {
		return err
	}
	if !ok {
		return apperrors.ErrPrivacyRestricted()
	}
	return nil
}

// LibraryMapComparison is the level of a friend in the scope and in some of its zones, with the
// viewer's own. A zone too small to tell has no level.
type LibraryMapComparison struct {
	Mine, Theirs LibraryMapLevel
	Zones        map[string]LibraryMapPairLevel
}

// LibraryMapPairLevel is the level of the viewer and of the friend in a zone.
type LibraryMapPairLevel struct {
	Mine, Theirs LibraryMapLevel
}

// Compare compares the viewer's map with a friend's, zone by zone (the same zones as Map).
func (s *LibraryMapService) Compare(ctx context.Context, viewerID, otherID uint, q LibraryMapQuery) (*LibraryMapComparison, error) {
	cfg, err := s.enabled()
	if err != nil {
		return nil, err
	}
	refs, err := parseLibraryMapPath(q.In)
	if err != nil {
		return nil, err
	}
	if err := checkLibraryMapLevel(q.By, refs); err != nil {
		return nil, err
	}
	if err := s.canCompare(ctx, viewerID, otherID); err != nil {
		return nil, err
	}
	total, err := s.libraryTotal(ctx, refs)
	if err != nil {
		return nil, err
	}
	pair := func(mine, theirs, scenes int64) (LibraryMapPairLevel, bool) {
		level, ok := libraryMapLevelOf(theirs, scenes, cfg.CompareMinScenes)
		if !ok {
			return LibraryMapPairLevel{}, false
		}
		own, _ := libraryMapLevelOf(mine, scenes, cfg.CompareMinScenes)
		return LibraryMapPairLevel{Mine: own, Theirs: level}, true
	}
	mineTotal, err := s.userTotal(ctx, viewerID, refs)
	if err != nil {
		return nil, err
	}
	theirTotal, err := s.userTotal(ctx, otherID, refs)
	if err != nil {
		return nil, err
	}
	out := &LibraryMapComparison{Zones: map[string]LibraryMapPairLevel{}}
	if p, ok := pair(mineTotal.Scenes, theirTotal.Scenes, total.Scenes); ok {
		out.Mine, out.Theirs = p.Mine, p.Theirs
	}
	zones, none, err := s.level(ctx, viewerID, q.By, refs, q.ByDuration)
	if err != nil {
		return nil, err
	}
	theirs, err := s.userZones(ctx, otherID, q.By, refs)
	if err != nil {
		return nil, err
	}
	limit := q.Limit
	if limit < 1 || limit > cfg.MaxZones {
		limit = cfg.MaxZones
	}
	offset := min(max(q.Offset, 0), len(zones))
	shown := zones[offset:min(offset+limit, len(zones)):len(zones)]
	if none != nil && offset == 0 {
		shown = append(append([]LibraryMapZone{}, shown...), *none)
	}
	for _, z := range shown {
		if p, ok := pair(z.Watched, theirs[z.key.key].Scenes, z.Scenes); ok {
			out.Zones[libraryMapZoneRef(q.By, refs, z.key.key).String()] = p
		}
	}
	return out, nil
}

// DrawTogether draws scenes neither the viewer nor the friend watched. The scope must hold at
// least CompareMinScenes scenes the viewer did not watch, whatever the friend watched, and the
// draws are limited per hour: otherwise the scenes never drawn would be the friend's history.
func (s *LibraryMapService) DrawTogether(ctx context.Context, viewerID, otherID uint, in []string, count int) ([]uint, error) {
	cfg, err := s.enabled()
	if err != nil {
		return nil, err
	}
	refs, err := parseLibraryMapPath(in)
	if err != nil {
		return nil, err
	}
	if err := s.canCompare(ctx, viewerID, otherID); err != nil {
		return nil, err
	}
	total, err := s.libraryTotal(ctx, refs)
	if err != nil {
		return nil, err
	}
	mineTotal, err := s.userTotal(ctx, viewerID, refs)
	if err != nil {
		return nil, err
	}
	if total.Scenes-mineTotal.Scenes < int64(cfg.CompareMinScenes) {
		return nil, apperrors.ErrLibraryMapZoneTooSmall
	}
	if !s.allowTogether(viewerID) {
		return nil, apperrors.ErrLibraryMapRateLimited
	}
	mine, err := s.watched(ctx, viewerID)
	if err != nil {
		return nil, err
	}
	theirs, err := s.watched(ctx, otherID)
	if err != nil {
		return nil, err
	}
	scope, err := s.scope(ctx, refs)
	if err != nil {
		return nil, err
	}
	exclude := append(append(make([]int64, 0, len(mine.ids)+len(theirs.ids)), mine.ids...), theirs.ids...)
	return s.repo.Draw(ctx, scope, exclude, libraryMapDrawSize(cfg, count))
}

func (s *LibraryMapService) allowTogether(userID uint) bool {
	s.limitMu.Lock()
	defer s.limitMu.Unlock()
	l, ok := s.limiters[userID]
	if !ok {
		l = rate.NewLimiter(rate.Every(time.Hour/libraryMapTogetherPerHour), libraryMapTogetherPerHour/3)
		s.limiters[userID] = l
	}
	return l.Allow()
}
