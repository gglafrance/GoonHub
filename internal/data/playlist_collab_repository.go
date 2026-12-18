package data

import (
	"errors"
	"time"

	"gorm.io/gorm"
)

// Collaborators of the playlists and the items version (docs/COLLABORATIVE_PLAYLISTS.md,
// migration 134).

// errNothingChanged rolls back an item change that changed nothing (the version stays).
var errNothingChanged = errors.New("nothing changed")

// addedByPtr is the added_by value of a new item (0: unknown, NULL).
func addedByPtr(userID uint) *uint {
	if userID == 0 {
		return nil
	}
	id := userID
	return &id
}

// bumpItemsVersion increments the items version of a playlist inside an item change; it also
// locks the playlist row until the transaction ends, so concurrent changes run one after the
// other. With an expected version, a playlist whose items changed since fails with
// ErrPlaylistVersionConflict (and nothing is changed).
func bumpItemsVersion(tx *gorm.DB, playlistID uint, expected *int64) error {
	q := "UPDATE playlists SET items_version = items_version + 1 WHERE id = ?"
	args := []any{playlistID}
	if expected != nil {
		q += " AND items_version = ?"
		args = append(args, *expected)
	}
	result := tx.Exec(q, args...)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 && expected != nil {
		return ErrPlaylistVersionConflict
	}
	return nil
}

// playlistUserColumns are the PlaylistUser columns of users aliased u (profile joined as up).
const playlistUserColumns = `u.id, u.username, COALESCE(up.display_name, '') AS display_name, COALESCE(up.avatar_version, 0) AS avatar_version`

func (r *PlaylistRepositoryImpl) GetCollaborator(playlistID, userID uint) (*PlaylistCollaborator, error) {
	var rows []PlaylistCollaborator
	if err := r.DB.Where("playlist_id = ? AND user_id = ?", playlistID, userID).Limit(1).Find(&rows).Error; err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, nil
	}
	return &rows[0], nil
}

func (r *PlaylistRepositoryImpl) ListCollaborators(playlistIDs []uint) (map[uint][]PlaylistCollaboratorRow, error) {
	out := make(map[uint][]PlaylistCollaboratorRow, len(playlistIDs))
	if len(playlistIDs) == 0 {
		return out, nil
	}
	var rows []PlaylistCollaboratorRow
	err := r.DB.Raw(`
		SELECT pc.playlist_id, pc.user_id, u.username, COALESCE(up.display_name, '') AS display_name,
			COALESCE(up.avatar_version, 0) AS avatar_version, pc.role, pc.status, pc.invited_by,
			pc.created_at, pc.accepted_at
		FROM playlist_collaborators pc
		JOIN users u ON u.id = pc.user_id
		LEFT JOIN user_profiles up ON up.user_id = u.id
		WHERE pc.playlist_id IN ?
		ORDER BY pc.playlist_id, pc.status = 'pending', pc.role = 'editor', COALESCE(pc.accepted_at, pc.created_at), u.id`,
		playlistIDs).Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		out[row.PlaylistID] = append(out[row.PlaylistID], row)
	}
	return out, nil
}

func (r *PlaylistRepositoryImpl) CountCollaborators(playlistID uint) (int64, error) {
	var count int64
	err := r.DB.Model(&PlaylistCollaborator{}).Where("playlist_id = ?", playlistID).Count(&count).Error
	return count, err
}

func (r *PlaylistRepositoryImpl) CreateCollaborator(c *PlaylistCollaborator) error {
	if c.CreatedAt.IsZero() {
		c.CreatedAt = time.Now()
	}
	if err := r.DB.Create(c).Error; err != nil {
		if isUniqueViolation(err) {
			return ErrPlaylistCollaboratorExists
		}
		return err
	}
	return nil
}

func (r *PlaylistRepositoryImpl) AcceptCollaborator(playlistID, userID uint) (bool, error) {
	result := r.DB.Model(&PlaylistCollaborator{}).
		Where("playlist_id = ? AND user_id = ? AND status = ?", playlistID, userID, PlaylistCollaboratorPending).
		Updates(map[string]any{"status": PlaylistCollaboratorAccepted, "accepted_at": time.Now()})
	return result.RowsAffected > 0, result.Error
}

func (r *PlaylistRepositoryImpl) SetCollaboratorRole(playlistID, userID uint, role string) (bool, error) {
	result := r.DB.Model(&PlaylistCollaborator{}).
		Where("playlist_id = ? AND user_id = ?", playlistID, userID).
		Update("role", role)
	return result.RowsAffected > 0, result.Error
}

func (r *PlaylistRepositoryImpl) DeleteCollaborator(playlistID, userID uint) (bool, error) {
	result := r.DB.Where("playlist_id = ? AND user_id = ?", playlistID, userID).Delete(&PlaylistCollaborator{})
	return result.RowsAffected > 0, result.Error
}

func (r *PlaylistRepositoryImpl) ListInvitations(userID uint) ([]PlaylistInvitationRow, error) {
	var rows []PlaylistInvitationRow
	err := r.DB.Raw(`
		SELECT pc.playlist_id, p.uuid::text AS playlist_uuid, p.name AS playlist_name, p.kind AS playlist_kind,
			p.user_id AS owner_id, COALESCE(o.username, '') AS owner_username, pc.invited_by,
			COALESCE(i.username, '') AS inviter_username, COALESCE(ip.display_name, '') AS inviter_display_name,
			COALESCE(ip.avatar_version, 0) AS inviter_avatar_version, pc.role, pc.created_at
		FROM playlist_collaborators pc
		JOIN playlists p ON p.id = pc.playlist_id
		LEFT JOIN users o ON o.id = p.user_id
		LEFT JOIN users i ON i.id = pc.invited_by
		LEFT JOIN user_profiles ip ON ip.user_id = i.id
		WHERE pc.user_id = ? AND pc.status = 'pending'
		ORDER BY pc.created_at DESC, pc.playlist_id DESC`, userID).Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	return rows, nil
}

func (r *PlaylistRepositoryImpl) CountInvitations(userID uint) (int64, error) {
	var count int64
	err := r.DB.Model(&PlaylistCollaborator{}).
		Where("user_id = ? AND status = ?", userID, PlaylistCollaboratorPending).Count(&count).Error
	return count, err
}

func (r *PlaylistRepositoryImpl) MemberIDs(playlistID uint) ([]uint, error) {
	var ids []uint
	err := r.DB.Raw(`
		SELECT user_id FROM playlists WHERE id = ?
		UNION
		SELECT user_id FROM playlist_collaborators WHERE playlist_id = ? AND status = 'accepted'`,
		playlistID, playlistID).Scan(&ids).Error
	if err != nil {
		return nil, err
	}
	return ids, nil
}

func (r *PlaylistRepositoryImpl) PlaylistUsers(userIDs []uint) (map[uint]PlaylistUser, error) {
	ids := uniqueUints(userIDs)
	out := make(map[uint]PlaylistUser, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	var rows []PlaylistUser
	err := r.DB.Raw(`SELECT `+playlistUserColumns+` FROM users u
		LEFT JOIN user_profiles up ON up.user_id = u.id
		WHERE u.id IN ?`, ids).Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		out[row.ID] = row
	}
	return out, nil
}
