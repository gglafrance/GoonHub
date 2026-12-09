package core

import "context"

// VisibilityMatrix returns, for each owner and each item, whether the viewer can see it, and
// the relation of the viewer toward each owner (the viewer toward themselves is Self and sees
// everything). One query per item for the stored audiences, one for the relations, whatever
// the number of owners. Used by the activity feed (docs/ACTIVITY_FEED.md), which checks many
// owners and items at once.
func (s *PrivacyService) VisibilityMatrix(ctx context.Context, viewerID uint, ownerIDs []uint, keys []string) (map[uint]map[string]bool, map[uint]Relationship, error) {
	items := make([]PrivacyItem, 0, len(keys))
	for _, k := range keys {
		item, err := catalogItem(k)
		if err != nil {
			return nil, nil, err
		}
		items = append(items, item)
	}
	out := make(map[uint]map[string]bool, len(ownerIDs))
	others := make([]uint, 0, len(ownerIDs))
	for _, id := range ownerIDs {
		out[id] = make(map[string]bool, len(keys))
		if id != viewerID {
			others = append(others, id)
		}
	}
	rels, err := loadRelationships(ctx, s.social, viewerID, ownerIDs)
	if err != nil {
		return nil, nil, err
	}
	if _, ok := out[viewerID]; ok {
		for _, k := range keys {
			out[viewerID][k] = true
		}
	}
	if len(others) == 0 {
		return out, rels, nil
	}
	for _, item := range items {
		stored, err := s.repo.AudiencesFor(ctx, others, item.Key)
		if err != nil {
			return nil, nil, err
		}
		for _, id := range others {
			out[id][item.Key] = rels[id].Passes(effectiveAudience(item, stored[id]))
		}
	}
	return out, rels, nil
}
