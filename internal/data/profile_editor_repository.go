package data

import (
	"context"
	"fmt"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// ProfileEditorChanges are the changes of one save of the profile editor (docs/PROFILES.md,
// "Editor"), already validated by the service. Nil fields are unchanged. They are written in
// one transaction: either everything is saved or nothing is.
type ProfileEditorChanges struct {
	// DisplayName and Bio: the identity (both written when Identity is set)
	Identity *ProfileIdentity
	// Tabs: the new tabs; ResetTabs: back to the default tabs (the older layout cleared too)
	Tabs      ProfileTabs
	ResetTabs bool
	// Showcases, ids in order (a pointer to an empty slice empties the showcase)
	FavoriteSceneIDs  *[]uint
	FavoriteMarkerIDs *[]uint
	// Banner: none or a scene (uploads go through their own route)
	Banner *ProfileBannerChange
	// ClearAvatar: back to the initials avatar
	ClearAvatar bool
	// Privacy: audiences set (item -> audience) and items back to their default
	PrivacySet   map[string]string
	PrivacyReset []string
}

// ProfileIdentity is the display name and bio of a profile.
type ProfileIdentity struct {
	DisplayName string
	Bio         string
}

// ProfileBannerChange is a banner set by the editor: none, or a scene thumbnail.
type ProfileBannerChange struct {
	Type    string
	SceneID *uint
}

// Empty reports whether the changes change nothing.
func (c ProfileEditorChanges) Empty() bool {
	return c.Identity == nil && c.Tabs == nil && !c.ResetTabs && c.FavoriteSceneIDs == nil &&
		c.FavoriteMarkerIDs == nil && c.Banner == nil && !c.ClearAvatar && len(c.PrivacySet) == 0 &&
		len(c.PrivacyReset) == 0
}

// SaveEditor writes the changes of one save of the profile editor in one transaction.
func (r *ProfileRepositoryImpl) SaveEditor(ctx context.Context, userID uint, ch ProfileEditorChanges) error {
	if ch.Empty() {
		return nil
	}
	return r.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		updates := map[string]any{}
		if ch.Identity != nil {
			updates["display_name"] = ch.Identity.DisplayName
			updates["bio"] = ch.Identity.Bio
		}
		if ch.ResetTabs {
			updates["tabs"] = ProfileTabs(nil)
			updates["layout"] = ProfileLayout(nil)
		} else if ch.Tabs != nil {
			updates["tabs"] = ch.Tabs
		}
		if ch.Banner != nil {
			updates["banner_type"] = ch.Banner.Type
			updates["banner_scene_id"] = ch.Banner.SceneID
			updates["banner_version"] = int64(0)
		}
		if ch.ClearAvatar {
			updates["avatar_version"] = int64(0)
		}
		if len(updates) > 0 {
			if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(DefaultUserProfile(userID)).Error; err != nil {
				return fmt.Errorf("failed to create the profile: %w", err)
			}
			updates["updated_at"] = time.Now()
			if err := tx.Model(&UserProfile{}).Where("user_id = ?", userID).Updates(updates).Error; err != nil {
				return fmt.Errorf("failed to save the profile: %w", err)
			}
		}
		if ch.FavoriteSceneIDs != nil {
			if err := replaceShowcaseTx(tx, "user_profile_favorite_scenes", "scene_id", userID, *ch.FavoriteSceneIDs); err != nil {
				return fmt.Errorf("failed to save the favorite videos: %w", err)
			}
		}
		if ch.FavoriteMarkerIDs != nil {
			if err := replaceShowcaseTx(tx, "user_profile_favorite_markers", "marker_id", userID, *ch.FavoriteMarkerIDs); err != nil {
				return fmt.Errorf("failed to save the favorite markers: %w", err)
			}
		}
		for item, audience := range ch.PrivacySet {
			if err := tx.Exec(`INSERT INTO user_privacy_settings (user_id, item, audience, updated_at) VALUES (?, ?, ?, NOW())
				ON CONFLICT (user_id, item) DO UPDATE SET audience = EXCLUDED.audience, updated_at = NOW()`, userID, item, audience).Error; err != nil {
				return fmt.Errorf("failed to save privacy setting %s: %w", item, err)
			}
		}
		if len(ch.PrivacyReset) > 0 {
			if err := tx.Exec(`DELETE FROM user_privacy_settings WHERE user_id = ? AND item IN ?`, userID, ch.PrivacyReset).Error; err != nil {
				return fmt.Errorf("failed to reset privacy settings: %w", err)
			}
		}
		return nil
	})
}

// replaceShowcaseTx replaces the rows of a showcase table inside a transaction.
func replaceShowcaseTx(tx *gorm.DB, table, column string, userID uint, ids []uint) error {
	if err := tx.Exec(`DELETE FROM `+table+` WHERE user_id = ?`, userID).Error; err != nil {
		return err
	}
	for i, id := range ids {
		if err := tx.Exec(`INSERT INTO `+table+` (user_id, `+column+`, position) VALUES (?, ?, ?)`, userID, id, i).Error; err != nil {
			return err
		}
	}
	return nil
}
