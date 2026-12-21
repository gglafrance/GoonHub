package core

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"goonhub/internal/apperrors"
	"goonhub/internal/data"

	"go.uber.org/zap"
	"golang.org/x/time/rate"
	"gorm.io/gorm"
)

// LibraryMapChangedEvent tells the tabs of a user that they watched something: their map may
// have changed (no data).
const LibraryMapChangedEvent = "library_map:changed"

const (
	// The library (zones and their sizes) is recounted at most this often
	libraryMapLibraryTTL = time.Minute
	// What a user watched is forgotten as soon as they watch something (OnWatched); the lifetime
	// covers what does not go through it (imports, trashed scenes)
	libraryMapUserTTL        = 5 * time.Minute
	libraryMapLibraryEntries = 128
	libraryMapUserEntries    = 512

	libraryMapCovers         = 4
	libraryMapNeglected      = 5
	libraryMapMaxDiscoveries = 48
	libraryMapMaxPage        = 100
	libraryMapSummaryZones   = 24
	// Shared explorations a user may start per hour (each draw tells a little about the friend)
	libraryMapTogetherPerHour = 12
)

var errLibraryMapLoad = errors.New("library map: loading failed")

// LibraryMapService is the library map (docs/LIBRARY_MAP.md): the zones of the library, how much
// of each a user explored, the expeditions into the unexplored part and the comparison with a
// friend.
type LibraryMapService struct {
	repo     data.LibraryMapRepository
	social   data.SocialRepository
	privacy  *PrivacyService
	eventBus *EventBus
	logger   *zap.Logger

	cfgMu sync.Mutex
	cfg   *LibraryMapConfig

	library *libraryMapCache
	users   *libraryMapCache

	limitMu  sync.Mutex
	limiters map[uint]*rate.Limiter
}

func NewLibraryMapService(repo data.LibraryMapRepository, social data.SocialRepository, privacy *PrivacyService, eventBus *EventBus, logger *zap.Logger) *LibraryMapService {
	return &LibraryMapService{
		repo: repo, social: social, privacy: privacy, eventBus: eventBus,
		logger:   logger.With(zap.String("service", "library_map")),
		library:  newLibraryMapCache(libraryMapLibraryTTL, libraryMapLibraryEntries),
		users:    newLibraryMapCache(libraryMapUserTTL, libraryMapUserEntries),
		limiters: make(map[uint]*rate.Limiter),
	}
}

// OnWatched forgets what is known of a user's exploration and tells their open tabs (nil-safe:
// called on every recorded watch).
func (s *LibraryMapService) OnWatched(userID uint) {
	if s == nil {
		return
	}
	s.users.clear(libraryMapUserKey(userID))
	if s.eventBus != nil && s.Config().Enabled {
		s.eventBus.PublishToUser(userID, SceneEvent{Type: LibraryMapChangedEvent})
	}
}

func libraryMapUserKey(userID uint) string { return "u" + strconv.FormatUint(uint64(userID), 10) + "|" }

// LibraryMapZone is a zone as a user sees it. Watched counts the scenes of the zone the user
// watched (docs/LIBRARY_MAP.md, "Watched").
type LibraryMapZone struct {
	Ref   string
	Name  string
	None  bool
	Color string
	UUID  string
	// Opens: the zone can only be opened as its list of scenes (the files of a folder)
	ScenesOnly      bool
	Scenes          int64
	Duration        int64
	Watched         int64
	WatchedDuration int64
	// Covers are watched scenes of the zone, to show their thumbnails
	Covers []uint

	key libraryMapKey
}

// libraryMapKey identifies a zone in its grouping.
type libraryMapKey struct {
	key string
	// hosts of a source site
	hosts []string
}

type libraryMapLibraryZone struct {
	libraryMapKey
	data.LibraryMapCount
}

// LibraryMapCrumb is a zone the map is zoomed into.
type LibraryMapCrumb struct {
	Ref  string
	Name string
	// Known: the user watched a scene of the zone (an unknown one may stay unnamed)
	Known bool
}

// LibraryMapOthers groups the zones left out: a scene can be in several of them.
type LibraryMapOthers struct {
	Zones    int
	Scenes   int64
	Duration int64
}

