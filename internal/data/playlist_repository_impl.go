package data

import (
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var _ PlaylistRepository = (*PlaylistRepositoryImpl)(nil)

type PlaylistRepositoryImpl struct {
	DB *gorm.DB
}

func NewPlaylistRepository(db *gorm.DB) *PlaylistRepositoryImpl {
	return &PlaylistRepositoryImpl{DB: db}
}

func (r *PlaylistRepositoryImpl) Create(playlist *Playlist) error {
	return r.DB.Create(playlist).Error
}

func (r *PlaylistRepositoryImpl) GetByUUID(uuid string) (*Playlist, error) {
	var playlist Playlist
	if err := r.DB.Preload("User").Where("uuid = ?", uuid).First(&playlist).Error; err != nil {
		return nil, err
	}
	return &playlist, nil
}

func (r *PlaylistRepositoryImpl) GetByID(id uint) (*Playlist, error) {
	var playlist Playlist
	if err := r.DB.Preload("User").First(&playlist, id).Error; err != nil {
		return nil, err
	}
	return &playlist, nil
}

func (r *PlaylistRepositoryImpl) Update(playlist *Playlist) error {
	return r.DB.Save(playlist).Error
}

func (r *PlaylistRepositoryImpl) Delete(id uint) error {
	result := r.DB.Delete(&Playlist{}, id)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}

func (r *PlaylistRepositoryImpl) List(params PlaylistListParams) ([]Playlist, int64, error) {
	query := r.DB.Model(&Playlist{}).Preload("User")
	viewer := params.UserID

	// Scope: every scope but "me" only holds playlists the viewer can see
	visible, visibleArgs := PlaylistVisibleSQL("playlists", viewer, params.CanViewOthers)
	switch params.Owner {
	case PlaylistScopeMine:
		query = query.Where("playlists.user_id = ?", viewer)
	case PlaylistScopeLiked:
		query = query.Where(visible, visibleArgs...).
			Where("playlists.id IN (SELECT playlist_id FROM playlist_likes WHERE user_id = ?)", viewer)
	case PlaylistScopeShared:
		if !params.CanViewOthers {
			query = query.Where("FALSE")
			break
		}
		others, args := PlaylistOthersVisibleSQL("playlists", viewer)
		query = query.Where("playlists.user_id <> ?", viewer).Where(others, args...).
			Where("(playlists.visibility <> 'public' OR "+playlistRelatedOwnerSQL("playlists")+")", viewer, viewer, viewer)
	case PlaylistScopePublic:
		query = query.Where("playlists.visibility = 'public'").Where(visible, visibleArgs...)
	case PlaylistScopeUser:
		query = query.Where("playlists.user_id = ?", params.OwnerID).Where(visible, visibleArgs...)
	case PlaylistScopeCollab:
		// Other users' playlists the viewer collaborates on (docs/COLLABORATIVE_PLAYLISTS.md)
		collab, collabArgs := PlaylistCollaboratorSQL("playlists", viewer)
		query = query.Where("playlists.user_id <> ?", viewer).Where(collab, collabArgs...)
	case PlaylistScopeEditable:
		// The playlists whose items the viewer may change: their own (playlists:edit) and those
		// they collaborate on (playlists:collaborate), never the smart ones
		collab, collabArgs := PlaylistCollaboratorSQL("playlists", viewer)
		switch {
		case params.CanEditOwn && params.CanCollaborate:
			query = query.Where("(playlists.user_id = ? OR "+collab+")", append([]any{viewer}, collabArgs...)...)
		case params.CanEditOwn:
			query = query.Where("playlists.user_id = ?", viewer)
		case params.CanCollaborate:
			query = query.Where("playlists.user_id <> ?", viewer).Where(collab, collabArgs...)
		default:
			query = query.Where("FALSE")
		}
		query = query.Where("playlists.kind <> ?", PlaylistKindSmart)
	default:
		query = query.Where(visible, visibleArgs...)
	}

	// Visibility filter
	if params.Visibility != "" {
		query = query.Where("playlists.visibility = ?", params.Visibility)
	}

	// Kind filter
	if params.Kind != "" {
		query = query.Where("kind = ?", params.Kind)
	}

	// Tag filter via subquery
	if len(params.TagIDs) > 0 {
		query = query.Where("id IN (?)",
			r.DB.Table("playlist_tags").
				Select("playlist_id").
				Where("tag_id IN ?", params.TagIDs).
				Group("playlist_id").
				Having("COUNT(DISTINCT tag_id) = ?", len(params.TagIDs)),
		)
	}

	// Name search
	if params.Search != "" {
		query = query.Where("name ILIKE ?", "%"+params.Search+"%")
	}

	// Count total before pagination
	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	// Sorting
	switch params.Sort {
	case "created_at_asc":
		query = query.Order("created_at ASC")
	case "name_asc":
		query = query.Order("name ASC")
	case "name_desc":
		query = query.Order("name DESC")
	case "updated_at_desc":
		query = query.Order("updated_at DESC")
	case "like_count_desc":
		query = query.Order("(SELECT COUNT(*) FROM playlist_likes pl WHERE pl.playlist_id = playlists.id) DESC, playlists.created_at DESC")
	case "scene_count_desc":
		// Items of either kind: scenes or markers
		query = query.Select("playlists.*, (SELECT COUNT(*) FROM playlist_scenes WHERE playlist_scenes.playlist_id = playlists.id) + (SELECT COUNT(*) FROM playlist_markers WHERE playlist_markers.playlist_id = playlists.id) as scene_count_sort").
			Order("scene_count_sort DESC")
	default:
		query = query.Order("created_at DESC")
	}

	// Pagination
	if params.Limit <= 0 {
		params.Limit = 20
	}
	if params.Page <= 0 {
		params.Page = 1
	}
	offset := (params.Page - 1) * params.Limit
	query = query.Offset(offset).Limit(params.Limit)

	var playlists []Playlist
	if err := query.Find(&playlists).Error; err != nil {
		return nil, 0, err
	}

	return playlists, total, nil
}

func (r *PlaylistRepositoryImpl) AddScenes(playlistID uint, sceneIDs []uint, addedBy uint) error {
	if len(sceneIDs) == 0 {
		return nil
	}

	return r.DB.Transaction(func(tx *gorm.DB) error {
		// Locks the playlist row (concurrent adds get distinct positions) and bumps the version
		if err := bumpItemsVersion(tx, playlistID, nil); err != nil {
			return err
		}
		// Get current max position
		var maxPos int
		err := tx.Model(&PlaylistScene{}).
			Where("playlist_id = ?", playlistID).
			Select("COALESCE(MAX(position), -1)").
			Scan(&maxPos).Error
		if err != nil {
			return err
		}

		by := addedByPtr(addedBy)
		scenes := make([]PlaylistScene, len(sceneIDs))
		for i, sceneID := range sceneIDs {
			scenes[i] = PlaylistScene{
				PlaylistID: playlistID,
				SceneID:    sceneID,
				Position:   maxPos + 1 + i,
				AddedAt:    time.Now(),
				AddedBy:    by,
			}
		}

		result := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&scenes)
		if result.Error != nil {
			return result.Error
		}

		// If fewer rows were created than requested, some were duplicates
		if result.RowsAffected < int64(len(sceneIDs)) && len(sceneIDs) == 1 {
			return duplicateSentinel
		}

		return nil
	})
}

