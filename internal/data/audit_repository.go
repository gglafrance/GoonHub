package data

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	"gorm.io/gorm"
)

// AuditRepository stores the audit log (docs/AUDIT_LOG.md).
type AuditRepository interface {
	// InsertBatch writes the entries in one statement and sets their IDs.
	InsertBatch(ctx context.Context, entries []AuditEntry) error
	// List returns a page of the entries matching the filter, newest first, and their total.
	List(ctx context.Context, filter AuditFilter, page, limit int) ([]AuditEntry, int64, error)
	// Get returns one entry (gorm.ErrRecordNotFound when unknown).
	Get(ctx context.Context, id uint64) (*AuditEntry, error)
	// Iterate calls fn with the matching entries, newest first, batchSize at a time, until
	// maxRows entries were given (0 = all) or fn fails.
	Iterate(ctx context.Context, filter AuditFilter, batchSize, maxRows int, fn func([]AuditEntry) error) error
	// PurgeBefore deletes the entries created before the cutoff, batchSize rows per statement,
	// and returns how many were deleted.
	PurgeBefore(ctx context.Context, cutoff time.Time, batchSize int) (int64, error)
	// Actors lists the users who appear as actors in the log (current username when the
	// account still exists, else the last recorded one), by name.
	Actors(ctx context.Context) ([]AuditActorOption, error)
	// ResourceRefs returns, for the resources of one type that still exist, their current
	// name and page, keyed by the given ID. Unknown types give an empty map.
	ResourceRefs(ctx context.Context, resourceType string, ids []string) (map[string]AuditResourceRef, error)
}

type AuditRepositoryImpl struct {
	DB *gorm.DB
}

func NewAuditRepository(db *gorm.DB) *AuditRepositoryImpl {
	return &AuditRepositoryImpl{DB: db}
}

func (r *AuditRepositoryImpl) InsertBatch(ctx context.Context, entries []AuditEntry) error {
	if len(entries) == 0 {
		return nil
	}
	if err := r.DB.WithContext(ctx).CreateInBatches(entries, 500).Error; err != nil {
		return fmt.Errorf("failed to write audit entries: %w", err)
	}
	return nil
}

func applyAuditFilter(q *gorm.DB, f AuditFilter) *gorm.DB {
	if f.ActorUserID != nil {
		q = q.Where("actor_user_id = ?", *f.ActorUserID)
	}
	if f.ActorKind != "" {
		q = q.Where("actor_kind = ?", f.ActorKind)
	}
	if f.Action != "" {
		q = q.Where("action = ?", f.Action)
	}
	if f.Category != "" {
		q = q.Where("category = ?", f.Category)
	}
	if f.ResourceType != "" {
		q = q.Where("resource_type = ?", f.ResourceType)
	}
	if f.ResourceID != "" {
		q = q.Where("resource_id = ?", f.ResourceID)
	}
	if f.Severity != "" {
		q = q.Where("severity = ?", f.Severity)
	}
	if f.FailuresOnly {
		q = q.Where("status = ?", AuditStatusFailure)
	}
	if f.Since != nil {
		q = q.Where("created_at >= ?", *f.Since)
	}
	if f.Until != nil {
		q = q.Where("created_at < ?", *f.Until)
	}
	if s := strings.TrimSpace(f.Query); s != "" {
		like := "%" + escapeLike(s) + "%"
		q = q.Where("(summary ILIKE ? OR resource_label ILIKE ? OR actor_username ILIKE ? OR action ILIKE ? OR ip ILIKE ? OR resource_id = ?)",
			like, like, like, like, like, s)
	}
	return q
}

func (r *AuditRepositoryImpl) List(ctx context.Context, filter AuditFilter, page, limit int) ([]AuditEntry, int64, error) {
	if page < 1 {
		page = 1
	}
	if limit < 1 {
		limit = 50
	}
	base := applyAuditFilter(r.DB.WithContext(ctx).Model(&AuditEntry{}), filter)
	var total int64
	if err := base.Session(&gorm.Session{}).Count(&total).Error; err != nil {
		return nil, 0, fmt.Errorf("failed to count audit entries: %w", err)
	}
	var rows []AuditEntry
	if err := base.Session(&gorm.Session{}).Order("created_at DESC, id DESC").
		Offset((page - 1) * limit).Limit(limit).Find(&rows).Error; err != nil {
		return nil, 0, fmt.Errorf("failed to list audit entries: %w", err)
	}
	return rows, total, nil
}

