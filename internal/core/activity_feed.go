package core

import (
	"context"
	"encoding/base64"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"goonhub/internal/apperrors"
	"goonhub/internal/data"
)

// Reading the feed (docs/ACTIVITY_FEED.md, "Reading"): the activities of the users the viewer
// follows and of their friends (and their own on request), filtered for the viewer, grouped
// for display, newest first, paginated with an opaque cursor.

// Feed page sizes (groups) and how many rows are read to build them.
const (
	FeedDefaultLimit = 20
	FeedMaxLimit     = 50
	// feedRowsPerGroup: rows read per group asked (grouping merges many rows)
	feedRowsPerGroup = 5
	feedMaxRows      = 250
	// feedMaxFetches: reads of one page when every row read was hidden
	feedMaxFetches = 4
	// FeedGroupMaxItems is the most items a group carries (its Count is the full number)
	FeedGroupMaxItems = 12
	// FeedUnreadCap is the most unread activities counted (the badge shows "99+")
	FeedUnreadCap = 100
	// feedUnreadDefaultSpan: the unread span of a user who never opened their feed
	feedUnreadDefaultSpan = 7 * 24 * time.Hour
)

// FeedParams are the options of a feed page.
type FeedParams struct {
	// Kinds keeps these kinds only (empty: every kind)
	Kinds []string
	// ActorID keeps the activities of one person (a followed user, a friend or oneself)
	ActorID uint
	// IncludeOwn adds the viewer's own activities
	IncludeOwn bool
	// Cursor is the next_cursor of the previous page ("" = first page)
	Cursor string
	Limit  int
}

// FeedPage is a page of the feed.
type FeedPage struct {
	Groups []FeedGroup
	// NextCursor reads the next page; "" = no more
	NextCursor string
	// HasPeople: the viewer follows someone or has friends (empty state)
	HasPeople bool
}

// FeedGroup is one item of the feed: one or more activities of one user and kind made close
// in time ("Alex liked 5 videos").
type FeedGroup struct {
	ID        string
	Kind      string
	Actor     data.SocialUser
	Count     int
	CreatedAt time.Time
	OldestAt  time.Time
	Items     []FeedItem
}

// FeedItem is one activity of a group with its subject.
type FeedItem struct {
	ActivityID uint
	CreatedAt  time.Time
	Rating     *float64
	Count      int
	Added      int
	Scene      *data.FeedScene
	Marker     *data.FeedMarker
	Playlist   *data.FeedPlaylist
	User       *data.SocialUser
	Lobby      *data.FeedLobby
	List       *FeedListRef
}

// FeedListRef is a profile custom list in the feed (title and owner, never its criteria).
type FeedListRef struct {
	ID            uint
	Title         string
	OwnerUsername string
}

// FeedKinds returns the kinds of the catalog, for the filters.
func FeedKinds() []ActivityKindSpec {
	out := make([]ActivityKindSpec, len(ActivityCatalog))
	copy(out, ActivityCatalog)
	return out
}

// EncodeFeedCursor and DecodeFeedCursor make the opaque cursor of a position.
func EncodeFeedCursor(c data.FeedCursor) string {
	raw := strconv.FormatInt(c.CreatedAt.UnixNano(), 10) + "." + strconv.FormatUint(uint64(c.ID), 10)
	return base64.RawURLEncoding.EncodeToString([]byte(raw))
}

func DecodeFeedCursor(s string) (*data.FeedCursor, error) {
	raw, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		return nil, apperrors.NewValidationErrorWithField("cursor", "invalid cursor")
	}
	parts := strings.Split(string(raw), ".")
	if len(parts) != 2 {
		return nil, apperrors.NewValidationErrorWithField("cursor", "invalid cursor")
	}
	ns, err1 := strconv.ParseInt(parts[0], 10, 64)
	id, err2 := strconv.ParseUint(parts[1], 10, 64)
	if err1 != nil || err2 != nil {
		return nil, apperrors.NewValidationErrorWithField("cursor", "invalid cursor")
	}
	return &data.FeedCursor{CreatedAt: time.Unix(0, ns).UTC(), ID: uint(id)}, nil
}

