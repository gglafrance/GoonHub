package core

import (
	"errors"
	"slices"

	"goonhub/internal/apperrors"
	"goonhub/internal/data"
	"goonhub/internal/pmv"
)

const (
	// pmvPoolMarkers and pmvPoolScenes bound the passages looked at: a reproducible sample of
	// larger sources (production has tens of thousands of markers)
	pmvPoolMarkers = 3000
	pmvPoolScenes  = 500
	// pmvSceneWindows is the number of passages taken from a scene without markers
	pmvSceneWindows = 5
	// pmvMaxPicked bounds a hand-made choice
	pmvMaxPicked = 1000
)

// normalizePMVSources keeps the useful part of the sources of a client.
func normalizePMVSources(in []data.PMVSource) ([]data.PMVSource, error) {
	if len(in) > pmvMaxSources {
		return nil, apperrors.NewValidationErrorWithField("sources", "too many sources")
	}
	out := make([]data.PMVSource, 0, len(in))
	for _, src := range in {
		if r := []rune(src.Name); len(r) > 200 {
			src.Name = string(r[:200])
		}
		clean := data.PMVSource{Kind: src.Kind, Name: src.Name}
		switch src.Kind {
		case data.PMVSourceMarkers:
			clean = src
			clean.PlaylistUUID, clean.TagID, clean.SceneIDs, clean.MarkerIDs = "", 0, nil, nil
			for _, list := range [][]string{src.Labels, src.Tags, src.Actors, src.MarkerTags, {src.Studio, src.Query}} {
				if len(list) > 200 {
					return nil, apperrors.NewValidationErrorWithField("sources", "too many filters")
				}
				for _, v := range list {
					if len(v) > 1000 {
						return nil, apperrors.NewValidationErrorWithField("sources", "a filter is too long")
					}
				}
			}
		case data.PMVSourcePlaylist:
			if clean.PlaylistUUID = src.PlaylistUUID; clean.PlaylistUUID == "" || len(clean.PlaylistUUID) > 64 {
				return nil, apperrors.NewValidationErrorWithField("sources", "a playlist source needs a playlist_uuid")
			}
		case data.PMVSourceActor:
			if clean.ActorID = src.ActorID; clean.ActorID == 0 {
				return nil, apperrors.NewValidationErrorWithField("sources", "an actor source needs an actor_id")
			}
		case data.PMVSourceTag:
			if clean.TagID = src.TagID; clean.TagID == 0 {
				return nil, apperrors.NewValidationErrorWithField("sources", "a tag source needs a tag_id")
			}
		case data.PMVSourcePicked:
			if len(src.SceneIDs)+len(src.MarkerIDs) > pmvMaxPicked {
				return nil, apperrors.NewValidationErrorWithField("sources", "too many scenes and markers chosen")
			}
			clean.SceneIDs, clean.MarkerIDs = src.SceneIDs, src.MarkerIDs
		default:
			return nil, apperrors.NewValidationErrorWithField("sources", "unknown kind of source")
		}
		out = append(out, clean)
	}
	return out, nil
}

// pmvPool is what the sources give: markers, scenes, and the ranges some markers play.
type pmvPool struct {
	markers map[uint]data.PMVMarker
	scenes  map[uint]bool
}

// collect resolves the sources as the user sees them.
func (s *PMVService) collect(viewer *UserAccess, sources []data.PMVSource, seed int64) (*pmvPool, error) {
	pool := &pmvPool{markers: map[uint]data.PMVMarker{}, scenes: map[uint]bool{}}
	var markerIDs []uint
	for _, src := range sources {
		switch src.Kind {
		case data.PMVSourceMarkers:
			markers, err := s.repo.FilterMarkers(viewer.UserID, data.MarkerListOptions{
				Seed: seed, Labels: src.Labels, Tags: src.Tags, Actors: src.Actors, ActorID: src.ActorID, Studio: src.Studio,
				MarkerTags: src.MarkerTags, Query: src.Query, RangesOnly: src.RangesOnly,
			}, pmvPoolMarkers)
			if err != nil {
				return nil, apperrors.NewInternalError("failed to read the markers", err)
			}
			for _, m := range markers {
				pool.markers[m.ID] = m
			}
		case data.PMVSourcePlaylist:
			playlist, err := s.playlists.GetByUUID(viewer, src.PlaylistUUID)
			if err != nil {
				// Deleted or no longer shared: the other sources still count
				if apperrors.IsNotFound(err) || apperrors.IsForbidden(err) {
					continue
				}
				return nil, err
			}
			for _, e := range playlist.Scenes {
				pool.scenes[e.Scene.ID] = true
			}
			for _, e := range playlist.Markers {
				markerIDs = append(markerIDs, e.Marker.ID)
			}
		case data.PMVSourceActor, data.PMVSourceTag:
			ids, err := s.repo.SampleSceneIDs(src.ActorID, src.TagID, seed, pmvPoolScenes)
			if err != nil {
				return nil, apperrors.NewInternalError("failed to read the scenes", err)
			}
			for _, id := range ids {
				pool.scenes[id] = true
			}
		case data.PMVSourcePicked:
			markerIDs = append(markerIDs, src.MarkerIDs...)
			for _, id := range src.SceneIDs {
				pool.scenes[id] = true
			}
		}
	}
	if len(markerIDs) > pmvPoolMarkers {
		markerIDs = markerIDs[:pmvPoolMarkers]
	}
	markers, err := s.repo.Markers(viewer.UserID, markerIDs)
	if err != nil {
		return nil, apperrors.NewInternalError("failed to read the markers", err)
	}
	for id, m := range markers {
		pool.markers[id] = m
	}
	return pool, nil
}

