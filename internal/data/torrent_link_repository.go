package data

import (
	"errors"
	"fmt"
	"time"

	"github.com/lib/pq"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// linkQueryBatch bounds the values of one IN / ANY query.
const linkQueryBatch = 5000

// TorrentLinkRepository holds the queries of the link feature of the qBittorrent integration
// (docs/TORRENTS.md, "Linking, adoption and import"). It is the only writer of the link
// columns of torrent_files (scene_id, link_method, link_level, linked_path, linked_at,
// link_checked_at).
type TorrentLinkRepository interface {
	GetSettings() (*TorrentLinkSettings, error)
	SaveSettings(s *TorrentLinkSettings) error

	// ListLinkFiles returns the files of a torrent with their link columns and scene.
	ListLinkFiles(torrentDBID uint) ([]TorrentLinkFile, error)
	// FindLibraryByPaths returns the library files (scene main files and copies of scenes
	// that are not deleted; trashed ones included and flagged) at the given paths.
	FindLibraryByPaths(paths []string) (map[string]LibraryFile, error)
	// FindLibraryBySizes returns the library files of the given sizes (trashed excluded).
	FindLibraryBySizes(sizes []int64) ([]LibraryFile, error)
	// FindLibraryByOshash returns the library files with the given oshash and size
	// (trashed excluded).
	FindLibraryByOshash(hash string, size int64) ([]LibraryFile, error)
	// SceneTitles returns the titles of scenes (deleted ones omitted).
	SceneTitles(ids []uint) (map[uint]string, error)
	// SceneExists reports whether a scene exists and is not deleted.
	SceneExists(id uint) (bool, error)

	// SetLinks writes links (and clears link_checked_at).
	SetLinks(links []TorrentFileLink) error
	// SetLinkLevel updates the verification level (and method) of a linked file.
	SetLinkLevel(fileID uint, method string, level *string) error
	// ClearLinks unlinks files of a torrent by index; returns the number unlinked.
	ClearLinks(torrentDBID uint, indexes []int) (int64, error)
	// MarkChecked records a deep automatic match that found nothing.
	MarkChecked(fileIDs []uint, at time.Time) error

	// FilesOfScene returns the torrent files linked to a scene.
	FilesOfScene(sceneID uint) ([]TorrentFileRefRow, error)
	// FilesByLinkedPaths returns the torrent files whose link points at one of the paths.
	FilesByLinkedPaths(paths []string) ([]TorrentFileRefRow, error)
	// TorrentFilesBySizes returns files of known torrents with the given sizes (except the
	// torrent excludeTorrentID).
	TorrentFilesBySizes(sizes []int64, excludeTorrentID string) ([]TorrentSizeMatch, error)
	// BackfillTargets lists the torrents still in qBittorrent that have unlinked files.
	BackfillTargets() ([]TorrentBackfillTarget, error)

	// Deletion sync queue
	EnqueueDeselects(entries []TorrentDeselectEntry) error
	DueDeselects(now time.Time, limit int) ([]TorrentDeselectEntry, error)
	DeleteDeselects(ids []uint) error
	RescheduleDeselect(id uint, attempts int, next time.Time, lastError string) error
	CountDeselects() (int64, error)
}

type TorrentLinkRepositoryImpl struct {
	DB *gorm.DB
}

func NewTorrentLinkRepository(db *gorm.DB) *TorrentLinkRepositoryImpl {
	return &TorrentLinkRepositoryImpl{DB: db}
}

func (r *TorrentLinkRepositoryImpl) GetSettings() (*TorrentLinkSettings, error) {
	var s TorrentLinkSettings
	if err := r.DB.First(&s, 1).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return &TorrentLinkSettings{ID: 1, AutoLink: true, AutoImport: true, ImportExtensions: DefaultTorrentImportExtensions,
				DeletionSync: TorrentDeletionSyncDeselect, Inheritance: TorrentInheritanceRules{CommentAsSourceURL: true, TorrentName: TorrentNameTitle, TrackerRules: []TorrentTrackerRule{}}}, nil
		}
		return nil, fmt.Errorf("failed to read torrent link settings: %w", err)
	}
	return &s, nil
}