// LibraryMapQuery asks for the zones of a scope.
type LibraryMapQuery struct {
	By data.LibraryMapGrouping
	// In: the references of the zones the map is zoomed into
	In []string
	// ByDuration sizes the zones by total duration instead of number of scenes
	ByDuration    bool
	Limit, Offset int
}

// LibraryMapView is a level of the map.
type LibraryMapView struct {
	Path     []LibraryMapCrumb
	Total    data.LibraryMapCount
	Watched  data.LibraryMapCount
	Overlaps bool
	Zones    []LibraryMapZone
	// None: the scenes without a value (nil when there is none, or past the first page)
	None   *LibraryMapZone
	Others *LibraryMapOthers
	// Zones of the whole level: how many, with a watched scene, fully watched
	ZonesTotal, ZonesStarted, ZonesDone int
	// Neglected: the largest zones hardly explored (first page only)
	Neglected []LibraryMapZone
}

type libraryMapWatched struct {
	ids  []int64
	set  map[uint]struct{}
	list []data.LibraryMapWatch
}

func (w *libraryMapWatched) has(id uint) bool {
	_, ok := w.set[id]
	return ok
}

func (s *LibraryMapService) watched(ctx context.Context, userID uint) (*libraryMapWatched, error) {
	return libraryMapCached(s.users, libraryMapUserKey(userID)+"watched", func() (*libraryMapWatched, error) {
		rows, err := s.repo.Watched(context.WithoutCancel(ctx), userID, s.Config().watchRule())
		if err != nil {
			return nil, err
		}
		w := &libraryMapWatched{ids: make([]int64, len(rows)), set: make(map[uint]struct{}, len(rows)), list: rows}
		for i, row := range rows {
			w.ids[i] = int64(row.SceneID)
			w.set[row.SceneID] = struct{}{}
		}
		return w, nil
	})
}

// scope turns references into the filters of the queries.
func (s *LibraryMapService) scope(ctx context.Context, refs []libraryMapRef) (data.LibraryMapScope, error) {
	scope := make(data.LibraryMapScope, 0, len(refs))
	for _, r := range refs {
		f := data.LibraryMapFilter{By: r.by, None: r.none, ID: r.id, Number: r.number, Direct: r.direct}
		if !r.none {
			switch r.by {
			case data.LibraryMapBySite:
				sites, err := s.libraryZones(ctx, data.LibraryMapBySite, nil)
				if err != nil {
					return nil, err
				}
				f.Hosts = []string{r.site}
				for _, z := range sites {
					if z.key == r.site {
						f.Hosts = z.hosts
					}
				}
			case data.LibraryMapByFolder:
				prefix, err := s.repo.FolderPrefix(ctx, r.id, r.folder)
				if errors.Is(err, gorm.ErrRecordNotFound) {
					return nil, apperrors.NewNotFoundError("storage path", r.id)
				}
				if err != nil {
					return nil, fmt.Errorf("failed to read the storage path: %w", err)
				}
				f.FolderPrefix = prefix
			}
		}
		scope = append(scope, f)
	}
	return scope, nil
}

// zones counts the zones of a level, the sites merged (www.example.com and example.com).
func (s *LibraryMapService) zones(ctx context.Context, by data.LibraryMapGrouping, refs []libraryMapRef, only []int64) ([]libraryMapLibraryZone, error) {
	ctx = context.WithoutCancel(ctx)
	scope, err := s.scope(ctx, refs)
	if err != nil {
		return nil, err
	}
	rows, err := s.repo.Zones(ctx, by, scope, only)
	if err != nil {
		return nil, err
	}
	out := make([]libraryMapLibraryZone, 0, len(rows))
	index := map[string]int{}
	for _, row := range rows {
		key := row.Key
		if by == data.LibraryMapBySite {
			key = normalizeSourceHost(row.Key)
		}
		i, ok := index[key]
		if !ok {
			i = len(out)
			index[key] = i
			out = append(out, libraryMapLibraryZone{libraryMapKey: libraryMapKey{key: key}})
		}
		out[i].Scenes += row.Scenes
		out[i].Duration += row.Duration
		if by == data.LibraryMapBySite {
			out[i].hosts = append(out[i].hosts, row.Key)
		}
	}
	return out, nil
}

func (s *LibraryMapService) libraryZones(ctx context.Context, by data.LibraryMapGrouping, refs []libraryMapRef) ([]libraryMapLibraryZone, error) {
	return libraryMapCached(s.library, "zones|"+string(by)+"|"+libraryMapPathKey(refs), func() ([]libraryMapLibraryZone, error) {
		return s.zones(ctx, by, refs, nil)
	})
}

