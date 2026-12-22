package data

import (
	"errors"
	"fmt"
	"reflect"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// TierListMutation changes a list and returns its new items (the whole set). It gets every item,
// also those not visible at the moment (a trashed scene comes back when restored): it must keep
// the ones it does not know.
type TierListMutation func(l *TierList, items []TierListItem) ([]TierListItem, error)

// TierListRepository stores the tier lists.
type TierListRepository interface {
	// Create stores a list and its items; ErrTierListLimit when the user already has maxPerUser
	// (0 = no limit), also under concurrent creations.
	Create(l *TierList, items []TierListItem, maxPerUser int) error
	// Get returns any list by UUID: the caller checks who may see it.
	Get(id uuid.UUID) (*TierListRow, error)
	// VisibleTo reports whether the viewer is in the audience of the list.
	VisibleTo(viewerID, listID uint) (bool, error)
	// List returns a page of the lists of a query, last changed first, and their number.
	List(q TierListQuery) ([]TierListRow, int64, error)
	CountOf(userID uint) (int64, error)
	// Items returns every item of a list, in tier and position order (tray last).
	Items(listID uint) ([]TierListItem, error)
	// Previews returns what the viewer sees of the items of some lists (without the tray, for the
	// lists of others), perList at most each.
	Previews(viewerID uint, lists []TierList, perList int) (map[uint]TierListPreview, error)
	// ItemDetails returns what the page of a list shows of items besides their cards, for a
	// reader who may see them (tier_list_details.go).
	ItemDetails(userID uint, itemType string, ids []uint) (map[uint]TierItemDetails, error)
	// Mutate changes a list of the user under its lock. The version goes up when something
	// changed. gorm.ErrRecordNotFound for another user's.
	Mutate(userID uint, id uuid.UUID, fn TierListMutation) (*TierList, []TierListItem, error)
	Delete(userID uint, id uuid.UUID) error
	// Unpublish makes a public list private, whoever owns it; false when it was not public.
	Unpublish(id uuid.UUID) (bool, error)
	// Cards returns lists by id with their audience check, for the shares.
	Cards(viewerID uint, ids []uint) ([]TierListRow, error)
}

type TierListRepositoryImpl struct {
	DB *gorm.DB
}

func NewTierListRepository(db *gorm.DB) *TierListRepositoryImpl {
	return &TierListRepositoryImpl{DB: db}
}

// tierListLockClass is the first key of the advisory lock taken while creating a list (the
// second one is the user), so the per-user limit holds.
const tierListLockClass = 0x544c

// TierListOthersVisibleSQL returns the condition "the viewer is in the audience of the tier list
// (alias)" and its arguments: the audiences of the playlists and of the privacy items
// (docs/SOCIAL.md). It does not look at the owner nor at the viewer's permissions.
func TierListOthersVisibleSQL(alias string, viewerID uint) (string, []any) {
	v := viewerID
	return "(" + alias + ".visibility = 'public'" +
		" OR (" + alias + ".visibility IN ('friends', 'mutuals', 'followers') AND " + playlistFriendsSQL(alias) + ")" +
		" OR (" + alias + ".visibility = 'followers' AND " + playlistFollowsOwnerSQL(alias) + ")" +
		" OR (" + alias + ".visibility = 'mutuals' AND " + playlistFollowsOwnerSQL(alias) + " AND " + playlistFollowedByOwnerSQL(alias) + "))", []any{v, v, v, v, v}
}

func (r *TierListRepositoryImpl) Create(l *TierList, items []TierListItem, maxPerUser int) error {
	return r.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec("SELECT pg_advisory_xact_lock(?::int, ?::int)", tierListLockClass, int32(l.UserID)).Error; err != nil {
			return err
		}
		if maxPerUser > 0 {
			var count int64
			if err := tx.Model(&TierList{}).Where("user_id = ?", l.UserID).Count(&count).Error; err != nil {
				return err
			}
			if count >= int64(maxPerUser) {
				return ErrTierListLimit
			}
		}
		l.Version = 1
		if err := tx.Create(l).Error; err != nil {
			return err
		}
		return saveTierItems(tx, l.ID, items)
	})
}

func saveTierItems(tx *gorm.DB, listID uint, items []TierListItem) error {
	if len(items) == 0 {
		return nil
	}
	rows := make([]TierListItem, len(items))
	now := time.Now()
	for i, it := range items {
		it.TierListID = listID
		if it.AddedAt.IsZero() {
			it.AddedAt = now
		}
		rows[i] = it
	}
	return tx.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "tier_list_id"}, {Name: "item_id"}},
		DoUpdates: clause.AssignmentColumns([]string{"tier_key", "position", "manual", "from_pool"}),
	}).CreateInBatches(&rows, 500).Error
}

