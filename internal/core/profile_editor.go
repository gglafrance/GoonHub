package core

import (
	"context"
	"fmt"

	"goonhub/internal/apperrors"
	"goonhub/internal/data"
)

// The profile editor (docs/PROFILES.md, "Editor"): the owner edits a local draft of their
// profile on the page itself and the server serves three things for it, all restricted to the
// owner:
//
//   - previews: the profile as an audience sees it (ViewAs), possibly with the unsaved tabs and
//     privacy choices of the draft (Draft), computed by the same code as the real page;
//   - block previews: the data of draft blocks (hidden ones included, any options), for the
//     live preview while the owner changes a block's settings;
//   - the save: every change of the draft validated first, then written in one transaction.

// ProfileViewAs is an audience the owner previews their profile as.
type ProfileViewAs string

const (
	// ProfileViewAsSelf is the owner themselves (every visible block).
	ProfileViewAsSelf ProfileViewAs = "self"
	// ProfileViewAsPublic is a signed-in user without any relation to the owner.
	ProfileViewAsPublic ProfileViewAs = "public"
	// ProfileViewAsFollowers is a user who follows the owner.
	ProfileViewAsFollowers ProfileViewAs = "followers"
	// ProfileViewAsMutuals is a user the owner follows back.
	ProfileViewAsMutuals ProfileViewAs = "mutuals"
	// ProfileViewAsFriends is a friend of the owner.
	ProfileViewAsFriends ProfileViewAs = "friends"
)

// ParseProfileViewAs reads a view_as parameter ("" = none).
func ParseProfileViewAs(v string) (ProfileViewAs, error) {
	switch ProfileViewAs(v) {
	case "", ProfileViewAsSelf, ProfileViewAsPublic, ProfileViewAsFollowers, ProfileViewAsMutuals, ProfileViewAsFriends:
		return ProfileViewAs(v), nil
	}
	return "", apperrors.NewValidationErrorWithField("view_as", fmt.Sprintf("unknown audience %q (self, public, followers, mutuals or friends)", v))
}

// relationship is the relation of a typical member of the audience toward the owner.
func (v ProfileViewAs) relationship() Relationship {
	switch v {
	case ProfileViewAsFollowers:
		return Relationship{Following: true}
	case ProfileViewAsMutuals:
		return Relationship{Following: true, FollowedBy: true, Mutual: true}
	case ProfileViewAsFriends:
		return Relationship{Friend: true, Following: true, FollowedBy: true, Mutual: true}
	case ProfileViewAsSelf:
		return selfRelationship
	}
	return Relationship{}
}

// ProfileGetOptions are the options of GetWith.
type ProfileGetOptions struct {
	// Tab is a tab id or custom tab slug ("" = the profile tab)
	Tab string
	// ViewAs previews the page as an audience sees it (owner only)
	ViewAs ProfileViewAs
	// Draft previews the page with unsaved changes (owner only)
	Draft *ProfileDraft
}

// ProfileDraft are the unsaved changes a preview applies.
type ProfileDraft struct {
	// Tabs replace the stored tabs (validated like a save); nil = the stored tabs
	Tabs data.ProfileTabs
	// Privacy: item -> audience or PrivacyAudienceDefault, over the stored choices
	Privacy map[string]string
}

// Preview is GetWith on the owner's own profile (a preview: ViewAs and/or Draft set).
func (s *ProfileService) Preview(ctx context.Context, owner ProfileViewer, opts ProfileGetOptions) (*ProfileView, error) {
	user, err := s.social.userByID(ctx, owner.UserID)
	if err != nil {
		return nil, err
	}
	return s.GetWith(ctx, owner, user.Username, opts)
}

