package core

import (
	"context"
	"fmt"
	"net/url"
	"path"
	"strings"
	"time"

	"goonhub/internal/apperrors"
	"goonhub/internal/data"
	"goonhub/internal/infrastructure/qbittorrent"

	"go.uber.org/zap"
)

// Bounds of the integration settings.
const (
	TorrentPollMinMs        = 500
	TorrentPollMaxMs        = 60000
	torrentMaxPathMappings  = 32
	torrentMaxCategoryRunes = 100
)

// TorrentSettingsView is the integration settings as answered by the API: the password is
// never sent, only whether one is stored (or given by GOONHUB_QBITTORRENT_PASSWORD).
type TorrentSettingsView struct {
	Enabled              bool                          `json:"enabled"`
	BaseURL              string                        `json:"base_url"`
	Username             string                        `json:"username"`
	HasPassword          bool                          `json:"has_password"`
	PasswordFromEnv      bool                          `json:"password_from_env"`
	PollIntervalMs       int                           `json:"poll_interval_ms"`
	DefaultCategory      string                        `json:"default_category"`
	DefaultStoragePathID *uint                         `json:"default_storage_path_id"`
	PathMappings         []data.QBittorrentPathMapping `json:"path_mappings"`
	UpdatedAt            time.Time                     `json:"updated_at"`
}

// TorrentSettingsUpdate is PUT /admin/torrents/settings. Password: nil keeps the stored one,
// "" with ClearPassword removes it.
type TorrentSettingsUpdate struct {
	Enabled              bool                          `json:"enabled"`
	BaseURL              string                        `json:"base_url"`
	Username             string                        `json:"username"`
	Password             *string                       `json:"password"`
	ClearPassword        bool                          `json:"clear_password"`
	PollIntervalMs       int                           `json:"poll_interval_ms"`
	DefaultCategory      string                        `json:"default_category"`
	DefaultStoragePathID *uint                         `json:"default_storage_path_id"`
	PathMappings         []data.QBittorrentPathMapping `json:"path_mappings"`
}

// TorrentConnectionRequest is POST /admin/torrents/settings/test: the values of the form
// (an empty password uses the stored one).
type TorrentConnectionRequest struct {
	BaseURL  string `json:"base_url"`
	Username string `json:"username"`
	Password string `json:"password"`
}

// TorrentSettingsService reads and changes the integration settings and applies them at once
// (TorrentIntegration.Reload).
type TorrentSettingsService struct {
	repo            data.QBittorrentSettingsRepository
	storagePathRepo data.StoragePathRepository
	integration     *TorrentIntegration
	logger          *zap.Logger
}

// NewTorrentSettingsService creates the service.
func NewTorrentSettingsService(repo data.QBittorrentSettingsRepository, storagePathRepo data.StoragePathRepository, integration *TorrentIntegration, logger *zap.Logger) *TorrentSettingsService {
	if logger == nil {
		logger = zap.NewNop()
	}
	return &TorrentSettingsService{repo: repo, storagePathRepo: storagePathRepo, integration: integration, logger: logger.With(zap.String("component", "torrent_settings"))}
}

// Get returns the settings without the password.
func (s *TorrentSettingsService) Get() (*TorrentSettingsView, error) {
	row, err := s.repo.Get()
	if err != nil {
		return nil, apperrors.NewInternalError("failed to read the torrent settings", err)
	}
	if row == nil {
		row = &data.QBittorrentSettings{PollIntervalMs: 2000, DefaultCategory: "goonhub"}
	}
	return s.view(row), nil
}

