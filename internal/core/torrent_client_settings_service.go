package core

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"goonhub/internal/apperrors"
	"goonhub/internal/infrastructure/qbittorrent"

	"go.uber.org/zap"
)

// torrentLockedPreferences cannot be changed from GoonHub: they would cut GoonHub's own
// connection to the WebUI.
var torrentLockedPreferences = map[string]bool{
	"web_ui_username": true, "web_ui_password": true, "web_ui_port": true, "web_ui_address": true,
	"use_https": true, "web_ui_https_cert_path": true, "web_ui_https_key_path": true,
	"bypass_local_auth": true, "bypass_auth_subnet_whitelist_enabled": true,
	"bypass_auth_subnet_whitelist": true, "web_ui_host_header_validation_enabled": true,
	"web_ui_domain_list": true, "web_ui_csrf_protection_enabled": true,
	"web_ui_clickjacking_protection_enabled": true, "web_ui_secure_cookie_enabled": true,
	"web_ui_max_auth_fail_count": true, "web_ui_ban_duration": true, "web_ui_session_timeout": true,
	"alternative_webui_enabled": true, "alternative_webui_path": true, "web_ui_reverse_proxy_enabled": true,
	"web_ui_reverse_proxies_list": true, "web_ui_use_custom_http_headers_enabled": true,
	"web_ui_custom_http_headers": true, "web_ui_api_key": true,
}

// torrentRelocationPreferences make qBittorrent move the files of the torrents in automatic
// management mode when the paths they depend on change.
var torrentRelocationPreferences = []string{"torrent_changed_tmm_enabled", "save_path_changed_tmm_enabled", "category_changed_tmm_enabled"}

// torrentPathPreferences are the paths whose change relocates automatic torrents.
var torrentPathPreferences = map[string]bool{"save_path": true, "temp_path": true, "temp_path_enabled": true, "use_subcategories": true}

// isSecretPreference reports a preference holding a secret (never sent back).
func isSecretPreference(key string) bool {
	k := strings.ToLower(key)
	return strings.Contains(k, "password") || strings.Contains(k, "api_key") || strings.Contains(k, "secret") || strings.HasSuffix(k, "_token")
}

// deletesContent reports a share limit action that deletes the files ("Remove torrent and its
// files": max_ratio_act 3, or RemoveWithContent in the string forms of newer versions).
func deletesContent(key string, value any) bool {
	k := strings.ToLower(key)
	if !strings.Contains(k, "ratio_act") && !strings.Contains(k, "limit_action") {
		return false
	}
	switch v := value.(type) {
	case float64:
		return v == 3
	case string:
		return strings.EqualFold(v, "RemoveWithContent") || v == "3"
	}
	return false
}

// TorrentPreferences is GET /admin/torrents/preferences.
type TorrentPreferences struct {
	Preferences map[string]json.RawMessage `json:"preferences"`
	// Secret keys exist but are write-only; Locked keys cannot be changed from GoonHub
	SecretKeys []string `json:"secret_keys"`
	LockedKeys []string `json:"locked_keys"`
}

// TorrentClientSettingsService reads and changes the qBittorrent preferences, categories and
// tags, refusing what could move files (docs/TORRENTS.md, "Safety rules").
type TorrentClientSettingsService struct {
	integration *TorrentIntegration
	logger      *zap.Logger
}

// NewTorrentClientSettingsService creates the service.
func NewTorrentClientSettingsService(integration *TorrentIntegration, logger *zap.Logger) *TorrentClientSettingsService {
	if logger == nil {
		logger = zap.NewNop()
	}
	return &TorrentClientSettingsService{integration: integration, logger: logger.With(zap.String("component", "torrent_client_settings"))}
}