// preview checks the draft of a preview and, for an audience, replaces the viewer's view of
// the owner (relationship, visibility of the privacy items) by that audience's. The viewer is
// the owner (checked by the caller); the library permissions stay the owner's.
func (s *ProfileService) preview(ctx context.Context, owner ProfileViewer, sp *SocialProfile, opts ProfileGetOptions) (data.ProfileTabs, *SocialProfile, func([]string) (map[string]bool, error), error) {
	var tabs data.ProfileTabs
	var overrides map[string]string
	if d := opts.Draft; d != nil {
		if d.Tabs != nil {
			var err error
			if tabs, err = s.checkTabs(ctx, owner.UserID, d.Tabs); err != nil {
				return nil, nil, nil, err
			}
		}
		if len(d.Privacy) > 0 {
			if _, _, err := ValidatePrivacyChanges(d.Privacy); err != nil {
				return nil, nil, nil, err
			}
			overrides = d.Privacy
		}
	}
	visibility := func(items []string) (map[string]bool, error) {
		out := make(map[string]bool, len(items))
		for _, k := range items {
			out[k] = true
		}
		return out, nil
	}
	if opts.ViewAs == "" || opts.ViewAs == ProfileViewAsSelf {
		return tabs, sp, visibility, nil
	}
	audiences, err := s.privacy.EffectiveAudiences(ctx, sp.User.ID, overrides)
	if err != nil {
		return nil, nil, nil, err
	}
	rel := opts.ViewAs.relationship()
	visibility = func(items []string) (map[string]bool, error) {
		out := make(map[string]bool, len(items))
		for _, k := range items {
			a, ok := audiences[k]
			if !ok {
				return nil, fmt.Errorf("unknown privacy item %q", k)
			}
			out[k] = rel.Passes(a)
		}
		return out, nil
	}
	simulated := *sp
	simulated.Relationship = rel
	visible, _ := visibility([]string{PrivacyProfile, PrivacyFriendsList, PrivacyFollowersList})
	simulated.ProfileVisible = visible[PrivacyProfile]
	simulated.FriendsVisible = simulated.ProfileVisible && visible[PrivacyFriendsList]
	simulated.FollowersVisible = simulated.ProfileVisible && visible[PrivacyFollowersList]
	if !simulated.FriendsVisible {
		simulated.Friends = nil
	}
	if !simulated.FollowersVisible {
		simulated.Followers, simulated.Following = nil, nil
	}
	return tabs, &simulated, visibility, nil
}

// PreviewBlocks fetches blocks of the owner's draft as the owner sees them, hidden ones
// included, for the live preview of the editor. Each block is validated like a saved one
// (type, options); nothing is stored. A custom list block of a list the owner does not have is
// empty; a block whose permission the owner lacks is Unavailable (never fetched).
func (s *ProfileService) PreviewBlocks(ctx context.Context, owner ProfileViewer, blocks []data.ProfileBlockConfig) ([]ProfileBlockView, error) {
	if len(blocks) > s.cfg.MaxBlocksPerTab {
		return nil, newProfileValidationError("blocks", fmt.Sprintf("at most %d blocks", s.cfg.MaxBlocksPerTab))
	}
	out := make([]ProfileBlockView, len(blocks))
	var listIDs []uint
	for i, b := range blocks {
		if b.ID != "" && !profileIDPattern.MatchString(b.ID) {
			return nil, newProfileValidationError("blocks", fmt.Sprintf("block %d: invalid id", i+1))
		}
		spec, cfg, err := validateBlockOptions(b)
		if err != nil {
			return nil, newProfileValidationError("blocks", err.Error())
		}
		out[i] = ProfileBlockView{ID: b.ID, Spec: spec, Config: spec.resolve(cfg)}
		if b.Type == customListBlockType {
			if id := uint(out[i].Config.Int("list_id")); id > 0 {
				listIDs = append(listIDs, id)
			}
		}
	}
	lists := map[uint]ResolvedProfileList{}
	if len(listIDs) > 0 {
		rows, err := s.repo.ListsByIDs(ctx, owner.UserID, listIDs)
		if err != nil {
			return nil, fmt.Errorf("failed to read the lists: %w", err)
		}
		for _, l := range rows {
			lists[l.ID] = s.resolveList(l)
		}
	}
	// The owner sees all their privacy items
	all := map[string]bool{}
	for _, item := range listFigurePrivacyItems() {
		all[item] = true
	}
	var fetch []int
	requests := make([]ProfileBlockRequest, len(out))
	for i, bv := range out {
		if bv.Spec.ViewerPermission != "" && !owner.Has(bv.Spec.ViewerPermission) {
			out[i].Unavailable = true
			continue
		}
		req := ProfileBlockRequest{OwnerID: owner.UserID, Viewer: owner, Config: bv.Config}
		if bv.Spec.Type == customListBlockType {
			rl, ok := lists[uint(bv.Config.Int("list_id"))]
			if !ok {
				out[i].Data = &ProfileBlockData{Empty: true}
				continue
			}
			if !listVisibleTo(owner, selfRelationship, all, rl) {
				// a list with size criteria the owner may not use anymore
				out[i].Unavailable = true
				continue
			}
			req.List = &rl
			req.ListFigures = effectiveListFigures(rl, bv.Config.String("figures"), all)
		}
		requests[i] = req
		fetch = append(fetch, i)
	}
	runBounded(len(fetch), pageFetchConcurrency, func(k int) {
		i := fetch[k]
		blockData, err := out[i].Spec.Fetch(ctx, &s.deps, requests[i])
		if err != nil {
			out[i].Failed = true
			return
		}
		out[i].Data = blockData
	})
	return out, nil
}