func (s *TorrentSettingsService) view(row *data.QBittorrentSettings) *TorrentSettingsView {
	mappings := []data.QBittorrentPathMapping(row.PathMappings)
	if mappings == nil {
		mappings = []data.QBittorrentPathMapping{}
	}
	return &TorrentSettingsView{
		Enabled: row.Enabled, BaseURL: row.BaseURL, Username: row.Username,
		HasPassword: row.Password != "" || s.integration.PasswordFromEnv(), PasswordFromEnv: s.integration.PasswordFromEnv(),
		PollIntervalMs: row.PollIntervalMs, DefaultCategory: row.DefaultCategory,
		DefaultStoragePathID: row.DefaultStoragePathID, PathMappings: mappings, UpdatedAt: row.UpdatedAt,
	}
}

// Update validates and stores the settings, then applies them (starts or stops the sync).
func (s *TorrentSettingsService) Update(actorID uint, req TorrentSettingsUpdate) (*TorrentSettingsView, error) {
	current, err := s.repo.Get()
	if err != nil {
		return nil, apperrors.NewInternalError("failed to read the torrent settings", err)
	}
	if current == nil {
		current = &data.QBittorrentSettings{}
	}
	baseURL, err := NormalizeQBittorrentURL(req.BaseURL)
	if err != nil {
		return nil, err
	}
	if req.Enabled && baseURL == "" {
		return nil, apperrors.NewValidationErrorWithField("base_url", "the WebUI URL is required to enable the integration")
	}
	username := strings.TrimSpace(req.Username)
	if len(username) > 255 {
		return nil, apperrors.NewValidationErrorWithField("username", "username too long")
	}
	poll := req.PollIntervalMs
	if poll == 0 {
		poll = 2000
	}
	if poll < TorrentPollMinMs || poll > TorrentPollMaxMs {
		return nil, apperrors.NewValidationErrorWithField("poll_interval_ms", fmt.Sprintf("poll interval must be between %d and %d ms", TorrentPollMinMs, TorrentPollMaxMs))
	}
	category := strings.TrimSpace(req.DefaultCategory)
	if err := validateCategoryName(category, true); err != nil {
		return nil, err
	}
	paths, err := s.storagePathRepo.List()
	if err != nil {
		return nil, apperrors.NewInternalError("failed to list storage paths", err)
	}
	mappings, err := ValidateTorrentPathMappings(req.PathMappings, paths)
	if err != nil {
		return nil, err
	}
	if req.DefaultStoragePathID != nil {
		found := false
		for _, m := range mappings {
			if m.StoragePathID == *req.DefaultStoragePathID {
				found = true
				break
			}
		}
		if !found {
			return nil, apperrors.NewValidationErrorWithField("default_storage_path_id", "the default storage path must be one of the mapped storage paths")
		}
	}

	password := current.Password
	switch {
	case req.ClearPassword:
		password = ""
	case req.Password != nil && *req.Password != "":
		password = *req.Password
	}
	actor := actorID
	row := &data.QBittorrentSettings{
		ID: 1, Enabled: req.Enabled, BaseURL: baseURL, Username: username, Password: password,
		PollIntervalMs: poll, DefaultCategory: category, DefaultStoragePathID: req.DefaultStoragePathID,
		PathMappings: data.QBittorrentPathMappings(mappings), UpdatedBy: &actor,
	}
	if actorID == 0 {
		row.UpdatedBy = nil
	}
	if err := s.repo.Save(row); err != nil {
		return nil, apperrors.NewInternalError("failed to save the torrent settings", err)
	}
	s.logger.Info("Torrent integration settings changed", zap.Uint("user_id", actorID), zap.Bool("enabled", row.Enabled), zap.Int("mappings", len(mappings)))
	if err := s.integration.Reload(); err != nil {
		return nil, apperrors.NewInternalError("failed to apply the torrent settings", err)
	}
	saved, err := s.repo.Get()
	if err != nil || saved == nil {
		return s.view(row), nil
	}
	return s.view(saved), nil
}