func (s *LibraryMapService) userZones(ctx context.Context, userID uint, by data.LibraryMapGrouping, refs []libraryMapRef) (map[string]data.LibraryMapCount, error) {
	return libraryMapCached(s.users, libraryMapUserKey(userID)+"zones|"+string(by)+"|"+libraryMapPathKey(refs), func() (map[string]data.LibraryMapCount, error) {
		w, err := s.watched(ctx, userID)
		if err != nil {
			return nil, err
		}
		out := map[string]data.LibraryMapCount{}
		if len(w.ids) == 0 {
			return out, nil
		}
		zones, err := s.zones(ctx, by, refs, w.ids)
		if err != nil {
			return nil, err
		}
		for _, z := range zones {
			out[z.key] = z.LibraryMapCount
		}
		return out, nil
	})
}

func (s *LibraryMapService) libraryTotal(ctx context.Context, refs []libraryMapRef) (data.LibraryMapCount, error) {
	return libraryMapCached(s.library, "total|"+libraryMapPathKey(refs), func() (data.LibraryMapCount, error) {
		scope, err := s.scope(context.WithoutCancel(ctx), refs)
		if err != nil {
			return data.LibraryMapCount{}, err
		}
		return s.repo.Total(context.WithoutCancel(ctx), scope, nil)
	})
}

func (s *LibraryMapService) userTotal(ctx context.Context, userID uint, refs []libraryMapRef) (data.LibraryMapCount, error) {
	return libraryMapCached(s.users, libraryMapUserKey(userID)+"total|"+libraryMapPathKey(refs), func() (data.LibraryMapCount, error) {
		w, err := s.watched(ctx, userID)
		if err != nil || len(w.ids) == 0 {
			return data.LibraryMapCount{}, err
		}
		scope, err := s.scope(context.WithoutCancel(ctx), refs)
		if err != nil {
			return data.LibraryMapCount{}, err
		}
		return s.repo.Total(context.WithoutCancel(ctx), scope, w.ids)
	})
}

// clampLibraryMapCount keeps a user's count inside the library's: the two are not read at the
// same moment.
func clampLibraryMapCount(n, total data.LibraryMapCount) data.LibraryMapCount {
	return data.LibraryMapCount{Scenes: min(n.Scenes, total.Scenes), Duration: min(n.Duration, total.Duration)}
}

func validLibraryMapGrouping(by data.LibraryMapGrouping) bool {
	for _, g := range LibraryMapGroupings {
		if g == by {
			return true
		}
	}
	return false
}

// checkLevel validates a grouping inside a path: grouping by what the map is already zoomed into
// only makes sense for the folders.
func checkLibraryMapLevel(by data.LibraryMapGrouping, refs []libraryMapRef) error {
	if !validLibraryMapGrouping(by) {
		return apperrors.NewValidationErrorWithField("by", fmt.Sprintf("unknown grouping %q", by))
	}
	for _, r := range refs {
		if r.by == by && (by != data.LibraryMapByFolder || r.none || r.direct) {
			return apperrors.NewValidationErrorWithField("by", "the map is already zoomed into one of these zones")
		}
	}
	return nil
}

// libraryMapZoneRef is the reference of a zone of a level.
func libraryMapZoneRef(by data.LibraryMapGrouping, refs []libraryMapRef, key string) (ref libraryMapRef) {
	ref = libraryMapRef{by: by}
	if by == data.LibraryMapByFolder {
		for _, r := range refs {
			if r.by != by {
				continue
			}
			ref.id = r.id
			ref.folder = r.folder
			if key == "" {
				ref.direct = true
				return ref
			}
			if ref.folder != "" {
				ref.folder += "/"
			}
			ref.folder += key
			return ref
		}
	}
	if key == "" {
		ref.none = true
		return ref
	}
	switch by {
	case data.LibraryMapBySite:
		ref.site = key
	case data.LibraryMapByYear, data.LibraryMapByLength:
		ref.number, _ = strconv.Atoi(key)
	default:
		id, _ := strconv.ParseUint(key, 10, 64)
		ref.id = uint(id)
	}
	return ref
}