// duplicateSentinel is an internal error used to signal duplicate scene addition
var duplicateSentinel = &duplicateError{}

type duplicateError struct{}

func (e *duplicateError) Error() string { return "duplicate" }

// ErrDuplicateSceneSentinel returns the duplicate scene sentinel error for testing.
func ErrDuplicateSceneSentinel() error { return duplicateSentinel }

// IsDuplicateScene checks if an error is a duplicate scene error from AddScenes
func IsDuplicateScene(err error) bool {
	_, ok := err.(*duplicateError)
	return ok
}

func (r *PlaylistRepositoryImpl) RemoveScene(playlistID uint, sceneID uint) error {
	return r.RemoveScenes(playlistID, []uint{sceneID}, nil)
}

func (r *PlaylistRepositoryImpl) RemoveScenes(playlistID uint, sceneIDs []uint, expectedVersion *int64) error {
	if len(sceneIDs) == 0 {
		return nil
	}
	return r.DB.Transaction(func(tx *gorm.DB) error {
		if err := bumpItemsVersion(tx, playlistID, expectedVersion); err != nil {
			return err
		}
		result := tx.Where("playlist_id = ? AND scene_id IN ?", playlistID, sceneIDs).Delete(&PlaylistScene{})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			// Rolled back: the version stays
			return gorm.ErrRecordNotFound
		}
		return nil
	})
}

