package core

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand/v2"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"go.uber.org/zap"
	"gorm.io/gorm"

	"goonhub/internal/apperrors"
	"goonhub/internal/data"
	"goonhub/internal/tv"
)

// TV channels (docs/TV_CHANNELS.md): linear channels on air 24/7.
//   - A channel is a schedule, not a stream: which scene plays from when to when, generated ahead
//     (internal/tv) and stored, so that everyone sees the same thing at the same time and a change
//     of the library moves nothing. A viewer plays the normal scene stream at the live offset.
//   - The background work (tv_scheduler.go) extends the schedules and replaces the programmes
//     whose scene is gone. Nothing runs while the TV is off.
//   - A channel of the instance is seen by everyone holding tv:watch, or by some roles; a
//     personal channel by its owner only.

// TVChangedEvent tells the clients that the channels, their schedules or the settings changed.
// It carries no data: each client reads again what it may see.
const TVChangedEvent = "tv:changed"

const (
	tvNameMax        = 60
	tvDescriptionMax = 500
	tvMaxSlots       = 24
	// tvPersonalFirstNumber is the first number given to the personal channels, after those of
	// the instance
	tvPersonalFirstNumber = 900
	tvMaxNumber           = 9999
	// tvPoolMax is above any library: a pool is read whole
	tvPoolMax = 10_000_000
	// tvLogoSide is the size of the logos, in pixels
	tvLogoSide = 256
)

var (
	tvIconPattern  = regexp.MustCompile(`^heroicons:[a-z0-9-]{1,50}$`)
	tvColorPattern = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)
)

// TVWatchRecorder adds a watch to the history of a user (core.WatchHistoryService).
type TVWatchRecorder interface {
	RecordWatchKeepResume(userID, sceneID uint, duration int) error
}

// TVInvisibleChecker tells whether a user hides their presence (core.PresenceService).
type TVInvisibleChecker interface {
	Invisible(ctx context.Context, userID uint) (bool, error)
}

// TVServiceDeps are the dependencies of the TV.
type TVServiceDeps struct {
	Repo     data.TVRepository
	Search   SmartPlaylistSearcher
	Tags     ProfileTagResolver
	EventBus *EventBus
	History  TVWatchRecorder
	Presence TVInvisibleChecker
	// Live side (tv_live.go): who may get an event, names and avatars, the emotes of the server
	// (nil: emoji only)
	Access TVAccessResolver
	Users  TVUserCards
	Emotes EmoteLookup
	Logger *zap.Logger
}

// TVService manages the TV channels and their schedules.
type TVService struct {
	repo     data.TVRepository
	search   SmartPlaylistSearcher
	tags     ProfileTagResolver
	eventBus *EventBus
	history  TVWatchRecorder
	access   TVAccessResolver
	users    TVUserCards
	emotes   EmoteLookup
	logger   *zap.Logger
	now      func() time.Time
	// fileMissing tells whether a video is known not to exist (tests replace it)
	fileMissing func(path string) bool

	settingsMu sync.RWMutex
	settings   *TVSettings

	pools   tvPoolCache
	views   tvViewCache
	viewers *tvViewers
	live    *tvLive

	// State of the scheduler: when to try again the channels that could not be scheduled, the
	// scenes whose file is missing (until when they are left out) and the files seen lately
	stateMu   sync.Mutex
	retryAt   map[uint]time.Time
	excluded  map[uint]time.Time
	fileSeen  map[uint]time.Time
	lastPrune time.Time

	wake     chan struct{}
	stop     chan struct{}
	done     chan struct{}
	startOne sync.Once
	stopOne  sync.Once
}

// NewTVService creates the service; Start runs its background work.
func NewTVService(deps TVServiceDeps) *TVService {
	logger := deps.Logger
	if logger == nil {
		logger = zap.NewNop()
	}
	return &TVService{
		repo: deps.Repo, search: deps.Search, tags: deps.Tags, eventBus: deps.EventBus, history: deps.History,
		access: deps.Access, users: deps.Users, emotes: deps.Emotes, live: newTVLive(),
		logger: logger.With(zap.String("component", "tv")), now: time.Now, fileMissing: tvFileMissing,
		viewers: newTVViewers(deps.Presence),
		retryAt: map[uint]time.Time{}, excluded: map[uint]time.Time{}, fileSeen: map[uint]time.Time{},
		wake: make(chan struct{}, 1), stop: make(chan struct{}), done: make(chan struct{}),
	}
}