// feedAudience is what the viewer may see: the actors allowed per kind and the visibility
// matrix (for the profile lists, checked after the query).
type feedAudience struct {
	actorsByKind map[string][]uint
	visible      map[uint]map[string]bool
	rels         map[uint]Relationship
	hasPeople    bool
}

// feedPrivacyItems are the items the feed reads: the catalog ones and those the criteria of
// a profile list may depend on.
func feedPrivacyItems() []string {
	items := activityPrivacyItems()
	seen := map[string]bool{}
	for _, it := range items {
		seen[it] = true
	}
	for _, it := range []string{PrivacyLiked, PrivacyRatings, PrivacyJizz, PrivacyActivity, PrivacyRecentMarkers} {
		if !seen[it] {
			seen[it] = true
			items = append(items, it)
		}
	}
	return items
}

// audience resolves who and what the viewer may see. includeOwn adds the viewer; actorID
// keeps one person (a followed user, a friend, or the viewer).
func (s *ActivityService) audience(ctx context.Context, viewer *UserAccess, kinds []string, actorID uint, includeOwn bool) (*feedAudience, error) {
	people, err := s.repo.FeedActorIDs(ctx, viewer.UserID)
	if err != nil {
		return nil, fmt.Errorf("failed to read the people of the feed: %w", err)
	}
	out := &feedAudience{actorsByKind: map[string][]uint{}, hasPeople: len(people) > 0}
	actors := people
	switch {
	case actorID == viewer.UserID:
		actors = []uint{viewer.UserID}
	case actorID != 0:
		actors = nil
		for _, id := range people {
			if id == actorID {
				actors = []uint{id}
			}
		}
	case includeOwn:
		actors = append(append([]uint(nil), people...), viewer.UserID)
	}
	if len(actors) == 0 {
		return out, nil
	}
	out.visible, out.rels, err = s.privacy.VisibilityMatrix(ctx, viewer.UserID, actors, feedPrivacyItems())
	if err != nil {
		return nil, fmt.Errorf("failed to read the privacy of the feed: %w", err)
	}
	wanted := map[string]bool{}
	for _, k := range kinds {
		wanted[k] = true
	}
	for _, spec := range ActivityCatalog {
		if len(wanted) > 0 && !wanted[spec.Kind] {
			continue
		}
		if spec.Permission != "" && !viewer.Has(spec.Permission) {
			continue
		}
		var allowed []uint
		for _, id := range actors {
			if feedActorAllowed(out.visible[id], spec) {
				allowed = append(allowed, id)
			}
		}
		if len(allowed) > 0 {
			out.actorsByKind[spec.Kind] = allowed
		}
	}
	return out, nil
}

// feedActorAllowed: the viewer passes the actor's feed item and every item of the kind.
func feedActorAllowed(visible map[string]bool, spec ActivityKindSpec) bool {
	if !visible[PrivacyFeed] {
		return false
	}
	for _, item := range spec.PrivacyItems {
		if !visible[item] {
			return false
		}
	}
	return true
}

// listAllowed tells whether the viewer gets a profile list of the feed: its audience, the
// items its criteria depend on and file sizes when they use them (the profile item was
// checked with the kind).
func listAllowed(viewer *UserAccess, rel Relationship, visible map[string]bool, l data.FeedList) bool {
	if !rel.Passes(Audience(l.Audience)) {
		return false
	}
	deps, needsSize := ProfileListDependencies(l.Filters)
	if needsSize && !viewer.Has(PermFilesViewSize) {
		return false
	}
	for _, item := range deps {
		if !visible[item] {
			return false
		}
	}
	return true
}

func validateFeedKinds(kinds []string) error {
	for _, k := range kinds {
		if _, ok := activityKindByName(k); !ok {
			return apperrors.NewValidationErrorWithField("kinds", fmt.Sprintf("unknown activity kind %q", k))
		}
	}
	return nil
}