// name fills the names of the zones of a level. Zones deleted since they were counted are
// dropped.
func (s *LibraryMapService) name(ctx context.Context, by data.LibraryMapGrouping, refs []libraryMapRef, zones []LibraryMapZone) ([]LibraryMapZone, error) {
	inFolder := false
	for _, r := range refs {
		inFolder = inFolder || r.by == data.LibraryMapByFolder
	}
	named := by == data.LibraryMapByTag || by == data.LibraryMapByActor || by == data.LibraryMapByStudio ||
		(by == data.LibraryMapByFolder && !inFolder)
	var info map[string]data.LibraryMapZoneInfo
	if named {
		keys := make([]string, 0, len(zones))
		for _, z := range zones {
			if z.key.key != "" {
				keys = append(keys, z.key.key)
			}
		}
		var err error
		if info, err = s.repo.ZoneInfo(ctx, by, keys); err != nil {
			return nil, err
		}
	}
	out := zones[:0]
	for _, z := range zones {
		ref := libraryMapZoneRef(by, refs, z.key.key)
		z.Ref, z.None, z.ScenesOnly = ref.String(), ref.none, ref.direct
		switch {
		case ref.direct:
			z.Name = libraryMapFilesName
		case ref.none:
			z.Name = libraryMapNoneNames[by]
		case named:
			i, ok := info[z.key.key]
			if !ok {
				continue
			}
			z.Name, z.Color, z.UUID = i.Name, i.Color, i.UUID
		case by == data.LibraryMapByLength:
			z.Name = libraryMapLengthNames[ref.number]
		default:
			z.Name = z.key.key
		}
		out = append(out, z)
	}
	return out, nil
}

func (s *LibraryMapService) crumbs(ctx context.Context, userID uint, refs []libraryMapRef) ([]LibraryMapCrumb, error) {
	out := make([]LibraryMapCrumb, 0, len(refs))
	for _, r := range refs {
		c := LibraryMapCrumb{Ref: r.String(), Known: r.none}
		switch {
		case r.none:
			c.Name = libraryMapNoneNames[r.by]
		case r.by == data.LibraryMapBySite:
			c.Name = r.site
		case r.by == data.LibraryMapByYear:
			c.Name = strconv.Itoa(r.number)
		case r.by == data.LibraryMapByLength:
			c.Name = libraryMapLengthNames[r.number]
		default:
			key := strconv.FormatUint(uint64(r.id), 10)
			info, err := s.repo.ZoneInfo(ctx, r.by, []string{key})
			if err != nil {
				return nil, err
			}
			i, ok := info[key]
			if !ok {
				return nil, apperrors.NewNotFoundError("map zone", c.Ref)
			}
			c.Name = i.Name
		}
		if !c.Known {
			watched, err := s.userTotal(ctx, userID, []libraryMapRef{r})
			if err != nil {
				return nil, err
			}
			c.Known = watched.Scenes > 0
		}
		out = append(out, c)
	}
	return out, nil
}

// level reads every zone of a level with what the user explored of it, largest first, the zone
// without a value apart. The slice may be changed by the caller.
func (s *LibraryMapService) level(ctx context.Context, userID uint, by data.LibraryMapGrouping, refs []libraryMapRef, byDuration bool) (zones []LibraryMapZone, none *LibraryMapZone, err error) {
	library, err := s.libraryZones(ctx, by, refs)
	if err != nil {
		return nil, nil, err
	}
	mine, err := s.userZones(ctx, userID, by, refs)
	if err != nil {
		return nil, nil, err
	}
	zones = make([]LibraryMapZone, 0, len(library))
	for _, z := range library {
		w := clampLibraryMapCount(mine[z.key], z.LibraryMapCount)
		zone := LibraryMapZone{key: z.libraryMapKey, Scenes: z.Scenes, Duration: z.Duration, Watched: w.Scenes, WatchedDuration: w.Duration}
		if z.key == "" {
			none = &zone
			continue
		}
		zones = append(zones, zone)
	}
	size := func(z *LibraryMapZone) int64 {
		if byDuration {
			return z.Duration
		}
		return z.Scenes
	}
	sort.Slice(zones, func(i, j int) bool {
		if a, b := size(&zones[i]), size(&zones[j]); a != b {
			return a > b
		}
		return zones[i].key.key < zones[j].key.key
	})
	return zones, none, nil
}