// changed forgets the cached views and tells the clients to read again.
func (s *TVService) changed() {
	s.views.clear()
	if s.eventBus != nil {
		s.eventBus.Publish(SceneEvent{Type: TVChangedEvent})
	}
}

// TVChannelInput is a channel sent by an editor. Nil fields keep their value (their default for
// a new channel); Number 0 takes the first free one.
type TVChannelInput struct {
	Name        *string
	Number      *int
	Description *string
	Icon        *string
	Color       *string
	Enabled     *bool
	// Live side of the channel, while the instance has it on
	ChatEnabled      *bool
	ReactionsEnabled *bool
	Audience         *string
	Roles            *[]string
	Rules            *data.TVRules
	Slots            *[]data.TVSlot
	Options          *data.TVChannelOptions
	// Seed of the random draws, given by a preview (another one makes another schedule)
	Seed *int64
}

// TVScope is whose channels an editor works on: those of the instance (Owner nil) or the
// personal ones of a user.
type TVScope struct {
	Owner *uint
}

func (scope TVScope) holds(ch *data.TVChannel) bool {
	if scope.Owner == nil {
		return ch.OwnerUserID == nil
	}
	return ch.OwnerUserID != nil && *ch.OwnerUserID == *scope.Owner
}

func (scope TVScope) firstNumber() int {
	if scope.Owner == nil {
		return 1
	}
	return tvPersonalFirstNumber
}

// checkScope refuses the personal channels while the instance does not allow them.
func (s *TVService) checkScope(scope TVScope) error {
	if scope.Owner == nil {
		return nil
	}
	cfg := s.Settings()
	if !cfg.Enabled {
		return apperrors.ErrTVDisabled
	}
	if !cfg.PersonalEnabled {
		return apperrors.NewForbiddenError("personal channels are turned off on this instance")
	}
	return nil
}

// applyTVInput puts the fields of an editor in a channel, checked.
func applyTVInput(ch *data.TVChannel, in TVChannelInput) error {
	fail := apperrors.NewValidationErrorWithField
	if in.Name != nil {
		ch.Name = strings.TrimSpace(*in.Name)
	}
	if ch.Name == "" || utf8.RuneCountInString(ch.Name) > tvNameMax {
		return fail("name", fmt.Sprintf("a channel needs a name of at most %d characters", tvNameMax))
	}
	if in.Description != nil {
		ch.Description = strings.TrimSpace(*in.Description)
		if utf8.RuneCountInString(ch.Description) > tvDescriptionMax {
			return fail("description", fmt.Sprintf("at most %d characters", tvDescriptionMax))
		}
	}
	if in.Number != nil {
		if *in.Number < 0 || *in.Number > tvMaxNumber {
			return fail("number", fmt.Sprintf("a channel number is between 1 and %d", tvMaxNumber))
		}
		if *in.Number > 0 {
			ch.Number = *in.Number
		}
	}
	if in.Icon != nil {
		if *in.Icon != "" && !tvIconPattern.MatchString(*in.Icon) {
			return fail("icon", "unknown icon")
		}
		ch.Icon = *in.Icon
	}
	if in.Color != nil {
		if *in.Color != "" && !tvColorPattern.MatchString(*in.Color) {
			return fail("color", "a color is #rrggbb")
		}
		ch.Color = strings.ToLower(*in.Color)
	}
	if in.Enabled != nil {
		ch.Enabled = *in.Enabled
	}
	if in.ChatEnabled != nil {
		ch.ChatEnabled = *in.ChatEnabled
	}
	if in.ReactionsEnabled != nil {
		ch.ReactionsEnabled = *in.ReactionsEnabled
	}
	if ch.OwnerUserID == nil {
		if in.Audience != nil {
			ch.Audience = *in.Audience
		}
		if in.Roles != nil {
			roles := slices.Clone(*in.Roles)
			slices.Sort(roles)
			ch.Roles = slices.Compact(roles)
		}
		switch {
		case ch.Audience == data.TVAudienceEveryone:
			ch.Roles = []string{}
		case ch.Audience != data.TVAudienceRoles:
			return fail("audience", "audience must be everyone or roles")
		case len(ch.Roles) == 0 && (in.Audience != nil || in.Roles != nil):
			return fail("roles", "choose at least one role")
		}
	}
	if in.Rules != nil {
		rules, err := validateTVRules(*in.Rules, "rules")
		if err != nil {
			return err
		}
		ch.Rules = rules
	}
	if in.Slots != nil {
		slots, err := validateTVSlots(*in.Slots)
		if err != nil {
			return err
		}
		ch.Slots = slots
	}
	if in.Options != nil {
		if err := validateTVOptions(*in.Options); err != nil {
			return err
		}
		ch.Options = *in.Options
	}
	if in.Seed != nil {
		if *in.Seed <= 0 || *in.Seed >= 1<<53 {
			return fail("seed", "invalid seed")
		}
		ch.Seed = *in.Seed
	}
	return nil
}

