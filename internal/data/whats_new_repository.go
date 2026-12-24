package data

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// AnnouncementKeyPrefix starts the read key of an announcement ("announcement:<id>"); the
// other read keys are changelog entry ids (docs/WHATS_NEW.md).
const AnnouncementKeyPrefix = "announcement:"

// AnnouncementKey returns the read key of an announcement.
func AnnouncementKey(id uint) string {
	return AnnouncementKeyPrefix + strconv.FormatUint(uint64(id), 10)
}

// WhatsNewRead is an item a user has read in the What's new window (whats_new_reads).
type WhatsNewRead struct {
	UserID  uint      `gorm:"primaryKey;autoIncrement:false"`
	ItemKey string    `gorm:"primaryKey;size:80"`
	ReadAt  time.Time `gorm:"not null;default:now()"`
}

func (WhatsNewRead) TableName() string { return "whats_new_reads" }

// Announcement is a message published to every user in the What's new window.
type Announcement struct {
	ID        uint      `gorm:"primaryKey"`
	Title     string    `gorm:"size:120;not null"`
	Body      string    `gorm:"not null;default:''"`
	AuthorID  *uint     `gorm:"column:author_id"`
	CreatedAt time.Time `gorm:"not null"`
	UpdatedAt time.Time `gorm:"not null"`
	// AuthorName is the author's username (read from users, empty when the account is gone)
	AuthorName string `gorm:"->;column:author_name"`
}

func (Announcement) TableName() string { return "announcements" }

// WhatsNewRepository stores the read state of the What's new items and the announcements.
type WhatsNewRepository interface {
	// UserCreatedAt returns when the account was created (gorm.ErrRecordNotFound if unknown).
	UserCreatedAt(ctx context.Context, userID uint) (time.Time, error)
	// ReadKeys returns the keys of the items the user has read.
	ReadKeys(ctx context.Context, userID uint) ([]string, error)
	// MarkRead records the items as read (already read ones are kept as they are).
	MarkRead(ctx context.Context, userID uint, keys []string) error
	// ListAnnouncements returns the newest announcements first, at most limit.
	ListAnnouncements(ctx context.Context, limit int) ([]Announcement, error)
	// GetAnnouncement returns an announcement (gorm.ErrRecordNotFound if unknown).
	GetAnnouncement(ctx context.Context, id uint) (*Announcement, error)
	// CreateAnnouncement inserts the announcement (ID and dates set).
	CreateAnnouncement(ctx context.Context, a *Announcement) error
	// UpdateAnnouncement changes the title and body (gorm.ErrRecordNotFound if unknown).
	UpdateAnnouncement(ctx context.Context, id uint, title, body string) error
	// DeleteAnnouncement removes the announcement and its read state (gorm.ErrRecordNotFound if
	// unknown).
	DeleteAnnouncement(ctx context.Context, id uint) error
}

type WhatsNewRepositoryImpl struct {
	DB *gorm.DB
}

func NewWhatsNewRepository(db *gorm.DB) *WhatsNewRepositoryImpl {
	return &WhatsNewRepositoryImpl{DB: db}
}

func (r *WhatsNewRepositoryImpl) UserCreatedAt(ctx context.Context, userID uint) (time.Time, error) {
	var row struct{ CreatedAt time.Time }
	res := r.DB.WithContext(ctx).Table("users").Select("created_at").Where("id = ?", userID).Limit(1).Scan(&row)
	if res.Error != nil {
		return time.Time{}, fmt.Errorf("failed to read the account creation date: %w", res.Error)
	}
	if res.RowsAffected == 0 {
		return time.Time{}, gorm.ErrRecordNotFound
	}
	return row.CreatedAt, nil
}

func (r *WhatsNewRepositoryImpl) ReadKeys(ctx context.Context, userID uint) ([]string, error) {
	keys := []string{}
	if err := r.DB.WithContext(ctx).Model(&WhatsNewRead{}).Where("user_id = ?", userID).
		Order("item_key").Pluck("item_key", &keys).Error; err != nil {
		return nil, fmt.Errorf("failed to read the read items: %w", err)
	}
	return keys, nil
}

func (r *WhatsNewRepositoryImpl) MarkRead(ctx context.Context, userID uint, keys []string) error {
	if len(keys) == 0 {
		return nil
	}
	now := time.Now()
	rows := make([]WhatsNewRead, 0, len(keys))
	seen := make(map[string]bool, len(keys))
	for _, k := range keys {
		if seen[k] {
			continue
		}
		seen[k] = true
		rows = append(rows, WhatsNewRead{UserID: userID, ItemKey: k, ReadAt: now})
	}
	if err := r.DB.WithContext(ctx).Clauses(clause.OnConflict{DoNothing: true}).Create(&rows).Error; err != nil {
		return fmt.Errorf("failed to mark items read: %w", err)
	}
	return nil
}

// announcementsQuery selects the announcements with their author's username.
func (r *WhatsNewRepositoryImpl) announcementsQuery(ctx context.Context) *gorm.DB {
	return r.DB.WithContext(ctx).Model(&Announcement{}).
		Select("announcements.*, COALESCE(users.username, '') AS author_name").
		Joins("LEFT JOIN users ON users.id = announcements.author_id")
}

func (r *WhatsNewRepositoryImpl) ListAnnouncements(ctx context.Context, limit int) ([]Announcement, error) {
	out := []Announcement{}
	if err := r.announcementsQuery(ctx).Order("announcements.created_at DESC, announcements.id DESC").
		Limit(limit).Find(&out).Error; err != nil {
		return nil, fmt.Errorf("failed to list the announcements: %w", err)
	}
	return out, nil
}

func (r *WhatsNewRepositoryImpl) GetAnnouncement(ctx context.Context, id uint) (*Announcement, error) {
	var a Announcement
	if err := r.announcementsQuery(ctx).Where("announcements.id = ?", id).Take(&a).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, err
		}
		return nil, fmt.Errorf("failed to read the announcement: %w", err)
	}
	return &a, nil
}

func (r *WhatsNewRepositoryImpl) CreateAnnouncement(ctx context.Context, a *Announcement) error {
	if err := r.DB.WithContext(ctx).Omit("author_name").Create(a).Error; err != nil {
		return fmt.Errorf("failed to create the announcement: %w", err)
	}
	return nil
}

func (r *WhatsNewRepositoryImpl) UpdateAnnouncement(ctx context.Context, id uint, title, body string) error {
	res := r.DB.WithContext(ctx).Model(&Announcement{}).Where("id = ?", id).
		Updates(map[string]any{"title": title, "body": body, "updated_at": time.Now()})
	if res.Error != nil {
		return fmt.Errorf("failed to update the announcement: %w", res.Error)
	}
	if res.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}

func (r *WhatsNewRepositoryImpl) DeleteAnnouncement(ctx context.Context, id uint) error {
	return r.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		res := tx.Where("id = ?", id).Delete(&Announcement{})
		if res.Error != nil {
			return fmt.Errorf("failed to delete the announcement: %w", res.Error)
		}
		if res.RowsAffected == 0 {
			return gorm.ErrRecordNotFound
		}
		if err := tx.Where("item_key = ?", AnnouncementKey(id)).Delete(&WhatsNewRead{}).Error; err != nil {
			return fmt.Errorf("failed to delete the announcement read state: %w", err)
		}
		return nil
	})
}
