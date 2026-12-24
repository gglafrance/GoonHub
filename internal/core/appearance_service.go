package core

import (
	"sync"

	"goonhub/internal/apperrors"
	"goonhub/internal/data"

	"go.uber.org/zap"
)

const (
	// AppearanceDefaultEvent is broadcast when an admin changes the instance default appearance
	// (data: theme, accent_color): the open tabs following it re-theme.
	AppearanceDefaultEvent = "appearance:default"
	// AppearanceChangedEvent tells the other tabs and devices of a user that their theme or
	// accent changed (personal, PublishToUser, no data: the client reads GET /settings/appearance).
	AppearanceChangedEvent = "settings:appearance"
)

// AppearanceDefault is the instance default theme and accent color.
type AppearanceDefault struct {
	Theme       string `json:"theme"`
	AccentColor string `json:"accent_color"`
}

// BuiltinAppearanceDefault is the instance default before an admin sets one (Deep Space, Lava).
func BuiltinAppearanceDefault() AppearanceDefault {
	return AppearanceDefault{Theme: DefaultAppearanceTheme, AccentColor: DefaultAccentColor}
}

// AppearanceService holds the instance default appearance and resolves the appearance of each
// user (docs/THEMES.md). The default is read on every settings load: it is kept in memory and
// only changes through SetDefault.
type AppearanceService struct {
	repo     data.InstanceAppearanceRepository
	eventBus *EventBus
	logger   *zap.Logger

	mu     sync.Mutex
	cached *AppearanceDefault
}

func NewAppearanceService(repo data.InstanceAppearanceRepository, eventBus *EventBus, logger *zap.Logger) *AppearanceService {
	return &AppearanceService{repo: repo, eventBus: eventBus, logger: logger}
}

// Default returns the instance default (the built-in one when no row is stored; a stored theme
// that no longer exists gives the built-in theme).
func (s *AppearanceService) Default() (AppearanceDefault, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cached != nil {
		return *s.cached, nil
	}
	row, err := s.repo.Get()
	if err != nil {
		return AppearanceDefault{}, apperrors.NewInternalError("failed to read the default appearance", err)
	}
	def := BuiltinAppearanceDefault()
	if row != nil {
		if IsAppearanceTheme(row.Theme) {
			def.Theme = row.Theme
		}
		if c, ok := NormalizeAccentColor(row.AccentColor); ok {
			def.AccentColor = c
		}
	}
	s.cached = &def
	return def, nil
}

// SetDefault validates and stores the instance default, then tells the open tabs.
func (s *AppearanceService) SetDefault(theme, accentColor string, actorID uint) (AppearanceDefault, error) {
	if !IsAppearanceTheme(theme) {
		return AppearanceDefault{}, apperrors.NewValidationErrorWithField("theme", "unknown theme")
	}
	accent, ok := NormalizeAccentColor(accentColor)
	if !ok {
		return AppearanceDefault{}, apperrors.NewValidationErrorWithField("accent_color", "accent color must be #rrggbb")
	}
	var by *uint
	if actorID != 0 {
		by = &actorID
	}

	s.mu.Lock()
	err := s.repo.Save(theme, accent, by)
	// cleared also on error: the row may have been written
	s.cached = nil
	s.mu.Unlock()
	if err != nil {
		return AppearanceDefault{}, apperrors.NewInternalError("failed to save the default appearance", err)
	}

	def := AppearanceDefault{Theme: theme, AccentColor: accent}
	if s.eventBus != nil {
		s.eventBus.Publish(SceneEvent{Type: AppearanceDefaultEvent, Data: map[string]any{
			"theme":        def.Theme,
			"accent_color": def.AccentColor,
		}})
	}
	if s.logger != nil {
		s.logger.Info("instance default appearance changed",
			zap.String("theme", def.Theme), zap.String("accent_color", def.AccentColor), zap.Uint("by", actorID))
	}
	return def, nil
}

