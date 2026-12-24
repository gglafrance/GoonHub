package core

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"go.uber.org/zap"
	"gorm.io/gorm"

	"goonhub/internal/apperrors"
	"goonhub/internal/data"
)

// Saved mosaics (docs/MOSAIC.md): each user keeps several mosaics (up to mosaic.max_per_user),
// each a grid of up to MosaicMaxTiles scenes, markers or ranges of scenes with the sound of
// each tile, a master volume and a big tile.
//   - Only the owner reads and changes their mosaics (no sharing, no admin access).
//   - A new tile must be playable for its owner: its scene live (neither trashed nor deleted),
//     its marker one the user sees (VisibleMarkersSQL) on a live scene, a range inside its
//     scene. Tiles already in the mosaic are not checked again: a mosaic whose scene was
//     trashed can still be saved (the tile shows as unavailable until removed).
//   - Every change bumps the version. A full update (PUT, the page's autosave) is sent with the
//     version it was made on and refused (409) when the mosaic changed meanwhile; adding and
//     removing tiles (the "Add to mosaic" menus) apply to the current version.
//   - Every change is published to the user's tabs and devices (MosaicChangedEvent), so an open
//     mosaic follows changes made elsewhere.

// MosaicChangedEvent tells the tabs of the user that a mosaic was created, changed or deleted
// (personal, PublishToUser; data: uuid, version, what).
const MosaicChangedEvent = "mosaic:changed"

// MosaicMaxTiles is the most tiles of a mosaic (web/app/utils/mosaic.ts MOSAIC_MAX_TILES): the
// streaming limit per IP (10 by default) must stay above it, every tile being a stream.
const MosaicMaxTiles = 9

// mosaicNameMax bounds the name of a mosaic (characters, the column is VARCHAR(100)).
const mosaicNameMax = 100

// mosaicRangeSlack is how far (seconds) the end of a range may go past the stored duration of
// its scene (whole seconds, rounded).
const mosaicRangeSlack = 1.0

// What changed, in the data of MosaicChangedEvent.
const (
	MosaicChangeCreated = "created"
	MosaicChangeUpdated = "updated"
	MosaicChangeDeleted = "deleted"
)

// MosaicTileInput is a tile sent by a client. Volume (percent) and Muted are optional: a new
// tile gets full volume, muted unless it is the first tile of the mosaic (no audio wall).
type MosaicTileInput struct {
	Kind     string  `json:"kind"`
	SceneID  uint    `json:"scene_id"`
	MarkerID uint    `json:"marker_id"`
	Start    float64 `json:"start"`
	End      float64 `json:"end"`
	Volume   *int    `json:"volume"`
	Muted    *bool   `json:"muted"`
}

// MosaicCreateInput creates a mosaic: a name ("" = "Mosaic N") and optional first tiles.
type MosaicCreateInput struct {
	Name         string
	Tiles        []MosaicTileInput
	MasterVolume *int
	FocusIndex   *int
	// Layout is "smart" (default) or "grid"
	Layout string
}

// MosaicUpdateInput changes a mosaic: the fields given replace the stored ones. Tiles is the
// whole new list (order, sound). ExpectedVersion is the version the change was made on.
type MosaicUpdateInput struct {
	ExpectedVersion int64
	Name            *string
	Tiles           *[]MosaicTileInput
	MasterVolume    *int
	FocusIndex      *int
	Layout          *string
}

// MosaicView is a mosaic with, for each tile, the scene to show as its preview: 0 when the
// tile is not playable anymore for the user (scene trashed, marker no longer shared).
type MosaicView struct {
	data.UserMosaic
	PreviewSceneIDs []uint
}

// MosaicAddResult is the result of adding tiles.
type MosaicAddResult struct {
	Mosaic *MosaicView
	// Added tiles, and tiles already in the mosaic (skipped)
	Added   int
	Skipped int
}

// MosaicService manages the saved mosaics.
type MosaicService struct {
	repo       data.MosaicRepository
	eventBus   *EventBus
	maxPerUser int
	// appSettings holds the limit set by an admin (nil: the config value only)
	appSettings MosaicSettings
	logger      *zap.Logger
}

