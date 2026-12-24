package core

import (
	"time"

	"go.uber.org/zap"

	"goonhub/internal/apperrors"
	"goonhub/internal/data"
	"goonhub/internal/pmv"
	"goonhub/internal/streaming"
)

// PMVSceneInfo is a scene of an edit as the player needs it.
type PMVSceneInfo struct {
	ID       uint                   `json:"id"`
	Title    string                 `json:"title"`
	Duration int                    `json:"duration"`
	Width    int                    `json:"width"`
	Height   int                    `json:"height"`
	Playback streaming.PlaybackInfo `json:"playback"`
	// Version of the thumbnail (URL)
	Version int64 `json:"version"`
}

// PMVMarkerInfo tells the previews of a marker the viewer sees.
type PMVMarkerInfo struct {
	Animated bool  `json:"animated"`
	Start    int   `json:"start"`
	Version  int64 `json:"version"`
}

// PMVMedia are the live scenes and the visible markers of an edit, by id. A cut whose scene is
// absent cannot be played.
type PMVMedia struct {
	Scenes  map[uint]PMVSceneInfo  `json:"scenes"`
	Markers map[uint]PMVMarkerInfo `json:"markers"`
}

// media reads what the viewer may see of the scenes and markers of the cuts (two queries).
func (s *PMVService) media(viewerID uint, cuts []pmv.Cut) (*PMVMedia, error) {
	sceneIDs, markerIDs := make([]uint, 0, len(cuts)), []uint{}
	for _, c := range cuts {
		sceneIDs = append(sceneIDs, c.SceneID)
		if c.MarkerID != 0 {
			markerIDs = append(markerIDs, c.MarkerID)
		}
	}
	scenes, err := s.repo.Scenes(sceneIDs)
	if err != nil {
		return nil, apperrors.NewInternalError("failed to read the scenes of the PMV", err)
	}
	markers, err := s.repo.Markers(viewerID, markerIDs)
	if err != nil {
		return nil, apperrors.NewInternalError("failed to read the markers of the PMV", err)
	}
	transcoding := s.canTranscode()
	out := &PMVMedia{Scenes: make(map[uint]PMVSceneInfo, len(scenes)), Markers: make(map[uint]PMVMarkerInfo, len(markers))}
	for id, sc := range scenes {
		info, _ := s.playback(sc, transcoding, false)
		out.Scenes[id] = PMVSceneInfo{ID: id, Title: sc.Title, Duration: sc.Duration, Width: sc.Width, Height: sc.Height,
			Playback: info, Version: sc.UpdatedAt.UnixMilli()}
	}
	for id, m := range markers {
		out.Markers[id] = PMVMarkerInfo{Animated: m.HasAnimated, Start: m.Timestamp, Version: data.MarkerThumbnailVersion(m.UpdatedAt)}
	}
	return out, nil
}

// PMVProjectView is a project as its viewer sees it.
type PMVProjectView struct {
	Project   *data.PMVProject
	Track     *data.PMVTrack
	OwnerName string
	Mine      bool
	Media     *PMVMedia
	Stats     *pmv.Stats
}

// Projects lists the user's projects, or those shared with them (pmv:view_shared).
func (s *PMVService) Projects(viewer *UserAccess, shared bool, limit, offset int) ([]data.PMVProjectSummary, int64, error) {
	if shared && !viewer.Has(PermPMVViewShared) {
		return []data.PMVProjectSummary{}, 0, nil
	}
	list, total, err := s.repo.ListProjects(data.PMVProjectScope{ViewerID: viewer.UserID, Shared: shared, Limit: limit, Offset: offset})
	return list, total, pmvError(err, nil, "failed to list the PMVs")
}

// visibleProject returns a project the viewer may watch: theirs, or one shared with them.
func (s *PMVService) visibleProject(viewer *UserAccess, id string) (*data.PMVProject, error) {
	uid, err := pmvUUID(id, apperrors.ErrPMVProjectNotFound)
	if err != nil {
		return nil, err
	}
	p, err := s.repo.GetProject(uid)
	if err != nil {
		return nil, pmvError(err, apperrors.ErrPMVProjectNotFound, "failed to read the PMV")
	}
	if p.UserID == viewer.UserID {
		return p, nil
	}
	if p.Visibility == data.PlaylistVisibilityPrivate || !viewer.Has(PermPMVViewShared) {
		return nil, apperrors.ErrPMVProjectNotFound
	}
	ok, err := s.repo.ProjectVisible(viewer.UserID, p.ID)
	if err != nil {
		return nil, apperrors.NewInternalError("failed to check the audience of the PMV", err)
	}
	if !ok {
		return nil, apperrors.ErrPMVProjectNotFound
	}
	return p, nil
}