const tierListRowSQL = `SELECT l.*, COALESCE(u.username, '') AS owner_username`

func (r *TierListRepositoryImpl) Get(id uuid.UUID) (*TierListRow, error) {
	var rows []TierListRow
	if err := r.DB.Raw(tierListRowSQL+` FROM tier_lists l LEFT JOIN users u ON u.id = l.user_id WHERE l.uuid = ?`, id).Scan(&rows).Error; err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, gorm.ErrRecordNotFound
	}
	return &rows[0], nil
}

func (r *TierListRepositoryImpl) VisibleTo(viewerID, listID uint) (bool, error) {
	rows, err := r.Cards(viewerID, []uint{listID})
	if err != nil || len(rows) == 0 {
		return false, err
	}
	return rows[0].VisibleToViewer, nil
}

func (r *TierListRepositoryImpl) Cards(viewerID uint, ids []uint) ([]TierListRow, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	visible, args := TierListOthersVisibleSQL("l", viewerID)
	var rows []TierListRow
	err := r.DB.Raw(tierListRowSQL+`, `+visible+` AS visible_to_viewer FROM tier_lists l LEFT JOIN users u ON u.id = l.user_id
		WHERE l.id = ANY(?)`, append(args, uintsToInt64Array(ids))...).Scan(&rows).Error
	return rows, err
}

func (r *TierListRepositoryImpl) List(q TierListQuery) ([]TierListRow, int64, error) {
	where, args := "l.user_id = ?", []any{q.ViewerID}
	if !q.Mine {
		visible, visibleArgs := TierListOthersVisibleSQL("l", q.ViewerID)
		where = "l.user_id <> ? AND l.visibility <> 'private' AND " + visible
		args = append(args, visibleArgs...)
		if q.OwnerID != 0 {
			where += " AND l.user_id = ?"
			args = append(args, q.OwnerID)
		}
		if q.Related {
			where += " AND " + playlistRelatedOwnerSQL("l")
			args = append(args, q.ViewerID, q.ViewerID, q.ViewerID)
		}
	}
	if q.ItemType != "" {
		where += " AND l.item_type = ?"
		args = append(args, q.ItemType)
	}
	var total int64
	if err := r.DB.Raw(`SELECT COUNT(*) FROM tier_lists l WHERE `+where, args...).Scan(&total).Error; err != nil {
		return nil, 0, err
	}
	rows := []TierListRow{}
	if err := r.DB.Raw(tierListRowSQL+`, true AS visible_to_viewer FROM tier_lists l LEFT JOIN users u ON u.id = l.user_id
		WHERE `+where+` ORDER BY l.updated_at DESC, l.id DESC LIMIT ? OFFSET ?`, append(args, q.Limit, q.Offset)...).Scan(&rows).Error; err != nil {
		return nil, 0, err
	}
	return rows, total, nil
}

func (r *TierListRepositoryImpl) CountOf(userID uint) (int64, error) {
	var count int64
	err := r.DB.Model(&TierList{}).Where("user_id = ?", userID).Count(&count).Error
	return count, err
}

// tierOrderSQL is the place of the tier of an item (alias i) in its list (alias l), tray last.
const tierOrderSQL = `(SELECT t.ord FROM jsonb_array_elements(l.tiers) WITH ORDINALITY AS t(tier, ord) WHERE t.tier->>'key' = i.tier_key)`

func tierItems(db *gorm.DB, listID uint) ([]TierListItem, error) {
	items := []TierListItem{}
	err := db.Raw(`SELECT i.* FROM tier_list_items i JOIN tier_lists l ON l.id = i.tier_list_id WHERE i.tier_list_id = ?
		ORDER BY `+tierOrderSQL+` NULLS LAST, i.position, i.item_id`, listID).Scan(&items).Error
	return items, err
}

func (r *TierListRepositoryImpl) Items(listID uint) ([]TierListItem, error) {
	return tierItems(r.DB, listID)
}

