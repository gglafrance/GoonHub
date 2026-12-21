package core

import (
	"context"
	"fmt"
	"sort"
	"time"

	"goonhub/internal/apperrors"
	"goonhub/internal/core/matching"
	"goonhub/internal/data"

	"go.uber.org/zap"
)

// FingerprintIndex finds, for the hashes of many scenes at once, where other scenes have them.
type FingerprintIndex interface {
	LookupSharedAudio(ctx context.Context, hashes []int32, limits matching.LookupLimits) (map[int32][]matching.AudioHit, error)
	LookupNearFrames(ctx context.Context, hashes []uint64, limits matching.LookupLimits) (map[uint64][]matching.VisualHit, error)
}

// SegmentService computes the passages shared by the scenes from their stored fingerprints and
// builds the tracklists of the compilations (docs/TRACKLISTS.md). It only reads fingerprints:
// no video is opened, and the duplicate groups are left alone.
type SegmentService struct {
	repo      data.SegmentRepository
	analysis  data.FingerprintAnalysisRepository
	index     FingerprintIndex // nil without ClickHouse
	markers   tracklistMarkers
	playlists tracklistPlaylists
	runner    *AnalysisRunner
	logger    *zap.Logger
}

// NewSegmentService creates the service; index is nil when ClickHouse is not configured (what
// was already computed is still shown, nothing new is).
func NewSegmentService(repo data.SegmentRepository, analysis data.FingerprintAnalysisRepository, index FingerprintIndex, markers tracklistMarkers, playlists tracklistPlaylists, logger *zap.Logger) *SegmentService {
	s := &SegmentService{repo: repo, analysis: analysis, index: index, markers: markers, playlists: playlists,
		logger: logger.With(zap.String("component", "segment_service"))}
	s.runner = newAnalysisRunner(analysis, s, logger)
	return s
}

// Runner gives access to the analysis: queue, library run, status.
func (s *SegmentService) Runner() *AnalysisRunner { return s.runner }

func (s *SegmentService) kind() string { return data.AnalysisKindSegments }

var (
	errAnalysisNoIndex = apperrors.NewConflictError("analysis", "the fingerprint index (ClickHouse) is not configured or duplicate detection is disabled")
	errTracklistsOff   = apperrors.NewConflictError("analysis", "tracklists are turned off in the settings")
)

func (s *SegmentService) plan() (analysisPlan, error) {
	if s.index == nil {
		return analysisPlan{}, errAnalysisNoIndex
	}
	cfg, err := s.repo.GetSettings()
	if err != nil {
		return analysisPlan{}, apperrors.NewInternalError("failed to read the settings", err)
	}
	if !cfg.Enabled {
		return analysisPlan{}, errTracklistsOff
	}
	return analysisPlan{analyzeNew: cfg.AnalyzeNew, batchItems: cfg.BatchHashes, pause: time.Duration(cfg.PauseMs) * time.Millisecond}, nil
}

const (
	// Other scenes verified for one scene, the ones with the most common hashes first
	segmentMaxPartners = 300
	// Fingerprints of other scenes read per query, and kept in memory during a batch
	fingerprintLoadBatch = 40
	fingerprintCacheSize = 64 << 20
	visualVoteWeight     = 16 // a frame spans as much as 16 audio hashes
)

// process finds every passage the scenes share with the library and replaces the stored ones.
func (s *SegmentService) process(ctx context.Context, scenes []data.AnalysisScene) (int, error) {
	cfg, err := s.repo.GetSettings()
	if err != nil {
		return 0, err
	}
	ids := make([]uint, len(scenes))
	for i, sc := range scenes {
		ids[i] = sc.ID
	}
	fps, err := loadParsedFingerprints(s.analysis, ids)
	if err != nil {
		return 0, err
	}
	exclusions, err := s.analysis.ListExclusions(ids)
	if err != nil {
		return 0, err
	}
	excluded := newDuplicateExclusionSet(exclusions)
	hits, err := s.lookup(ctx, cfg, fps)
	if err != nil {
		return 0, err
	}

	cache := newFingerprintCache(s.analysis, fps)
	found := 0
	for _, id := range ids {
		if err := ctx.Err(); err != nil {
			return found, err
		}
		fp := fps[id]
		if fp == nil {
			continue // deleted meanwhile
		}
		segments, err := s.analyzeScene(cfg, fp, hits, excluded, cache)
		if err != nil {
			return found, err
		}
		n, err := s.repo.ReplaceSceneSegments(id, segments)
		if err != nil {
			return found, err
		}
		found += n
	}
	return found, nil
}