func validateTVSlots(slots []data.TVSlot) (data.TVSlots, error) {
	fail := apperrors.NewValidationErrorWithField
	if len(slots) > tvMaxSlots {
		return nil, fail("slots", fmt.Sprintf("at most %d time slots", tvMaxSlots))
	}
	out := make(data.TVSlots, 0, len(slots))
	for i, slot := range slots {
		field := fmt.Sprintf("slots[%d]", i)
		slot.Name = strings.TrimSpace(slot.Name)
		if utf8.RuneCountInString(slot.Name) > tvNameMax {
			return nil, fail(field+".name", fmt.Sprintf("at most %d characters", tvNameMax))
		}
		slot.Days = slices.Clone(slot.Days)
		slices.Sort(slot.Days)
		slot.Days = slices.Compact(slot.Days)
		if len(slot.Days) == 0 || slot.Days[0] < 0 || slot.Days[len(slot.Days)-1] > 6 {
			return nil, fail(field+".days", "choose at least one day of the week")
		}
		for name, clock := range map[string]string{"start": slot.Start, "end": slot.End} {
			if _, err := tv.ParseClock(clock); err != nil {
				return nil, fail(field+"."+name, err.Error())
			}
		}
		rules, err := validateTVRules(slot.Rules, field+".rules")
		if err != nil {
			return nil, err
		}
		slot.Rules = rules
		out = append(out, slot)
	}
	return out, nil
}

func validateTVOptions(o data.TVChannelOptions) error {
	for _, f := range []struct {
		field  string
		value  *int
		bounds tvBounds
	}{
		{"options.min_duration", o.MinDuration, tvDurationBounds},
		{"options.max_duration", o.MaxDuration, tvDurationBounds},
		{"options.repeat_hours", o.RepeatHours, tvRepeatBounds},
		{"options.gap_seconds", o.GapSeconds, tvGapBounds},
	} {
		if f.value != nil {
			if err := f.bounds.check(f.field, *f.value); err != nil {
				return err
			}
		}
	}
	if o.ShortMode != nil && !validTVShortMode(*o.ShortMode) {
		return apperrors.NewValidationErrorWithField("options.short_mode", "short_mode must be mix, block or skip")
	}
	return nil
}

// tvScheduleKey changes when a channel no longer airs the same things.
func tvScheduleKey(ch *data.TVChannel) []byte {
	key, _ := json.Marshal([]any{ch.Rules, ch.Slots, ch.Options, ch.Seed})
	return key
}

func newTVSeed() int64 { return rand.Int64N(1<<53-1) + 1 }

// tvRepoError maps the errors of the repository.
func (s *TVService) tvRepoError(err error, scope TVScope) error {
	switch {
	case errors.Is(err, gorm.ErrRecordNotFound):
		return apperrors.ErrTVChannelNotFound
	case errors.Is(err, data.ErrTVNumberTaken):
		return apperrors.ErrTVNumberTaken
	case errors.Is(err, data.ErrTVChannelLimit):
		return apperrors.ErrTVChannelLimit(s.maxChannels(scope))
	}
	return err
}

func (s *TVService) maxChannels(scope TVScope) int {
	if scope.Owner == nil {
		return s.Settings().MaxChannels
	}
	return s.Settings().MaxPersonalPerUser
}

// Channels returns the channels of a scope, off ones included.
func (s *TVService) Channels(scope TVScope) ([]data.TVChannel, error) {
	if err := s.checkScope(scope); err != nil {
		return nil, err
	}
	return s.repo.ListChannels(scope.Owner)
}

// Channel returns a channel of a scope.
func (s *TVService) Channel(scope TVScope, id uint) (*data.TVChannel, error) {
	if err := s.checkScope(scope); err != nil {
		return nil, err
	}
	ch, err := s.repo.GetChannel(id)
	if err != nil {
		return nil, s.tvRepoError(err, scope)
	}
	if !scope.holds(ch) {
		return nil, apperrors.ErrTVChannelNotFound
	}
	return ch, nil
}