// neglected are the zones with the most unexplored scenes, among those explored at 10 % or less.
func libraryMapNeglectedZones(zones []LibraryMapZone, limit int) []LibraryMapZone {
	var out []LibraryMapZone
	for _, z := range zones {
		if z.Watched*10 <= z.Scenes {
			out = append(out, z)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Scenes-out[i].Watched > out[j].Scenes-out[j].Watched })
	if len(out) > limit {
		out = out[:limit]
	}
	return out
}

// Map returns a level of the map of a user.
func (s *LibraryMapService) Map(ctx context.Context, userID uint, q LibraryMapQuery) (*LibraryMapView, error) {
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
	limit := q.Limit
	if limit < 1 || limit > cfg.MaxZones {
		limit = cfg.MaxZones
	}
	offset := max(q.Offset, 0)

	v := &LibraryMapView{Overlaps: libraryMapOverlaps(q.By)}
	if v.Path, err = s.crumbs(ctx, userID, refs); err != nil {
		return nil, err
	}
	if v.Total, err = s.libraryTotal(ctx, refs); err != nil {
		return nil, err
	}
	watched, err := s.userTotal(ctx, userID, refs)
	if err != nil {
		return nil, err
	}
	v.Watched = clampLibraryMapCount(watched, v.Total)
	all, none, err := s.level(ctx, userID, q.By, refs, q.ByDuration)
	if err != nil {
		return nil, err
	}
	v.ZonesTotal = len(all)
	for _, z := range all {
		if z.Watched > 0 {
			v.ZonesStarted++
		}
		if z.Watched >= z.Scenes {
			v.ZonesDone++
		}
	}
	if offset == 0 {
		if v.Neglected, err = s.name(ctx, q.By, refs, libraryMapNeglectedZones(all, libraryMapNeglected)); err != nil {
			return nil, err
		}
	}
	offset = min(offset, len(all))
	end := min(offset+limit, len(all))
	if end < len(all) {
		v.Others = &LibraryMapOthers{Zones: len(all) - end}
		for _, z := range all[end:] {
			v.Others.Scenes += z.Scenes
			v.Others.Duration += z.Duration
		}
	}
	page := all[offset:end:end]
	if none != nil && offset == 0 {
		page = append(page, *none)
	}
	if page, err = s.name(ctx, q.By, refs, page); err != nil {
		return nil, err
	}
	if err := s.cover(ctx, userID, q.By, refs, page); err != nil {
		return nil, err
	}
	v.Zones = page
	if n := len(page); n > 0 && none != nil && offset == 0 && page[n-1].key.key == "" {
		v.None = &page[n-1]
		v.Zones = page[:n-1]
	}
	return v, nil
}

// cover picks the thumbnails of the zones, among the scenes the user watched.
func (s *LibraryMapService) cover(ctx context.Context, userID uint, by data.LibraryMapGrouping, refs []libraryMapRef, zones []LibraryMapZone) error {
	w, err := s.watched(ctx, userID)
	if err != nil {
		return err
	}
	var keys []string
	for _, z := range zones {
		if z.Watched == 0 {
			continue
		}
		if len(z.key.hosts) > 0 {
			keys = append(keys, z.key.hosts...)
		} else {
			keys = append(keys, z.key.key)
		}
	}
	if len(keys) == 0 {
		return nil
	}
	cacheKey := libraryMapUserKey(userID) + "covers|" + string(by) + "|" + libraryMapPathKey(refs) + "|" + strings.Join(keys, "\x00")
	covers, err := libraryMapCached(s.users, cacheKey, func() (map[string][]uint, error) {
		ctx := context.WithoutCancel(ctx)
		scope, err := s.scope(ctx, refs)
		if err != nil {
			return nil, err
		}
		return s.repo.Covers(ctx, by, scope, keys, w.ids, libraryMapCovers)
	})
	if err != nil {
		return err
	}
	for i := range zones {
		z := &zones[i]
		if len(z.key.hosts) == 0 {
			z.Covers = covers[z.key.key]
			continue
		}
		for _, h := range z.key.hosts {
			z.Covers = append(z.Covers, covers[h]...)
		}
		if len(z.Covers) > libraryMapCovers {
			z.Covers = z.Covers[:libraryMapCovers]
		}
	}
	return nil
}

// LibraryMapScene is a scene of the map, foggy until watched.
type LibraryMapScene struct {
	Scene   data.Scene
	Watched bool
	// At: when the scene was first watched (discoveries only)
	At *time.Time
}