// Project returns a project with everything needed to play it.
func (s *PMVService) Project(viewer *UserAccess, id string) (*PMVProjectView, error) {
	p, err := s.visibleProject(viewer, id)
	if err != nil {
		return nil, err
	}
	return s.view(viewer, p)
}

func (s *PMVService) view(viewer *UserAccess, p *data.PMVProject) (*PMVProjectView, error) {
	track, err := s.repo.GetTrackByID(p.TrackID)
	if err != nil {
		return nil, pmvError(err, apperrors.ErrPMVTrackNotFound, "failed to read the music of the PMV")
	}
	names, err := s.repo.UserNames([]uint{p.UserID})
	if err != nil {
		return nil, apperrors.NewInternalError("failed to read the owner of the PMV", err)
	}
	v := &PMVProjectView{Project: p, Track: track, OwnerName: names[p.UserID], Mine: p.UserID == viewer.UserID}
	if v.Media, err = s.media(viewer.UserID, p.Cuts.V); err != nil {
		return nil, err
	}
	if !v.Mine {
		// The others get what they may see: no source, no private marker, no trashed scene
		p.Sources.V = []data.PMVSource{}
		p.Settings.V.LabelOrder = []string{}
		for i := range p.Cuts.V {
			c := &p.Cuts.V[i]
			c.Label = ""
			if _, ok := v.Media.Markers[c.MarkerID]; !ok {
				c.MarkerID = 0
			}
			if _, ok := v.Media.Scenes[c.SceneID]; !ok {
				c.SceneID = 0
			}
		}
	}
	return v, nil
}

// ProjectTrack returns the music of a project the viewer may watch.
func (s *PMVService) ProjectTrack(viewer *UserAccess, id string) (*data.PMVTrack, error) {
	p, err := s.visibleProject(viewer, id)
	if err != nil {
		return nil, err
	}
	track, err := s.repo.GetTrackByID(p.TrackID)
	return track, pmvError(err, apperrors.ErrPMVTrackNotFound, "failed to read the music of the PMV")
}

// CreateProject generates a first edit and saves it.
func (s *PMVService) CreateProject(viewer *UserAccess, name string, in PMVEditInput) (*PMVProjectView, error) {
	track, err := s.Track(viewer.UserID, in.TrackUUID)
	if err != nil {
		return nil, err
	}
	fallback := track.Name
	if r := []rune(fallback); len(r) > pmvNameMax {
		fallback = string(r[:pmvNameMax])
	}
	if name, err = pmvName(name, fallback, pmvNameMax); err != nil {
		return nil, err
	}
	sources, err := normalizePMVSources(in.Sources)
	if err != nil {
		return nil, err
	}
	in.Cuts = nil
	edit, err := s.generate(viewer, track, in)
	if err != nil {
		return nil, err
	}
	p := &data.PMVProject{UserID: viewer.UserID, TrackID: track.ID, Name: name}
	p.Sources.V, p.Settings.V, p.Cuts.V = sources, in.Settings.Normalized(), edit.Cuts
	view, err := s.insert(viewer, p)
	if err == nil {
		view.Stats = &edit.Stats
	}
	return view, err
}

func (s *PMVService) insert(viewer *UserAccess, p *data.PMVProject) (*PMVProjectView, error) {
	settings, err := s.Settings()
	if err != nil {
		return nil, err
	}
	if err := s.repo.CreateProject(p, settings.MaxProjectsPerUser); err != nil {
		return nil, pmvError(err, apperrors.ErrPMVProjectNotFound, "failed to create the PMV")
	}
	return s.view(viewer, p)
}

// PMVProjectInput changes a project: the fields given replace the stored ones.
type PMVProjectInput struct {
	// ExpectedVersion is the version the change was made on (409 when it is not the last one)
	ExpectedVersion int64
	Name            *string
	TrackUUID       *string
	Sources         *[]data.PMVSource
	Settings        *pmv.Settings
	Cuts            *[]pmv.Cut
}

