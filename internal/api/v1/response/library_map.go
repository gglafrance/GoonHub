package response

import (
	"time"

	"goonhub/internal/core"
	"goonhub/internal/data"
)

// Library map payloads (docs/LIBRARY_MAP.md).

// LibraryMapStatusResponse is GET /library-map/status, answered even while the map is off.
type LibraryMapStatusResponse struct {
	Enabled           bool `json:"enabled"`
	WatchedMinSeconds int  `json:"watched_min_seconds"`
	WatchedMinPercent int  `json:"watched_min_percent"`
	ExpeditionDefault int  `json:"expedition_default"`
	ExpeditionMax     int  `json:"expedition_max"`
	MaxZones          int  `json:"max_zones"`
	CompareMinScenes  int  `json:"compare_min_scenes"`
}

func NewLibraryMapStatusResponse(c core.LibraryMapConfig) LibraryMapStatusResponse {
	return LibraryMapStatusResponse{Enabled: c.Enabled, WatchedMinSeconds: c.WatchedMinSeconds, WatchedMinPercent: c.WatchedMinPercent,
		ExpeditionDefault: c.ExpeditionDefault, ExpeditionMax: c.ExpeditionMax, MaxZones: c.MaxZones, CompareMinScenes: c.CompareMinScenes}
}

// LibraryMapCountResponse is a number of scenes and their duration in seconds.
type LibraryMapCountResponse struct {
	Scenes   int64 `json:"scenes"`
	Duration int64 `json:"duration"`
}

func newLibraryMapCount(c data.LibraryMapCount) LibraryMapCountResponse {
	return LibraryMapCountResponse{Scenes: c.Scenes, Duration: c.Duration}
}

// LibraryMapZoneResponse is a zone. Covers are scene ids, whose thumbnails show the explored
// part.
type LibraryMapZoneResponse struct {
	Ref             string `json:"ref"`
	Name            string `json:"name"`
	None            bool   `json:"none,omitempty"`
	ScenesOnly      bool   `json:"scenes_only,omitempty"`
	Color           string `json:"color,omitempty"`
	UUID            string `json:"uuid,omitempty"`
	Scenes          int64  `json:"scenes"`
	Duration        int64  `json:"duration"`
	Watched         int64  `json:"watched"`
	WatchedDuration int64  `json:"watched_duration"`
	Covers          []uint `json:"covers"`
}

func newLibraryMapZone(z core.LibraryMapZone) LibraryMapZoneResponse {
	covers := z.Covers
	if covers == nil {
		covers = []uint{}
	}
	return LibraryMapZoneResponse{Ref: z.Ref, Name: z.Name, None: z.None, ScenesOnly: z.ScenesOnly, Color: z.Color, UUID: z.UUID,
		Scenes: z.Scenes, Duration: z.Duration, Watched: z.Watched, WatchedDuration: z.WatchedDuration, Covers: covers}
}

func newLibraryMapZones(zones []core.LibraryMapZone) []LibraryMapZoneResponse {
	out := make([]LibraryMapZoneResponse, len(zones))
	for i, z := range zones {
		out[i] = newLibraryMapZone(z)
	}
	return out
}

func newLibraryMapZonePtr(z *core.LibraryMapZone) *LibraryMapZoneResponse {
	if z == nil {
		return nil
	}
	out := newLibraryMapZone(*z)
	return &out
}

// LibraryMapCrumbResponse is a zone the map is zoomed into.
type LibraryMapCrumbResponse struct {
	Ref   string `json:"ref"`
	Name  string `json:"name"`
	Known bool   `json:"known"`
}

func newLibraryMapPath(path []core.LibraryMapCrumb) []LibraryMapCrumbResponse {
	out := make([]LibraryMapCrumbResponse, len(path))
	for i, c := range path {
		out[i] = LibraryMapCrumbResponse{Ref: c.Ref, Name: c.Name, Known: c.Known}
	}
	return out
}

// LibraryMapOthersResponse groups the zones left out: scenes and duration add up over zones
// that overlap.
type LibraryMapOthersResponse struct {
	Zones    int   `json:"zones"`
	Scenes   int64 `json:"scenes"`
	Duration int64 `json:"duration"`
}

// LibraryMapResponse is GET /library-map.
type LibraryMapResponse struct {
	Path         []LibraryMapCrumbResponse `json:"path"`
	Total        LibraryMapCountResponse   `json:"total"`
	Watched      LibraryMapCountResponse   `json:"watched"`
	Overlaps     bool                      `json:"overlaps"`
	ZonesTotal   int                       `json:"zones_total"`
	ZonesStarted int                       `json:"zones_started"`
	ZonesDone    int                       `json:"zones_done"`
	Zones        []LibraryMapZoneResponse  `json:"zones"`
	None         *LibraryMapZoneResponse   `json:"none"`
	Others       *LibraryMapOthersResponse `json:"others"`
	Neglected    []LibraryMapZoneResponse  `json:"neglected"`
}

func NewLibraryMapResponse(v *core.LibraryMapView) LibraryMapResponse {
	out := LibraryMapResponse{
		Path: newLibraryMapPath(v.Path), Total: newLibraryMapCount(v.Total), Watched: newLibraryMapCount(v.Watched), Overlaps: v.Overlaps,
		ZonesTotal: v.ZonesTotal, ZonesStarted: v.ZonesStarted, ZonesDone: v.ZonesDone,
		Zones: newLibraryMapZones(v.Zones), None: newLibraryMapZonePtr(v.None), Neglected: newLibraryMapZones(v.Neglected),
	}
	if v.Others != nil {
		out.Others = &LibraryMapOthersResponse{Zones: v.Others.Zones, Scenes: v.Others.Scenes, Duration: v.Others.Duration}
	}
	return out
}