// LibraryMapSceneFilter keeps the explored or the unexplored scenes ("" = all).
type LibraryMapSceneFilter string

const (
	LibraryMapAllScenes      LibraryMapSceneFilter = ""
	LibraryMapDarkScenes     LibraryMapSceneFilter = "dark"
	LibraryMapExploredScenes LibraryMapSceneFilter = "explored"
)

// LibraryMapScenePage is a page of the scenes of a scope, last added first.
type LibraryMapScenePage struct {
	Path           []LibraryMapCrumb
	Scenes         []LibraryMapScene
	Total          data.LibraryMapCount
	Watched        data.LibraryMapCount
	Matching       int64
	Page, PageSize int
}

// Scenes lists the scenes of a scope.
func (s *LibraryMapService) Scenes(ctx context.Context, userID uint, in []string, filter LibraryMapSceneFilter, page, limit int) (*LibraryMapScenePage, error) {
	if _, err := s.enabled(); err != nil {
		return nil, err
	}
	refs, err := parseLibraryMapPath(in)
	if err != nil {
		return nil, err
	}
	out := &LibraryMapScenePage{Page: max(page, 1), PageSize: limit}
	if out.PageSize < 1 || out.PageSize > libraryMapMaxPage {
		out.PageSize = libraryMapMaxPage
	}
	if out.Path, err = s.crumbs(ctx, userID, refs); err != nil {
		return nil, err
	}
	if out.Total, err = s.libraryTotal(ctx, refs); err != nil {
		return nil, err
	}
	watched, err := s.userTotal(ctx, userID, refs)
	if err != nil {
		return nil, err
	}
	out.Watched = clampLibraryMapCount(watched, out.Total)
	w, err := s.watched(ctx, userID)
	if err != nil {
		return nil, err
	}
	var among, exclude []int64
	switch filter {
	case LibraryMapAllScenes:
		out.Matching = out.Total.Scenes
	case LibraryMapDarkScenes:
		out.Matching, exclude = out.Total.Scenes-out.Watched.Scenes, w.ids
	case LibraryMapExploredScenes:
		out.Matching, among = out.Watched.Scenes, w.ids
	default:
		return nil, apperrors.NewValidationErrorWithField("show", "show must be dark or explored")
	}
	scope, err := s.scope(ctx, refs)
	if err != nil {
		return nil, err
	}
	scenes, err := s.repo.Scenes(ctx, scope, among, exclude, out.PageSize, (out.Page-1)*out.PageSize)
	if err != nil {
		return nil, err
	}
	out.Scenes = make([]LibraryMapScene, len(scenes))
	for i, sc := range scenes {
		out.Scenes[i] = LibraryMapScene{Scene: sc, Watched: w.has(sc.ID)}
	}
	return out, nil
}

