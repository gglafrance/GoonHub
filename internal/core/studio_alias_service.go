package core

import (
	"errors"
	"strings"

	"goonhub/internal/apperrors"
	"goonhub/internal/data"

	"github.com/lib/pq"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

// StudioResolution is the studio an exact name resolves to.
type StudioResolution struct {
	Studio *data.Studio
	// MatchedAlias is the alias that matched ("" when the name matched).
	MatchedAlias string
	// Candidates is the number of studios with this name or alias (more than 1 = ambiguous,
	// Studio is then the best one: a name match before an alias match, the oldest first).
	Candidates int
}

// StudioMergeResult describes the merge of a source studio into a target studio (done or to do).
type StudioMergeResult struct {
	Target *data.Studio
	Source *data.Studio
	data.StudioMergeStats
	// AliasesAdded are the names the target gains as aliases (the source's name and aliases).
	AliasesAdded []string
	// LogoFromSource is true when the target has no logo and takes the source's (same for
	// the favicon and the poster, each taken when missing).
	LogoFromSource bool
}

// Resolve returns the studio whose name or one of whose aliases is name (exact match,
// case-insensitive). Not found is an apperrors.NotFoundError.
func (s *StudioService) Resolve(name string) (*StudioResolution, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, apperrors.NewValidationErrorWithField("name", "name is required")
	}
	matches, err := s.studioRepo.FindByNameOrAlias([]string{name}, 0)
	if err != nil {
		return nil, apperrors.NewInternalError("failed to resolve studio", err)
	}
	if len(matches) == 0 {
		return nil, apperrors.ErrStudioNotFoundByName(name)
	}
	best, alias := s.names().best(matches, name)
	return &StudioResolution{Studio: best, MatchedAlias: alias, Candidates: len(matches)}, nil
}

// names holds the rules on the names and aliases of the studios.
func (s *StudioService) names() *entityNames[data.Studio] {
	return &entityNames[data.Studio]{
		kind: "studio",
		find: s.studioRepo.FindByNameOrAlias,
		of: func(e *data.Studio) (uint, string, []string) {
			return e.ID, e.Name, e.Aliases
		},
		logger: s.logger,
	}
}

// loadMergePair loads the target and source studios of a merge.
func (s *StudioService) loadMergePair(targetID, sourceID uint) (*data.Studio, *data.Studio, error) {
	if targetID == sourceID {
		return nil, nil, apperrors.NewValidationError("cannot merge a studio into itself")
	}
	target, err := s.GetByID(targetID)
	if err != nil {
		return nil, nil, err
	}
	source, err := s.GetByID(sourceID)
	if err != nil {
		return nil, nil, err
	}
	return target, source, nil
}

// mergedStudioTarget returns a copy of target with the source merged in: aliases and, when the
// target has none, the source's logo, favicon and poster.
func mergedStudioTarget(target, source *data.Studio) (*data.Studio, []string, bool) {
	merged := *target
	aliases, added := MergeAliases(target.Name, target.Aliases, source.Name, source.Aliases)
	merged.Aliases = pq.StringArray(aliases)
	logoFromSource := target.Logo == "" && source.Logo != ""
	fill := func(dst *string, src string) {
		if *dst == "" {
			*dst = src
		}
	}
	fill(&merged.Logo, source.Logo)
	fill(&merged.Favicon, source.Favicon)
	fill(&merged.Poster, source.Poster)
	return &merged, added, logoFromSource
}

// MergePreview describes what merging sourceID into targetID would do, without doing it.
func (s *StudioService) MergePreview(targetID, sourceID uint) (*StudioMergeResult, error) {
	target, source, err := s.loadMergePair(targetID, sourceID)
	if err != nil {
		return nil, err
	}
	stats, err := s.studioRepo.GetMergePreview(targetID, sourceID)
	if err != nil {
		return nil, apperrors.NewInternalError("failed to preview studio merge", err)
	}
	merged, added, logoFromSource := mergedStudioTarget(target, source)
	return &StudioMergeResult{Target: merged, Source: source, StudioMergeStats: *stats, AliasesAdded: added, LogoFromSource: logoFromSource}, nil
}

// Merge merges studio sourceID into studio targetID: the source's scenes, child studios,
// ratings and likes move to the target, the source's name and aliases become aliases of the
// target, the target keeps its logo unless it has none, and the source is deleted.
func (s *StudioService) Merge(targetID, sourceID uint) (*StudioMergeResult, error) {
	target, source, err := s.loadMergePair(targetID, sourceID)
	if err != nil {
		return nil, err
	}
	merged, added, logoFromSource := mergedStudioTarget(target, source)
	stats, sceneIDs, err := s.studioRepo.Merge(merged, source)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, apperrors.ErrStudioNotFound(sourceID)
		}
		return nil, apperrors.NewInternalError("failed to merge studios", err)
	}
	reindexScenesInBatches(s.sceneRepo, s.indexer, s.logger, sceneIDs)
	s.logger.Info("Studio merged",
		zap.Uint("source_id", source.ID), zap.String("source", source.Name),
		zap.Uint("target_id", merged.ID), zap.String("target", merged.Name),
		zap.Int64("scenes", stats.Scenes), zap.Int64("ratings", stats.Ratings), zap.Int64("likes", stats.Likes))
	return &StudioMergeResult{Target: merged, Source: source, StudioMergeStats: *stats, AliasesAdded: added, LogoFromSource: logoFromSource}, nil
}
