package data

import (
	"strings"
	"time"

	"gorm.io/gorm"
)

// Queries of the marker homepage widgets (moments, marker_compilation, recent_markers,
// browse_tags). Markers of trashed or deleted scenes are excluded.

// WidgetMarkerQuery selects markers of a user for a homepage widget.
type WidgetMarkerQuery struct {
	Labels     []string
	RangesOnly bool
	// Order: "random" or "recent" (newest markers first)
	Order string
	Limit int
}

// WidgetMarker is a marker with its scene title, as shown by the marker widgets.
type WidgetMarker struct {
	ID                    uint   `json:"id"`
	SceneID               uint   `json:"scene_id"`
	SceneTitle            string `json:"scene_title"`
	Label                 string `json:"label"`
	Color                 string `json:"color"`
	Timestamp             int    `json:"timestamp"`
	EndTimestamp          *int   `json:"end_timestamp,omitempty"`
	ThumbnailPath         string `json:"-"`
	AnimatedThumbnailPath string `json:"-"`
	HasThumbnail          bool   `json:"has_thumbnail" gorm:"-"`
	HasAnimated           bool   `json:"has_animated" gorm:"-"`
	// UpdatedAt versions the thumbnail URLs (see MarkerThumbnailVersion)
	UpdatedAt time.Time `json:"updated_at"`
	// Tags of the marker (label tag included), shown as "+X" on the card
	Tags []MarkerTagInfo `json:"tags,omitempty" gorm:"-"`
}

// ListWidgetMarkers returns the markers a user sees (own and shared) for a widget.
func ListWidgetMarkers(db *gorm.DB, userID uint, q WidgetMarkerQuery) ([]WidgetMarker, error) {
	// The markers are picked first (live scenes checked on idx_scenes_gone), then only the
	// picked ones are joined to their scene for the title, in the same order
	columns, order, outerOrder := "m.*", "m.created_at DESC, m.id DESC", "m.created_at DESC, m.id DESC"
	if q.Order == "random" {
		columns, order, outerOrder = "m.*, RANDOM() AS rnd", "rnd", "m.rnd"
	}
	picked := db.Table("user_scene_markers AS m").Select(columns).
		Where(VisibleMarkersSQL("m")+" AND "+liveSceneRefSQL("m.scene_id"), userID)
	if len(q.Labels) > 0 {
		picked = picked.Where(markerLabelInSQL("m"), markerLabelKeys(q.Labels))
	}
	if q.RangesOnly {
		picked = picked.Where("m.end_timestamp IS NOT NULL")
	}
	picked = picked.Order(order).Limit(q.Limit)
	var markers []WidgetMarker
	if err := db.Table("(?) AS m", picked).
		Select("m.id, m.scene_id, s.title AS scene_title, m.label, m.color, m.timestamp, m.end_timestamp, " +
			"m.thumbnail_path, m.animated_thumbnail_path, m.updated_at").
		Joins("JOIN scenes s ON s.id = m.scene_id").
		Order(outerOrder).Scan(&markers).Error; err != nil {
		return nil, err
	}
	for i := range markers {
		markers[i].HasThumbnail = markers[i].ThumbnailPath != ""
		markers[i].HasAnimated = markers[i].AnimatedThumbnailPath != ""
	}
	return markers, nil
}

// WidgetTile is a tag or marker label tile with a cover.
type WidgetTile struct {
	Key           string `json:"key"`
	Label         string `json:"label"`
	Color         string `json:"color,omitempty"`
	Count         int64  `json:"count"`
	CoverMarkerID *uint  `json:"cover_marker_id,omitempty"`
	// CoverMarkerVersion is the thumbnail version of the cover marker (MarkerThumbnailVersion)
	CoverMarkerVersion *int64 `json:"cover_marker_version,omitempty"`
	CoverSceneID       *uint  `json:"cover_scene_id,omitempty"`
}

// markerOnLiveSceneSQL keeps the markers (of the table aliased as alias) whose scene is neither
// trashed nor deleted. user_scene_markers.scene_id is a NOT NULL foreign key to scenes, so this
// equals joining scenes with "trashed_at IS NULL AND deleted_at IS NULL", but only the few
// trashed or deleted scenes are read (from their partial indexes), not every scene row.
func markerOnLiveSceneSQL(alias string) string {
	return liveSceneRefSQL(alias + ".scene_id")
}