// MaxMosaicsPerUser bounds the admin setting of the mosaics per account.
const MaxMosaicsPerUser = 100000

// MosaicSettings reads the admin setting of the limit (data.AppSettingsRepository).
type MosaicSettings interface {
	Get() (*data.AppSettingsRecord, error)
}

// MosaicLimits is the most mosaics per account and where it comes from (0 = no limit).
type MosaicLimits struct {
	// MaxPerUser is the limit applied: the setting, else the default
	MaxPerUser int `json:"max_per_user"`
	// Setting is app_settings.mosaic_max_per_user (nil: not set)
	Setting *int `json:"setting"`
	// Default is the config value mosaic.max_per_user
	Default int `json:"default"`
	// Max is the largest value of the setting
	Max int `json:"max"`
}

// NewMosaicService creates the service; maxPerUser bounds the mosaics of a user (0 = no limit).
func NewMosaicService(repo data.MosaicRepository, eventBus *EventBus, maxPerUser int, logger *zap.Logger) *MosaicService {
	if maxPerUser < 0 {
		maxPerUser = 0
	}
	if logger == nil {
		logger = zap.NewNop()
	}
	return &MosaicService{repo: repo, eventBus: eventBus, maxPerUser: maxPerUser, logger: logger}
}

// SetAppSettings lets the admin setting override the configured limit, without a restart.
func (s *MosaicService) SetAppSettings(settings MosaicSettings) {
	s.appSettings = settings
}

// Limits returns the most mosaics per account; the config value applies when the settings
// cannot be read.
func (s *MosaicService) Limits() MosaicLimits {
	limits := MosaicLimits{MaxPerUser: s.maxPerUser, Default: s.maxPerUser, Max: MaxMosaicsPerUser}
	if s.appSettings == nil {
		return limits
	}
	record, err := s.appSettings.Get()
	if err != nil {
		s.logger.Warn("Failed to read the mosaic limit, using the config value", zap.Error(err))
		return limits
	}
	if record.MosaicMaxPerUser != nil {
		v := min(max(*record.MosaicMaxPerUser, 0), MaxMosaicsPerUser)
		limits.Setting = &v
		limits.MaxPerUser = v
	}
	return limits
}

// MaxPerUser is the most mosaics a user keeps (0 = no limit).
func (s *MosaicService) MaxPerUser() int { return s.Limits().MaxPerUser }

// MosaicTileKey is the identity of a tile in a mosaic (the same as the URL keys of the page):
// s12 (scene), m56 (marker), r34@30-60 (range of a scene, seconds).
func MosaicTileKey(t data.MosaicTile) string {
	switch t.Kind {
	case data.MosaicTileScene:
		return "s" + strconv.FormatUint(uint64(t.SceneID), 10)
	case data.MosaicTileMarker:
		return "m" + strconv.FormatUint(uint64(t.MarkerID), 10)
	default:
		return "r" + strconv.FormatUint(uint64(t.SceneID), 10) + "@" +
			strconv.FormatFloat(roundTenth(t.Start), 'f', -1, 64) + "-" +
			strconv.FormatFloat(roundTenth(t.End), 'f', -1, 64)
	}
}

func roundTenth(v float64) float64 {
	return math.Round(v*10) / 10
}

// parseMosaicUUID reads a mosaic UUID from a route (an invalid one is not found).
func parseMosaicUUID(raw string) (uuid.UUID, error) {
	id, err := uuid.Parse(strings.TrimSpace(raw))
	if err != nil {
		return uuid.Nil, apperrors.ErrMosaicNotFound
	}
	return id, nil
}