func (r *TorrentLinkRepositoryImpl) SaveSettings(s *TorrentLinkSettings) error {
	s.ID = 1
	s.UpdatedAt = time.Now()
	if s.ImportExtensions == nil {
		s.ImportExtensions = pq.StringArray{}
	}
	if err := r.DB.Save(s).Error; err != nil {
		return fmt.Errorf("failed to save torrent link settings: %w", err)
	}
	return nil
}

func (r *TorrentLinkRepositoryImpl) ListLinkFiles(torrentDBID uint) ([]TorrentLinkFile, error) {
	var out []TorrentLinkFile
	err := r.DB.Raw(`SELECT f.id, f.torrent_id, f.file_index, f.path, f.size, f."offset", f.first_piece, f.last_piece,
			f.pieces_root, f.priority, f.progress, f.scene_id, f.link_method, f.link_level, f.linked_path, f.linked_at,
			f.link_checked_at, s.title AS scene_title, (s.trashed_at IS NOT NULL) AS scene_trashed,
			(s.id IS NOT NULL AND f.linked_path IS NOT NULL AND f.linked_path <> s.stored_path) AS is_copy
		FROM torrent_files f
		LEFT JOIN scenes s ON s.id = f.scene_id AND s.deleted_at IS NULL
		WHERE f.torrent_id = ?
		ORDER BY f.file_index`, torrentDBID).Scan(&out).Error
	if err != nil {
		return nil, fmt.Errorf("failed to list torrent link files: %w", err)
	}
	return out, nil
}

func (r *TorrentLinkRepositoryImpl) FindLibraryByPaths(paths []string) (map[string]LibraryFile, error) {
	out := make(map[string]LibraryFile, len(paths))
	for start := 0; start < len(paths); start += linkQueryBatch {
		end := min(start+linkQueryBatch, len(paths))
		chunk := paths[start:end]
		var rows []LibraryFile
		// A pointer to the slice goes to pgx as is (binary array): through pq.StringArray the
		// paths would be quoted to text, parsed back and encoded, for each of the two uses.
		err := r.DB.Raw(`WITH wanted AS (SELECT ?::text[] AS paths)
			SELECT s.id AS scene_id, s.stored_path AS path, s.size, s.file_hash AS oshash, FALSE AS is_copy,
				(s.trashed_at IS NOT NULL) AS trashed, s.title
			FROM scenes s WHERE s.deleted_at IS NULL AND s.stored_path = ANY((SELECT paths FROM wanted)::text[])
			UNION ALL
			SELECT c.scene_id, c.stored_path, c.size, c.oshash, TRUE, (s.trashed_at IS NOT NULL), s.title
			FROM scene_copies c JOIN scenes s ON s.id = c.scene_id AND s.deleted_at IS NULL
			WHERE c.stored_path = ANY((SELECT paths FROM wanted)::text[])`, &chunk).Scan(&rows).Error
		if err != nil {
			return nil, fmt.Errorf("failed to find library files by path: %w", err)
		}
		for _, row := range rows {
			// a main file wins over a copy recorded at the same path
			if prev, ok := out[row.Path]; ok && !prev.IsCopy {
				continue
			}
			out[row.Path] = row
		}
	}
	return out, nil
}

func (r *TorrentLinkRepositoryImpl) FindLibraryBySizes(sizes []int64) ([]LibraryFile, error) {
	var out []LibraryFile
	for start := 0; start < len(sizes); start += linkQueryBatch {
		end := min(start+linkQueryBatch, len(sizes))
		var rows []LibraryFile
		err := r.DB.Raw(`SELECT s.id AS scene_id, s.stored_path AS path, s.size, s.file_hash AS oshash, FALSE AS is_copy,
				FALSE AS trashed, s.title
			FROM scenes s WHERE s.deleted_at IS NULL AND s.trashed_at IS NULL AND s.size = ANY(?::bigint[])
			UNION ALL
			SELECT c.scene_id, c.stored_path, c.size, c.oshash, TRUE, FALSE, s.title
			FROM scene_copies c JOIN scenes s ON s.id = c.scene_id AND s.deleted_at IS NULL AND s.trashed_at IS NULL
			WHERE c.size = ANY(?::bigint[])
			ORDER BY 1, 5`, pq.Int64Array(sizes[start:end]), pq.Int64Array(sizes[start:end])).Scan(&rows).Error
		if err != nil {
			return nil, fmt.Errorf("failed to find library files by size: %w", err)
		}
		out = append(out, rows...)
	}
	return out, nil
}