// candidates turns the sources into passages with their strength. Scenes give the markers the
// user sees on them or, without any, the parts they replayed, around their O, and samples.
func (s *PMVService) candidates(viewer *UserAccess, sources []data.PMVSource, seed int64, hevc bool) ([]pmv.Candidate, error) {
	pool, err := s.collect(viewer, sources, seed)
	if err != nil {
		return nil, err
	}
	sceneIDs := make([]uint, 0, len(pool.scenes))
	for id := range pool.scenes {
		sceneIDs = append(sceneIDs, id)
	}
	slices.Sort(sceneIDs)
	if len(sceneIDs) > 2*pmvPoolScenes {
		sceneIDs = sceneIDs[:2*pmvPoolScenes]
	}
	onScenes, err := s.repo.SceneMarkers(viewer.UserID, sceneIDs, pmvPoolMarkers)
	if err != nil {
		return nil, apperrors.NewInternalError("failed to read the markers of the scenes", err)
	}
	covered := map[uint]bool{}
	for _, m := range onScenes {
		pool.markers[m.ID], covered[m.SceneID] = m, true
	}

	all := slices.Clone(sceneIDs)
	for _, m := range pool.markers {
		all = append(all, m.SceneID)
	}
	scenes, err := s.repo.Scenes(all)
	if err != nil {
		return nil, apperrors.NewInternalError("failed to read the scenes", err)
	}
	signals, err := s.repo.Signals(viewer.UserID, all)
	if err != nil {
		return nil, apperrors.NewInternalError("failed to read the replay heatmaps", err)
	}

	transcoding := s.canTranscode()
	out := make([]pmv.Candidate, 0, len(pool.markers)+pmvSceneWindows*len(sceneIDs))
	add := func(scene data.PMVScene, markerID uint, label string, w pmv.Window) {
		_, direct := s.playback(scene, transcoding, hevc)
		if scene.Duration <= 0 || (!direct && !transcoding) {
			return
		}
		out = append(out, pmv.Candidate{
			SceneID: scene.ID, MarkerID: markerID, Label: label, Start: w.Start, End: w.End, Strength: w.Strength,
			SceneDuration: float64(scene.Duration), Width: scene.Width, Height: scene.Height, Direct: direct,
		})
	}
	for _, m := range pool.markers {
		scene, ok := scenes[m.SceneID]
		if !ok {
			continue
		}
		start, end := data.MarkerPlayRange(m.Timestamp, m.End, scene.Duration, s.markerDuration)
		sig := signals[m.SceneID]
		add(scene, m.ID, m.Label, pmv.Window{Start: float64(start), End: float64(end),
			Strength: pmv.MarkerStrength(float64(start), float64(end), float64(scene.Duration), sig.Heat, sig.Climaxes, sig.Os)})
	}
	for _, id := range sceneIDs {
		scene, ok := scenes[id]
		if !ok || covered[id] {
			continue
		}
		sig := signals[id]
		for _, w := range pmv.SceneWindows(float64(scene.Duration), sig.Heat, sig.Climaxes, pmvSceneWindows) {
			add(scene, 0, "", w)
		}
	}
	return out, nil
}

// PMVEditInput is a request to the generator.
type PMVEditInput struct {
	TrackUUID string
	Sources   []data.PMVSource
	Settings  pmv.Settings
	// Cuts is the current edit: its locked cuts are kept
	Cuts []pmv.Cut
	// HEVC: the browser decodes it
	HEVC bool
}

// PMVEdit is an edit with what the player needs to know about its scenes.
type PMVEdit struct {
	Cuts    []pmv.Cut
	Stats   pmv.Stats
	Media   *PMVMedia
	Moments []PMVMoment
}

func (s *PMVService) editInput(viewer *UserAccess, track *data.PMVTrack, in PMVEditInput) (pmv.Input, error) {
	var out pmv.Input
	settings, err := s.Settings()
	if err != nil {
		return out, err
	}
	sources, err := normalizePMVSources(in.Sources)
	if err != nil {
		return out, err
	}
	out = pmv.Input{Duration: track.Duration, Rhythm: track.Rhythm.V, Settings: in.Settings.Normalized(), MaxCuts: settings.MaxCutsPerProject}
	out.Candidates, err = s.candidates(viewer, sources, int64(out.Settings.Seed), in.HEVC)
	return out, err
}