// normalizeTile checks the shape of a tile; existing is the number of tiles before it (its
// default sound).
func normalizeTile(in MosaicTileInput, existing int) (data.MosaicTile, error) {
	t := data.MosaicTile{Kind: in.Kind, Volume: 100, Muted: existing > 0}
	switch in.Kind {
	case data.MosaicTileScene:
		if in.SceneID == 0 {
			return t, apperrors.NewValidationErrorWithField("tiles", "a scene tile needs a scene_id")
		}
		t.SceneID = in.SceneID
	case data.MosaicTileMarker:
		if in.MarkerID == 0 {
			return t, apperrors.NewValidationErrorWithField("tiles", "a marker tile needs a marker_id")
		}
		t.MarkerID = in.MarkerID
	case data.MosaicTileRange:
		if in.SceneID == 0 {
			return t, apperrors.NewValidationErrorWithField("tiles", "a range tile needs a scene_id")
		}
		start, end := roundTenth(in.Start), roundTenth(in.End)
		if math.IsNaN(start) || math.IsNaN(end) || math.IsInf(start, 0) || math.IsInf(end, 0) || start < 0 || !(end > start) {
			return t, apperrors.NewValidationErrorWithField("tiles", "a range needs 0 <= start < end")
		}
		t.SceneID, t.Start, t.End = in.SceneID, start, end
	default:
		return t, apperrors.NewValidationErrorWithField("tiles", "a tile kind is scene, marker or range")
	}
	if in.Volume != nil {
		if *in.Volume < 0 || *in.Volume > 100 {
			return t, apperrors.NewValidationErrorWithField("tiles", "a tile volume is between 0 and 100")
		}
		t.Volume = *in.Volume
	}
	if in.Muted != nil {
		t.Muted = *in.Muted
	}
	return t, nil
}

// normalizeTiles checks a list of tiles: duplicates are dropped (the first one stays), at most
// MosaicMaxTiles (ErrMosaicFull beyond). existing is the number of tiles before them.
func normalizeTiles(in []MosaicTileInput, existing int, present map[string]bool) ([]data.MosaicTile, int, error) {
	out := make([]data.MosaicTile, 0, len(in))
	seen := make(map[string]bool, len(in)+len(present))
	for k := range present {
		seen[k] = true
	}
	skipped := 0
	for _, raw := range in {
		t, err := normalizeTile(raw, existing+len(out))
		if err != nil {
			return nil, 0, err
		}
		key := MosaicTileKey(t)
		if seen[key] {
			skipped++
			continue
		}
		seen[key] = true
		out = append(out, t)
	}
	if existing+len(out) > MosaicMaxTiles {
		return nil, 0, apperrors.ErrMosaicFull
	}
	return out, skipped, nil
}

// checkPlayable refuses tiles the user can't play: scene trashed, deleted or unknown, marker
// not visible to the user, range outside its scene.
func (s *MosaicService) checkPlayable(userID uint, tiles []data.MosaicTile) error {
	var sceneIDs, markerIDs []uint
	for _, t := range tiles {
		if t.Kind == data.MosaicTileMarker {
			markerIDs = append(markerIDs, t.MarkerID)
		} else {
			sceneIDs = append(sceneIDs, t.SceneID)
		}
	}
	if len(sceneIDs) > 0 {
		durations, err := s.repo.LiveSceneDurations(sceneIDs)
		if err != nil {
			return apperrors.NewInternalError("failed to check the scenes", err)
		}
		for _, t := range tiles {
			if t.Kind == data.MosaicTileMarker {
				continue
			}
			duration, ok := durations[t.SceneID]
			if !ok {
				return apperrors.ErrMosaicSceneNotFound
			}
			if t.Kind == data.MosaicTileRange && duration > 0 &&
				(t.Start >= float64(duration) || t.End > float64(duration)+mosaicRangeSlack) {
				return apperrors.NewValidationErrorWithField("tiles", "the range is outside the scene")
			}
		}
	}
	if len(markerIDs) > 0 {
		visible, err := s.repo.VisibleMarkerScenes(userID, markerIDs)
		if err != nil {
			return apperrors.NewInternalError("failed to check the markers", err)
		}
		for _, id := range markerIDs {
			if _, ok := visible[id]; !ok {
				return apperrors.ErrMosaicMarkerNotFound
			}
		}
	}
	return nil
}