type indexHits struct {
	audio  map[int32][]matching.AudioHit
	visual map[uint64][]matching.VisualHit
}

func (s *SegmentService) lookup(ctx context.Context, cfg data.SegmentSettings, fps map[uint]*parsedFingerprint) (indexHits, error) {
	var hits indexHits
	limits := matching.LookupLimits{MaxScenes: cfg.MaxHashScenes, MaxDistance: visualLookupDistance(cfg.VisualMaxDistance), Threads: cfg.ClickhouseThreads}
	var err error
	if cfg.AudioEnabled {
		if hits.audio, err = s.index.LookupSharedAudio(ctx, distinctAudio(fps, 0, 0), limits); err != nil {
			return hits, err
		}
	}
	if cfg.VisualEnabled {
		if hits.visual, err = s.index.LookupNearFrames(ctx, distinctFrames(fps, 0, 0), limits); err != nil {
			return hits, err
		}
	}
	return hits, nil
}

// visualLookupDistance is a little stricter than the verification: a few close frames are
// enough to propose a passage, and the index can only find frames having 16 bits in common.
func visualLookupDistance(maxDistance int) int { return max(1, maxDistance-2) }

func (s *SegmentService) analyzeScene(cfg data.SegmentSettings, fp *parsedFingerprint, hits indexHits, excluded duplicateExclusionSet, cache *fingerprintCache) ([]data.SceneSegment, error) {
	audio := matching.AudioCandidates(fp.id, fp.audio, hits.audio, matching.DefaultAudioVotes)
	visual := matching.VisualCandidates(fp.id, fp.visual, hits.visual, matching.DefaultVisualVotes)
	partners := rankPartners(audio, visual, segmentMaxPartners, func(id uint) bool { return !excluded.has(fp.id, id) })

	var out []data.SceneSegment
	err := cache.each(partners, func(other *parsedFingerprint) {
		segs := matching.MergeAudioVisual(
			matching.VerifyAudio(fp.audio, other.audio, audio[other.id], matching.AudioVerifyParams{MaxBitError: cfg.AudioMaxBitError, MinSeconds: cfg.MinAudioSeconds}),
			matching.VerifyVisual(fp.visual, other.visual, visual[other.id], matching.VisualVerifyParams{MaxDistance: cfg.VisualMaxDistance, MinSeconds: cfg.MinVisualSeconds}),
		)
		for _, seg := range segs {
			if row, ok := orderedSegment(fp, other, seg); ok {
				out = append(out, row)
			}
		}
	})
	return out, err
}

// orderedSegment stores a passage with the lowest scene ID first, within both durations.
func orderedSegment(fp, other *parsedFingerprint, seg matching.Segment) (data.SceneSegment, bool) {
	clamp := func(end float64, duration int) float64 {
		if duration > 0 {
			return min(end, float64(duration)+1) // the duration is cut to the second
		}
		return end
	}
	row := data.SceneSegment{
		SceneAID: fp.id, AStart: seg.ThisStart, AEnd: clamp(seg.ThisEnd, fp.duration),
		SceneBID: other.id, BStart: seg.OtherStart, BEnd: clamp(seg.OtherEnd, other.duration),
		MatchType: seg.Type, Confidence: seg.Confidence,
	}
	if row.SceneAID > row.SceneBID {
		row = flipSegment(row)
	}
	return row, row.AEnd > row.AStart && row.BEnd > row.BStart
}

func flipSegment(s data.SceneSegment) data.SceneSegment {
	s.SceneAID, s.SceneBID = s.SceneBID, s.SceneAID
	s.AStart, s.BStart = s.BStart, s.AStart
	s.AEnd, s.BEnd = s.BEnd, s.AEnd
	return s
}