// Generate builds an edit without saving anything.
func (s *PMVService) Generate(viewer *UserAccess, in PMVEditInput) (*PMVEdit, error) {
	track, err := s.Track(viewer.UserID, in.TrackUUID)
	if err != nil {
		return nil, err
	}
	return s.generate(viewer, track, in)
}

func (s *PMVService) generate(viewer *UserAccess, track *data.PMVTrack, in PMVEditInput) (*PMVEdit, error) {
	input, err := s.editInput(viewer, track, in)
	if err != nil {
		return nil, err
	}
	if len(in.Cuts) > 0 {
		cuts, err := pmv.NormalizeCuts(in.Cuts, track.Duration, 0)
		if err != nil {
			return nil, apperrors.NewValidationErrorWithField("cuts", err.Error())
		}
		for _, c := range cuts {
			if c.Locked {
				input.Locked = append(input.Locked, c)
			}
		}
	}
	cuts, stats, err := pmv.Generate(input)
	if errors.Is(err, pmv.ErrNoCandidates) {
		return nil, apperrors.ErrPMVNoExcerpt
	} else if err != nil {
		return nil, apperrors.NewInternalError("failed to generate the edit", err)
	}
	media, err := s.media(viewer.UserID, cuts)
	return &PMVEdit{Cuts: cuts, Stats: stats, Media: media}, err
}

// Alternatives proposes other excerpts for one cut.
func (s *PMVService) Alternatives(viewer *UserAccess, in PMVEditInput, index, count int, variant uint32) (*PMVEdit, error) {
	track, err := s.Track(viewer.UserID, in.TrackUUID)
	if err != nil {
		return nil, err
	}
	cuts, err := pmv.NormalizeCuts(in.Cuts, track.Duration, 0)
	if err != nil {
		return nil, apperrors.NewValidationErrorWithField("cuts", err.Error())
	}
	input, err := s.editInput(viewer, track, in)
	if err != nil {
		return nil, err
	}
	found, err := pmv.Alternatives(input, cuts, index, min(max(count, 1), 24), variant)
	if err != nil {
		return nil, apperrors.ErrPMVNoExcerpt
	}
	media, err := s.media(viewer.UserID, found)
	return &PMVEdit{Cuts: found, Media: media}, err
}

// PMVMoment is a passage chosen by hand, before it becomes a cut.
type PMVMoment struct {
	SceneID  uint    `json:"scene_id"`
	MarkerID uint    `json:"marker_id,omitempty"`
	Label    string  `json:"label,omitempty"`
	Start    float64 `json:"start"`
	End      float64 `json:"end"`
}

// Resolve gives the passages of scenes and markers chosen by hand (the best one of a scene).
func (s *PMVService) Resolve(viewer *UserAccess, sceneIDs, markerIDs []uint) (*PMVEdit, error) {
	if len(sceneIDs)+len(markerIDs) > 100 {
		return nil, apperrors.NewValidationError("too many scenes and markers")
	}
	markers, err := s.repo.Markers(viewer.UserID, markerIDs)
	if err != nil {
		return nil, apperrors.NewInternalError("failed to read the markers", err)
	}
	cuts := make([]pmv.Cut, 0, len(sceneIDs)+len(markerIDs))
	for _, id := range sceneIDs {
		cuts = append(cuts, pmv.Cut{SceneID: id})
	}
	for _, id := range markerIDs {
		if m, ok := markers[id]; ok {
			cuts = append(cuts, pmv.Cut{SceneID: m.SceneID, MarkerID: id})
		}
	}
	media, err := s.media(viewer.UserID, cuts)
	if err != nil {
		return nil, err
	}
	signals, err := s.repo.Signals(viewer.UserID, sceneIDs)
	if err != nil {
		return nil, apperrors.NewInternalError("failed to read the replay heatmaps", err)
	}
	moments := make([]PMVMoment, 0, len(cuts))
	for _, c := range cuts {
		scene, ok := media.Scenes[c.SceneID]
		if !ok {
			continue
		}
		if c.MarkerID != 0 {
			m := markers[c.MarkerID]
			start, end := data.MarkerPlayRange(m.Timestamp, m.End, scene.Duration, s.markerDuration)
			moments = append(moments, PMVMoment{SceneID: c.SceneID, MarkerID: m.ID, Label: m.Label, Start: float64(start), End: float64(end)})
			continue
		}
		sig := signals[c.SceneID]
		if w := pmv.SceneWindows(float64(scene.Duration), sig.Heat, sig.Climaxes, 1); len(w) > 0 {
			moments = append(moments, PMVMoment{SceneID: c.SceneID, Start: w[0].Start, End: w[0].End})
		}
	}
	return &PMVEdit{Cuts: []pmv.Cut{}, Media: media, Moments: moments}, nil
}