// validateBlockOptions checks the type and options of a block sent by its owner and returns
// its spec and normalized options (the error says what is wrong).
func validateBlockOptions(b data.ProfileBlockConfig) (ProfileBlockSpec, map[string]any, error) {
	spec, ok := profileBlocks[b.Type]
	if !ok {
		return ProfileBlockSpec{}, nil, fmt.Errorf("unknown block type %q", b.Type)
	}
	cfg := make(map[string]any, len(b.Config))
	for key, raw := range b.Config {
		opt, ok := spec.option(key)
		if !ok {
			return ProfileBlockSpec{}, nil, fmt.Errorf("block %q has no option %q", b.Type, key)
		}
		v, err := opt.normalize(raw)
		if err != nil {
			return ProfileBlockSpec{}, nil, fmt.Errorf("block %q: %v", b.Type, err)
		}
		cfg[key] = v
	}
	return spec, cfg, nil
}

// ProfileEditorInput is one save of the profile editor: every field is optional (nil or false
// = unchanged). Avatar and banner uploads go through their own routes, after this save.
type ProfileEditorInput struct {
	DisplayName *string
	Bio         *string
	// Tabs: the new tabs (whole); ResetTabs: back to the default tabs
	Tabs      data.ProfileTabs
	ResetTabs bool
	// Privacy: item -> audience or PrivacyAudienceDefault
	Privacy           map[string]string
	FavoriteSceneIDs  *[]uint
	FavoriteMarkerIDs *[]uint
	// BannerType: "none" or "scene" (BannerSceneID); "" = unchanged
	BannerType    string
	BannerSceneID uint
	RemoveAvatar  bool
}

func forbidden(what, perm string) error {
	return apperrors.NewForbiddenError(fmt.Sprintf("%s needs the %s permission", what, perm))
}

