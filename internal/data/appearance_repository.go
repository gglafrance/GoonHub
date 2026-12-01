package data

import (
	"errors"
	"fmt"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// InstanceAppearance is the instance default theme and accent color (docs/THEMES.md): what the
// accounts that did not pick their own get, and the login page. One row (id 1).
type InstanceAppearance struct {
	ID          int        `gorm:"primaryKey" json:"-"`
	Theme       string     `gorm:"size:32;not null" json:"theme"`
	AccentColor string     `gorm:"size:7;not null" json:"accent_color"`
	UpdatedBy   *uint      `json:"-"`
	UpdatedAt   *time.Time `json:"-"`
}

func (InstanceAppearance) TableName() string {
	return "instance_appearance"
}

// AppearanceView is the appearance of a user: the theme and accent applied (the stored choice,
// or the instance default when there is none, it is unknown or not allowed) and the instance
// default (what "Reset to default" gives).
type AppearanceView struct {
	Theme              string `json:"theme"`
	AccentColor        string `json:"accent_color"`
	DefaultTheme       string `json:"default_theme"`
	DefaultAccentColor string `json:"default_accent_color"`
}

// InstanceAppearanceRepository reads and writes the instance default appearance.
type InstanceAppearanceRepository interface {
	// Get returns the stored row, nil when there is none.
	Get() (*InstanceAppearance, error)
	// Save writes the row (id 1).
	Save(theme, accentColor string, updatedBy *uint) error
}

type InstanceAppearanceRepositoryImpl struct {
	DB *gorm.DB
}

func NewInstanceAppearanceRepository(db *gorm.DB) *InstanceAppearanceRepositoryImpl {
	return &InstanceAppearanceRepositoryImpl{DB: db}
}

func (r *InstanceAppearanceRepositoryImpl) Get() (*InstanceAppearance, error) {
	var row InstanceAppearance
	if err := r.DB.Where("id = ?", 1).Take(&row).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to read the instance appearance: %w", err)
	}
	return &row, nil
}

func (r *InstanceAppearanceRepositoryImpl) Save(theme, accentColor string, updatedBy *uint) error {
	now := time.Now()
	row := InstanceAppearance{ID: 1, Theme: theme, AccentColor: accentColor, UpdatedBy: updatedBy, UpdatedAt: &now}
	err := r.DB.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "id"}},
		DoUpdates: clause.AssignmentColumns([]string{"theme", "accent_color", "updated_by", "updated_at"}),
	}).Create(&row).Error
	if err != nil {
		return fmt.Errorf("failed to save the instance appearance: %w", err)
	}
	return nil
}
