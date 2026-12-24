package data

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/lib/pq"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// TrackerIndexRepository stores the tracker accounts, proxies, crawl states, indexed torrents and
// exclusion rules (migration 138, docs/TRACKER_INDEX.md).
type TrackerIndexRepository interface {
	ListProxies() ([]TrackerProxy, error)
	GetProxy(id uint) (*TrackerProxy, error)
	SaveProxy(p *TrackerProxy) error
	// DeleteProxy fails with ErrTrackerProxyInUse while an account uses it
	DeleteProxy(id uint) error

	ListAccounts() ([]TrackerAccount, error)
	GetAccount(id uint) (*TrackerAccount, error)
	// GetAccountByTracker returns nil, nil when the tracker has no account
	GetAccountByTracker(tracker string) (*TrackerAccount, error)
	SaveAccount(a *TrackerAccount) error
	UpdateAccountStatus(id uint, status, accountName, lastError string, checkedAt time.Time) error
	UpdateAccountCookies(id uint, cookies string) error

	// GetCrawlState returns the state of an account (a new one when missing)
	GetCrawlState(accountID uint) (*TrackerCrawlState, error)
	SaveCrawlState(s *TrackerCrawlState) error
	// PurgeIndex deletes the torrents of an account and resets its crawl
	PurgeIndex(accountID uint) (int64, error)

	// UpsertTorrents stores a page of the list; returns how many torrents were new
	UpsertTorrents(accountID uint, rows []TrackerTorrentUpsert, wantDetails bool) (int, error)
	// NextDetailsPending is the next torrent whose details page should be read (nil: none):
	// the wanted ones first, then (backlog) any without details
	NextDetailsPending(accountID uint, backlog bool) (*TrackerTorrent, error)
	ApplyDetails(id uint, d TrackerTorrentDetails) error
	MarkDetailsFailed(id uint) error
	// ResetFailedDetails clears the failures so that the crawl reads those details again
	ResetFailedDetails(accountID uint) (int64, error)
	SetFiles(id uint, files []TrackerFile) error
	GetTorrent(accountID uint, externalID string) (*TrackerTorrent, error)
	Search(ctx context.Context, q TrackerSearchParams) (*TrackerSearchResult, error)
	CategoryFacets(accountIDs []uint) ([]TrackerFacet, error)
	TopTags(accountIDs []uint, limit int) ([]TrackerFacet, error)
	IndexStats(accountID uint) (*TrackerIndexStats, error)

	ListExclusions() ([]TrackerExclusion, error)
	CreateExclusion(e *TrackerExclusion) error
	DeleteExclusion(id uint) error
	// ApplyIndexExclusions tombstones the torrents an index rule matches (content emptied) and
	// revives the tombstones no rule matches anymore (their details are read again); returns
	// both counts
	ApplyIndexExclusions(rules []TrackerExclusion) (excluded, revived int64, err error)
	CountMatching(rule TrackerExclusion) (int64, error)

	ListSavedSearches(userID uint) ([]TrackerSavedSearch, error)
	// GetSavedSearch returns a search of the user (gorm.ErrRecordNotFound otherwise)
	GetSavedSearch(userID, id uint) (*TrackerSavedSearch, error)
	CountSavedSearches(userID uint) (int64, error)
	// SaveSavedSearch creates or updates; is_default clears the default of the other searches
	SaveSavedSearch(s *TrackerSavedSearch) error
	DeleteSavedSearch(userID, id uint) error

	ListWishlist(userID uint) ([]TrackerWishlistItem, error)
	// GetWishlistItem returns an item of the user (gorm.ErrRecordNotFound otherwise)
	GetWishlistItem(userID, id uint) (*TrackerWishlistItem, error)
	// FindWishlistItem returns the item of a torrent (nil, nil when not wished)
	FindWishlistItem(userID, accountID uint, externalID string) (*TrackerWishlistItem, error)
	CountWishlist(userID uint) (int64, error)
	CreateWishlistItem(it *TrackerWishlistItem) error
	UpdateWishlistNote(userID, id uint, note string) error
	DeleteWishlistItem(userID, id uint) error
	// WishlistKeys returns the wished torrents of a user: "account_id:external_id" -> item id
	WishlistKeys(userID uint) (map[string]uint, error)
	// WishlistToCheck returns the wanted items not checked since before (oldest first)
	WishlistToCheck(before time.Time, limit int) ([]TrackerWishlistItem, error)
	MarkWishlistChecked(id uint, gone bool) error
}

// ErrTrackerProxyInUse is returned when deleting a proxy an account uses.
var ErrTrackerProxyInUse = errors.New("the proxy is used by a tracker account")

// TrackerImage, TrackerFile are the JSON items of images and files.
type TrackerImage struct {
	Thumb string `json:"thumb,omitempty"`
	Full  string `json:"full,omitempty"`
}

type TrackerFile struct {
	Path string `json:"path"`
	Size int64  `json:"size"`
}

// TrackerTorrentUpsert is a torrent of a list page.
type TrackerTorrentUpsert struct {
	ExternalID    string
	Title         string
	Category      string
	CategoryName  string
	Subcategories []string
	Tags          []string
	TagsKnown     bool
	Description   string
	SizeBytes     int64
	SizeExact     bool
	FileCount     int
	Seeders       int
	Leechers      int
	Snatched      int
	Uploader      string
	AddedAt       *time.Time
	Freeleech     bool
	Images        []TrackerImage
	Extra         map[string]string
	// Excluded: an index rule matches (stored as a tombstone, content emptied)
	Excluded bool
}