// checkRoles refuses the roles that do not exist.
func (s *TVService) checkRoles(roles *[]string) error {
	if roles == nil || len(*roles) == 0 {
		return nil
	}
	known, err := s.repo.RoleNames()
	if err != nil {
		return fmt.Errorf("failed to list the roles: %w", err)
	}
	for _, role := range *roles {
		if !slices.Contains(known, role) {
			return apperrors.NewValidationErrorWithField("roles", fmt.Sprintf("unknown role %q", role))
		}
	}
	return nil
}

// CreateChannel adds a channel to a scope and makes its schedule.
func (s *TVService) CreateChannel(ctx context.Context, scope TVScope, userID uint, in TVChannelInput) (*data.TVChannel, error) {
	if err := s.checkScope(scope); err != nil {
		return nil, err
	}
	if in.Rules == nil {
		in.Rules = &data.TVRules{}
	}
	ch := &data.TVChannel{OwnerUserID: scope.Owner, Enabled: true, ChatEnabled: true, ReactionsEnabled: true, Audience: data.TVAudienceEveryone, Roles: []string{}, Slots: data.TVSlots{}, Seed: newTVSeed(), Outdated: true}
	if userID != 0 {
		ch.CreatedBy = &userID
	}
	if err := s.checkRoles(in.Roles); err != nil {
		return nil, err
	}
	if err := applyTVInput(ch, in); err != nil {
		return nil, err
	}
	if err := s.repo.CreateChannel(ch, s.maxChannels(scope), scope.firstNumber()); err != nil {
		return nil, s.tvRepoError(err, scope)
	}
	return s.saved(ctx, ch), nil
}

// saved makes the schedule of a channel just written when it has to be, and tells the clients.
// A schedule that fails does not undo the change: the channel says why (ScheduleError) and the
// background work tries again. While the channel or the TV is off, it waits (Outdated).
func (s *TVService) saved(ctx context.Context, ch *data.TVChannel) *data.TVChannel {
	s.forgetRetry(ch.ID)
	if ch.Outdated && ch.Enabled && s.Settings().Enabled {
		if err := s.rebuild(ctx, ch); err != nil {
			s.logger.Warn("Failed to make the schedule of a channel", zap.Uint("channel_id", ch.ID), zap.Error(err))
		}
	}
	s.Wake() // turned on again, its schedule may have run out
	s.changed()
	if fresh, err := s.repo.GetChannel(ch.ID); err == nil {
		return fresh
	}
	return ch
}

// UpdateChannel changes a channel; its schedule is made again after the programme on air when
// what it airs changed.
func (s *TVService) UpdateChannel(ctx context.Context, scope TVScope, id uint, in TVChannelInput) (*data.TVChannel, error) {
	if err := s.checkScope(scope); err != nil {
		return nil, err
	}
	if err := s.checkRoles(in.Roles); err != nil {
		return nil, err
	}
	ch, err := s.repo.UpdateChannel(id, func(ch *data.TVChannel) error {
		if !scope.holds(ch) {
			return apperrors.ErrTVChannelNotFound
		}
		before := tvScheduleKey(ch)
		if err := applyTVInput(ch, in); err != nil {
			return err
		}
		ch.Outdated = ch.Outdated || !bytes.Equal(before, tvScheduleKey(ch))
		return nil
	})
	if err != nil {
		return nil, s.tvRepoError(err, scope)
	}
	return s.saved(ctx, ch), nil
}

// DuplicateChannel copies a channel (without its logo and schedule) at the end of the list; the
// copy is off, so that it can be changed first.
func (s *TVService) DuplicateChannel(ctx context.Context, scope TVScope, id, userID uint) (*data.TVChannel, error) {
	source, err := s.Channel(scope, id)
	if err != nil {
		return nil, err
	}
	name := []rune(source.Name)
	const suffix = " (copy)"
	if len(name) > tvNameMax-len(suffix) {
		name = name[:tvNameMax-len(suffix)]
	}
	ch := *source
	ch.ID, ch.Number, ch.Position, ch.Name = 0, 0, 0, string(name)+suffix
	ch.Outdated = true
	ch.Enabled, ch.Seed, ch.ScheduleError, ch.GeneratedAt, ch.LogoUpdatedAt, ch.CreatedBy = false, newTVSeed(), "", nil, nil, nil
	if userID != 0 {
		ch.CreatedBy = &userID
	}
	if err := s.repo.CreateChannel(&ch, s.maxChannels(scope), scope.firstNumber()); err != nil {
		return nil, s.tvRepoError(err, scope)
	}
	return s.saved(ctx, &ch), nil
}

