package data

import (
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type AppSettingsRecord struct {
	ID                 int  `gorm:"primaryKey" json:"id"`
	TrashRetentionDays int  `gorm:"column:trash_retention_days" json:"trash_retention_days"`
	ServeOGMetadata    bool `gorm:"column:serve_og_metadata" json:"serve_og_metadata"`
	TranscodingEnabled bool `gorm:"column:transcoding_enabled" json:"transcoding_enabled"` // on-the-fly conversion of the scenes browsers can't play
	// SmartPlaylistMaxItems caps the scenes of every smart playlist (nil: the config value
	// playlists.smart_max_items, docs/SMART_PLAYLISTS.md)
	SmartPlaylistMaxItems *int `gorm:"column:smart_playlist_max_items" json:"smart_playlist_max_items"`
	// MosaicMaxPerUser is the most mosaics an account keeps (0: no limit, nil: the config value
	// mosaic.max_per_user, docs/MOSAIC.md)
	MosaicMaxPerUser *int      `gorm:"column:mosaic_max_per_user" json:"mosaic_max_per_user"`
	UpdatedAt        time.Time `gorm:"column:updated_at" json:"updated_at"`
}

func (AppSettingsRecord) TableName() string {
	return "app_settings"
}

type AppSettingsRepository interface {
	Get() (*AppSettingsRecord, error)
	Upsert(record *AppSettingsRecord) error
}

type AppSettingsRepositoryImpl struct {
	DB *gorm.DB
}

func NewAppSettingsRepository(db *gorm.DB) *AppSettingsRepositoryImpl {
	return &AppSettingsRepositoryImpl{DB: db}
}

func (r *AppSettingsRepositoryImpl) Get() (*AppSettingsRecord, error) {
	record, _, err := r.getStored()
	return record, err
}

// getStored is Get telling whether the record is the stored row (false: the defaults returned
// when the row doesn't exist).
func (r *AppSettingsRepositoryImpl) getStored() (*AppSettingsRecord, bool, error) {
	var record AppSettingsRecord
	err := r.DB.First(&record).Error
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			// Return default values if no record exists
			return &AppSettingsRecord{
				ID:                 1,
				TrashRetentionDays: 7,
				ServeOGMetadata:    true,
				TranscodingEnabled: true,
				UpdatedAt:          time.Now(),
			}, false, nil
		}
		return nil, false, err
	}
	return &record, true, nil
}

func (r *AppSettingsRepositoryImpl) Upsert(record *AppSettingsRecord) error {
	record.ID = 1
	record.UpdatedAt = time.Now()
	return r.DB.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "id"}},
		DoUpdates: clause.AssignmentColumns([]string{"trash_retention_days", "serve_og_metadata", "transcoding_enabled", "smart_playlist_max_items", "mosaic_max_per_user", "updated_at"}),
	}).Create(record).Error
}