// views adds the previews of the tiles (two queries for every mosaic given).
func (s *MosaicService) views(userID uint, mosaics []data.UserMosaic) ([]MosaicView, error) {
	var sceneIDs, markerIDs []uint
	for _, m := range mosaics {
		for _, t := range m.Tiles {
			if t.Kind == data.MosaicTileMarker {
				markerIDs = append(markerIDs, t.MarkerID)
			} else {
				sceneIDs = append(sceneIDs, t.SceneID)
			}
		}
	}
	durations, err := s.repo.LiveSceneDurations(sceneIDs)
	if err != nil {
		return nil, apperrors.NewInternalError("failed to read the scenes of the mosaics", err)
	}
	markers, err := s.repo.VisibleMarkerScenes(userID, markerIDs)
	if err != nil {
		return nil, apperrors.NewInternalError("failed to read the markers of the mosaics", err)
	}
	out := make([]MosaicView, 0, len(mosaics))
	for _, m := range mosaics {
		if m.Tiles == nil {
			m.Tiles = data.MosaicTiles{}
		}
		previews := make([]uint, len(m.Tiles))
		for i, t := range m.Tiles {
			if t.Kind == data.MosaicTileMarker {
				previews[i] = markers[t.MarkerID]
			} else if _, ok := durations[t.SceneID]; ok {
				previews[i] = t.SceneID
			}
		}
		out = append(out, MosaicView{UserMosaic: m, PreviewSceneIDs: previews})
	}
	return out, nil
}

func (s *MosaicService) view(userID uint, m *data.UserMosaic) (*MosaicView, error) {
	views, err := s.views(userID, []data.UserMosaic{*m})
	if err != nil {
		return nil, err
	}
	return &views[0], nil
}

// List returns the user's mosaics, most recently used first.
func (s *MosaicService) List(userID uint) ([]MosaicView, error) {
	mosaics, err := s.repo.List(userID)
	if err != nil {
		return nil, apperrors.NewInternalError("failed to list the mosaics", err)
	}
	return s.views(userID, mosaics)
}

func (s *MosaicService) get(userID uint, rawID string) (*data.UserMosaic, error) {
	id, err := parseMosaicUUID(rawID)
	if err != nil {
		return nil, err
	}
	m, err := s.repo.Get(userID, id)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, apperrors.ErrMosaicNotFound
		}
		return nil, apperrors.NewInternalError("failed to read the mosaic", err)
	}
	return m, nil
}

// Get returns one mosaic of the user.
func (s *MosaicService) Get(userID uint, rawID string) (*MosaicView, error) {
	m, err := s.get(userID, rawID)
	if err != nil {
		return nil, err
	}
	return s.view(userID, m)
}

// normalizeName trims a name; "" stays "" (the caller picks a default).
func normalizeName(name string) (string, error) {
	n := strings.TrimSpace(name)
	if utf8.RuneCountInString(n) > mosaicNameMax {
		return "", apperrors.NewValidationErrorWithField("name", fmt.Sprintf("the name is at most %d characters", mosaicNameMax))
	}
	return n, nil
}

func checkMasterVolume(v *int) error {
	if v != nil && (*v < 0 || *v > 100) {
		return apperrors.NewValidationErrorWithField("master_volume", "the master volume is between 0 and 100")
	}
	return nil
}

// normalizeLayout checks a layout; "" is the default (smart).
func normalizeLayout(layout string) (string, error) {
	switch strings.TrimSpace(layout) {
	case "", data.MosaicLayoutSmart:
		return data.MosaicLayoutSmart, nil
	case data.MosaicLayoutGrid:
		return data.MosaicLayoutGrid, nil
	}
	return "", apperrors.NewValidationErrorWithField("layout", "the layout is smart or grid")
}

func checkFocus(focus *int, count int) error {
	if focus != nil && (*focus < -1 || *focus >= count) {
		return apperrors.NewValidationErrorWithField("focus_index", "the focused tile is -1 or the index of a tile")
	}
	return nil
}