// TrackerTorrentDetails is what a details page adds.
type TrackerTorrentDetails struct {
	Title         string
	Category      string
	CategoryName  string
	Subcategories []string
	Tags          []string
	Description   string
	SizeBytes     int64
	SizeExact     bool
	FileCount     int
	Seeders       int
	Leechers      int
	Snatched      int
	Uploader      string
	Freeleech     bool
	Images        []TrackerImage
	Extra         map[string]string
	Excluded      bool
}

// TrackerTextCondition is one condition of the text search, built by the core (SQL with ?
// placeholders).
type TrackerTextCondition struct {
	SQL  string
	Args []any
}

// TrackerSearchParams are the filters of a search of the index.
type TrackerSearchParams struct {
	AccountIDs []uint
	Text       []TrackerTextCondition
	// RankSQL orders by relevance when Sort is "relevance" (with RankArgs)
	RankSQL     string
	RankArgs    []any
	Categories  []string
	TagsAll     []string
	TagsNone    []string
	SizeMin     int64
	SizeMax     int64
	AddedAfter  *time.Time
	AddedBefore *time.Time
	MinSeeders  int
	Freeleech   bool
	HideDead    bool
	// Exclusions are the rules applied (search scope and index scope)
	Exclusions []TrackerExclusion
	Sort       string
	Desc       bool
	Limit      int
	Offset     int
}

// TrackerSearchResult is a page of results.
type TrackerSearchResult struct {
	Items []TrackerTorrent
	Total int
	// Capped: there are more than Total results (counting stops at the cap)
	Capped bool
}

// TrackerFacet is a value with its count.
type TrackerFacet struct {
	AccountID uint   `json:"account_id,omitempty"`
	Value     string `json:"value"`
	Label     string `json:"label,omitempty"`
	Count     int    `json:"count"`
}

// TrackerIndexStats counts the torrents of an account.
type TrackerIndexStats struct {
	Torrents      int64      `json:"torrents"`
	WithDetails   int64      `json:"with_details"`
	DetailsQueued int64      `json:"details_queued"`
	Excluded      int64      `json:"excluded"`
	Newest        *time.Time `json:"newest,omitempty"`
}

// TrackerSearchCountCap bounds the count of a search.
const TrackerSearchCountCap = 10000

// TrackerWordSimilarity is the pg_trgm word similarity threshold of the smart search.
const TrackerWordSimilarity = 0.5

// TrackerIndexRepositoryImpl implements TrackerIndexRepository.
type TrackerIndexRepositoryImpl struct {
	DB    *gorm.DB
	cache trackerIndexCache
}

// NewTrackerIndexRepository creates the repository.
func NewTrackerIndexRepository(db *gorm.DB) *TrackerIndexRepositoryImpl {
	return &TrackerIndexRepositoryImpl{DB: db}
}

// --- proxies ---

func (r *TrackerIndexRepositoryImpl) ListProxies() ([]TrackerProxy, error) {
	var out []TrackerProxy
	return out, r.DB.Order("lower(name)").Find(&out).Error
}

func (r *TrackerIndexRepositoryImpl) GetProxy(id uint) (*TrackerProxy, error) {
	var p TrackerProxy
	if err := r.DB.First(&p, id).Error; err != nil {
		return nil, err
	}
	return &p, nil
}

func (r *TrackerIndexRepositoryImpl) SaveProxy(p *TrackerProxy) error {
	p.UpdatedAt = time.Now()
	if p.ID == 0 {
		p.CreatedAt = p.UpdatedAt
		return r.DB.Create(p).Error
	}
	return r.DB.Save(p).Error
}

func (r *TrackerIndexRepositoryImpl) DeleteProxy(id uint) error {
	var n int64
	if err := r.DB.Model(&TrackerAccount{}).Where("proxy_id = ?", id).Count(&n).Error; err != nil {
		return err
	}
	if n > 0 {
		return ErrTrackerProxyInUse
	}
	res := r.DB.Delete(&TrackerProxy{}, id)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}

// --- accounts ---

func (r *TrackerIndexRepositoryImpl) ListAccounts() ([]TrackerAccount, error) {
	var out []TrackerAccount
	return out, r.DB.Order("tracker").Find(&out).Error
}

func (r *TrackerIndexRepositoryImpl) GetAccount(id uint) (*TrackerAccount, error) {
	var a TrackerAccount
	if err := r.DB.First(&a, id).Error; err != nil {
		return nil, err
	}
	return &a, nil
}

func (r *TrackerIndexRepositoryImpl) GetAccountByTracker(tracker string) (*TrackerAccount, error) {
	var a TrackerAccount
	err := r.DB.Where("tracker = ?", tracker).First(&a).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &a, nil
}

func (r *TrackerIndexRepositoryImpl) SaveAccount(a *TrackerAccount) error {
	a.UpdatedAt = time.Now()
	if a.ID == 0 {
		a.CreatedAt = a.UpdatedAt
		return r.DB.Create(a).Error
	}
	return r.DB.Save(a).Error
}

func (r *TrackerIndexRepositoryImpl) UpdateAccountStatus(id uint, status, accountName, lastError string, checkedAt time.Time) error {
	updates := map[string]any{"status": status, "last_error": lastError, "last_check_at": checkedAt}
	if accountName != "" {
		updates["account_name"] = accountName
	}
	return r.DB.Model(&TrackerAccount{}).Where("id = ?", id).Updates(updates).Error
}