func (r *TierListRepositoryImpl) Previews(viewerID uint, lists []TierList, perList int) (map[uint]TierListPreview, error) {
	out := make(map[uint]TierListPreview, len(lists))
	byType := map[string][]uint{}
	for _, l := range lists {
		byType[l.ItemType] = append(byType[l.ItemType], l.ID)
	}
	for itemType, ids := range byType {
		live, args := liveRankedSQL(itemType, "x", viewerID)
		args = append([]any{uintsToInt64Array(ids), viewerID}, args...)
		var rows []struct {
			TierListItem
			Total  int64
			InTier int64
		}
		// The first items of each list, and the first of each tier for its count
		if err := r.DB.Raw(`SELECT * FROM (
				SELECT i.*, COUNT(*) OVER (PARTITION BY i.tier_list_id) AS total,
					COUNT(*) OVER (PARTITION BY i.tier_list_id, i.tier_key) AS in_tier,
					ROW_NUMBER() OVER (PARTITION BY i.tier_list_id, i.tier_key ORDER BY i.position, i.item_id) AS tier_rn,
					ROW_NUMBER() OVER (PARTITION BY i.tier_list_id ORDER BY `+tierOrderSQL+` NULLS LAST, i.position, i.item_id) AS rn
				FROM tier_list_items i JOIN tier_lists l ON l.id = i.tier_list_id JOIN `+rankedTables[itemType]+` x ON x.id = i.item_id
				WHERE i.tier_list_id = ANY(?) AND (l.user_id = ? OR i.tier_key IS NOT NULL) AND `+live+`
			) p WHERE rn <= ? OR tier_rn = 1 ORDER BY tier_list_id, rn`, append(args, perList)...).Scan(&rows).Error; err != nil {
			return nil, fmt.Errorf("failed to read the items of the tier lists: %w", err)
		}
		for _, row := range rows {
			p := out[row.TierListID]
			p.Count = row.Total
			if p.TierCounts == nil {
				p.TierCounts = map[string]int64{}
			}
			p.TierCounts[row.Tier()] = row.InTier
			if len(p.Items) < perList {
				p.Items = append(p.Items, row.TierListItem)
			}
			out[row.TierListID] = p
		}
	}
	return out, nil
}

func (r *TierListRepositoryImpl) Mutate(userID uint, id uuid.UUID, fn TierListMutation) (*TierList, []TierListItem, error) {
	var list TierList
	var items []TierListItem
	err := r.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("user_id = ? AND uuid = ?", userID, id).Take(&list).Error; err != nil {
			return err
		}
		before, err := tierItems(tx, list.ID)
		if err != nil {
			return err
		}
		stored := make(map[uint]TierListItem, len(before))
		for _, it := range before {
			stored[it.ItemID] = it
		}
		was := list
		was.Tiers = append(Tiers(nil), list.Tiers...)
		if items, err = fn(&list, append([]TierListItem(nil), before...)); err != nil {
			return err
		}
		var changed []TierListItem
		kept := make(map[uint]bool, len(items))
		for _, it := range items {
			kept[it.ItemID] = true
			old, ok := stored[it.ItemID]
			if !ok || old.Tier() != it.Tier() || old.Position != it.Position || old.Manual != it.Manual || old.FromPool != it.FromPool {
				changed = append(changed, it)
			}
		}
		var gone []uint
		for itemID := range stored {
			if !kept[itemID] {
				gone = append(gone, itemID)
			}
		}
		if len(changed) == 0 && len(gone) == 0 && reflect.DeepEqual(was, list) {
			return nil
		}
		if len(gone) > 0 {
			if err := tx.Exec(`DELETE FROM tier_list_items WHERE tier_list_id = ? AND item_id = ANY(?)`, list.ID, uintsToInt64Array(gone)).Error; err != nil {
				return err
			}
		}
		if err := saveTierItems(tx, list.ID, changed); err != nil {
			return err
		}
		list.Version = was.Version + 1
		list.UpdatedAt = time.Now()
		return tx.Save(&list).Error
	})
	if err != nil {
		return nil, nil, err
	}
	return &list, items, nil
}

func (r *TierListRepositoryImpl) Delete(userID uint, id uuid.UUID) error {
	res := r.DB.Where("user_id = ? AND uuid = ?", userID, id).Delete(&TierList{})
	if res.Error == nil && res.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return res.Error
}

func (r *TierListRepositoryImpl) Unpublish(id uuid.UUID) (bool, error) {
	res := r.DB.Exec(`UPDATE tier_lists SET visibility = 'private', version = version + 1, updated_at = NOW() WHERE uuid = ? AND visibility = 'public'`, id)
	if errors.Is(res.Error, gorm.ErrRecordNotFound) {
		return false, nil
	}
	return res.RowsAffected > 0, res.Error
}

// Ensure TierListRepositoryImpl implements TierListRepository
var _ TierListRepository = (*TierListRepositoryImpl)(nil)
