package data

// liveSceneRefSQL keeps the rows whose scene (column col, a NOT NULL foreign key to scenes.id)
// is neither trashed nor soft deleted. It gives the same rows as
// "JOIN scenes s ON s.id = col AND s.deleted_at IS NULL AND s.trashed_at IS NULL" (the foreign
// key guarantees the scene row exists) without reading the scenes heap: the anti join only
// reads the small partial index idx_scenes_gone (migration 110), so its predicate must stay
// written exactly like the index one.
func liveSceneRefSQL(col string) string {
	return "NOT EXISTS (SELECT 1 FROM scenes gone WHERE gone.id = " + col +
		" AND (gone.deleted_at IS NOT NULL OR gone.trashed_at IS NOT NULL))"
}

// incompleteScenesSQL keeps the live scenes (alias s) missing a thumbnail, sprites, a preview
// or a fingerprint. It matches the partial index idx_scenes_incomplete (migration 110), which
// holds only those few scenes: keep it written exactly like the index predicate.
const incompleteScenesSQL = `s.deleted_at IS NULL AND s.trashed_at IS NULL AND (COALESCE(s.thumbnail_path, '') = ''
	OR COALESCE(s.sprite_sheet_path, '') = '' OR COALESCE(s.preview_video_path, '') = '' OR s.fingerprint_type IS NULL)`