func (r *AuditRepositoryImpl) Get(ctx context.Context, id uint64) (*AuditEntry, error) {
	var row AuditEntry
	if err := r.DB.WithContext(ctx).Where("id = ?", id).Take(&row).Error; err != nil {
		return nil, err
	}
	return &row, nil
}

func (r *AuditRepositoryImpl) Iterate(ctx context.Context, filter AuditFilter, batchSize, maxRows int, fn func([]AuditEntry) error) error {
	if batchSize < 1 {
		batchSize = 1000
	}
	given := 0
	var lastAt time.Time
	var lastID uint64
	first := true
	for {
		limit := batchSize
		if maxRows > 0 && maxRows-given < limit {
			limit = maxRows - given
		}
		if limit <= 0 {
			return nil
		}
		q := applyAuditFilter(r.DB.WithContext(ctx).Model(&AuditEntry{}), filter)
		if !first {
			// keyset: strictly older than the last row given
			q = q.Where("(created_at, id) < (?, ?)", lastAt, lastID)
		}
		var rows []AuditEntry
		if err := q.Order("created_at DESC, id DESC").Limit(limit).Find(&rows).Error; err != nil {
			return fmt.Errorf("failed to read audit entries: %w", err)
		}
		if len(rows) == 0 {
			return nil
		}
		if err := fn(rows); err != nil {
			return err
		}
		given += len(rows)
		last := rows[len(rows)-1]
		lastAt, lastID, first = last.CreatedAt, last.ID, false
		if len(rows) < limit {
			return nil
		}
	}
}

func (r *AuditRepositoryImpl) PurgeBefore(ctx context.Context, cutoff time.Time, batchSize int) (int64, error) {
	if batchSize < 1 {
		batchSize = 5000
	}
	var total int64
	for {
		res := r.DB.WithContext(ctx).Exec(
			`DELETE FROM audit_log WHERE id IN (SELECT id FROM audit_log WHERE created_at < ? ORDER BY created_at LIMIT ?)`,
			cutoff, batchSize)
		if res.Error != nil {
			return total, fmt.Errorf("failed to purge audit entries: %w", res.Error)
		}
		total += res.RowsAffected
		if res.RowsAffected < int64(batchSize) {
			return total, nil
		}
		if err := ctx.Err(); err != nil {
			return total, err
		}
	}
}

func (r *AuditRepositoryImpl) Actors(ctx context.Context) ([]AuditActorOption, error) {
	var rows []AuditActorOption
	err := r.DB.WithContext(ctx).Raw(`
		SELECT a.actor_user_id AS user_id, COALESCE(u.username, a.actor_username) AS username
		FROM (
			SELECT DISTINCT ON (actor_user_id) actor_user_id, actor_username
			FROM audit_log WHERE actor_user_id IS NOT NULL
			ORDER BY actor_user_id, created_at DESC
		) a
		LEFT JOIN users u ON u.id = a.actor_user_id
		ORDER BY LOWER(COALESCE(u.username, a.actor_username))`).Scan(&rows).Error
	if err != nil {
		return nil, fmt.Errorf("failed to list audit actors: %w", err)
	}
	return rows, nil
}

// numericIDs keeps the IDs that are positive integers.
func numericIDs(ids []string) []int64 {
	out := make([]int64, 0, len(ids))
	for _, id := range ids {
		if n, err := strconv.ParseInt(id, 10, 64); err == nil && n > 0 {
			out = append(out, n)
		}
	}
	return out
}

// uuidIDs keeps the IDs that look like UUIDs (compared as text).
func uuidIDs(ids []string) []string {
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		if len(id) == 36 && strings.Count(id, "-") == 4 {
			out = append(out, strings.ToLower(id))
		}
	}
	return out
}

type auditRefRow struct {
	ID    string
	UUID  string
	Label string
}