// Feed returns a page of the viewer's feed.
func (s *ActivityService) Feed(ctx context.Context, viewer *UserAccess, p FeedParams) (*FeedPage, error) {
	if viewer == nil || viewer.UserID == 0 {
		return nil, apperrors.NewUnauthorizedError("unauthorized")
	}
	if err := validateFeedKinds(p.Kinds); err != nil {
		return nil, err
	}
	limit := p.Limit
	if limit <= 0 {
		limit = FeedDefaultLimit
	}
	if limit > FeedMaxLimit {
		limit = FeedMaxLimit
	}
	var cursor *data.FeedCursor
	if p.Cursor != "" {
		c, err := DecodeFeedCursor(p.Cursor)
		if err != nil {
			return nil, err
		}
		cursor = c
	}
	aud, err := s.audience(ctx, viewer, p.Kinds, p.ActorID, p.IncludeOwn)
	if err != nil {
		return nil, err
	}
	page := &FeedPage{Groups: []FeedGroup{}, HasPeople: aud.hasPeople}
	if len(aud.actorsByKind) == 0 {
		return page, nil
	}
	rowsWanted := limit * feedRowsPerGroup
	if rowsWanted > feedMaxRows {
		rowsWanted = feedMaxRows
	}
	q := data.FeedQuery{
		ViewerID:              viewer.UserID,
		ActorsByKind:          aud.actorsByKind,
		CanViewOtherPlaylists: viewer.Has(PermPlaylistsPublic),
		Limit:                 rowsWanted + 1,
	}
	for fetch := 0; fetch < feedMaxFetches; fetch++ {
		q.Before = cursor
		rows, err := s.repo.ListFeed(ctx, q)
		if err != nil {
			return nil, err
		}
		more := len(rows) > rowsWanted
		if more {
			rows = rows[:rowsWanted]
		}
		if len(rows) == 0 {
			return page, nil
		}
		lastRow := rows[len(rows)-1]
		lists, err := s.repo.Lists(ctx, activitySubjects(rows, data.ActivityListCreated))
		if err != nil {
			return nil, fmt.Errorf("failed to read the lists of the feed: %w", err)
		}
		kept := rows[:0:0]
		for _, row := range rows {
			if row.Kind == data.ActivityListCreated {
				l, ok := lists[row.SubjectID]
				if !ok || l.UserID != row.UserID || !listAllowed(viewer, aud.rels[row.UserID], aud.visible[row.UserID], l) {
					continue
				}
			}
			kept = append(kept, row)
		}
		groups, last, stopped := groupActivities(kept, limit, s.groupWindow())
		switch {
		case stopped:
			page.NextCursor = EncodeFeedCursor(data.FeedCursor{CreatedAt: last.CreatedAt, ID: last.ID})
		case more:
			page.NextCursor = EncodeFeedCursor(data.FeedCursor{CreatedAt: lastRow.CreatedAt, ID: lastRow.ID})
		}
		if len(groups) > 0 {
			hydrated, err := s.hydrate(ctx, groups, lists)
			if err != nil {
				return nil, err
			}
			page.Groups = hydrated
		}
		if len(page.Groups) > 0 || page.NextCursor == "" {
			return page, nil
		}
		// Every row of this read was hidden: read on
		cursor, err = DecodeFeedCursor(page.NextCursor)
		if err != nil {
			return nil, err
		}
	}
	return page, nil
}

// activityGroup is a group being built: rows of one key, newest first.
type activityGroup struct {
	key  string
	rows []data.UserActivity
	// subjects already in the group (a subject is shown once, its newest activity)
	subjects map[uint]bool
}

// activityGroupKey: one user and kind; the markers also by scene ("4 markers on Z").
func activityGroupKey(a data.UserActivity) string {
	key := a.Kind + ":" + strconv.FormatUint(uint64(a.UserID), 10)
	if a.Kind == data.ActivityMarkerCreated && a.SceneID != nil {
		key += ":" + strconv.FormatUint(uint64(*a.SceneID), 10)
	}
	return key
}

// friendshipPair is the key of a friendship, the same from both sides.
func friendshipPair(a data.UserActivity) string {
	lo, hi := a.UserID, a.SubjectID
	if lo > hi {
		lo, hi = hi, lo
	}
	return strconv.FormatUint(uint64(lo), 10) + "-" + strconv.FormatUint(uint64(hi), 10)
}