// rankPartners returns the other scenes to verify, the ones with the most votes first.
func rankPartners(audio, visual map[uint][]matching.Candidate, limit int, keep func(uint) bool) []uint {
	votes := make(map[uint]int, len(audio)+len(visual))
	for id, cands := range audio {
		for _, c := range cands {
			votes[id] += c.Votes
		}
	}
	for id, cands := range visual {
		for _, c := range cands {
			votes[id] += c.Votes * visualVoteWeight
		}
	}
	ids := make([]uint, 0, len(votes))
	for id := range votes {
		if keep(id) {
			ids = append(ids, id)
		}
	}
	sort.Slice(ids, func(i, j int) bool {
		if votes[ids[i]] != votes[ids[j]] {
			return votes[ids[i]] > votes[ids[j]]
		}
		return ids[i] < ids[j]
	})
	return ids[:min(limit, len(ids))]
}

// parsedFingerprint is the fingerprint of a scene ready to be compared.
type parsedFingerprint struct {
	id       uint
	duration int
	audio    []int32
	visual   []uint64
}

func (f *parsedFingerprint) size() int { return 4*len(f.audio) + 8*len(f.visual) }

func loadParsedFingerprints(repo data.FingerprintAnalysisRepository, ids []uint) (map[uint]*parsedFingerprint, error) {
	out := make(map[uint]*parsedFingerprint, len(ids))
	for len(ids) > 0 {
		n := min(len(ids), fingerprintLoadBatch)
		rows, err := repo.LoadFingerprints(ids[:n])
		if err != nil {
			return nil, err
		}
		for _, r := range rows {
			out[r.ID] = &parsedFingerprint{id: r.ID, duration: r.Duration, audio: BytesToInt32Slice(r.Audio), visual: BytesToUint64Slice(r.Visual)}
		}
		ids = ids[n:]
	}
	return out, nil
}

// fingerprintCache keeps the fingerprints read during a batch, within a size limit.
type fingerprintCache struct {
	repo  data.FingerprintAnalysisRepository
	batch map[uint]*parsedFingerprint // the scenes of the batch itself, always there
	kept  map[uint]*parsedFingerprint
	size  int
}

func newFingerprintCache(repo data.FingerprintAnalysisRepository, batch map[uint]*parsedFingerprint) *fingerprintCache {
	return &fingerprintCache{repo: repo, batch: batch, kept: map[uint]*parsedFingerprint{}}
}

// each calls fn with the fingerprint of every scene that still exists, in no given order.
func (c *fingerprintCache) each(ids []uint, fn func(*parsedFingerprint)) error {
	var missing []uint
	for _, id := range ids {
		if fp := c.batch[id]; fp != nil {
			fn(fp)
		} else if fp := c.kept[id]; fp != nil {
			fn(fp)
		} else {
			missing = append(missing, id)
		}
	}
	for len(missing) > 0 {
		n := min(len(missing), fingerprintLoadBatch)
		loaded, err := loadParsedFingerprints(c.repo, missing[:n])
		if err != nil {
			return err
		}
		if c.size > fingerprintCacheSize {
			c.kept, c.size = map[uint]*parsedFingerprint{}, 0
		}
		for id, fp := range loaded {
			c.kept[id] = fp
			c.size += fp.size()
			fn(fp)
		}
		missing = missing[n:]
	}
	return nil
}

// distinctAudio lists the hashes of scenes worth looking up, in their first head items and last
// tail items (0 and 0: everywhere). The ones repeated within a scene are silence.
func distinctAudio(fps map[uint]*parsedFingerprint, head, tail int) []int32 {
	set := map[int32]struct{}{}
	for _, fp := range fps {
		counts := make(map[int32]int, len(fp.audio))
		for _, h := range fp.audio {
			counts[h]++
		}
		forEnds(len(fp.audio), head, tail, func(i int) {
			if counts[fp.audio[i]] <= matching.MaxQueryHashRepeats {
				set[fp.audio[i]] = struct{}{}
			}
		})
	}
	out := make([]int32, 0, len(set))
	for h := range set {
		out = append(out, h)
	}
	return out
}

// distinctFrames is distinctAudio for the frames, without the ones that identify nothing.
func distinctFrames(fps map[uint]*parsedFingerprint, head, tail int) []uint64 {
	set := map[uint64]struct{}{}
	for _, fp := range fps {
		usable := matching.UsableFrames(fp.visual)
		forEnds(len(fp.visual), head, tail, func(i int) {
			if usable[i] {
				set[fp.visual[i]] = struct{}{}
			}
		})
	}
	out := make([]uint64, 0, len(set))
	for h := range set {
		out = append(out, h)
	}
	return out
}