func (r *PlaylistRepositoryImpl) ReorderScenes(playlistID uint, sceneIDs []uint, expectedVersion *int64) error {
	return r.DB.Transaction(func(tx *gorm.DB) error {
		if err := bumpItemsVersion(tx, playlistID, expectedVersion); err != nil {
			return err
		}
		for i, sceneID := range sceneIDs {
			result := tx.Model(&PlaylistScene{}).
				Where("playlist_id = ? AND scene_id = ?", playlistID, sceneID).
				Update("position", i)
			if result.Error != nil {
				return result.Error
			}
		}
		return nil
	})
}

func (r *PlaylistRepositoryImpl) GetPlaylistScenes(playlistID uint) ([]PlaylistScene, error) {
	var scenes []PlaylistScene
	err := r.DB.
		Preload("Scene").
		Where("playlist_id = ?", playlistID).
		Order("position ASC").
		Find(&scenes).Error
	if err != nil {
		return nil, err
	}
	return scenes, nil
}

func (r *PlaylistRepositoryImpl) GetMaxPosition(playlistID uint) (int, error) {
	var maxPos int
	err := r.DB.Model(&PlaylistScene{}).
		Where("playlist_id = ?", playlistID).
		Select("COALESCE(MAX(position), -1)").
		Scan(&maxPos).Error
	return maxPos, err
}

func (r *PlaylistRepositoryImpl) GetPlaylistTags(playlistID uint) ([]Tag, error) {
	var tags []Tag
	err := r.DB.
		Joins("JOIN playlist_tags ON playlist_tags.tag_id = tags.id").
		Where("playlist_tags.playlist_id = ?", playlistID).
		Order("tags.name ASC").
		Find(&tags).Error
	if err != nil {
		return nil, err
	}
	return tags, nil
}

func (r *PlaylistRepositoryImpl) SetPlaylistTags(playlistID uint, tagIDs []uint) error {
	return r.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("playlist_id = ?", playlistID).Delete(&PlaylistTag{}).Error; err != nil {
			return err
		}

		if len(tagIDs) == 0 {
			return nil
		}

		playlistTags := make([]PlaylistTag, len(tagIDs))
		for i, tagID := range tagIDs {
			playlistTags[i] = PlaylistTag{
				PlaylistID: playlistID,
				TagID:      tagID,
			}
		}

		return tx.Create(&playlistTags).Error
	})
}

func (r *PlaylistRepositoryImpl) ToggleLike(userID uint, playlistID uint) (bool, error) {
	var existing PlaylistLike
	err := r.DB.Where("user_id = ? AND playlist_id = ?", userID, playlistID).First(&existing).Error

	if err == nil {
		// Exists, remove
		if err := r.DB.Where("user_id = ? AND playlist_id = ?", userID, playlistID).Delete(&PlaylistLike{}).Error; err != nil {
			return false, err
		}
		return false, nil
	}

	if err != gorm.ErrRecordNotFound {
		return false, err
	}

	// Doesn't exist, create
	like := PlaylistLike{
		UserID:     userID,
		PlaylistID: playlistID,
		CreatedAt:  time.Now(),
	}
	if err := r.DB.Create(&like).Error; err != nil {
		if strings.Contains(err.Error(), "duplicate") || strings.Contains(err.Error(), "UNIQUE") {
			// Race condition, already liked
			return true, nil
		}
		return false, err
	}

	return true, nil
}

func (r *PlaylistRepositoryImpl) GetLikeStatus(userID uint, playlistID uint) (bool, error) {
	var count int64
	err := r.DB.Model(&PlaylistLike{}).
		Where("user_id = ? AND playlist_id = ?", userID, playlistID).
		Count(&count).Error
	return count > 0, err
}

func (r *PlaylistRepositoryImpl) GetLikeCount(playlistID uint) (int64, error) {
	var count int64
	err := r.DB.Model(&PlaylistLike{}).
		Where("playlist_id = ?", playlistID).
		Count(&count).Error
	return count, err
}