// groupActivities groups rows (newest first) into at most limit groups: a row joins the
// latest group of its key when it is within window of that group's newest row, else it starts
// a new group, ordered by its newest row. A friendship seen from both sides is kept once.
// When a row would start group limit+1, it stops: stopped is true and last is the last row
// consumed (the next page starts after it). The split is deterministic, so pages are stable.
func groupActivities(rows []data.UserActivity, limit int, window time.Duration) (groups []*activityGroup, last data.UserActivity, stopped bool) {
	open := map[string]*activityGroup{}
	pairs := map[string]bool{}
	for _, row := range rows {
		if row.Kind == data.ActivityFriendship {
			pair := friendshipPair(row)
			if pairs[pair] {
				last = row
				continue
			}
			pairs[pair] = true
		}
		key := activityGroupKey(row)
		if g := open[key]; g != nil && g.rows[0].CreatedAt.Sub(row.CreatedAt) <= window {
			if !g.subjects[row.SubjectID] {
				g.subjects[row.SubjectID] = true
				g.rows = append(g.rows, row)
			}
			last = row
			continue
		}
		if len(groups) == limit {
			return groups, last, true
		}
		g := &activityGroup{key: key, rows: []data.UserActivity{row}, subjects: map[uint]bool{row.SubjectID: true}}
		open[key] = g
		groups = append(groups, g)
		last = row
	}
	return groups, last, false
}

// activitySubjects lists the distinct subjects of the rows of a kind.
func activitySubjects(rows []data.UserActivity, kinds ...string) []uint {
	want := map[string]bool{}
	for _, k := range kinds {
		want[k] = true
	}
	seen := map[uint]bool{}
	var ids []uint
	for _, r := range rows {
		if want[r.Kind] && !seen[r.SubjectID] {
			seen[r.SubjectID] = true
			ids = append(ids, r.SubjectID)
		}
	}
	return ids
}

// hydrate loads the actors and subjects of the groups and builds the feed items; an item whose
// subject is gone (or hidden since the query) is left out, a group without items too.
func (s *ActivityService) hydrate(ctx context.Context, groups []*activityGroup, lists map[uint]data.FeedList) ([]FeedGroup, error) {
	var rows []data.UserActivity
	userSet := map[uint]bool{}
	for _, g := range groups {
		for i, r := range g.rows {
			if i >= FeedGroupMaxItems {
				break
			}
			rows = append(rows, r)
		}
		userSet[g.rows[0].UserID] = true
	}
	for _, r := range rows {
		if r.SubjectType == data.ActivitySubjectUser {
			userSet[r.SubjectID] = true
		}
	}
	for _, l := range lists {
		userSet[l.UserID] = true
	}
	userIDs := make([]uint, 0, len(userSet))
	for id := range userSet {
		userIDs = append(userIDs, id)
	}
	sort.Slice(userIDs, func(i, j int) bool { return userIDs[i] < userIDs[j] })
	users, err := s.repo.Users(ctx, userIDs)
	if err != nil {
		return nil, fmt.Errorf("failed to read the users of the feed: %w", err)
	}
	scenes, err := s.repo.Scenes(ctx, activitySubjects(rows, data.ActivitySceneLiked, data.ActivitySceneRated, data.ActivitySceneJizzed))
	if err != nil {
		return nil, fmt.Errorf("failed to read the scenes of the feed: %w", err)
	}
	markers, err := s.repo.Markers(ctx, activitySubjects(rows, data.ActivityMarkerCreated))
	if err != nil {
		return nil, fmt.Errorf("failed to read the markers of the feed: %w", err)
	}
	playlists, err := s.repo.Playlists(ctx, activitySubjects(rows, data.ActivityPlaylistPublished, data.ActivityPlaylistUpdated))
	if err != nil {
		return nil, fmt.Errorf("failed to read the playlists of the feed: %w", err)
	}
	lobbies, err := s.repo.Lobbies(ctx, activitySubjects(rows, data.ActivityLobbyOpened))
	if err != nil {
		return nil, fmt.Errorf("failed to read the lobbies of the feed: %w", err)
	}

	out := make([]FeedGroup, 0, len(groups))
	for _, g := range groups {
		first := g.rows[0]
		actor, ok := users[first.UserID]
		if !ok {
			continue
		}
		fg := FeedGroup{
			ID:        "a" + strconv.FormatUint(uint64(first.ID), 10),
			Kind:      first.Kind,
			Actor:     actor,
			Count:     len(g.rows),
			CreatedAt: first.CreatedAt,
			OldestAt:  g.rows[len(g.rows)-1].CreatedAt,
			Items:     []FeedItem{},
		}
		missing := 0
		for i, r := range g.rows {
			if i >= FeedGroupMaxItems {
				break
			}
			item := FeedItem{ActivityID: r.ID, CreatedAt: r.CreatedAt, Rating: r.Payload.Rating, Count: r.Payload.Count, Added: r.Payload.Added}
			switch r.SubjectType {
			case data.ActivitySubjectScene:
				if sc, ok := scenes[r.SubjectID]; ok {
					item.Scene = &sc
				}
			case data.ActivitySubjectMarker:
				if m, ok := markers[r.SubjectID]; ok {
					item.Marker = &m
				}
			case data.ActivitySubjectPlaylist:
				if p, ok := playlists[r.SubjectID]; ok {
					item.Playlist = &p
				}
			case data.ActivitySubjectUser:
				if u, ok := users[r.SubjectID]; ok {
					item.User = &u
				}
			case data.ActivitySubjectLobby:
				if l, ok := lobbies[r.SubjectID]; ok {
					item.Lobby = &l
				}
			case data.ActivitySubjectList:
				if l, ok := lists[r.SubjectID]; ok {
					item.List = &FeedListRef{ID: l.ID, Title: l.Title, OwnerUsername: users[l.UserID].Username}
				}
			}
			if item.Scene == nil && item.Marker == nil && item.Playlist == nil && item.User == nil && item.Lobby == nil && item.List == nil {
				missing++
				continue
			}
			fg.Items = append(fg.Items, item)
		}
		fg.Count -= missing
		if len(fg.Items) == 0 {
			continue
		}
		out = append(out, fg)
	}
	return out, nil
}