// View returns the appearance a user gets from their stored choice and permissions.
func (s *AppearanceService) View(settings *data.UserSettings, access *UserAccess) (*data.AppearanceView, error) {
	def, err := s.Default()
	if err != nil {
		return nil, err
	}
	theme, accent := "", ""
	if settings != nil {
		theme, accent = settings.Theme, settings.AccentColor
	}
	return ResolveAppearance(theme, accent, def, access), nil
}

// NotifyUserChanged tells the other tabs and devices of the user that their appearance changed.
func (s *AppearanceService) NotifyUserChanged(userID uint) {
	if s.eventBus != nil {
		s.eventBus.PublishToUser(userID, SceneEvent{Type: AppearanceChangedEvent})
	}
}

// ResolveAppearance is the theme and accent a user gets: their stored choice when they may
// customize (appearance:customize; a color outside the presets also needs
// appearance:custom_accent) and it is valid, else the instance default. Theme and accent fall
// back independently.
func ResolveAppearance(theme, accentColor string, def AppearanceDefault, access *UserAccess) *data.AppearanceView {
	view := &data.AppearanceView{
		Theme:              def.Theme,
		AccentColor:        def.AccentColor,
		DefaultTheme:       def.Theme,
		DefaultAccentColor: def.AccentColor,
	}
	if !access.Has(PermAppearanceCustomize) {
		return view
	}
	if IsAppearanceTheme(theme) {
		view.Theme = theme
	}
	if c, ok := NormalizeAccentColor(accentColor); ok && accentColor != "" {
		if IsAccentPreset(c) || access.Has(PermAppearanceCustomAccent) {
			view.AccentColor = c
		}
	}
	return view
}

// CheckAppearanceChange refuses a settings change of the theme or accent (nil: not changed)
// the user may not make: any change needs appearance:customize ("" included: going back to the
// default is a change of one's appearance too), a color outside the presets also needs
// appearance:custom_accent. Malformed values are left to WithTheme / WithAccentColor.
func CheckAppearanceChange(theme, accentColor *string, access *UserAccess) error {
	if theme == nil && accentColor == nil {
		return nil
	}
	if !access.Has(PermAppearanceCustomize) {
		return apperrors.NewForbiddenError("changing the theme or accent color needs the appearance:customize permission")
	}
	if accentColor != nil && *accentColor != "" {
		if c, ok := NormalizeAccentColor(*accentColor); ok && !IsAccentPreset(c) && !access.Has(PermAppearanceCustomAccent) {
			return apperrors.NewForbiddenError("a custom accent color needs the appearance:custom_accent permission")
		}
	}
	return nil
}

// WithTheme sets the theme: a known theme id, or "" to follow the instance default.
func WithTheme(theme string) SettingsOption {
	return func(settings *data.UserSettings) error {
		if theme != "" && !IsAppearanceTheme(theme) {
			return apperrors.NewValidationErrorWithField("theme", "unknown theme")
		}
		settings.Theme = theme
		return nil
	}
}

// WithAccentColor sets the accent color: "#rrggbb" (stored in lower case), or "" to follow the
// instance default.
func WithAccentColor(color string) SettingsOption {
	return func(settings *data.UserSettings) error {
		if color == "" {
			settings.AccentColor = ""
			return nil
		}
		c, ok := NormalizeAccentColor(color)
		if !ok {
			return apperrors.NewValidationErrorWithField("accent_color", "accent color must be #rrggbb")
		}
		settings.AccentColor = c
		return nil
	}
}

// WithAppearance sets the theme and accent color when given (nil keeps the current value), with
// the rules of WithTheme and WithAccentColor.
func WithAppearance(theme, accentColor *string) SettingsOption {
	return func(settings *data.UserSettings) error {
		if theme != nil {
			if err := WithTheme(*theme)(settings); err != nil {
				return err
			}
		}
		if accentColor != nil {
			if err := WithAccentColor(*accentColor)(settings); err != nil {
				return err
			}
		}
		return nil
	}
}