// LibraryMapSceneResponse is a scene of the map.
type LibraryMapSceneResponse struct {
	Scene   SceneListItem `json:"scene"`
	Watched bool          `json:"watched"`
	At      *time.Time    `json:"at,omitempty"`
}

func NewLibraryMapScenes(scenes []core.LibraryMapScene, vis FileVisibility) []LibraryMapSceneResponse {
	out := make([]LibraryMapSceneResponse, len(scenes))
	for i, s := range scenes {
		out[i] = LibraryMapSceneResponse{Scene: ToSceneListItem(s.Scene, vis), Watched: s.Watched, At: s.At}
	}
	return out
}

// LibraryMapScenesResponse is GET /library-map/scenes. Matching counts the scenes of every page.
type LibraryMapScenesResponse struct {
	Path     []LibraryMapCrumbResponse `json:"path"`
	Total    LibraryMapCountResponse   `json:"total"`
	Watched  LibraryMapCountResponse   `json:"watched"`
	Scenes   []LibraryMapSceneResponse `json:"scenes"`
	Matching int64                     `json:"matching"`
	Page     int                       `json:"page"`
	Limit    int                       `json:"limit"`
}

func NewLibraryMapScenesResponse(p *core.LibraryMapScenePage, vis FileVisibility) LibraryMapScenesResponse {
	return LibraryMapScenesResponse{Path: newLibraryMapPath(p.Path), Total: newLibraryMapCount(p.Total), Watched: newLibraryMapCount(p.Watched),
		Scenes: NewLibraryMapScenes(p.Scenes, vis), Matching: p.Matching, Page: p.Page, Limit: p.PageSize}
}

// LibraryMapExpeditionResponse is GET /library-map/expedition.
type LibraryMapExpeditionResponse struct {
	Scenes []SceneListItem         `json:"scenes"`
	Zone   *LibraryMapZoneResponse `json:"zone"`
}

func NewLibraryMapExpeditionResponse(d *core.LibraryMapDraw, vis FileVisibility) LibraryMapExpeditionResponse {
	return LibraryMapExpeditionResponse{Scenes: ToSceneListItems(d.Scenes, vis), Zone: newLibraryMapZonePtr(d.Zone)}
}

// LibraryMapUncoveredResponse is a zone an expedition lit up.
type LibraryMapUncoveredResponse struct {
	LibraryMapZoneResponse
	By     data.LibraryMapGrouping `json:"by"`
	Gained int64                   `json:"gained"`
	First  bool                    `json:"first"`
}

// LibraryMapSummaryResponse is GET /library-map/expedition/summary.
type LibraryMapSummaryResponse struct {
	Scenes  []LibraryMapSceneResponse     `json:"scenes"`
	Total   LibraryMapCountResponse       `json:"total"`
	Watched LibraryMapCountResponse       `json:"watched"`
	Zones   []LibraryMapUncoveredResponse `json:"zones"`
}

func NewLibraryMapSummaryResponse(s *core.LibraryMapExpeditionSummary, vis FileVisibility) LibraryMapSummaryResponse {
	out := LibraryMapSummaryResponse{Scenes: NewLibraryMapScenes(s.Scenes, vis), Total: newLibraryMapCount(s.Total), Watched: newLibraryMapCount(s.Watched),
		Zones: make([]LibraryMapUncoveredResponse, len(s.Zones))}
	for i, z := range s.Zones {
		out.Zones[i] = LibraryMapUncoveredResponse{LibraryMapZoneResponse: newLibraryMapZone(z.LibraryMapZone), By: z.By, Gained: z.Gained, First: z.First}
	}
	return out
}

// LibraryMapPersonResponse is someone the user may compare their map with.
type LibraryMapPersonResponse struct {
	User   SocialUserResponse `json:"user"`
	Friend bool               `json:"friend"`
}

func NewLibraryMapPeople(people []core.LibraryMapPerson) []LibraryMapPersonResponse {
	out := make([]LibraryMapPersonResponse, len(people))
	for i, p := range people {
		out[i] = LibraryMapPersonResponse{User: NewSocialUserResponse(p.User), Friend: p.Friend}
	}
	return out
}

// LibraryMapLevelsResponse is how well the viewer and the friend know a zone: rough levels,
// never a number.
type LibraryMapLevelsResponse struct {
	Mine   core.LibraryMapLevel `json:"mine"`
	Theirs core.LibraryMapLevel `json:"theirs"`
}

// LibraryMapCompareResponse is GET /library-map/compare. Zones are keyed by reference; one too
// small to tell is missing. Overall is null when the whole scope is too small.
type LibraryMapCompareResponse struct {
	Overall *LibraryMapLevelsResponse           `json:"overall"`
	Zones   map[string]LibraryMapLevelsResponse `json:"zones"`
}

func NewLibraryMapCompareResponse(c *core.LibraryMapComparison) LibraryMapCompareResponse {
	out := LibraryMapCompareResponse{Zones: make(map[string]LibraryMapLevelsResponse, len(c.Zones))}
	if c.Theirs != "" {
		out.Overall = &LibraryMapLevelsResponse{Mine: c.Mine, Theirs: c.Theirs}
	}
	for ref, p := range c.Zones {
		out.Zones[ref] = LibraryMapLevelsResponse{Mine: p.Mine, Theirs: p.Theirs}
	}
	return out
}