func (r *TrackerIndexRepositoryImpl) UpdateAccountCookies(id uint, cookies string) error {
	return r.DB.Model(&TrackerAccount{}).Where("id = ?", id).Update("cookies", cookies).Error
}

// --- crawl state ---

func (r *TrackerIndexRepositoryImpl) GetCrawlState(accountID uint) (*TrackerCrawlState, error) {
	var s TrackerCrawlState
	err := r.DB.Where("account_id = ?", accountID).First(&s).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		s = TrackerCrawlState{AccountID: accountID, UpdatedAt: time.Now()}
		if err := r.DB.Clauses(clause.OnConflict{DoNothing: true}).Create(&s).Error; err != nil {
			return nil, err
		}
		return &s, nil
	}
	if err != nil {
		return nil, err
	}
	return &s, nil
}

func (r *TrackerIndexRepositoryImpl) SaveCrawlState(s *TrackerCrawlState) error {
	s.UpdatedAt = time.Now()
	return r.DB.Save(s).Error
}

func (r *TrackerIndexRepositoryImpl) PurgeIndex(accountID uint) (int64, error) {
	defer r.cache.changed()
	var n int64
	err := r.DB.Transaction(func(tx *gorm.DB) error {
		res := tx.Exec(`DELETE FROM tracker_torrents WHERE account_id = ?`, accountID)
		if res.Error != nil {
			return res.Error
		}
		n = res.RowsAffected
		return tx.Exec(`UPDATE tracker_crawl_states SET backfill_cursor = '', backfill_done = FALSE, backfill_pages = 0,
			backfill_started_at = NULL, backfill_finished_at = NULL, last_refresh_at = NULL, last_refresh_new = 0,
			last_error = '', last_error_at = NULL, updated_at = NOW() WHERE account_id = ?`, accountID).Error
	})
	return n, err
}

// --- torrents ---