func (r *PlaylistRepositoryImpl) GetProgress(userID uint, playlistID uint) (*PlaylistProgress, error) {
	var progress PlaylistProgress
	err := r.DB.Where("user_id = ? AND playlist_id = ?", userID, playlistID).First(&progress).Error
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, nil
		}
		return nil, err
	}
	return &progress, nil
}

func (r *PlaylistRepositoryImpl) UpsertProgress(userID uint, playlistID uint, sceneID uint, markerID *uint, positionS float64) error {
	progress := PlaylistProgress{
		UserID:        userID,
		PlaylistID:    playlistID,
		LastSceneID:   &sceneID,
		LastMarkerID:  markerID,
		LastPositionS: positionS,
		UpdatedAt:     time.Now(),
	}
	return r.DB.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "user_id"}, {Name: "playlist_id"}},
		DoUpdates: clause.AssignmentColumns([]string{"last_scene_id", "last_marker_id", "last_position_s", "updated_at"}),
	}).Create(&progress).Error
}

func (r *PlaylistRepositoryImpl) GetSceneStatsMultiple(playlistIDs []uint) (map[uint]PlaylistSceneStats, error) {
	stats := make(map[uint]PlaylistSceneStats, len(playlistIDs))
	if len(playlistIDs) == 0 {
		return stats, nil
	}
	var rows []struct {
		PlaylistID    uint
		SceneCount    int64
		TotalDuration int64
	}
	err := r.DB.Raw(`
		SELECT ps.playlist_id, COUNT(*) AS scene_count,
			COALESCE(SUM(s.duration) FILTER (WHERE s.deleted_at IS NULL), 0) AS total_duration
		FROM playlist_scenes ps
		LEFT JOIN scenes s ON s.id = ps.scene_id
		WHERE ps.playlist_id IN ?
		GROUP BY ps.playlist_id`, playlistIDs).Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		stats[row.PlaylistID] = PlaylistSceneStats{SceneCount: row.SceneCount, TotalDuration: row.TotalDuration}
	}
	return stats, nil
}

func (r *PlaylistRepositoryImpl) GetThumbnailScenesMultiple(playlistIDs []uint, limit int) (map[uint][]PlaylistThumbnailRef, error) {
	refs := make(map[uint][]PlaylistThumbnailRef, len(playlistIDs))
	if len(playlistIDs) == 0 || limit <= 0 {
		return refs, nil
	}
	var rows []struct {
		PlaylistID    uint
		ID            uint
		ThumbnailPath string
	}
	// A LIMIT per playlist (LATERAL) walks only the first rows of each by position
	err := r.DB.Raw(`
		SELECT p.id AS playlist_id, t.id, t.thumbnail_path
		FROM playlists p
		CROSS JOIN LATERAL (
			SELECT s.id, s.thumbnail_path, ps.position
			FROM playlist_scenes ps
			JOIN scenes s ON s.id = ps.scene_id
			WHERE ps.playlist_id = p.id AND s.deleted_at IS NULL
				AND s.thumbnail_path IS NOT NULL AND s.thumbnail_path != ''
			ORDER BY ps.position ASC
			LIMIT ?
		) t
		WHERE p.id IN ?
		ORDER BY p.id, t.position`, limit, playlistIDs).Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		refs[row.PlaylistID] = append(refs[row.PlaylistID], PlaylistThumbnailRef{ID: row.ID, ThumbnailPath: row.ThumbnailPath})
	}
	return refs, nil
}

func (r *PlaylistRepositoryImpl) GetPlaylistTagsMultiple(playlistIDs []uint) (map[uint][]Tag, error) {
	tags := make(map[uint][]Tag, len(playlistIDs))
	if len(playlistIDs) == 0 {
		return tags, nil
	}
	var rows []struct {
		PlaylistID uint
		Tag
	}
	err := r.DB.Raw(`
		SELECT playlist_tags.playlist_id, tags.id, tags.created_at, tags.name, tags.color
		FROM tags
		JOIN playlist_tags ON playlist_tags.tag_id = tags.id
		WHERE playlist_tags.playlist_id IN ?
		ORDER BY tags.name ASC`, playlistIDs).Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		tags[row.PlaylistID] = append(tags[row.PlaylistID], row.Tag)
	}
	return tags, nil
}

