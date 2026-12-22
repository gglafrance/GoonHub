package core

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"go.uber.org/zap"
	"gorm.io/gorm"

	"goonhub/internal/apperrors"
	"goonhub/internal/data"
	"goonhub/internal/streaming"
	"goonhub/pkg/beat"
	"goonhub/pkg/ffmpeg"
)

// PMV generator (docs/PMV.md): music videos made of short excerpts of scenes cut on the beat
// of a music the user uploaded, played by the browser from the original files.
//   - pmv_service.go: settings and shared helpers
//   - pmv_tracks.go: the music (upload, analysis, rhythm corrections, files)
//   - pmv_pool.go: the passages the generator may use
//   - pmv_projects.go: the projects and their edit
// The beat analysis (pkg/beat) and the generator (internal/pmv) are pure functions.

const (
	pmvNameMax      = 100
	pmvTrackNameMax = 200
	// pmvMaxSources bounds the sources of a project
	pmvMaxSources = 20
	// pmvAnalysisTimeout bounds the conversion and the analysis of an upload
	pmvAnalysisTimeout = 5 * time.Minute
)

// PMVPlaylists reads a playlist as its viewer sees it.
type PMVPlaylists interface {
	GetByUUID(viewer *UserAccess, uuid string) (*PlaylistDetail, error)
}

// PMVAudioTools are the operations on the uploaded files (ffmpeg, replaced in tests).
type PMVAudioTools struct {
	Probe   func(ctx context.Context, path string) (*ffmpeg.AudioInfo, error)
	Package func(ctx context.Context, in, out string, info *ffmpeg.AudioInfo, maxSeconds float64) error
	Decode  func(ctx context.Context, path string, rate int, maxSeconds float64) ([]float32, error)
}

// PMVLimits are the limits of the player, given to the interface.
type PMVLimits struct {
	// MaxStreams is the number of streams per address (0 = no limit)
	MaxStreams int `json:"max_streams"`
	// MaxConversions is the number of conversions at once on the whole server
	MaxConversions int `json:"max_conversions"`
}

// PMVService manages the PMV projects and their music.
type PMVService struct {
	repo      data.PMVRepository
	playlists PMVPlaylists
	// transcoding tells whether the server converts files (nil: yes)
	transcoding func() bool
	limits      PMVLimits
	musicDir    string
	// markerDuration is the length (seconds) of a marker without an end
	markerDuration int
	audio          PMVAudioTools
	// analysis lets one upload be converted and analyzed at a time
	analysis chan struct{}
	stop     chan struct{}
	logger   *zap.Logger
}

// PMVOptions configures the service.
type PMVOptions struct {
	MusicDir       string
	MarkerDuration int
	Limits         PMVLimits
	Transcoding    func() bool
}

func NewPMVService(repo data.PMVRepository, playlists PMVPlaylists, opts PMVOptions, logger *zap.Logger) *PMVService {
	if logger == nil {
		logger = zap.NewNop()
	}
	if opts.MarkerDuration <= 0 {
		opts.MarkerDuration = 30
	}
	if opts.MusicDir == "" {
		opts.MusicDir = "./data/pmv-music"
	}
	return &PMVService{
		repo: repo, playlists: playlists, transcoding: opts.Transcoding, limits: opts.Limits, musicDir: opts.MusicDir,
		markerDuration: opts.MarkerDuration, analysis: make(chan struct{}, 1), stop: make(chan struct{}), logger: logger,
		audio: PMVAudioTools{Probe: ffmpeg.ProbeAudio, Package: ffmpeg.PackageAudio, Decode: ffmpeg.DecodeMono},
	}
}

// PMVConfig is what the interface needs to know before anything else.
type PMVConfig struct {
	Settings     *data.PMVSettings
	Limits       PMVLimits
	StorageBytes int64
	Projects     int64
	Transcoding  bool
}

// Settings returns the instance settings.
func (s *PMVService) Settings() (*data.PMVSettings, error) {
	settings, err := s.repo.GetSettings()
	if err != nil {
		return nil, apperrors.NewInternalError("failed to read the PMV settings", err)
	}
	return settings, nil
}