// Create makes a new mosaic with the given tiles (they must be playable for the user).
func (s *MosaicService) Create(userID uint, in MosaicCreateInput) (*MosaicView, error) {
	name, err := normalizeName(in.Name)
	if err != nil {
		return nil, err
	}
	tiles, _, err := normalizeTiles(in.Tiles, 0, nil)
	if err != nil {
		return nil, err
	}
	if err := checkMasterVolume(in.MasterVolume); err != nil {
		return nil, err
	}
	if err := checkFocus(in.FocusIndex, len(tiles)); err != nil {
		return nil, err
	}
	layout, err := normalizeLayout(in.Layout)
	if err != nil {
		return nil, err
	}
	if err := s.checkPlayable(userID, tiles); err != nil {
		return nil, err
	}
	if name == "" {
		name, err = s.defaultName(userID)
		if err != nil {
			return nil, err
		}
	}
	m := &data.UserMosaic{UserID: userID, Name: name, Tiles: tiles, MasterVolume: 100, FocusIndex: -1, Layout: layout}
	if in.MasterVolume != nil {
		m.MasterVolume = *in.MasterVolume
	}
	if in.FocusIndex != nil {
		m.FocusIndex = *in.FocusIndex
	}
	return s.create(m)
}

func (s *MosaicService) create(m *data.UserMosaic) (*MosaicView, error) {
	if err := s.repo.Create(m, s.MaxPerUser()); err != nil {
		if errors.Is(err, data.ErrMosaicLimit) {
			return nil, apperrors.ErrMosaicLimit
		}
		return nil, apperrors.NewInternalError("failed to create the mosaic", err)
	}
	s.publish(m.UserID, m.UUID, m.Version, MosaicChangeCreated)
	return s.view(m.UserID, m)
}

// defaultName is "Mosaic N", N the first number not taken by one of the user's mosaics.
func (s *MosaicService) defaultName(userID uint) (string, error) {
	mosaics, err := s.repo.List(userID)
	if err != nil {
		return "", apperrors.NewInternalError("failed to list the mosaics", err)
	}
	taken := make(map[string]bool, len(mosaics))
	for _, m := range mosaics {
		taken[strings.ToLower(m.Name)] = true
	}
	for n := len(mosaics) + 1; ; n++ {
		name := fmt.Sprintf("Mosaic %d", n)
		if !taken[strings.ToLower(name)] {
			return name, nil
		}
	}
}

// Update replaces the fields given (the page's autosave). The tiles not already in the mosaic
// must be playable for the user. Refused with ErrMosaicVersionConflict when the mosaic is not
// at ExpectedVersion anymore. A change that changes nothing keeps the version.
func (s *MosaicService) Update(userID uint, rawID string, in MosaicUpdateInput) (*MosaicView, error) {
	if in.ExpectedVersion <= 0 {
		return nil, apperrors.NewValidationErrorWithField("expected_version", "expected_version is required")
	}
	current, err := s.get(userID, rawID)
	if err != nil {
		return nil, err
	}
	if current.Version != in.ExpectedVersion {
		return nil, apperrors.ErrMosaicVersionConflict
	}
	var name *string
	if in.Name != nil {
		n, err := normalizeName(*in.Name)
		if err != nil {
			return nil, err
		}
		if n == "" {
			return nil, apperrors.NewValidationErrorWithField("name", "the name can't be empty")
		}
		name = &n
	}
	if err := checkMasterVolume(in.MasterVolume); err != nil {
		return nil, err
	}
	var layout *string
	if in.Layout != nil {
		l, err := normalizeLayout(*in.Layout)
		if err != nil {
			return nil, err
		}
		layout = &l
	}
	var tiles data.MosaicTiles
	if in.Tiles != nil {
		normalized, _, err := normalizeTiles(*in.Tiles, 0, nil)
		if err != nil {
			return nil, err
		}
		present := make(map[string]bool, len(current.Tiles))
		for _, t := range current.Tiles {
			present[MosaicTileKey(t)] = true
		}
		var fresh []data.MosaicTile
		for _, t := range normalized {
			if !present[MosaicTileKey(t)] {
				fresh = append(fresh, t)
			}
		}
		if err := s.checkPlayable(userID, fresh); err != nil {
			return nil, err
		}
		tiles = normalized
	}
	count := len(current.Tiles)
	if tiles != nil {
		count = len(tiles)
	}
	if err := checkFocus(in.FocusIndex, count); err != nil {
		return nil, err
	}

	updated, err := s.repo.Mutate(userID, current.UUID, func(m *data.UserMosaic) error {
		if m.Version != in.ExpectedVersion {
			return apperrors.ErrMosaicVersionConflict
		}
		before := *m
		if name != nil {
			m.Name = *name
		}
		if tiles != nil {
			m.Tiles = tiles
			if in.FocusIndex == nil && m.FocusIndex >= len(tiles) {
				m.FocusIndex = -1
			}
		}
		if in.MasterVolume != nil {
			m.MasterVolume = *in.MasterVolume
		}
		if in.FocusIndex != nil {
			m.FocusIndex = *in.FocusIndex
		}
		if layout != nil {
			m.Layout = *layout
		}
		if sameMosaicState(&before, m) {
			return data.ErrMosaicStop
		}
		return nil
	})
	if err != nil {
		return nil, s.mutateError(err)
	}
	if updated.Version != current.Version {
		s.publish(userID, updated.UUID, updated.Version, MosaicChangeUpdated)
	}
	return s.view(userID, updated)
}

