package core

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"go.uber.org/zap"

	"goonhub/internal/apperrors"
	"goonhub/internal/data"
	"goonhub/internal/pmv"
	"goonhub/pkg/beat"
)

// The music of the PMVs. An upload is never stored as sent: its sound is packaged to an M4A
// under a random name in the music directory, GoonHub's own data. The analysis runs on that
// file, once.

// pmvOwnFile matches the only files the sweep may remove, all created here.
var pmvOwnFile = regexp.MustCompile(`^(upload-)?[0-9a-f]{32}\.(m4a|tmp)$`)

// pmvSweepAge spares the files of the uploads in progress.
const pmvSweepAge = time.Hour

func pmvFileName() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// removeFile deletes a file of the music directory made by this service.
func (s *PMVService) removeFile(name string) {
	if !pmvOwnFile.MatchString(name) {
		return
	}
	if err := os.Remove(filepath.Join(s.musicDir, name)); err != nil && !errors.Is(err, os.ErrNotExist) {
		s.logger.Warn("Failed to remove a PMV music file", zap.String("file", name), zap.Error(err))
	}
}

// Tracks returns the user's music.
func (s *PMVService) Tracks(userID uint) ([]data.PMVTrackSummary, error) {
	tracks, err := s.repo.ListTracks(userID)
	return tracks, pmvError(err, nil, "failed to list the PMV music")
}

// Track returns a music of the user with its analysis.
func (s *PMVService) Track(userID uint, id string) (*data.PMVTrack, error) {
	uid, err := pmvUUID(id, apperrors.ErrPMVTrackNotFound)
	if err != nil {
		return nil, err
	}
	track, err := s.repo.GetTrack(userID, uid)
	return track, pmvError(err, apperrors.ErrPMVTrackNotFound, "failed to read the PMV music")
}

// UploadTrack stores a music: size and real type checked, packaged, analyzed.
func (s *PMVService) UploadTrack(ctx context.Context, userID uint, name string, r io.Reader) (*data.PMVTrack, error) {
	settings, err := s.Settings()
	if err != nil {
		return nil, err
	}
	if !settings.Enabled {
		return nil, apperrors.ErrPMVDisabled
	}
	name = strings.TrimSpace(strings.TrimSuffix(filepath.Base(strings.ReplaceAll(name, "\\", "/")), filepath.Ext(name)))
	if runes := []rune(name); len(runes) > pmvTrackNameMax {
		name = string(runes[:pmvTrackNameMax])
	}
	if name, err = pmvName(name, "Music", pmvTrackNameMax); err != nil {
		return nil, err
	}
	quota := int64(settings.MaxStorageMBPerUser) << 20
	if quota > 0 {
		used, err := s.repo.TrackStorage(userID)
		if err != nil {
			return nil, apperrors.NewInternalError("failed to read the PMV storage", err)
		}
		if used >= quota {
			return nil, apperrors.ErrPMVStorageLimit
		}
	}
	if err := os.MkdirAll(s.musicDir, 0o755); err != nil {
		return nil, apperrors.NewInternalError("failed to create the PMV music directory", err)
	}
	base, err := pmvFileName()
	if err != nil {
		return nil, apperrors.NewInternalError("failed to name the music file", err)
	}
	upload, stored := "upload-"+base+".tmp", base+".m4a"
	defer s.removeFile(upload)
	if err := s.receive(filepath.Join(s.musicDir, upload), r, settings.MaxTrackMB); err != nil {
		return nil, err
	}

	track, err := s.analyzeUpload(ctx, upload, stored, settings)
	if err == nil {
		track.UserID, track.Name = userID, name
		err = s.repo.CreateTrack(track, quota)
	}
	if err != nil {
		s.removeFile(stored)
		return nil, pmvError(err, apperrors.ErrPMVTrackNotFound, "failed to store the music")
	}
	s.logger.Info("PMV music stored", zap.Uint("user_id", userID), zap.String("uuid", track.UUID.String()),
		zap.Float64("duration", track.Duration), zap.Float64("bpm", track.Analysis.V.BPM))
	return track, nil
}

func (s *PMVService) receive(path string, r io.Reader, maxMB int) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return apperrors.NewInternalError("failed to store the upload", err)
	}
	limit := int64(maxMB) << 20
	n, err := io.Copy(f, io.LimitReader(r, limit+1))
	if closeErr := f.Close(); err == nil && closeErr != nil {
		return apperrors.NewInternalError("failed to store the upload", closeErr)
	}
	if err != nil {
		return apperrors.NewValidationErrorWithField("file", "the upload was interrupted")
	}
	if n > limit {
		return apperrors.NewPMVTrackTooLarge(maxMB)
	}
	return nil
}