func jsonOr(v any, empty string) string {
	b, err := json.Marshal(v)
	if err != nil || string(b) == "null" {
		return empty
	}
	return string(b)
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

const upsertColumns = `account_id, external_id, title, category, category_name, subcategories, tags, tags_known,
	description, size_bytes, size_exact, file_count, seeders, leechers, snatched, uploader, added_at, freeleech,
	images, extra, details_wanted, excluded, first_seen_at, last_seen_at`

// upsertRow is one row of the VALUES list, with the types of upsertColumns.
const upsertRow = `(?::bigint,?::text,?::text,?::text,?::text,?::text[],?::text[],?::boolean,?::text,?::bigint,?::boolean,?::int,?::int,?::int,` +
	`?::int,?::text,?::timestamptz,?::boolean,?::jsonb,?::jsonb,?::boolean,?::boolean,?::timestamptz,?::timestamptz)`

// upsertColumn is the value a column takes when a known torrent is seen again: cur is the
// stored row, new the one just read.
type upsertColumn struct{ name, value string }

// upsertLive are the columns that change at every pass; the text search does not use them.
var upsertLive = []upsertColumn{
	{"seeders", "new.seeders"},
	{"leechers", "new.leechers"},
	{"snatched", "GREATEST(cur.snatched, new.snatched)"},
	{"freeleech", "new.freeleech"},
	{"last_seen_at", "new.last_seen_at"},
}

// upsertContent are the columns that rarely change.
var upsertContent = []upsertColumn{
	{"excluded", "cur.excluded OR new.excluded"},
	{"title", "CASE WHEN new.title <> '' THEN new.title ELSE cur.title END"},
	{"category", "CASE WHEN new.category <> '' THEN new.category ELSE cur.category END"},
	{"category_name", "CASE WHEN new.category_name <> '' THEN new.category_name ELSE cur.category_name END"},
	{"subcategories", "CASE WHEN cardinality(new.subcategories) > 0 THEN new.subcategories ELSE cur.subcategories END"},
	{"tags", "CASE WHEN new.tags_known THEN new.tags ELSE cur.tags END"},
	{"tags_known", "cur.tags_known OR new.tags_known"},
	{"description", `CASE WHEN cur.excluded OR new.excluded THEN ''
		WHEN cur.details_fetched_at IS NULL AND new.description <> '' THEN new.description
		ELSE cur.description END`},
	{"images", `CASE WHEN cur.excluded OR new.excluded THEN '[]'::jsonb
		WHEN cur.details_fetched_at IS NULL AND jsonb_array_length(new.images) > 0 THEN new.images
		ELSE cur.images END`},
	{"extra", `CASE WHEN cur.excluded OR new.excluded THEN '{}'::jsonb
		ELSE cur.extra || new.extra END`},
	{"size_bytes", "CASE WHEN cur.size_exact OR new.size_bytes = 0 THEN cur.size_bytes ELSE new.size_bytes END"},
	{"size_exact", "cur.size_exact OR new.size_exact"},
	{"file_count", "CASE WHEN new.file_count > 0 THEN new.file_count ELSE cur.file_count END"},
	{"uploader", "CASE WHEN new.uploader <> '' THEN new.uploader ELSE cur.uploader END"},
	{"added_at", "COALESCE(cur.added_at, new.added_at)"},
}

// upsertBefore and upsertAfter surround the VALUES list. A known torrent whose content did not
// change only gets its live columns: rebuilding its search text and rewriting it in the search
// indexes would cost far more than the rest. The others go through the full upsert.
var upsertBefore, upsertAfter = func() (string, string) {
	value := func(c upsertColumn, cur, new string) string {
		return strings.NewReplacer("cur.", cur+".", "new.", new+".").Replace(c.value)
	}
	var live, same, set []string
	for _, c := range upsertLive {
		live = append(live, c.name+" = "+value(c, "cur", "seen"))
		set = append(set, c.name+" = "+value(c, "tracker_torrents", "EXCLUDED"))
	}
	for _, c := range upsertContent {
		cast := ""
		if c.name == "images" || c.name == "extra" {
			cast = "::text" // 1 and 1.0 are equal numbers in jsonb
		}
		same = append(same, "("+value(c, "cur", "seen")+")"+cast+" IS NOT DISTINCT FROM cur."+c.name+cast)
		set = append(set, c.name+" = "+value(c, "tracker_torrents", "EXCLUDED"))
	}
	return "WITH seen (" + upsertColumns + ") AS (VALUES ",
		`), unchanged AS (
UPDATE tracker_torrents cur SET ` + strings.Join(live, ", ") + `
FROM seen WHERE cur.account_id = seen.account_id AND cur.external_id = seen.external_id
	AND ` + strings.Join(same, "\n\tAND ") + `
RETURNING cur.external_id)
INSERT INTO tracker_torrents (` + upsertColumns + `)
SELECT ` + upsertColumns + ` FROM seen WHERE external_id NOT IN (SELECT external_id FROM unchanged)
ON CONFLICT (account_id, external_id) DO UPDATE SET ` + strings.Join(set, ", ") + `
RETURNING (xmax = 0) AS inserted`
}()

func (r *TrackerIndexRepositoryImpl) UpsertTorrents(accountID uint, rows []TrackerTorrentUpsert, wantDetails bool) (int, error) {
	if len(rows) == 0 {
		return 0, nil
	}
	defer r.cache.changed()
	now := time.Now()
	inserted := 0
	for start := 0; start < len(rows); start += 100 {
		batch := rows[start:min(start+100, len(rows))]
		var sb strings.Builder
		args := make([]any, 0, len(batch)*24)
		sb.WriteString(upsertBefore)
		for i, t := range batch {
			if i > 0 {
				sb.WriteString(",")
			}
			sb.WriteString(upsertRow)
			desc, images, extra := t.Description, jsonOr(t.Images, "[]"), jsonOr(t.Extra, "{}")
			if t.Excluded {
				desc, images, extra = "", "[]", "{}"
			}
			args = append(args, accountID, t.ExternalID, t.Title, t.Category, t.CategoryName, pq.Array(nonNil(t.Subcategories)),
				pq.Array(nonNil(t.Tags)), t.TagsKnown, desc, t.SizeBytes, t.SizeExact, t.FileCount, t.Seeders, t.Leechers,
				t.Snatched, t.Uploader, t.AddedAt, t.Freeleech, images, extra, wantDetails && !t.Excluded, t.Excluded, now, now)
		}
		sb.WriteString(upsertAfter)
		var flags []bool
		if err := r.DB.Raw(sb.String(), args...).Scan(&flags).Error; err != nil {
			return inserted, fmt.Errorf("upsert tracker torrents: %w", err)
		}
		for _, f := range flags {
			if f {
				inserted++
			}
		}
	}
	return inserted, nil
}

func (r *TrackerIndexRepositoryImpl) NextDetailsPending(accountID uint, backlog bool) (*TrackerTorrent, error) {
	q := r.DB.Where("account_id = ? AND details_failed_at IS NULL AND NOT excluded", accountID)
	if backlog {
		q = q.Where("details_fetched_at IS NULL")
	} else {
		// the wanted ones, and once more the recent torrents whose details were read on their
		// first day without tags (members tag a torrent after its upload)
		q = q.Where(`((details_wanted AND details_fetched_at IS NULL) OR (cardinality(tags) = 0 AND details_fetched_at IS NOT NULL
			AND details_fetched_at < added_at + interval '1 day' AND added_at < NOW() - interval '2 days'
			AND added_at > NOW() - interval '30 days'))`)
	}
	var t TrackerTorrent
	err := q.Order("details_wanted DESC, added_at DESC NULLS LAST").Limit(1).Take(&t).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &t, nil
}

func (r *TrackerIndexRepositoryImpl) ApplyDetails(id uint, d TrackerTorrentDetails) error {
	defer r.cache.changed()
	desc, images, extra := d.Description, jsonOr(d.Images, "[]"), jsonOr(d.Extra, "{}")
	if d.Excluded {
		desc, images, extra = "", "[]", "{}"
	}
	return r.DB.Exec(`UPDATE tracker_torrents SET
		title = CASE WHEN ? <> '' THEN ? ELSE title END,
		category = CASE WHEN ? <> '' THEN ? ELSE category END,
		category_name = CASE WHEN ? <> '' THEN ? ELSE category_name END,
		subcategories = CASE WHEN cardinality(?::text[]) > 0 THEN ?::text[] ELSE subcategories END,
		tags = ?::text[], tags_known = TRUE,
		description = CASE WHEN ? THEN '' WHEN ? <> '' THEN ? ELSE description END,
		size_bytes = CASE WHEN ? THEN ?::bigint WHEN size_exact OR ?::bigint = 0 THEN size_bytes ELSE ?::bigint END,
		size_exact = size_exact OR ?,
		file_count = CASE WHEN ?::int > 0 THEN ?::int ELSE file_count END,
		seeders = ?::int, leechers = ?::int, snatched = GREATEST(snatched, ?::int),
		uploader = CASE WHEN ? <> '' THEN ? ELSE uploader END,
		freeleech = freeleech OR ?,
		images = CASE WHEN ? THEN '[]'::jsonb WHEN jsonb_array_length(?::jsonb) > 0 THEN ?::jsonb ELSE images END,
		extra = CASE WHEN ? THEN '{}'::jsonb ELSE extra || ?::jsonb END,
		excluded = excluded OR ?,
		details_fetched_at = NOW(), details_failed_at = NULL, details_wanted = FALSE
		WHERE id = ?`,
		d.Title, d.Title, d.Category, d.Category, d.CategoryName, d.CategoryName,
		pq.Array(nonNil(d.Subcategories)), pq.Array(nonNil(d.Subcategories)), pq.Array(nonNil(d.Tags)),
		d.Excluded, desc, desc,
		d.SizeExact, d.SizeBytes, d.SizeBytes, d.SizeBytes, d.SizeExact,
		d.FileCount, d.FileCount, d.Seeders, d.Leechers, d.Snatched, d.Uploader, d.Uploader, d.Freeleech,
		d.Excluded, images, images, d.Excluded, extra, d.Excluded, id).Error
}

func (r *TrackerIndexRepositoryImpl) MarkDetailsFailed(id uint) error {
	defer r.cache.changed()
	return r.DB.Exec(`UPDATE tracker_torrents SET details_failed_at = NOW(), details_wanted = FALSE WHERE id = ?`, id).Error
}

func (r *TrackerIndexRepositoryImpl) ResetFailedDetails(accountID uint) (int64, error) {
	defer r.cache.changed()
	res := r.DB.Exec(`UPDATE tracker_torrents SET details_failed_at = NULL, details_wanted = TRUE
		WHERE account_id = ? AND details_failed_at IS NOT NULL AND NOT excluded`, accountID)
	return res.RowsAffected, res.Error
}

func (r *TrackerIndexRepositoryImpl) SetFiles(id uint, files []TrackerFile) error {
	defer r.cache.changed()
	return r.DB.Exec(`UPDATE tracker_torrents SET files = ?::jsonb, files_fetched_at = NOW(),
		file_count = CASE WHEN ? > 0 THEN ? ELSE file_count END WHERE id = ?`,
		jsonOr(files, "[]"), len(files), len(files), id).Error
}

func (r *TrackerIndexRepositoryImpl) GetTorrent(accountID uint, externalID string) (*TrackerTorrent, error) {
	var t TrackerTorrent
	if err := r.DB.Where("account_id = ? AND external_id = ?", accountID, externalID).Take(&t).Error; err != nil {
		return nil, err
	}
	return &t, nil
}

// --- exclusions ---

// likeEscape escapes the LIKE wildcards of s.
func likeEscape(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}

// TrackerExclusionSQL is the condition matching the torrents of a rule (column prefix t.).
func TrackerExclusionSQL(e TrackerExclusion) (string, []any) {
	var cond string
	var args []any
	v := strings.ToLower(strings.TrimSpace(e.Value))
	switch e.Field {
	case TrackerExcludeTag:
		cond, args = "? = ANY(t.tags)", []any{v}
	case TrackerExcludeCategory:
		cond = "(lower(t.category) = ? OR split_part(lower(t.category), '/', 1) = ? OR lower(t.category_name) = ? OR EXISTS (SELECT 1 FROM unnest(t.subcategories) s WHERE lower(s) = ?))"
		args = []any{v, v, v, v}
	case TrackerExcludeKeyword:
		cond, args = "lower(t.title) LIKE ?", []any{"%" + likeEscape(v) + "%"}
	case TrackerExcludeUploader:
		cond, args = "lower(t.uploader) = ?", []any{v}
	default:
		return "FALSE", nil
	}
	if e.AccountID != nil {
		cond = "(t.account_id = ? AND " + cond + ")"
		args = append([]any{*e.AccountID}, args...)
	}
	return cond, args
}

func (r *TrackerIndexRepositoryImpl) ListExclusions() ([]TrackerExclusion, error) {
	var out []TrackerExclusion
	return out, r.DB.Order("field, value").Find(&out).Error
}

func (r *TrackerIndexRepositoryImpl) CreateExclusion(e *TrackerExclusion) error {
	e.CreatedAt = time.Now()
	return r.DB.Create(e).Error
}

func (r *TrackerIndexRepositoryImpl) DeleteExclusion(id uint) error {
	res := r.DB.Delete(&TrackerExclusion{}, id)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}

func (r *TrackerIndexRepositoryImpl) ApplyIndexExclusions(rules []TrackerExclusion) (int64, int64, error) {
	defer r.cache.changed()
	var conds []string
	var args []any
	for _, e := range rules {
		if e.Scope != TrackerScopeIndex {
			continue
		}
		c, a := TrackerExclusionSQL(e)
		conds = append(conds, c)
		args = append(args, a...)
	}
	match := "FALSE"
	if len(conds) > 0 {
		match = "(" + strings.Join(conds, " OR ") + ")"
	}
	var excluded, revived int64
	err := r.DB.Transaction(func(tx *gorm.DB) error {
		res := tx.Exec(`UPDATE tracker_torrents t SET excluded = TRUE, description = '', images = '[]'::jsonb, extra = '{}'::jsonb,
			files = NULL, details_wanted = FALSE WHERE NOT t.excluded AND `+match, args...)
		if res.Error != nil {
			return res.Error
		}
		excluded = res.RowsAffected
		res = tx.Exec(`UPDATE tracker_torrents t SET excluded = FALSE, details_fetched_at = NULL, details_failed_at = NULL,
			details_wanted = TRUE WHERE t.excluded AND NOT `+match, args...)
		if res.Error != nil {
			return res.Error
		}
		revived = res.RowsAffected
		return nil
	})
	return excluded, revived, err
}

func (r *TrackerIndexRepositoryImpl) CountMatching(rule TrackerExclusion) (int64, error) {
	c, a := TrackerExclusionSQL(rule)
	var n int64
	err := r.DB.Raw(`SELECT count(*) FROM tracker_torrents t WHERE NOT t.excluded AND `+c, a...).Scan(&n).Error
	return n, err
}

// --- saved searches ---

func (r *TrackerIndexRepositoryImpl) ListSavedSearches(userID uint) ([]TrackerSavedSearch, error) {
	var out []TrackerSavedSearch
	return out, r.DB.Where("user_id = ?", userID).Order("lower(name)").Find(&out).Error
}

func (r *TrackerIndexRepositoryImpl) GetSavedSearch(userID, id uint) (*TrackerSavedSearch, error) {
	var s TrackerSavedSearch
	if err := r.DB.Where("user_id = ? AND id = ?", userID, id).Take(&s).Error; err != nil {
		return nil, err
	}
	return &s, nil
}

func (r *TrackerIndexRepositoryImpl) CountSavedSearches(userID uint) (int64, error) {
	var n int64
	return n, r.DB.Model(&TrackerSavedSearch{}).Where("user_id = ?", userID).Count(&n).Error
}

func (r *TrackerIndexRepositoryImpl) SaveSavedSearch(s *TrackerSavedSearch) error {
	return r.DB.Transaction(func(tx *gorm.DB) error {
		if s.IsDefault {
			q := tx.Model(&TrackerSavedSearch{}).Where("user_id = ? AND is_default", s.UserID)
			if s.ID != 0 {
				q = q.Where("id <> ?", s.ID)
			}
			if err := q.Update("is_default", false).Error; err != nil {
				return err
			}
		}
		s.UpdatedAt = time.Now()
		if s.ID == 0 {
			s.CreatedAt = s.UpdatedAt
			return tx.Create(s).Error
		}
		return tx.Save(s).Error
	})
}

func (r *TrackerIndexRepositoryImpl) DeleteSavedSearch(userID, id uint) error {
	res := r.DB.Where("user_id = ? AND id = ?", userID, id).Delete(&TrackerSavedSearch{})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}

// --- wishlist ---

func (r *TrackerIndexRepositoryImpl) ListWishlist(userID uint) ([]TrackerWishlistItem, error) {
	var out []TrackerWishlistItem
	return out, r.DB.Where("user_id = ?", userID).Order("created_at DESC, id DESC").Find(&out).Error
}

func (r *TrackerIndexRepositoryImpl) GetWishlistItem(userID, id uint) (*TrackerWishlistItem, error) {
	var it TrackerWishlistItem
	if err := r.DB.Where("user_id = ? AND id = ?", userID, id).Take(&it).Error; err != nil {
		return nil, err
	}
	return &it, nil
}

func (r *TrackerIndexRepositoryImpl) FindWishlistItem(userID, accountID uint, externalID string) (*TrackerWishlistItem, error) {
	var it TrackerWishlistItem
	err := r.DB.Where("user_id = ? AND account_id = ? AND external_id = ?", userID, accountID, externalID).Take(&it).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &it, nil
}

func (r *TrackerIndexRepositoryImpl) CountWishlist(userID uint) (int64, error) {
	var n int64
	return n, r.DB.Model(&TrackerWishlistItem{}).Where("user_id = ?", userID).Count(&n).Error
}

func (r *TrackerIndexRepositoryImpl) CreateWishlistItem(it *TrackerWishlistItem) error {
	it.CreatedAt = time.Now()
	if it.Status == "" {
		it.Status = TrackerWishlistWanted
	}
	return r.DB.Create(it).Error
}

func (r *TrackerIndexRepositoryImpl) UpdateWishlistNote(userID, id uint, note string) error {
	res := r.DB.Model(&TrackerWishlistItem{}).Where("user_id = ? AND id = ?", userID, id).Update("note", note)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}

func (r *TrackerIndexRepositoryImpl) DeleteWishlistItem(userID, id uint) error {
	res := r.DB.Where("user_id = ? AND id = ?", userID, id).Delete(&TrackerWishlistItem{})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}

func (r *TrackerIndexRepositoryImpl) WishlistKeys(userID uint) (map[string]uint, error) {
	var rows []TrackerWishlistItem
	if err := r.DB.Select("id, account_id, external_id").Where("user_id = ?", userID).Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make(map[string]uint, len(rows))
	for _, it := range rows {
		out[fmt.Sprintf("%d:%s", it.AccountID, it.ExternalID)] = it.ID
	}
	return out, nil
}

func (r *TrackerIndexRepositoryImpl) WishlistToCheck(before time.Time, limit int) ([]TrackerWishlistItem, error) {
	var out []TrackerWishlistItem
	return out, r.DB.Where("status = ? AND (last_checked_at IS NULL OR last_checked_at < ?)", TrackerWishlistWanted, before).
		Order("last_checked_at NULLS FIRST, id").Limit(limit).Find(&out).Error
}

func (r *TrackerIndexRepositoryImpl) MarkWishlistChecked(id uint, gone bool) error {
	updates := map[string]any{"last_checked_at": time.Now()}
	if gone {
		updates["status"] = TrackerWishlistGone
		updates["gone_at"] = time.Now()
	}
	return r.DB.Model(&TrackerWishlistItem{}).Where("id = ?", id).Updates(updates).Error
}

// --- search ---

var trackerSortColumns = map[string]string{
	"added":    "t.added_at",
	"seeders":  "t.seeders",
	"leechers": "t.leechers",
	"size":     "t.size_bytes",
	"snatched": "t.snatched",
	"title":    "lower(t.title)",
}

func uintsToInt64(ids []uint) []int64 {
	out := make([]int64, len(ids))
	for i, id := range ids {
		out[i] = int64(id)
	}
	return out
}

// whereSQL builds the WHERE of a search.
func (q TrackerSearchParams) whereSQL() (string, []any) {
	conds := []string{"NOT t.excluded"}
	var args []any
	add := func(c string, a ...any) {
		conds = append(conds, c)
		args = append(args, a...)
	}
	if len(q.AccountIDs) > 0 {
		add("t.account_id = ANY(?)", pq.Array(uintsToInt64(q.AccountIDs)))
	}
	for _, tc := range q.Text {
		add(tc.SQL, tc.Args...)
	}
	if len(q.Categories) > 0 {
		cats := make([]string, len(q.Categories))
		for i, c := range q.Categories {
			cats[i] = strings.ToLower(c)
		}
		// a main category id ("porn") also matches its subcategories ("porn/anal")
		add("(lower(t.category) = ANY(?) OR split_part(lower(t.category), '/', 1) = ANY(?) OR lower(t.category_name) = ANY(?) OR EXISTS (SELECT 1 FROM unnest(t.subcategories) s WHERE lower(s) = ANY(?)))",
			pq.Array(cats), pq.Array(cats), pq.Array(cats), pq.Array(cats))
	}
	if len(q.TagsAll) > 0 {
		add("t.tags @> ?::text[]", pq.Array(q.TagsAll))
	}
	if len(q.TagsNone) > 0 {
		add("NOT (t.tags && ?::text[])", pq.Array(q.TagsNone))
	}
	if q.SizeMin > 0 {
		add("t.size_bytes >= ?", q.SizeMin)
	}
	if q.SizeMax > 0 {
		add("t.size_bytes <= ?", q.SizeMax)
	}
	if q.AddedAfter != nil {
		add("t.added_at >= ?", *q.AddedAfter)
	}
	if q.AddedBefore != nil {
		add("t.added_at <= ?", *q.AddedBefore)
	}
	if q.MinSeeders > 0 {
		add("t.seeders >= ?", q.MinSeeders)
	}
	if q.Freeleech {
		add("t.freeleech")
	}
	if q.HideDead {
		add("t.seeders > 0")
	}
	for _, e := range q.Exclusions {
		c, a := TrackerExclusionSQL(e)
		add("NOT "+c, a...)
	}
	return strings.Join(conds, " AND "), args
}

const trackerListColumns = `t.id, t.account_id, t.external_id, t.title, t.category, t.category_name, t.subcategories,
	t.tags, t.tags_known, left(t.description, 600) AS description, t.size_bytes, t.size_exact, t.file_count, t.seeders,
	t.leechers, t.snatched, t.uploader, t.added_at, t.freeleech, t.images, t.extra, t.files_fetched_at,
	t.details_fetched_at, t.first_seen_at, t.last_seen_at`

// Search returns a page of the index. The ids are found and ordered first, then only the rows of the
// page are read (the descriptions and pictures of a broad search are most of its cost). The ids of
// the sorts which need every match are kept for the next pages until the index changes.
func (r *TrackerIndexRepositoryImpl) Search(ctx context.Context, q TrackerSearchParams) (*TrackerSearchResult, error) {
	where, args := q.whereSQL()
	limit := q.Limit
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	offset := max(q.Offset, 0)
	dir := "ASC"
	if q.Desc {
		dir = "DESC"
	}
	order := ""
	var orderArgs []any
	// idx_tracker_torrents_added gives this order without reading every match
	byDate := false
	if q.Sort == "relevance" && q.RankSQL != "" {
		order = "(" + q.RankSQL + ") DESC, t.added_at DESC NULLS LAST"
		orderArgs = q.RankArgs
	} else if col, ok := trackerSortColumns[q.Sort]; ok {
		order = col + " " + dir + " NULLS LAST"
		byDate = q.Sort == "added"
	} else {
		order = "t.added_at DESC NULLS LAST"
		byDate = true
	}
	order += ", t.id DESC"

	// the ids read: the page, or the first ones of the search when every match is sorted anyway
	from, count := offset, limit
	if !byDate && offset+limit <= trackerSearchWindow {
		from, count = 0, trackerSearchWindow
	}
	all := append(append(append([]any{}, args...), orderArgs...), count, from)
	sqlStr := "SELECT t.id FROM tracker_torrents t WHERE " + where + " ORDER BY " + order + " LIMIT ? OFFSET ?"
	key := trackerSearchKey(sqlStr, all)

	out := &TrackerSearchResult{}
	version := r.cache.current()
	found, cached := r.cache.getSearch(key)
	err := r.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if !cached {
			// typo tolerance of the smart search ("<%" operator): one wrong letter in a 5 letter
			// word is about 0.57, the default threshold is 0.6
			if err := tx.Exec(fmt.Sprintf("SET LOCAL pg_trgm.word_similarity_threshold = %.2f", TrackerWordSimilarity)).Error; err != nil {
				return err
			}
			if err := tx.Raw(sqlStr, all...).Scan(&found.ids).Error; err != nil {
				return fmt.Errorf("search tracker index: %w", err)
			}
			if n := len(found.ids); n < count && (n > 0 || from == 0) {
				// the last matches are among them
				found.total = min(from+n, TrackerSearchCountCap+1)
			} else {
				countArgs := append(append([]any{}, args...), TrackerSearchCountCap+1)
				if err := tx.Raw("SELECT count(*) FROM (SELECT 1 FROM tracker_torrents t WHERE "+where+" LIMIT ?) x", countArgs...).Scan(&found.total).Error; err != nil {
					return fmt.Errorf("count tracker index: %w", err)
				}
			}
		}
		page := found.ids[min(offset-from, len(found.ids)):min(offset-from+limit, len(found.ids))]
		if len(page) == 0 {
			return nil
		}
		var rows []TrackerTorrent
		if err := tx.Raw("SELECT "+trackerListColumns+" FROM tracker_torrents t WHERE t.id = ANY(?)", pq.Array(uintsToInt64(page))).Scan(&rows).Error; err != nil {
			return fmt.Errorf("read tracker index page: %w", err)
		}
		byID := make(map[uint]int, len(rows))
		for i := range rows {
			byID[rows[i].ID] = i
		}
		out.Items = make([]TrackerTorrent, 0, len(page))
		for _, id := range page {
			if i, ok := byID[id]; ok {
				out.Items = append(out.Items, rows[i])
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if !cached {
		r.cache.putSearch(version, key, found)
	}
	out.Total = found.total
	if out.Total > TrackerSearchCountCap {
		out.Total, out.Capped = TrackerSearchCountCap, true
	}
	return out, nil
}

// trackerSearchKey identifies a query and its arguments.
func trackerSearchKey(sqlStr string, args []any) string {
	var sb strings.Builder
	sb.WriteString(sqlStr)
	for _, a := range args {
		switch v := a.(type) {
		case time.Time:
			a = v.UnixNano()
		case driver.Valuer:
			a, _ = v.Value()
		}
		fmt.Fprintf(&sb, "\x00%T:%v", a, a)
	}
	return sb.String()
}

func (r *TrackerIndexRepositoryImpl) CategoryFacets(accountIDs []uint) ([]TrackerFacet, error) {
	var out []TrackerFacet
	err := r.DB.Raw(`SELECT t.account_id, t.category AS value, max(t.category_name) AS label, count(*) AS count
		FROM tracker_torrents t WHERE NOT t.excluded AND t.account_id = ANY(?) AND t.category <> ''
		GROUP BY t.account_id, t.category ORDER BY count DESC LIMIT 500`, pq.Array(uintsToInt64(accountIDs))).Scan(&out).Error
	return out, err
}

func (r *TrackerIndexRepositoryImpl) TopTags(accountIDs []uint, limit int) ([]TrackerFacet, error) {
	if limit <= 0 || limit > 1000 {
		limit = 300
	}
	var out []TrackerFacet
	err := r.DB.Raw(`SELECT tag AS value, count(*) AS count FROM tracker_torrents t, unnest(t.tags) tag
		WHERE NOT t.excluded AND t.account_id = ANY(?) GROUP BY tag ORDER BY count DESC, tag LIMIT ?`,
		pq.Array(uintsToInt64(accountIDs)), limit).Scan(&out).Error
	return out, err
}

func (r *TrackerIndexRepositoryImpl) IndexStats(accountID uint) (*TrackerIndexStats, error) {
	if s, ok := r.cache.getStats(accountID); ok {
		return &s, nil
	}
	version := r.cache.current()
	var s TrackerIndexStats
	// each count has its index (migration 158): one scan of the table would read all of it
	err := r.DB.Raw(`SELECT total - excluded AS torrents, with_details, details_queued, excluded, newest FROM (SELECT
		(SELECT count(*) FROM tracker_torrents WHERE account_id = @id) AS total,
		(SELECT count(*) FROM tracker_torrents WHERE account_id = @id AND details_fetched_at IS NOT NULL AND NOT excluded) AS with_details,
		(SELECT count(*) FROM tracker_torrents WHERE account_id = @id AND details_wanted AND details_fetched_at IS NULL
			AND details_failed_at IS NULL AND NOT excluded) AS details_queued,
		(SELECT count(*) FROM tracker_torrents WHERE account_id = @id AND excluded) AS excluded,
		(SELECT max(added_at) FROM tracker_torrents WHERE account_id = @id) AS newest) c`, sql.Named("id", accountID)).Scan(&s).Error
	if err != nil {
		return &s, err
	}
	r.cache.putStats(version, accountID, s)
	return &s, nil
}