// auditUUIDResources are the resources with a public UUID page: table and page prefix.
var auditUUIDResources = map[string][2]string{
	"actor":    {"actors", "/actors/"},
	"studio":   {"studios", "/studios/"},
	"playlist": {"playlists", "/playlists/"},
}

// auditSettingsPaths are the resources shown in a settings tab rather than a page of their own.
var auditSettingsPaths = map[string]struct{ table, tab string }{
	"storage_path": {"storage_paths", "storage"},
	"role":         {"roles", "users"},
	"marker_label": {"marker_labels", "marker-labels"},
	"worker":       {"workers", "workers"},
	"webhook":      {"webhooks", "webhooks"},
}

func (r *AuditRepositoryImpl) ResourceRefs(ctx context.Context, resourceType string, ids []string) (map[string]AuditResourceRef, error) {
	out := map[string]AuditResourceRef{}
	if len(ids) == 0 {
		return out, nil
	}
	db := r.DB.WithContext(ctx)
	nums := numericIDs(ids)
	var rows []auditRefRow
	var err error
	switch resourceType {
	case "scene":
		if len(nums) == 0 {
			return out, nil
		}
		err = db.Raw(`SELECT id::text AS id, COALESCE(title, '') AS label FROM scenes WHERE id IN ? AND deleted_at IS NULL`, nums).Scan(&rows).Error
		for _, row := range rows {
			out[row.ID] = AuditResourceRef{Label: row.Label, Path: "/watch/" + row.ID}
		}
	case "user":
		if len(nums) == 0 {
			return out, nil
		}
		err = db.Raw(`SELECT id::text AS id, username AS label FROM users WHERE id IN ?`, nums).Scan(&rows).Error
		for _, row := range rows {
			out[row.ID] = AuditResourceRef{Label: row.Label, Path: "/u/" + url.PathEscape(row.Label)}
		}
	case "tag":
		if len(nums) == 0 {
			return out, nil
		}
		err = db.Raw(`SELECT id::text AS id, name AS label FROM tags WHERE id IN ?`, nums).Scan(&rows).Error
		for _, row := range rows {
			out[row.ID] = AuditResourceRef{Label: row.Label, Path: "/search?tags=" + url.QueryEscape(row.Label)}
		}
	case "actor", "studio", "playlist":
		table, page := auditUUIDResources[resourceType][0], auditUUIDResources[resourceType][1]
		uuids := uuidIDs(ids)
		if len(nums) == 0 && len(uuids) == 0 {
			return out, nil
		}
		if len(nums) == 0 {
			nums = []int64{0}
		}
		if len(uuids) == 0 {
			uuids = []string{""}
		}
		live := ""
		if resourceType != "playlist" {
			live = " AND deleted_at IS NULL"
		}
		err = db.Raw(`SELECT id::text AS id, uuid::text AS uuid, name AS label FROM `+table+
			` WHERE (id IN ? OR uuid::text IN ?)`+live, nums, uuids).Scan(&rows).Error
		for _, row := range rows {
			ref := AuditResourceRef{Label: row.Label, Path: page + row.UUID}
			out[row.ID] = ref
			out[row.UUID] = ref
		}
	case "duplicate_group":
		if len(nums) == 0 {
			return out, nil
		}
		err = db.Raw(`SELECT id::text AS id, '' AS label FROM duplicate_groups WHERE id IN ?`, nums).Scan(&rows).Error
		for _, row := range rows {
			out[row.ID] = AuditResourceRef{Label: "Group #" + row.ID, Path: "/duplicates"}
		}
	default:
		sp, ok := auditSettingsPaths[resourceType]
		if !ok || len(nums) == 0 {
			return out, nil
		}
		err = db.Raw(`SELECT id::text AS id, name AS label FROM `+sp.table+` WHERE id IN ?`, nums).Scan(&rows).Error
		for _, row := range rows {
			out[row.ID] = AuditResourceRef{Label: row.Label, Path: "/settings?tab=" + sp.tab}
		}
	}
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, fmt.Errorf("failed to resolve %s references: %w", resourceType, err)
	}
	return out, nil
}