// analyzeUpload packages the upload and finds its rhythm, one upload at a time.
func (s *PMVService) analyzeUpload(ctx context.Context, upload, stored string, settings *data.PMVSettings) (*data.PMVTrack, error) {
	ctx, cancel := context.WithTimeout(ctx, pmvAnalysisTimeout)
	defer cancel()
	select {
	case s.analysis <- struct{}{}:
		defer func() { <-s.analysis }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	in, out := filepath.Join(s.musicDir, upload), filepath.Join(s.musicDir, stored)
	info, err := s.audio.Probe(ctx, in)
	if err != nil {
		return nil, err
	}
	// One second of margin tells a music that is too long whatever its container says
	most := float64(settings.MaxTrackMinutes) * 60
	if info.Duration > most+1 {
		return nil, apperrors.NewPMVTrackTooLong(settings.MaxTrackMinutes)
	}
	if err := s.audio.Package(ctx, in, out, info, most+2); err != nil {
		if ctx.Err() == nil {
			s.logger.Info("PMV music refused", zap.Error(err))
			return nil, apperrors.ErrPMVNotAudio
		}
		return nil, err
	}
	samples, err := s.audio.Decode(ctx, out, beat.SampleRate, most+2)
	if err != nil {
		return nil, err
	}
	if float64(len(samples)) > (most+1)*beat.SampleRate {
		return nil, apperrors.NewPMVTrackTooLong(settings.MaxTrackMinutes)
	}
	analysis, err := beat.Analyze(samples)
	if err != nil {
		return nil, err
	}
	stat, err := os.Stat(out)
	if err != nil {
		return nil, err
	}
	return &data.PMVTrack{
		Filename: stored, SizeBytes: stat.Size(), Duration: analysis.Duration,
		Analysis: data.PMVJSON[beat.Analysis]{V: *analysis}, Rhythm: data.PMVJSON[pmv.Rhythm]{V: pmv.RhythmFromAnalysis(analysis)},
	}, nil
}

// PMVTrackInput changes a music. ResetRhythm goes back to the detected rhythm.
type PMVTrackInput struct {
	Name        *string
	Rhythm      *pmv.Rhythm
	ResetRhythm bool
}

// UpdateTrack renames a music or corrects its rhythm.
func (s *PMVService) UpdateTrack(userID uint, id string, in PMVTrackInput) (*data.PMVTrack, error) {
	track, err := s.Track(userID, id)
	if err != nil {
		return nil, err
	}
	if in.Name != nil {
		if track.Name, err = pmvName(*in.Name, track.Name, pmvTrackNameMax); err != nil {
			return nil, err
		}
	}
	switch {
	case in.ResetRhythm:
		track.Rhythm.V = pmv.RhythmFromAnalysis(&track.Analysis.V)
	case in.Rhythm != nil:
		rhythm, err := pmv.NormalizeRhythm(*in.Rhythm, track.Duration)
		if err != nil {
			return nil, apperrors.NewValidationErrorWithField("rhythm", err.Error())
		}
		track.Rhythm.V = rhythm
	}
	return track, pmvError(s.repo.UpdateTrack(track), apperrors.ErrPMVTrackNotFound, "failed to save the music")
}

// DeleteTrack removes a music no project uses, with its file.
func (s *PMVService) DeleteTrack(userID uint, id string) error {
	uid, err := pmvUUID(id, apperrors.ErrPMVTrackNotFound)
	if err != nil {
		return err
	}
	filename, err := s.repo.DeleteTrack(userID, uid)
	if err != nil {
		return pmvError(err, apperrors.ErrPMVTrackNotFound, "failed to delete the music")
	}
	s.removeFile(filename)
	return nil
}

// TrackFile opens the file of a music.
func (s *PMVService) TrackFile(track *data.PMVTrack) (*os.File, error) {
	if !pmvOwnFile.MatchString(track.Filename) {
		return nil, apperrors.ErrPMVTrackNotFound
	}
	f, err := os.Open(filepath.Join(s.musicDir, track.Filename))
	if errors.Is(err, os.ErrNotExist) {
		return nil, apperrors.ErrPMVTrackNotFound
	}
	return f, pmvError(err, nil, "failed to open the music")
}

// Start removes the files left by interrupted uploads and deleted accounts, now and then once
// a day.
func (s *PMVService) Start() {
	go func() {
		ticker := time.NewTicker(24 * time.Hour)
		defer ticker.Stop()
		for {
			s.Sweep()
			select {
			case <-ticker.C:
			case <-s.stop:
				return
			}
		}
	}()
}

// Stop ends the sweep.
func (s *PMVService) Stop() { close(s.stop) }

// Sweep removes the old files of the music directory that no track uses. Only files named by
// this service are looked at.
func (s *PMVService) Sweep() int {
	entries, err := os.ReadDir(s.musicDir)
	if err != nil {
		return 0
	}
	var old []string
	for _, e := range entries {
		if info, err := e.Info(); err == nil && info.Mode().IsRegular() && pmvOwnFile.MatchString(e.Name()) && time.Since(info.ModTime()) > pmvSweepAge {
			old = append(old, e.Name())
		}
	}
	if len(old) == 0 {
		return 0
	}
	used, err := s.repo.TrackFiles()
	if err != nil {
		s.logger.Warn("PMV music cleanup skipped", zap.Error(err))
		return 0
	}
	removed := 0
	for _, name := range old {
		if !used[name] {
			s.removeFile(name)
			removed++
		}
	}
	if removed > 0 {
		s.logger.Info("Unused PMV music files removed", zap.Int("files", removed))
	}
	return removed
}