func sameMosaicState(a, b *data.UserMosaic) bool {
	if a.Name != b.Name || a.MasterVolume != b.MasterVolume || a.FocusIndex != b.FocusIndex || a.Layout != b.Layout || len(a.Tiles) != len(b.Tiles) {
		return false
	}
	for i := range a.Tiles {
		if a.Tiles[i] != b.Tiles[i] {
			return false
		}
	}
	return true
}

func (s *MosaicService) mutateError(err error) error {
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return apperrors.ErrMosaicNotFound
	}
	var appErr apperrors.AppError
	if errors.As(err, &appErr) {
		return err
	}
	return apperrors.NewInternalError("failed to save the mosaic", err)
}

// AddTiles appends tiles to a mosaic (the "Add to mosaic" menus): those already in it are
// skipped; the new ones must be playable for the user and fit (ErrMosaicFull: nothing added).
func (s *MosaicService) AddTiles(userID uint, rawID string, in []MosaicTileInput) (*MosaicAddResult, error) {
	if len(in) == 0 {
		return nil, apperrors.ErrMosaicEmptyRequest
	}
	if len(in) > MosaicMaxTiles {
		return nil, apperrors.ErrMosaicFull
	}
	current, err := s.get(userID, rawID)
	if err != nil {
		return nil, err
	}
	// Shape and playability first (independent of the current tiles), then the merge on the
	// locked row
	shaped, _, err := normalizeTiles(in, 0, nil)
	if err != nil {
		return nil, err
	}
	if err := s.checkPlayable(userID, shaped); err != nil {
		return nil, err
	}
	added, skipped := 0, 0
	updated, err := s.repo.Mutate(userID, current.UUID, func(m *data.UserMosaic) error {
		present := make(map[string]bool, len(m.Tiles))
		for _, t := range m.Tiles {
			present[MosaicTileKey(t)] = true
		}
		fresh, dup, err := normalizeTiles(in, len(m.Tiles), present)
		if err != nil {
			return err
		}
		added, skipped = len(fresh), dup
		if len(fresh) == 0 {
			return data.ErrMosaicStop
		}
		m.Tiles = append(append(data.MosaicTiles{}, m.Tiles...), fresh...)
		return nil
	})
	if err != nil {
		return nil, s.mutateError(err)
	}
	if added > 0 {
		s.publish(userID, updated.UUID, updated.Version, MosaicChangeUpdated)
	} else {
		// Nothing new: still the most recently used one
		s.touch(userID, updated.UUID)
	}
	view, err := s.view(userID, updated)
	if err != nil {
		return nil, err
	}
	return &MosaicAddResult{Mosaic: view, Added: added, Skipped: skipped}, nil
}