// Unread counts the activities of other people in the viewer's feed made since they last
// opened it (at most FeedUnreadCap; the default kinds, privacy and visibility apply).
func (s *ActivityService) Unread(ctx context.Context, viewer *UserAccess) (int64, error) {
	if viewer == nil || viewer.UserID == 0 {
		return 0, apperrors.NewUnauthorizedError("unauthorized")
	}
	seen, err := s.repo.SeenAt(ctx, viewer.UserID)
	if err != nil {
		return 0, fmt.Errorf("failed to read the feed state: %w", err)
	}
	if floor := s.now().Add(-feedUnreadDefaultSpan); seen.Before(floor) {
		seen = floor
	}
	aud, err := s.audience(ctx, viewer, nil, 0, false)
	if err != nil {
		return 0, err
	}
	if len(aud.actorsByKind) == 0 {
		return 0, nil
	}
	return s.repo.CountFeed(ctx, data.FeedQuery{
		ViewerID:              viewer.UserID,
		ActorsByKind:          aud.actorsByKind,
		CanViewOtherPlaylists: viewer.Has(PermPlaylistsPublic),
		After:                 &seen,
	}, FeedUnreadCap)
}

// EventFeedSeen tells the other tabs of a user that they opened their feed (no data).
const EventFeedSeen = "feed:seen"

// MarkSeen records that the user opened their feed now (unread count back to 0 on every
// device).
func (s *ActivityService) MarkSeen(ctx context.Context, userID uint) error {
	if err := s.repo.MarkSeen(ctx, userID, s.now()); err != nil {
		return fmt.Errorf("failed to save the feed state: %w", err)
	}
	if s.eventBus != nil {
		s.eventBus.PublishToUser(userID, SceneEvent{Type: EventFeedSeen})
	}
	return nil
}

// People returns the users whose activities the feed may show (followed users and friends),
// by username, for the filter by person.
func (s *ActivityService) People(ctx context.Context, viewerID uint) ([]data.SocialUser, error) {
	ids, err := s.repo.FeedActorIDs(ctx, viewerID)
	if err != nil {
		return nil, fmt.Errorf("failed to read the people of the feed: %w", err)
	}
	users, err := s.repo.Users(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("failed to read the people of the feed: %w", err)
	}
	out := make([]data.SocialUser, 0, len(users))
	for _, u := range users {
		out = append(out, u)
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i].Username) < strings.ToLower(out[j].Username) })
	return out, nil
}