// ListMarkerLabelTiles returns the label tiles of the markers a user sees (own and shared, most
// used first), each with a random
// marker thumbnail as cover. With labels, only those labels are returned (in that order).
func ListMarkerLabelTiles(db *gorm.DB, userID uint, labels []string, limit int) ([]WidgetTile, error) {
	type row struct {
		Label         string
		Color         string
		Count         int64
		CoverMarkerID *uint
	}
	query := db.Table("user_scene_markers AS m").
		Select(`m.label, MIN(ml.color) AS color, COUNT(*) AS count,
			(SELECT m2.id FROM user_scene_markers m2
			 WHERE `+VisibleMarkersSQL("m2")+` AND m2.label = m.label AND m2.thumbnail_path <> ''
			   AND `+liveSceneRefSQL("m2.scene_id")+`
			 ORDER BY RANDOM() LIMIT 1) AS cover_marker_id`, userID).
		Joins("JOIN marker_labels ml ON ml.id = m.label_id").
		Where(VisibleMarkersSQL("m")+" AND "+liveSceneRefSQL("m.scene_id"), userID).
		Group("m.label")
	if len(labels) > 0 {
		query = query.Where(markerLabelInSQL("m"), markerLabelKeys(labels))
	}
	var rows []row
	if err := query.Order("count DESC, m.label ASC").Limit(limit).Scan(&rows).Error; err != nil {
		return nil, err
	}
	tiles := make([]WidgetTile, len(rows))
	for i, r := range rows {
		tiles[i] = WidgetTile{Key: r.Label, Label: r.Label, Color: r.Color, Count: r.Count, CoverMarkerID: r.CoverMarkerID}
	}
	if err := setCoverMarkerVersions(db, tiles); err != nil {
		return nil, err
	}
	return orderLabelTiles(tiles, labels), nil
}

// setCoverMarkerVersions fills the thumbnail version of the tiles' cover markers (picked at
// random by the tile query, so read in a second query).
func setCoverMarkerVersions(db *gorm.DB, tiles []WidgetTile) error {
	var ids []uint
	for _, t := range tiles {
		if t.CoverMarkerID != nil {
			ids = append(ids, *t.CoverMarkerID)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	var refs []MarkerThumbnailRef
	if err := db.Table("user_scene_markers").Select("id, updated_at").Where("id IN ?", ids).Scan(&refs).Error; err != nil {
		return err
	}
	versions := make(map[uint]int64, len(refs))
	for _, ref := range refs {
		versions[ref.ID] = MarkerThumbnailVersion(ref.UpdatedAt)
	}
	for i := range tiles {
		if tiles[i].CoverMarkerID == nil {
			continue
		}
		if v, ok := versions[*tiles[i].CoverMarkerID]; ok {
			tiles[i].CoverMarkerVersion = &v
		}
	}
	return nil
}

// ListSceneTagTiles returns scene tag tiles (most used first), each with a random scene
// thumbnail as cover. With names, only those tags are returned (in that order).
func ListSceneTagTiles(db *gorm.DB, names []string, limit int) ([]WidgetTile, error) {
	type row struct {
		Name         string
		Color        string
		Count        int64
		CoverSceneID *uint
	}
	query := db.Table("tags AS t").
		Select(`t.name, t.color, COUNT(*) AS count,
			(SELECT s2.id FROM scene_tags st2 JOIN scenes s2 ON s2.id = st2.scene_id
			 WHERE st2.tag_id = t.id AND s2.thumbnail_path <> ''
			   AND s2.trashed_at IS NULL AND s2.deleted_at IS NULL
			 ORDER BY RANDOM() LIMIT 1) AS cover_scene_id`).
		Joins("JOIN scene_tags st ON st.tag_id = t.id").
		Where(liveSceneRefSQL("st.scene_id")).
		Group("t.id, t.name, t.color")
	if len(names) > 0 {
		query = query.Where("t.name IN ?", names)
	}
	var rows []row
	if err := query.Order("count DESC, t.name ASC").Limit(limit).Scan(&rows).Error; err != nil {
		return nil, err
	}
	tiles := make([]WidgetTile, len(rows))
	for i, r := range rows {
		tiles[i] = WidgetTile{Key: r.Name, Label: r.Name, Color: r.Color, Count: r.Count, CoverSceneID: r.CoverSceneID}
	}
	return orderTiles(tiles, names), nil
}

// orderTiles keeps the explicit order of the configured items, when given.
// orderLabelTiles is orderTiles for marker label tiles: the configured names match the labels
// ignoring case and surrounding spaces (label names are unique that way).
func orderLabelTiles(tiles []WidgetTile, order []string) []WidgetTile {
	if len(order) == 0 {
		return tiles
	}
	byKey := make(map[string]WidgetTile, len(tiles))
	for _, t := range tiles {
		byKey[strings.ToLower(t.Key)] = t
	}
	ordered := make([]WidgetTile, 0, len(tiles))
	for _, key := range markerLabelKeys(order) {
		if t, ok := byKey[key]; ok {
			ordered = append(ordered, t)
			delete(byKey, key)
		}
	}
	return ordered
}

func orderTiles(tiles []WidgetTile, order []string) []WidgetTile {
	if len(order) == 0 {
		return tiles
	}
	byKey := make(map[string]WidgetTile, len(tiles))
	for _, t := range tiles {
		byKey[t.Key] = t
	}
	ordered := make([]WidgetTile, 0, len(tiles))
	for _, key := range order {
		if t, ok := byKey[key]; ok {
			ordered = append(ordered, t)
			delete(byKey, key)
		}
	}
	return ordered
}