// Test checks a connection with the given values (the stored password when none is given).
func (s *TorrentSettingsService) Test(ctx context.Context, req TorrentConnectionRequest) (*TorrentConnectionTest, error) {
	baseURL, err := NormalizeQBittorrentURL(req.BaseURL)
	if err != nil {
		return nil, err
	}
	if baseURL == "" {
		return nil, apperrors.NewValidationErrorWithField("base_url", "the WebUI URL is required")
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	return s.integration.TestConnection(ctx, qbittorrent.Config{BaseURL: baseURL, Username: strings.TrimSpace(req.Username), Password: req.Password})
}

// NormalizeQBittorrentURL validates a WebUI URL: http or https, a host, no credentials, query
// nor fragment; the trailing slash is removed. "" stays "".
func NormalizeQBittorrentURL(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", nil
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return "", apperrors.NewValidationErrorWithField("base_url", "the WebUI URL must be like http://host:8080")
	}
	if u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return "", apperrors.NewValidationErrorWithField("base_url", "the WebUI URL must not contain credentials, a query or a fragment")
	}
	return strings.TrimRight(u.Scheme+"://"+u.Host+u.EscapedPath(), "/"), nil
}

// ValidateTorrentPathMappings checks the mappings: absolute qBittorrent paths (cleaned, no
// trailing slash), each once, known storage paths. Returns the cleaned list.
func ValidateTorrentPathMappings(in []data.QBittorrentPathMapping, storagePaths []data.StoragePath) ([]data.QBittorrentPathMapping, error) {
	if len(in) > torrentMaxPathMappings {
		return nil, apperrors.NewValidationErrorWithField("path_mappings", fmt.Sprintf("at most %d path mappings", torrentMaxPathMappings))
	}
	known := make(map[uint]bool, len(storagePaths))
	for _, sp := range storagePaths {
		known[sp.ID] = true
	}
	seen := map[string]bool{}
	out := make([]data.QBittorrentPathMapping, 0, len(in))
	for i, m := range in {
		p := strings.ReplaceAll(strings.TrimSpace(m.QbitPath), "\\", "/")
		if p == "" || !(strings.HasPrefix(p, "/") || isWindowsDrivePath(p)) {
			return nil, apperrors.NewValidationErrorWithField("path_mappings", fmt.Sprintf("mapping %d: the qBittorrent path must be absolute", i+1))
		}
		if strings.ContainsRune(p, 0) {
			return nil, apperrors.NewValidationErrorWithField("path_mappings", fmt.Sprintf("mapping %d: invalid path", i+1))
		}
		p = path.Clean(p)
		if seen[p] {
			return nil, apperrors.NewValidationErrorWithField("path_mappings", fmt.Sprintf("mapping %d: %s is mapped twice", i+1, p))
		}
		if !known[m.StoragePathID] {
			return nil, apperrors.NewValidationErrorWithField("path_mappings", fmt.Sprintf("mapping %d: unknown storage path", i+1))
		}
		seen[p] = true
		out = append(out, data.QBittorrentPathMapping{QbitPath: p, StoragePathID: m.StoragePathID})
	}
	return out, nil
}

// isWindowsDrivePath reports "C:/..." paths (qBittorrent running on Windows).
func isWindowsDrivePath(p string) bool {
	return len(p) >= 3 && p[1] == ':' && p[2] == '/' &&
		((p[0] >= 'a' && p[0] <= 'z') || (p[0] >= 'A' && p[0] <= 'Z'))
}

// validateCategoryName checks a qBittorrent category name ("" allowed when allowEmpty).
func validateCategoryName(name string, allowEmpty bool) error {
	if name == "" {
		if allowEmpty {
			return nil
		}
		return apperrors.NewValidationErrorWithField("category", "category name required")
	}
	if len([]rune(name)) > torrentMaxCategoryRunes || strings.ContainsAny(name, "\\\x00\r\n") ||
		strings.HasPrefix(name, "/") || strings.HasSuffix(name, "/") || strings.Contains(name, "//") {
		return apperrors.NewValidationErrorWithField("category", "invalid category name")
	}
	return nil
}