// SaveEditor validates every change of the owner's draft, then writes them in one transaction
// (all or nothing). Permissions, per change: profiles:edit for the display name, bio, scene
// banner and showcases (the last two also need scenes:view), profiles:customize_layout for the
// tabs (profiles:custom_tabs for a new custom tab); privacy choices, removing the avatar or
// the banner need nothing more than being the owner.
func (s *ProfileService) SaveEditor(ctx context.Context, owner ProfileViewer, in ProfileEditorInput) error {
	userID := owner.UserID
	identity := in.DisplayName != nil || in.Bio != nil
	showcases := in.FavoriteSceneIDs != nil || in.FavoriteMarkerIDs != nil
	sceneBanner := in.BannerType == data.ProfileBannerScene
	switch {
	case (identity || showcases || sceneBanner) && !owner.Has(PermProfilesEdit):
		return forbidden("editing the profile", PermProfilesEdit)
	case (showcases || sceneBanner) && !owner.Has(PermScenesView):
		return forbidden("picking videos or markers", PermScenesView)
	case (in.Tabs != nil || in.ResetTabs) && !owner.Has(PermProfilesLayout):
		return forbidden("arranging the profile", PermProfilesLayout)
	}

	var ch data.ProfileEditorChanges
	if identity {
		current, err := s.repo.GetProfile(ctx, userID)
		if err != nil {
			return fmt.Errorf("failed to read the profile: %w", err)
		}
		name, bio, err := s.cleanIdentity(current, UpdateProfileInput{DisplayName: in.DisplayName, Bio: in.Bio})
		if err != nil {
			return err
		}
		ch.Identity = &data.ProfileIdentity{DisplayName: name, Bio: bio}
	}
	if in.ResetTabs {
		ch.ResetTabs = true
	} else if in.Tabs != nil {
		tabs, err := s.checkTabs(ctx, userID, in.Tabs)
		if err != nil {
			return err
		}
		if err := s.checkNewCustomTabs(ctx, owner, tabs); err != nil {
			return err
		}
		ch.Tabs = tabs
	}
	if len(in.Privacy) > 0 {
		set, reset, err := ValidatePrivacyChanges(in.Privacy)
		if err != nil {
			return err
		}
		ch.PrivacySet, ch.PrivacyReset = set, reset
	}
	if in.FavoriteSceneIDs != nil {
		if err := s.checkFavoriteScenes(ctx, *in.FavoriteSceneIDs); err != nil {
			return err
		}
		ch.FavoriteSceneIDs = in.FavoriteSceneIDs
	}
	if in.FavoriteMarkerIDs != nil {
		if err := s.checkFavoriteMarkers(ctx, userID, *in.FavoriteMarkerIDs); err != nil {
			return err
		}
		ch.FavoriteMarkerIDs = in.FavoriteMarkerIDs
	}
	switch in.BannerType {
	case "":
	case data.ProfileBannerNone:
		ch.Banner = &data.ProfileBannerChange{Type: data.ProfileBannerNone}
	case data.ProfileBannerScene:
		if in.BannerSceneID == 0 {
			return newProfileValidationError("banner", "scene_id is required")
		}
		live, err := s.repo.LiveSceneIDs(ctx, []uint{in.BannerSceneID})
		if err != nil {
			return fmt.Errorf("failed to check the scene: %w", err)
		}
		if !live[in.BannerSceneID] {
			return newProfileValidationError("banner", fmt.Sprintf("scene %d does not exist", in.BannerSceneID))
		}
		id := in.BannerSceneID
		ch.Banner = &data.ProfileBannerChange{Type: data.ProfileBannerScene, SceneID: &id}
	default:
		return newProfileValidationError("banner", `the banner type must be "none" or "scene" (uploads use POST /profiles/me/banner)`)
	}
	ch.ClearAvatar = in.RemoveAvatar

	if err := s.repo.SaveEditor(ctx, userID, ch); err != nil {
		return fmt.Errorf("failed to save the profile: %w", err)
	}
	// After the commit: the files of a removed avatar or a replaced uploaded banner, and the
	// listeners of the privacy changes
	if ch.ClearAvatar {
		s.removeImages("avatars", userID, ProfileAvatarSizes)
	}
	if ch.Banner != nil {
		s.removeImages("banners", userID, ProfileBannerSizes)
	}
	if len(ch.PrivacySet) > 0 || len(ch.PrivacyReset) > 0 {
		s.privacy.notifyChange(userID, changedPrivacyItems(ch.PrivacySet, ch.PrivacyReset))
	}
	return nil
}