// Preferences returns the qBittorrent preferences, secrets removed.
func (s *TorrentClientSettingsService) Preferences(ctx context.Context) (*TorrentPreferences, error) {
	client, err := s.integration.Client()
	if err != nil {
		return nil, err
	}
	prefs, err := client.Preferences(ctx)
	if err != nil {
		return nil, mapClientError(err)
	}
	out := &TorrentPreferences{Preferences: map[string]json.RawMessage{}, SecretKeys: []string{}, LockedKeys: []string{}}
	for k, v := range prefs {
		if isSecretPreference(k) {
			out.SecretKeys = append(out.SecretKeys, k)
			continue
		}
		out.Preferences[k] = v
		if torrentLockedPreferences[k] {
			out.LockedKeys = append(out.LockedKeys, k)
		}
	}
	sort.Strings(out.SecretKeys)
	sort.Strings(out.LockedKeys)
	return out, nil
}

// SetPreferences changes preferences. Only keys qBittorrent reports are accepted; locked keys
// are refused; turning on a relocation option, or changing a default path while it would
// relocate torrents in automatic management mode, is refused. A secret key may be written
// (never read back).
func (s *TorrentClientSettingsService) SetPreferences(ctx context.Context, userID uint, changes map[string]json.RawMessage) error {
	client, err := s.integration.Client()
	if err != nil {
		return err
	}
	if len(changes) == 0 {
		return apperrors.NewValidationError("no preference given")
	}
	current, err := client.Preferences(ctx)
	if err != nil {
		return mapClientError(err)
	}
	values := make(map[string]any, len(changes))
	for k, raw := range changes {
		if _, known := current[k]; !known {
			return apperrors.NewValidationErrorWithField(k, "unknown qBittorrent preference")
		}
		if torrentLockedPreferences[k] {
			return apperrors.NewValidationErrorWithField(k, "this preference cannot be changed from GoonHub (it would cut its connection)")
		}
		var v any
		if err := json.Unmarshal(raw, &v); err != nil {
			return apperrors.NewValidationErrorWithField(k, "invalid value")
		}
		if v == nil {
			return apperrors.NewValidationErrorWithField(k, "invalid value")
		}
		values[k] = v
	}
	for k, v := range values {
		if deletesContent(k, v) {
			return apperrors.ErrTorrentUnsafe(fmt.Sprintf("%s: qBittorrent would delete the files of torrents reaching their share limit; GoonHub never sets it", k))
		}
	}
	for _, k := range torrentRelocationPreferences {
		if b, ok := values[k].(bool); ok && b {
			return apperrors.ErrTorrentUnsafe(fmt.Sprintf("%s would make qBittorrent move files: GoonHub never turns it on", k))
		}
	}
	if s.changesRelocatingPaths(current, values) {
		return apperrors.ErrTorrentUnsafe("changing the default paths would make qBittorrent move the files of torrents in automatic management mode: turn the relocation options off first")
	}
	if err := client.SetPreferences(ctx, values); err != nil {
		return mapClientError(err)
	}
	keys := make([]string, 0, len(values))
	for k := range values {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	s.logger.Info("qBittorrent preferences changed", zap.Uint("user_id", userID), zap.Strings("keys", keys))
	return nil
}

// changesRelocatingPaths reports a change of a default path while a relocation option is on
// (current values) and torrents in automatic management mode exist.
func (s *TorrentClientSettingsService) changesRelocatingPaths(current map[string]json.RawMessage, values map[string]any) bool {
	changed := false
	for k, v := range values {
		if !torrentPathPreferences[k] {
			continue
		}
		var cur any
		_ = json.Unmarshal(current[k], &cur)
		if fmt.Sprint(cur) != fmt.Sprint(v) {
			changed = true
		}
	}
	if !changed {
		return false
	}
	relocating := false
	for _, k := range torrentRelocationPreferences {
		var b bool
		if json.Unmarshal(current[k], &b) == nil && b {
			relocating = true
		}
	}
	if !relocating {
		return false
	}
	for _, t := range s.integration.Snapshot().Torrents {
		if t.Info.AutoTMM {
			return true
		}
	}
	return false
}

// Categories returns the qBittorrent categories (live).
func (s *TorrentClientSettingsService) Categories(ctx context.Context) ([]qbittorrent.Category, error) {
	client, err := s.integration.Client()
	if err != nil {
		return nil, err
	}
	cats, err := client.Categories(ctx)
	if err != nil {
		return nil, mapClientError(err)
	}
	return sortedCategories(cats), nil
}

// autoTMMInCategories returns the live torrents in automatic management mode in the
// categories.
func (s *TorrentClientSettingsService) autoTMMInCategories(names map[string]bool) []*LiveTorrent {
	var out []*LiveTorrent
	for _, t := range s.integration.Snapshot().Torrents {
		if t.Info.AutoTMM && names[t.Info.Category] {
			out = append(out, t)
		}
	}
	return out
}

// CreateCategory creates a category (its save path only applies to torrents in automatic
// management mode; GoonHub adds torrents with an explicit save path).
func (s *TorrentClientSettingsService) CreateCategory(ctx context.Context, name, savePath string) error {
	client, err := s.integration.Client()
	if err != nil {
		return err
	}
	name = strings.TrimSpace(name)
	if err := validateCategoryName(name, false); err != nil {
		return err
	}
	if err := client.CreateCategory(ctx, name, strings.TrimSpace(savePath)); err != nil {
		return mapClientError(err)
	}
	s.integration.RequestSync()
	return nil
}

// EditCategory changes the save path of a category; refused when torrents in automatic
// management mode use it (qBittorrent would move them).
func (s *TorrentClientSettingsService) EditCategory(ctx context.Context, name, savePath string) error {
	client, err := s.integration.Client()
	if err != nil {
		return err
	}
	if err := validateCategoryName(name, false); err != nil {
		return err
	}
	if err := refuseAutoTMM(s.autoTMMInCategories(map[string]bool{name: true}), "changing the category path"); err != nil {
		return err
	}
	if err := client.EditCategory(ctx, name, strings.TrimSpace(savePath)); err != nil {
		return mapClientError(err)
	}
	s.integration.RequestSync()
	return nil
}

// RemoveCategories removes categories; refused when torrents in automatic management mode use
// them.
func (s *TorrentClientSettingsService) RemoveCategories(ctx context.Context, names []string) error {
	client, err := s.integration.Client()
	if err != nil {
		return err
	}
	if len(names) == 0 {
		return apperrors.NewValidationErrorWithField("names", "no category given")
	}
	set := map[string]bool{}
	for _, n := range names {
		set[n] = true
	}
	if err := refuseAutoTMM(s.autoTMMInCategories(set), "removing the category"); err != nil {
		return err
	}
	if err := client.RemoveCategories(ctx, names); err != nil {
		return mapClientError(err)
	}
	s.integration.RequestSync()
	return nil
}

// Tags returns the qBittorrent tags (live).
func (s *TorrentClientSettingsService) Tags(ctx context.Context) ([]string, error) {
	client, err := s.integration.Client()
	if err != nil {
		return nil, err
	}
	tags, err := client.Tags(ctx)
	if err != nil {
		return nil, mapClientError(err)
	}
	sort.Strings(tags)
	return tags, nil
}

// CreateTags creates tags.
func (s *TorrentClientSettingsService) CreateTags(ctx context.Context, tags []string) error {
	client, err := s.integration.Client()
	if err != nil {
		return err
	}
	tags, err = cleanTags(tags)
	if err != nil {
		return err
	}
	if len(tags) == 0 {
		return apperrors.NewValidationErrorWithField("tags", "no tag given")
	}
	if err := client.CreateTags(ctx, tags); err != nil {
		return mapClientError(err)
	}
	s.integration.RequestSync()
	return nil
}

// DeleteTags deletes tags (removed from every torrent; no file is touched).
func (s *TorrentClientSettingsService) DeleteTags(ctx context.Context, tags []string) error {
	client, err := s.integration.Client()
	if err != nil {
		return err
	}
	tags, err = cleanTags(tags)
	if err != nil {
		return err
	}
	if len(tags) == 0 {
		return apperrors.NewValidationErrorWithField("tags", "no tag given")
	}
	if err := client.DeleteTags(ctx, tags); err != nil {
		return mapClientError(err)
	}
	s.integration.RequestSync()
	return nil
}