// Enabled reports whether the feature is on.
func (s *PMVService) Enabled() (bool, error) {
	settings, err := s.Settings()
	return err == nil && settings.Enabled, err
}

// UpdateSettings checks and saves the instance settings.
func (s *PMVService) UpdateSettings(in data.PMVSettings) (*data.PMVSettings, error) {
	bounds := []struct {
		field     string
		v, lo, hi int
	}{
		{"max_track_mb", in.MaxTrackMB, 1, 2000},
		{"max_track_minutes", in.MaxTrackMinutes, 1, 60},
		{"max_projects_per_user", in.MaxProjectsPerUser, 0, 100000},
		{"max_storage_mb_per_user", in.MaxStorageMBPerUser, 0, 10000000},
		{"max_cuts_per_project", in.MaxCutsPerProject, 10, 10000},
	}
	for _, b := range bounds {
		if b.v < b.lo || b.v > b.hi {
			return nil, apperrors.NewValidationErrorWithField(b.field, b.field+" is out of range")
		}
	}
	if err := s.repo.UpdateSettings(&in); err != nil {
		return nil, apperrors.NewInternalError("failed to save the PMV settings", err)
	}
	return &in, nil
}

// Config returns the settings, the limits and what the user already uses.
func (s *PMVService) Config(userID uint) (*PMVConfig, error) {
	settings, err := s.Settings()
	if err != nil {
		return nil, err
	}
	cfg := &PMVConfig{Settings: settings, Limits: s.limits, Transcoding: s.canTranscode()}
	if cfg.StorageBytes, err = s.repo.TrackStorage(userID); err == nil {
		cfg.Projects, err = s.repo.CountProjects(userID)
	}
	if err != nil {
		return nil, apperrors.NewInternalError("failed to read the PMV usage", err)
	}
	return cfg, nil
}

func (s *PMVService) canTranscode() bool { return s.transcoding == nil || s.transcoding() }

// playback is how the browser gets the scene, and whether it needs no conversion.
func (s *PMVService) playback(scene data.PMVScene, transcoding, hevc bool) (info streaming.PlaybackInfo, direct bool) {
	info = streaming.NewPlaybackInfo(scene.StoredPath, scene.VideoCodec, scene.AudioCodec, transcoding)
	mode := info.Mode
	if hevc && info.HEVCMode != "" {
		mode = info.HEVCMode
	}
	return info, mode == streaming.PlaybackDirect
}

func pmvUUID(raw string, notFound error) (uuid.UUID, error) {
	id, err := uuid.Parse(strings.TrimSpace(raw))
	if err != nil {
		return uuid.Nil, notFound
	}
	return id, nil
}

// pmvError maps a repository error to an API one.
func pmvError(err, notFound error, message string) error {
	var app apperrors.AppError
	switch {
	case err == nil:
		return nil
	case errors.As(err, &app):
		return err
	case errors.Is(err, gorm.ErrRecordNotFound):
		return notFound
	case errors.Is(err, data.ErrPMVProjectLimit):
		return apperrors.ErrPMVProjectLimit
	case errors.Is(err, data.ErrPMVStorageLimit):
		return apperrors.ErrPMVStorageLimit
	case errors.Is(err, data.ErrPMVTrackInUse):
		return apperrors.ErrPMVTrackInUse
	case errors.Is(err, ffmpeg.ErrNotAudio):
		return apperrors.ErrPMVNotAudio
	case errors.Is(err, beat.ErrTooShort):
		return apperrors.ErrPMVTrackTooShort
	}
	return apperrors.NewInternalError(message, err)
}

func pmvName(name, fallback string, most int) (string, error) {
	name = strings.TrimSpace(strings.ToValidUTF8(name, ""))
	if name == "" {
		name = fallback
	}
	if utf8.RuneCountInString(name) > most {
		return "", apperrors.NewValidationErrorWithField("name", "the name is too long")
	}
	return name, nil
}