// UpdateProject saves a change of the editor (autosave).
func (s *PMVService) UpdateProject(userID uint, id string, in PMVProjectInput) (*data.PMVProject, error) {
	uid, err := pmvUUID(id, apperrors.ErrPMVProjectNotFound)
	if err != nil {
		return nil, err
	}
	settings, err := s.Settings()
	if err != nil {
		return nil, err
	}
	var track *data.PMVTrack
	if in.TrackUUID != nil {
		if track, err = s.Track(userID, *in.TrackUUID); err != nil {
			return nil, err
		}
	}
	p, err := s.repo.MutateProject(userID, uid, func(p *data.PMVProject) error {
		if in.ExpectedVersion != p.Version {
			return apperrors.ErrPMVVersionConflict
		}
		if in.Name != nil {
			name, err := pmvName(*in.Name, p.Name, pmvNameMax)
			if err != nil {
				return err
			}
			p.Name = name
		}
		if in.Sources != nil {
			sources, err := normalizePMVSources(*in.Sources)
			if err != nil {
				return err
			}
			p.Sources.V = sources
		}
		if in.Settings != nil {
			p.Settings.V = in.Settings.Normalized()
		}
		if track != nil && track.ID != p.TrackID {
			if in.Cuts == nil {
				return apperrors.NewValidationErrorWithField("cuts", "another music needs a new edit")
			}
			p.TrackID = track.ID
		}
		if in.Cuts != nil {
			t := track
			if t == nil {
				if t, err = s.repo.GetTrackByID(p.TrackID); err != nil {
					return err
				}
			}
			cuts, err := pmv.NormalizeCuts(*in.Cuts, t.Duration, settings.MaxCutsPerProject)
			if err != nil {
				return apperrors.NewValidationErrorWithField("cuts", err.Error())
			}
			p.Cuts.V = cuts
		}
		return nil
	})
	return p, pmvError(err, apperrors.ErrPMVProjectNotFound, "failed to save the PMV")
}

// SetVisibility changes who sees a project: everyone needs pmv:publish, friends, mutuals and
// followers pmv:share; making it private is always allowed.
func (s *PMVService) SetVisibility(viewer *UserAccess, id, visibility string) (*data.PMVProject, error) {
	p, err := s.visibleProject(viewer, id)
	if err != nil {
		return nil, err
	}
	switch {
	case p.UserID != viewer.UserID:
		return nil, apperrors.ErrPMVProjectNotFound
	case !data.ValidPlaylistVisibility(visibility):
		return nil, apperrors.NewValidationErrorWithField("visibility", "unknown audience")
	case visibility == p.Visibility:
		return p, nil
	case visibility == data.PlaylistVisibilityPublic && !viewer.Has(PermPMVPublish):
		return nil, apperrors.ErrPMVPublishDenied
	case visibility != data.PlaylistVisibilityPrivate && visibility != data.PlaylistVisibilityPublic && !viewer.Has(PermPMVShare):
		return nil, apperrors.ErrPMVShareForbidden
	}
	if err := s.repo.SetVisibility(p.ID, visibility); err != nil {
		return nil, apperrors.NewInternalError("failed to share the PMV", err)
	}
	p.Visibility = visibility
	return p, nil
}

// Unpublish makes a public project private (pmv:moderate, checked by the route).
func (s *PMVService) Unpublish(viewer *UserAccess, id string) error {
	uid, err := pmvUUID(id, apperrors.ErrPMVProjectNotFound)
	if err != nil {
		return err
	}
	p, err := s.repo.GetProject(uid)
	if err != nil || p.Visibility != data.PlaylistVisibilityPublic {
		return pmvError(err, apperrors.ErrPMVProjectNotFound, "failed to read the PMV")
	}
	if err := s.repo.SetVisibility(p.ID, data.PlaylistVisibilityPrivate); err != nil {
		return apperrors.NewInternalError("failed to unpublish the PMV", err)
	}
	s.logger.Info("PMV unpublished", zap.Uint("moderator_id", viewer.UserID), zap.Uint("owner_id", p.UserID), zap.String("uuid", id))
	return nil
}

// DuplicateProject copies a project of the user (private, unlocked nothing: the same edit).
func (s *PMVService) DuplicateProject(viewer *UserAccess, id string) (*PMVProjectView, error) {
	p, err := s.visibleProject(viewer, id)
	if err != nil {
		return nil, err
	}
	if p.UserID != viewer.UserID {
		return nil, apperrors.ErrPMVProjectNotFound
	}
	const suffix = " (copy)"
	name := []rune(p.Name)
	if len(name) > pmvNameMax-len(suffix) {
		name = name[:pmvNameMax-len(suffix)]
	}
	dup := &data.PMVProject{UserID: p.UserID, TrackID: p.TrackID, Name: string(name) + suffix, Sources: p.Sources,
		Settings: p.Settings, Cuts: p.Cuts, UpdatedAt: time.Now()}
	return s.insert(viewer, dup)
}

// DeleteProject removes a project of the user; its music stays.
func (s *PMVService) DeleteProject(userID uint, id string) error {
	uid, err := pmvUUID(id, apperrors.ErrPMVProjectNotFound)
	if err != nil {
		return err
	}
	ok, err := s.repo.DeleteProject(userID, uid)
	if err != nil {
		return apperrors.NewInternalError("failed to delete the PMV", err)
	}
	if !ok {
		return apperrors.ErrPMVProjectNotFound
	}
	return nil
}