func forEnds(n, head, tail int, fn func(int)) {
	if head == 0 && tail == 0 {
		head = n
	}
	for i := 0; i < min(head, n); i++ {
		fn(i)
	}
	for i := max(min(head, n), n-tail); i < n; i++ {
		fn(i)
	}
}

// ---------------------------------------------------------------------------------------
// Settings and curation
// ---------------------------------------------------------------------------------------

func (s *SegmentService) Settings() (data.SegmentSettings, error) {
	cfg, err := s.repo.GetSettings()
	if err != nil {
		return cfg, apperrors.NewInternalError("failed to read the tracklist settings", err)
	}
	return cfg, nil
}

// UpdateSettings validates and saves the settings; they apply from the next batch.
func (s *SegmentService) UpdateSettings(cfg data.SegmentSettings) (data.SegmentSettings, error) {
	cfg.MarkerLabel = data.NormalizeMarkerLabelName(cfg.MarkerLabel)
	if len(cfg.MarkerLabel) > maxMarkerLabelNameLength {
		return cfg, apperrors.NewValidationErrorWithField("marker_label", "marker_label must be 100 characters or fewer")
	}
	if err := checkRanges([]settingRange{
		{"min_audio_seconds", cfg.MinAudioSeconds, 4, 120},
		{"min_visual_seconds", cfg.MinVisualSeconds, 6, 300},
		{"audio_max_bit_error", cfg.AudioMaxBitError, 1, 12},
		{"visual_max_distance", float64(cfg.VisualMaxDistance), 1, 16},
		{"max_hash_scenes", float64(cfg.MaxHashScenes), 2, 100},
		{"copy_coverage", cfg.CopyCoverage, 0.5, 1},
		{"batch_hashes", float64(cfg.BatchHashes), 10000, 2000000},
		{"clickhouse_threads", float64(cfg.ClickhouseThreads), 1, 32},
		{"pause_ms", float64(cfg.PauseMs), 0, 600000},
	}); err != nil {
		return cfg, err
	}
	if err := s.repo.SaveSettings(cfg); err != nil {
		return cfg, apperrors.NewInternalError("failed to save the tracklist settings", err)
	}
	s.runner.wakeUp()
	return s.Settings()
}

type settingRange struct {
	field    string
	value    float64
	min, max float64
}

func checkRanges(ranges []settingRange) error {
	for _, r := range ranges {
		if !(r.value >= r.min && r.value <= r.max) { // refuses NaN too
			return apperrors.NewValidationErrorWithField(r.field, fmt.Sprintf("%s must be between %g and %g", r.field, r.min, r.max))
		}
	}
	return nil
}

// SegmentStatus is the state of the analysis with the number of passages found.
type SegmentStatus struct {
	AnalysisStatus
	Segments int64 `json:"segments"`
	Scenes   int64 `json:"scenes"`
}

func (s *SegmentService) Status() (*SegmentStatus, error) {
	st, err := s.runner.Status()
	if err != nil {
		return nil, err
	}
	out := &SegmentStatus{AnalysisStatus: *st}
	if out.Segments, out.Scenes, err = s.repo.CountSegments(); err != nil {
		return nil, apperrors.NewInternalError("failed to count the shared passages", err)
	}
	return out, nil
}

const maxHideSegments = 500

// Hide hides passages for good (a new analysis does not bring them back) or shows them again.
func (s *SegmentService) Hide(segmentIDs []uint, hidden bool, userID uint) (int64, error) {
	if len(segmentIDs) == 0 || len(segmentIDs) > maxHideSegments {
		return 0, apperrors.NewValidationErrorWithField("segment_ids", fmt.Sprintf("give 1 to %d segment_ids", maxHideSegments))
	}
	n, err := s.repo.HideSegments(segmentIDs, hidden, userID)
	if err != nil {
		return 0, apperrors.NewInternalError("failed to update the passages", err)
	}
	return n, nil
}

func (s *SegmentService) ListHidden(page, limit int) ([]data.HiddenSegment, int64, error) {
	rows, total, err := s.repo.ListHidden(max(1, page), min(max(1, limit), 100))
	if err != nil {
		return nil, 0, apperrors.NewInternalError("failed to list the hidden passages", err)
	}
	return rows, total, nil
}