// RemoveTiles takes tiles out of a mosaic by key (MosaicTileKey); unknown keys are ignored.
func (s *MosaicService) RemoveTiles(userID uint, rawID string, keys []string) (*MosaicView, error) {
	if len(keys) == 0 {
		return nil, apperrors.ErrMosaicEmptyRequest
	}
	id, err := parseMosaicUUID(rawID)
	if err != nil {
		return nil, err
	}
	drop := make(map[string]bool, len(keys))
	for _, k := range keys {
		drop[strings.TrimSpace(k)] = true
	}
	before := int64(0)
	updated, err := s.repo.Mutate(userID, id, func(m *data.UserMosaic) error {
		before = m.Version
		kept := data.MosaicTiles{}
		focus := -1
		for i, t := range m.Tiles {
			if drop[MosaicTileKey(t)] {
				continue
			}
			if i == m.FocusIndex {
				focus = len(kept)
			}
			kept = append(kept, t)
		}
		if len(kept) == len(m.Tiles) {
			return data.ErrMosaicStop
		}
		m.Tiles = kept
		m.FocusIndex = focus
		return nil
	})
	if err != nil {
		return nil, s.mutateError(err)
	}
	if updated.Version != before {
		s.publish(userID, updated.UUID, updated.Version, MosaicChangeUpdated)
	}
	return s.view(userID, updated)
}

// Duplicate copies a mosaic of the user ("" name: "<name> (copy)").
func (s *MosaicService) Duplicate(userID uint, rawID, name string) (*MosaicView, error) {
	src, err := s.get(userID, rawID)
	if err != nil {
		return nil, err
	}
	n, err := normalizeName(name)
	if err != nil {
		return nil, err
	}
	if n == "" {
		n = copyName(src.Name)
	}
	m := &data.UserMosaic{
		UserID:       userID,
		Name:         n,
		Tiles:        append(data.MosaicTiles{}, src.Tiles...),
		MasterVolume: src.MasterVolume,
		FocusIndex:   src.FocusIndex,
		Layout:       src.Layout,
	}
	return s.create(m)
}

// copyName is "<name> (copy)", the name cut so that it fits.
func copyName(name string) string {
	const suffix = " (copy)"
	runes := []rune(name)
	if room := mosaicNameMax - utf8.RuneCountInString(suffix); len(runes) > room {
		runes = runes[:room]
	}
	return strings.TrimSpace(string(runes)) + suffix
}

// Delete removes a mosaic of the user.
func (s *MosaicService) Delete(userID uint, rawID string) error {
	id, err := parseMosaicUUID(rawID)
	if err != nil {
		return err
	}
	deleted, err := s.repo.Delete(userID, id)
	if err != nil {
		return apperrors.NewInternalError("failed to delete the mosaic", err)
	}
	if !deleted {
		return apperrors.ErrMosaicNotFound
	}
	s.publish(userID, id, 0, MosaicChangeDeleted)
	return nil
}

// Opened records that the user opened a mosaic (most recently used first in the menus).
func (s *MosaicService) Opened(userID uint, rawID string) error {
	id, err := parseMosaicUUID(rawID)
	if err != nil {
		return err
	}
	if err := s.repo.Touch(userID, id, time.Now()); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return apperrors.ErrMosaicNotFound
		}
		return apperrors.NewInternalError("failed to update the mosaic", err)
	}
	return nil
}

func (s *MosaicService) touch(userID uint, id uuid.UUID) {
	if err := s.repo.Touch(userID, id, time.Now()); err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		s.logger.Warn("Failed to update the last use of a mosaic", zap.Uint("user_id", userID), zap.Error(err))
	}
}

func (s *MosaicService) publish(userID uint, id uuid.UUID, version int64, what string) {
	if s.eventBus == nil {
		return
	}
	s.eventBus.PublishToUser(userID, SceneEvent{
		Type: MosaicChangedEvent,
		Data: map[string]any{"uuid": id.String(), "version": version, "what": what},
	})
}