func (r *TorrentLinkRepositoryImpl) FindLibraryByOshash(hash string, size int64) ([]LibraryFile, error) {
	var rows []LibraryFile
	err := r.DB.Raw(`SELECT s.id AS scene_id, s.stored_path AS path, s.size, s.file_hash AS oshash, FALSE AS is_copy,
			FALSE AS trashed, s.title
		FROM scenes s WHERE s.deleted_at IS NULL AND s.trashed_at IS NULL AND s.file_hash = ? AND s.size = ?
		UNION ALL
		SELECT c.scene_id, c.stored_path, c.size, c.oshash, TRUE, FALSE, s.title
		FROM scene_copies c JOIN scenes s ON s.id = c.scene_id AND s.deleted_at IS NULL AND s.trashed_at IS NULL
		WHERE c.oshash = ? AND c.size = ?
		ORDER BY 1, 5`, hash, size, hash, size).Scan(&rows).Error
	if err != nil {
		return nil, fmt.Errorf("failed to find library files by oshash: %w", err)
	}
	return rows, nil
}

func (r *TorrentLinkRepositoryImpl) SceneTitles(ids []uint) (map[uint]string, error) {
	out := make(map[uint]string, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	var rows []struct {
		ID    uint
		Title string
	}
	if err := r.DB.Raw(`SELECT id, title FROM scenes WHERE deleted_at IS NULL AND id IN ?`, ids).Scan(&rows).Error; err != nil {
		return nil, fmt.Errorf("failed to read scene titles: %w", err)
	}
	for _, row := range rows {
		out[row.ID] = row.Title
	}
	return out, nil
}

func (r *TorrentLinkRepositoryImpl) SceneExists(id uint) (bool, error) {
	var n int64
	if err := r.DB.Raw(`SELECT COUNT(*) FROM scenes WHERE id = ? AND deleted_at IS NULL`, id).Scan(&n).Error; err != nil {
		return false, fmt.Errorf("failed to check the scene: %w", err)
	}
	return n > 0, nil
}

func (r *TorrentLinkRepositoryImpl) SetLinks(links []TorrentFileLink) error {
	if len(links) == 0 {
		return nil
	}
	return r.DB.Transaction(func(tx *gorm.DB) error {
		for start := 0; start < len(links); start += syncUpsertBatch {
			end := min(start+syncUpsertBatch, len(links))
			ids := make(pq.Int64Array, 0, end-start)
			scenes := make(pq.Int64Array, 0, end-start)
			methods := make(pq.StringArray, 0, end-start)
			levels := make([]*string, 0, end-start)
			paths := make(pq.StringArray, 0, end-start)
			for _, l := range links[start:end] {
				ids = append(ids, int64(l.FileID))
				scenes = append(scenes, int64(l.SceneID))
				methods = append(methods, l.Method)
				levels = append(levels, l.Level)
				paths = append(paths, l.LinkedPath)
			}
			// a scene deleted meanwhile is skipped (the join), not an error
			err := tx.Exec(`UPDATE torrent_files f SET scene_id = v.scene_id, link_method = v.method,
					link_level = NULLIF(v.level, ''), linked_path = NULLIF(v.path, ''), linked_at = NOW(),
					link_checked_at = NULL, updated_at = NOW()
				FROM (SELECT * FROM unnest(?::bigint[], ?::bigint[], ?::text[], ?::text[], ?::text[])
					AS t(id, scene_id, method, level, path)) v
				JOIN scenes s ON s.id = v.scene_id AND s.deleted_at IS NULL
				WHERE f.id = v.id`, ids, scenes, methods, levelArray(levels), paths).Error
			if err != nil {
				return fmt.Errorf("failed to save torrent links: %w", err)
			}
		}
		return nil
	})
}

func levelArray(levels []*string) pq.StringArray {
	out := make(pq.StringArray, len(levels))
	for i, l := range levels {
		if l != nil {
			out[i] = *l
		}
	}
	return out
}

func (r *TorrentLinkRepositoryImpl) SetLinkLevel(fileID uint, method string, level *string) error {
	err := r.DB.Exec(`UPDATE torrent_files SET link_method = ?, link_level = ?, updated_at = NOW()
		WHERE id = ? AND scene_id IS NOT NULL`, method, level, fileID).Error
	if err != nil {
		return fmt.Errorf("failed to update the link level: %w", err)
	}
	return nil
}

func (r *TorrentLinkRepositoryImpl) ClearLinks(torrentDBID uint, indexes []int) (int64, error) {
	if len(indexes) == 0 {
		return 0, nil
	}
	res := r.DB.Exec(`UPDATE torrent_files SET scene_id = NULL, link_method = NULL, link_level = NULL, linked_path = NULL,
			linked_at = NULL, link_checked_at = NOW(), updated_at = NOW()
		WHERE torrent_id = ? AND file_index IN ? AND scene_id IS NOT NULL`, torrentDBID, indexes)
	if res.Error != nil {
		return 0, fmt.Errorf("failed to unlink torrent files: %w", res.Error)
	}
	return res.RowsAffected, nil
}

func (r *TorrentLinkRepositoryImpl) MarkChecked(fileIDs []uint, at time.Time) error {
	for start := 0; start < len(fileIDs); start += linkQueryBatch {
		end := min(start+linkQueryBatch, len(fileIDs))
		if err := r.DB.Exec(`UPDATE torrent_files SET link_checked_at = ? WHERE id IN ? AND scene_id IS NULL`, at, fileIDs[start:end]).Error; err != nil {
			return fmt.Errorf("failed to mark torrent files checked: %w", err)
		}
	}
	return nil
}

const torrentFileRefSelect = `SELECT f.id AS file_id, t.id AS torrent_db_id, t.torrent_id, f.file_index, f.path, f.scene_id, f.linked_path
	FROM torrent_files f JOIN torrents t ON t.id = f.torrent_id `

func (r *TorrentLinkRepositoryImpl) FilesOfScene(sceneID uint) ([]TorrentFileRefRow, error) {
	var out []TorrentFileRefRow
	if err := r.DB.Raw(torrentFileRefSelect+`WHERE f.scene_id = ? ORDER BY t.id, f.file_index`, sceneID).Scan(&out).Error; err != nil {
		return nil, fmt.Errorf("failed to list the torrent files of a scene: %w", err)
	}
	return out, nil
}

func (r *TorrentLinkRepositoryImpl) FilesByLinkedPaths(paths []string) ([]TorrentFileRefRow, error) {
	var out []TorrentFileRefRow
	for start := 0; start < len(paths); start += linkQueryBatch {
		end := min(start+linkQueryBatch, len(paths))
		var rows []TorrentFileRefRow
		if err := r.DB.Raw(torrentFileRefSelect+`WHERE f.linked_path = ANY(?::text[]) ORDER BY t.id, f.file_index`, pq.StringArray(paths[start:end])).Scan(&rows).Error; err != nil {
			return nil, fmt.Errorf("failed to list torrent files by linked path: %w", err)
		}
		out = append(out, rows...)
	}
	return out, nil
}

func (r *TorrentLinkRepositoryImpl) TorrentFilesBySizes(sizes []int64, excludeTorrentID string) ([]TorrentSizeMatch, error) {
	var out []TorrentSizeMatch
	for start := 0; start < len(sizes); start += linkQueryBatch {
		end := min(start+linkQueryBatch, len(sizes))
		var rows []TorrentSizeMatch
		err := r.DB.Raw(`SELECT t.id AS torrent_db_id, t.torrent_id, t.name, f.file_index, f.path, f.size, f.pieces_root,
				(t.removed_from_client_at IS NOT NULL) AS removed
			FROM torrent_files f JOIN torrents t ON t.id = f.torrent_id
			WHERE f.size = ANY(?::bigint[]) AND f.size > 0 AND t.torrent_id <> ?
			ORDER BY t.id, f.file_index`, pq.Int64Array(sizes[start:end]), excludeTorrentID).Scan(&rows).Error
		if err != nil {
			return nil, fmt.Errorf("failed to find torrent files by size: %w", err)
		}
		out = append(out, rows...)
	}
	return out, nil
}

func (r *TorrentLinkRepositoryImpl) BackfillTargets() ([]TorrentBackfillTarget, error) {
	var out []TorrentBackfillTarget
	err := r.DB.Raw(`SELECT t.id, t.torrent_id, t.save_path, COUNT(*) AS unlinked
		FROM torrents t JOIN torrent_files f ON f.torrent_id = t.id AND f.scene_id IS NULL
		WHERE t.removed_from_client_at IS NULL
		GROUP BY t.id ORDER BY t.id`).Scan(&out).Error
	if err != nil {
		return nil, fmt.Errorf("failed to list torrents to link: %w", err)
	}
	return out, nil
}

func (r *TorrentLinkRepositoryImpl) EnqueueDeselects(entries []TorrentDeselectEntry) error {
	if len(entries) == 0 {
		return nil
	}
	now := time.Now()
	rows := make([]TorrentDeselectEntry, len(entries))
	for i, e := range entries {
		e.ID, e.Attempts, e.LastError, e.NextAttemptAt, e.CreatedAt = 0, 0, "", now, now
		rows[i] = e
	}
	err := r.DB.Clauses(clause.OnConflict{
		Columns: []clause.Column{{Name: "torrent_id"}, {Name: "file_index"}},
		DoUpdates: clause.Assignments(map[string]any{
			"reason":          gorm.Expr("EXCLUDED.reason"),
			"scene_id":        gorm.Expr("COALESCE(EXCLUDED.scene_id, torrent_deselect_queue.scene_id)"),
			"stop_when_empty": gorm.Expr("EXCLUDED.stop_when_empty OR torrent_deselect_queue.stop_when_empty"),
			"next_attempt_at": gorm.Expr("EXCLUDED.next_attempt_at"),
		}),
	}).CreateInBatches(&rows, syncUpsertBatch).Error
	if err != nil {
		return fmt.Errorf("failed to queue torrent file deselections: %w", err)
	}
	return nil
}

func (r *TorrentLinkRepositoryImpl) DueDeselects(now time.Time, limit int) ([]TorrentDeselectEntry, error) {
	var out []TorrentDeselectEntry
	if err := r.DB.Where("next_attempt_at <= ?", now).Order("torrent_id, file_index").Limit(limit).Find(&out).Error; err != nil {
		return nil, fmt.Errorf("failed to read the deselection queue: %w", err)
	}
	return out, nil
}

func (r *TorrentLinkRepositoryImpl) DeleteDeselects(ids []uint) error {
	if len(ids) == 0 {
		return nil
	}
	if err := r.DB.Where("id IN ?", ids).Delete(&TorrentDeselectEntry{}).Error; err != nil {
		return fmt.Errorf("failed to clear the deselection queue: %w", err)
	}
	return nil
}

func (r *TorrentLinkRepositoryImpl) RescheduleDeselect(id uint, attempts int, next time.Time, lastError string) error {
	err := r.DB.Model(&TorrentDeselectEntry{}).Where("id = ?", id).
		Updates(map[string]any{"attempts": attempts, "next_attempt_at": next, "last_error": lastError}).Error
	if err != nil {
		return fmt.Errorf("failed to reschedule a deselection: %w", err)
	}
	return nil
}

func (r *TorrentLinkRepositoryImpl) CountDeselects() (int64, error) {
	var n int64
	if err := r.DB.Model(&TorrentDeselectEntry{}).Count(&n).Error; err != nil {
		return 0, fmt.Errorf("failed to count the deselection queue: %w", err)
	}
	return n, nil
}