func (r *PlaylistRepositoryImpl) GetLikeInfoMultiple(userID uint, playlistIDs []uint) (map[uint]PlaylistLikeInfo, error) {
	likes := make(map[uint]PlaylistLikeInfo, len(playlistIDs))
	if len(playlistIDs) == 0 {
		return likes, nil
	}
	var rows []struct {
		PlaylistID uint
		LikeCount  int64
		IsLiked    bool
	}
	err := r.DB.Raw(`
		SELECT playlist_id, COUNT(*) AS like_count, BOOL_OR(user_id = ?) AS is_liked
		FROM playlist_likes
		WHERE playlist_id IN ?
		GROUP BY playlist_id`, userID, playlistIDs).Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		likes[row.PlaylistID] = PlaylistLikeInfo{LikeCount: row.LikeCount, IsLiked: row.IsLiked}
	}
	return likes, nil
}

func (r *PlaylistRepositoryImpl) VisibleTo(viewerID uint, playlistIDs []uint) (map[uint]bool, error) {
	out := make(map[uint]bool, len(playlistIDs))
	if len(playlistIDs) == 0 {
		return out, nil
	}
	cond, args := PlaylistOthersVisibleSQL("p", viewerID)
	var ids []uint
	err := r.DB.Raw("SELECT p.id FROM playlists p WHERE p.id IN ? AND "+cond,
		append([]any{playlistIDs}, args...)...).Scan(&ids).Error
	if err != nil {
		return nil, err
	}
	for _, id := range ids {
		out[id] = true
	}
	return out, nil
}

func (r *PlaylistRepositoryImpl) ListUserShares(playlistID uint) ([]PlaylistShareUser, error) {
	var users []PlaylistShareUser
	err := r.DB.Raw(`
		SELECT u.id, u.username
		FROM playlist_user_shares pus
		JOIN users u ON u.id = pus.user_id
		WHERE pus.playlist_id = ?
		ORDER BY LOWER(u.username), u.id`, playlistID).Scan(&users).Error
	if err != nil {
		return nil, err
	}
	return users, nil
}

func (r *PlaylistRepositoryImpl) SetUserShares(playlistID uint, userIDs []uint) error {
	return r.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("playlist_id = ?", playlistID).Delete(&PlaylistUserShare{}).Error; err != nil {
			return err
		}
		if len(userIDs) == 0 {
			return nil
		}
		rows := make([]PlaylistUserShare, len(userIDs))
		now := time.Now()
		for i, id := range userIDs {
			rows[i] = PlaylistUserShare{PlaylistID: playlistID, UserID: id, CreatedAt: now}
		}
		return tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&rows).Error
	})
}

func (r *PlaylistRepositoryImpl) Duplicate(sourceID uint, dst *Playlist, markerIDs []uint) error {
	return r.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(dst).Error; err != nil {
			return err
		}
		if err := tx.Exec(`INSERT INTO playlist_tags (playlist_id, tag_id)
			SELECT ?, tag_id FROM playlist_tags WHERE playlist_id = ?`, dst.ID, sourceID).Error; err != nil {
			return err
		}
		if dst.Kind == PlaylistKindMarkers {
			if len(markerIDs) == 0 {
				return nil
			}
			now := time.Now()
			rows := make([]PlaylistMarker, len(markerIDs))
			for i, id := range markerIDs {
				rows[i] = PlaylistMarker{PlaylistID: dst.ID, MarkerID: id, Position: i, AddedAt: now}
			}
			return tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&rows).Error
		}
		if dst.Kind != PlaylistKindScenes {
			return nil
		}
		// The scenes that are neither trashed nor deleted, in order, renumbered from 0
		return tx.Exec(`INSERT INTO playlist_scenes (playlist_id, scene_id, position, added_at)
			SELECT ?, ps.scene_id, (ROW_NUMBER() OVER (ORDER BY ps.position, ps.id)) - 1, NOW()
			FROM playlist_scenes ps
			JOIN scenes s ON s.id = ps.scene_id
			WHERE ps.playlist_id = ? AND s.deleted_at IS NULL AND s.trashed_at IS NULL`, dst.ID, sourceID).Error
	})
}