// DeleteChannel deletes a channel and its schedule (no video is touched).
func (s *TVService) DeleteChannel(scope TVScope, id uint) (*data.TVChannel, error) {
	ch, err := s.Channel(scope, id)
	if err != nil {
		return nil, err
	}
	if _, err := s.repo.DeleteChannel(id); err != nil {
		return nil, fmt.Errorf("failed to delete the channel: %w", err)
	}
	s.changed()
	return ch, nil
}

// ReorderChannels gives the channels of a scope the order of ids; renumber also numbers them
// one after the other in that order.
func (s *TVService) ReorderChannels(scope TVScope, ids []uint, renumber bool) ([]data.TVChannel, error) {
	if err := s.checkScope(scope); err != nil {
		return nil, err
	}
	if len(ids) == 0 {
		return nil, apperrors.NewValidationErrorWithField("ids", "give the channels in order")
	}
	if err := s.repo.ReorderChannels(scope.Owner, ids, renumber, scope.firstNumber()); err != nil {
		return nil, s.tvRepoError(err, scope)
	}
	s.changed()
	return s.repo.ListChannels(scope.Owner)
}

// SetLogo stores an uploaded logo: re-encoded to a small square JPEG.
func (s *TVService) SetLogo(scope TVScope, id uint, upload []byte) (*data.TVChannel, error) {
	if _, err := s.Channel(scope, id); err != nil {
		return nil, err
	}
	images, err := ProcessProfileImage(bytes.NewReader(upload), ProfileImageLimits{MaxBytes: TVLogoMaxBytes, MaxPixels: 40_000_000},
		ProfileImageCrop{}, []ProfileImageSize{{Name: "logo", Width: tvLogoSide, Height: tvLogoSide}})
	if err != nil {
		return nil, err
	}
	if err := s.repo.SetLogo(id, images["logo"]); err != nil {
		return nil, fmt.Errorf("failed to save the logo: %w", err)
	}
	s.changed()
	return s.Channel(scope, id)
}

// TVLogoMaxBytes bounds the upload of a logo.
const TVLogoMaxBytes = 5 << 20

// DeleteLogo removes the logo of a channel.
func (s *TVService) DeleteLogo(scope TVScope, id uint) (*data.TVChannel, error) {
	if _, err := s.Channel(scope, id); err != nil {
		return nil, err
	}
	if err := s.repo.DeleteLogo(id); err != nil {
		return nil, fmt.Errorf("failed to delete the logo: %w", err)
	}
	s.changed()
	return s.Channel(scope, id)
}

// Logo returns the logo of a channel the viewer may watch or edit.
func (s *TVService) Logo(viewer *UserAccess, id uint) ([]byte, time.Time, error) {
	ch, err := s.repo.GetChannel(id)
	if err != nil {
		return nil, time.Time{}, s.tvRepoError(err, TVScope{})
	}
	manages := ch.OwnerUserID == nil && viewer.Has(PermTVManageChannels)
	if !manages && !s.mayWatch(ch, viewer) {
		return nil, time.Time{}, apperrors.ErrTVChannelNotFound
	}
	image, updated, err := s.repo.Logo(id)
	if err != nil {
		return nil, time.Time{}, s.tvRepoError(err, TVScope{})
	}
	return image, updated, nil
}

// mayWatch tells whether a channel is on the TV of a user.
func (s *TVService) mayWatch(ch *data.TVChannel, viewer *UserAccess) bool {
	cfg := s.Settings()
	if viewer == nil || !cfg.Enabled || !ch.Enabled {
		return false
	}
	if ch.OwnerUserID != nil {
		return cfg.PersonalEnabled && *ch.OwnerUserID == viewer.UserID && viewer.Has(PermTVPersonal)
	}
	return viewer.Superuser || ch.Audience == data.TVAudienceEveryone || slices.Contains(ch.Roles, viewer.Role)
}

// RoleNames lists the roles a channel may be for.
func (s *TVService) RoleNames() ([]string, error) { return s.repo.RoleNames() }