// Discoveries lists the scenes the user discovered last (their first session on it).
func (s *LibraryMapService) Discoveries(ctx context.Context, userID uint, limit int) ([]LibraryMapScene, error) {
	if _, err := s.enabled(); err != nil {
		return nil, err
	}
	if limit < 1 || limit > libraryMapMaxDiscoveries {
		limit = libraryMapMaxDiscoveries
	}
	w, err := s.watched(ctx, userID)
	if err != nil {
		return nil, err
	}
	list := w.list[:min(limit, len(w.list))]
	ids := make([]uint, len(list))
	at := make(map[uint]time.Time, len(list))
	for i, row := range list {
		ids[i], at[row.SceneID] = row.SceneID, row.FirstWatchedAt
	}
	scenes, err := s.repo.LiveScenes(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := make([]LibraryMapScene, len(scenes))
	for i, sc := range scenes {
		t := at[sc.ID]
		out[i] = LibraryMapScene{Scene: sc, Watched: true, At: &t}
	}
	return out, nil
}

// LibraryMapExploration sums a user's exploration up (homepage widget, profile block).
type LibraryMapExploration struct {
	Total   data.LibraryMapCount
	Watched data.LibraryMapCount
	// Zones of the tags and actors: how many, and with a watched scene
	Tags, TagsStarted     int
	Actors, ActorsStarted int
	// Suggestion is a large zone (a tag) hardly explored, another one each day
	Suggestion *LibraryMapZone
}

// Exploration returns the figures of a user, nil when the map is turned off.
func (s *LibraryMapService) Exploration(ctx context.Context, userID uint, now time.Time) (*LibraryMapExploration, error) {
	if s == nil || !s.Config().Enabled {
		return nil, nil
	}
	out := &LibraryMapExploration{}
	var err error
	if out.Total, err = s.libraryTotal(ctx, nil); err != nil {
		return nil, err
	}
	watched, err := s.userTotal(ctx, userID, nil)
	if err != nil {
		return nil, err
	}
	out.Watched = clampLibraryMapCount(watched, out.Total)
	started := func(zones []LibraryMapZone) int {
		n := 0
		for _, z := range zones {
			if z.Watched > 0 {
				n++
			}
		}
		return n
	}
	tags, _, err := s.level(ctx, userID, data.LibraryMapByTag, nil, false)
	if err != nil {
		return nil, err
	}
	actors, _, err := s.level(ctx, userID, data.LibraryMapByActor, nil, false)
	if err != nil {
		return nil, err
	}
	out.Tags, out.TagsStarted = len(tags), started(tags)
	out.Actors, out.ActorsStarted = len(actors), started(actors)
	if zones := libraryMapNeglectedZones(tags, libraryMapNeglected); len(zones) > 0 {
		i := now.YearDay() % len(zones)
		if zones, err = s.name(ctx, data.LibraryMapByTag, nil, zones[i:i+1]); err != nil {
			return nil, err
		}
		if len(zones) == 1 {
			out.Suggestion = &zones[0]
		}
	}
	return out, nil
}

// LibraryMapDraw is an expedition: the scenes to play and, when it was drawn in a zone picked by
// the server, that zone.
type LibraryMapDraw struct {
	Scenes []data.Scene
	Zone   *LibraryMapZone
}

// Expedition draws scenes the user never watched, in a scope, or (pick) in a dark zone of the
// level picked at random.
func (s *LibraryMapService) Expedition(ctx context.Context, userID uint, in []string, pick data.LibraryMapGrouping, count int) (*LibraryMapDraw, error) {
	cfg, err := s.enabled()
	if err != nil {
		return nil, err
	}
	refs, err := parseLibraryMapPath(in)
	if err != nil {
		return nil, err
	}
	count = libraryMapDrawSize(cfg, count)
	out := &LibraryMapDraw{}
	if pick != "" {
		if err := checkLibraryMapLevel(pick, refs); err != nil {
			return nil, err
		}
		zones, _, err := s.level(ctx, userID, pick, refs, false)
		if err != nil {
			return nil, err
		}
		if out.Zone, err = s.pickDarkZone(ctx, pick, refs, zones, count); err != nil {
			return nil, err
		}
		if out.Zone != nil {
			ref, err := parseLibraryMapRef(out.Zone.Ref)
			if err != nil {
				return nil, err
			}
			refs = libraryMapInto(refs, ref)
		}
	}
	w, err := s.watched(ctx, userID)
	if err != nil {
		return nil, err
	}
	scope, err := s.scope(ctx, refs)
	if err != nil {
		return nil, err
	}
	ids, err := s.repo.Draw(ctx, scope, w.ids, count)
	if err != nil {
		return nil, err
	}
	out.Scenes, err = s.repo.LiveScenes(ctx, ids)
	return out, err
}

func libraryMapDrawSize(cfg LibraryMapConfig, count int) int {
	if count < 1 {
		count = cfg.ExpeditionDefault
	}
	return min(count, cfg.ExpeditionMax)
}

// libraryMapInto zooms into a zone: a folder replaces the folder it is in.
func libraryMapInto(refs []libraryMapRef, ref libraryMapRef) []libraryMapRef {
	out := make([]libraryMapRef, 0, len(refs)+1)
	for _, r := range refs {
		if r.by != ref.by {
			out = append(out, r)
		}
	}
	return append(out, ref)
}

// pickDarkZone picks a random zone among the least explored tenth of the zones that hold enough
// unwatched scenes for the draw (any zone when none does).
func (s *LibraryMapService) pickDarkZone(ctx context.Context, by data.LibraryMapGrouping, refs []libraryMapRef, zones []LibraryMapZone, count int) (*LibraryMapZone, error) {
	var dark []LibraryMapZone
	for _, need := range []int64{int64(count), 1} {
		for _, z := range zones {
			if z.Scenes-z.Watched >= need {
				dark = append(dark, z)
			}
		}
		if len(dark) > 0 {
			break
		}
	}
	if len(dark) == 0 {
		return nil, nil
	}
	sort.SliceStable(dark, func(i, j int) bool {
		return float64(dark[i].Watched)/float64(dark[i].Scenes) < float64(dark[j].Watched)/float64(dark[j].Scenes)
	})
	n := max(len(dark)/10, min(len(dark), 5))
	// every zone still fully dark is as good a candidate
	for n < len(dark) && dark[n].Watched == 0 {
		n++
	}
	i := rand.IntN(n)
	named, err := s.name(ctx, by, refs, []LibraryMapZone{dark[i]})
	if err != nil || len(named) == 0 {
		return nil, err
	}
	return &named[0], nil
}

// LibraryMapUncovered is a zone an expedition lit up.
type LibraryMapUncovered struct {
	LibraryMapZone
	By data.LibraryMapGrouping
	// Gained: scenes of the expedition watched in it; First: nothing else was watched in it
	Gained int64
	First  bool
}

// LibraryMapExpeditionSummary is what an expedition uncovered.
type LibraryMapExpeditionSummary struct {
	Scenes  []LibraryMapScene
	Total   data.LibraryMapCount
	Watched data.LibraryMapCount
	Zones   []LibraryMapUncovered
}

// ExpeditionSummary tells what the scenes of an expedition uncovered: which ones are watched by
// now, and the tags, actors and studios they lit up (first lights first).
func (s *LibraryMapService) ExpeditionSummary(ctx context.Context, userID uint, sceneIDs []uint) (*LibraryMapExpeditionSummary, error) {
	cfg, err := s.enabled()
	if err != nil {
		return nil, err
	}
	if len(sceneIDs) == 0 || len(sceneIDs) > cfg.ExpeditionMax {
		return nil, apperrors.NewValidationErrorWithField("ids", fmt.Sprintf("give 1 to %d scenes", cfg.ExpeditionMax))
	}
	scenes, err := s.repo.LiveScenes(ctx, sceneIDs)
	if err != nil {
		return nil, err
	}
	w, err := s.watched(ctx, userID)
	if err != nil {
		return nil, err
	}
	out := &LibraryMapExpeditionSummary{Scenes: make([]LibraryMapScene, len(scenes)), Zones: []LibraryMapUncovered{}}
	seen := []int64{}
	for i, sc := range scenes {
		out.Scenes[i] = LibraryMapScene{Scene: sc, Watched: w.has(sc.ID)}
		if out.Scenes[i].Watched {
			seen = append(seen, int64(sc.ID))
		}
	}
	if out.Total, err = s.libraryTotal(ctx, nil); err != nil {
		return nil, err
	}
	mine, err := s.userTotal(ctx, userID, nil)
	if err != nil {
		return nil, err
	}
	out.Watched = clampLibraryMapCount(mine, out.Total)
	if len(seen) == 0 {
		return out, nil
	}
	for _, by := range []data.LibraryMapGrouping{data.LibraryMapByTag, data.LibraryMapByActor, data.LibraryMapByStudio} {
		gained, err := s.zones(ctx, by, nil, seen)
		if err != nil {
			return nil, err
		}
		gain := make(map[string]int64, len(gained))
		for _, g := range gained {
			gain[g.key] = g.Scenes
		}
		all, _, err := s.level(ctx, userID, by, nil, false)
		if err != nil {
			return nil, err
		}
		var lit []LibraryMapZone
		for _, z := range all {
			if gain[z.key.key] > 0 {
				lit = append(lit, z)
			}
		}
		if lit, err = s.name(ctx, by, nil, lit); err != nil {
			return nil, err
		}
		for _, z := range lit {
			g := gain[z.key.key]
			out.Zones = append(out.Zones, LibraryMapUncovered{LibraryMapZone: z, By: by, Gained: g, First: z.Watched <= g})
		}
	}
	sort.SliceStable(out.Zones, func(i, j int) bool {
		a, b := out.Zones[i], out.Zones[j]
		if a.First != b.First {
			return a.First
		}
		return a.Scenes > b.Scenes
	})
	if len(out.Zones) > libraryMapSummaryZones {
		out.Zones = out.Zones[:libraryMapSummaryZones]
	}
	return out, nil
}
