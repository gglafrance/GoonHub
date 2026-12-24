package core

import (
	"fmt"
	"math"
	"slices"
	"sort"

	"goonhub/internal/apperrors"
	"goonhub/internal/core/matching"
	"goonhub/internal/data"
)

// Tracklists: how the passages shared by the scenes (scene_segments) are read for one scene.
// See docs/TRACKLISTS.md for the rules and their limits.

// TracklistScene is the card of a scene of a tracklist.
type TracklistScene struct {
	ID            uint   `json:"id"`
	Title         string `json:"title"`
	Duration      int    `json:"duration"`
	Width         int    `json:"width"`
	Height        int    `json:"height"`
	ThumbnailPath string `json:"thumbnail_path"`
}

// TracklistPassage maps a passage of the current scene (start, end) to another one
// (scene_start, scene_end), in seconds.
type TracklistPassage struct {
	Start      float64 `json:"start"`
	End        float64 `json:"end"`
	SceneStart float64 `json:"scene_start"`
	SceneEnd   float64 `json:"scene_end"`
	MatchType  string  `json:"match_type"`
	Confidence float64 `json:"confidence"`
	// SegmentIDs are the stored passages behind it: hiding them removes it
	SegmentIDs []uint `json:"segment_ids"`
}

func (p TracklistPassage) length() float64 { return p.End - p.Start }

func (p *TracklistPassage) addSegments(ids []uint) {
	for _, id := range ids {
		if !slices.Contains(p.SegmentIDs, id) {
			p.SegmentIDs = append(p.SegmentIDs, id)
		}
	}
}

// TracklistMatch is a passage with the scene it was found in.
type TracklistMatch struct {
	TracklistPassage
	Scene TracklistScene `json:"scene"`
}

// TracklistEntry is a part of a compilation and the scene it comes from.
type TracklistEntry struct {
	TracklistMatch
	// Copies are other files of the same video, Alternatives other videos matching there
	Copies       []TracklistMatch `json:"copies"`
	Alternatives []TracklistMatch `json:"alternatives"`
}

// TracklistGap is a passage of a compilation found in no other scene. It may hold several parts.
type TracklistGap struct {
	Start float64 `json:"start"`
	End   float64 `json:"end"`
}

// How the current scene relates to another one when nothing tells which one is the original.
const (
	TracklistContains  = "contains"  // the whole other scene is in this one
	TracklistContained = "contained" // the whole current scene is in the other one
	TracklistPartial   = "partial"   // some passages are common
)

// TracklistOther is another scene with the passages it shares with the current one.
type TracklistOther struct {
	Scene    TracklistScene     `json:"scene"`
	Copies   []TracklistScene   `json:"copies"`
	Passages []TracklistPassage `json:"passages"`
	// Relation is set in Shared only
	Relation string `json:"relation,omitempty"`
}

// Tracklist is what the passages tell about a scene.
type Tracklist struct {
	SceneID uint `json:"scene_id"`
	// Analysis is the state of the analysis of the scene (data.AnalysisScene*)
	Analysis string `json:"analysis"`
	// IsCompilation is what an editor said, null when nobody did
	IsCompilation *bool `json:"is_compilation"`
	// Entries are the parts found when the scene looks like a compilation, with the passages
	// left over; Parts counts both
	Entries        []TracklistEntry `json:"entries"`
	Gaps           []TracklistGap   `json:"gaps"`
	Parts          int              `json:"parts"`
	CoveredSeconds float64          `json:"covered_seconds"`
	// Appearances are the compilations using this scene
	Appearances []TracklistOther `json:"appearances"`
	// Shared are the scenes with common passages when nothing tells which one uses the other
	Shared []TracklistOther `json:"shared"`
}

const (
	tracklistMaxSegments        = 2000  // passages read for the scene
	tracklistMaxPartnerSegments = 20000 // passages read for the scenes it matches
	tracklistMinGap             = 10.0  // seconds: shorter gaps are transitions, not parts
	tracklistMaxAlternatives    = 5
	tracklistEdgeSeconds        = 15.0 // passages at the start (or end) of both scenes: intros
	tracklistOverlap            = 0.5  // share of the shorter of two passages at the same place
	tracklistCompilationCover   = 0.5
	// Two passages of a source following each other are one excerpt when the source runs on
	// between them: same offset, and a hole (altered sound or picture) no longer than that
	tracklistJoinOffset = 2.5
	tracklistJoinHole   = 30.0
)

// tracklistInput is all the builder needs.
type tracklistInput struct {
	sceneID      uint
	scenes       map[uint]data.SegmentScene
	segments     []data.SceneSegment // of the scene and of the scenes it matches
	copyCoverage float64
}

// tracklistGraph indexes the passages by scene and partner.
type tracklistGraph struct {
	in      tracklistInput
	byScene map[uint]map[uint][]TracklistPassage // scene -> other -> passages on the scene side
}

func buildTracklist(in tracklistInput) *Tracklist {
	out := &Tracklist{SceneID: in.sceneID, Entries: []TracklistEntry{}, Gaps: []TracklistGap{},
		Appearances: []TracklistOther{}, Shared: []TracklistOther{}}
	if _, ok := in.scenes[in.sceneID]; !ok {
		return out
	}
	g := &tracklistGraph{in: in, byScene: map[uint]map[uint][]TracklistPassage{}}
	for _, s := range in.segments {
		g.add(s)
		g.add(flipSegment(s))
	}

	partners := g.byScene[in.sceneID]
	ids := make([]uint, 0, len(partners))
	for id := range partners {
		if _, ok := in.scenes[id]; ok && !g.copies(in.sceneID, id) {
			ids = append(ids, id)
		}
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	groups := g.copyGroups(ids)

	var sources, users, unclear []uint
	own := g.stats(in.sceneID)
	for _, id := range ids {
		switch g.direction(id, own) {
		case 1:
			sources = append(sources, id)
		case -1:
			users = append(users, id)
		default:
			if g.relation(id) != TracklistPartial || !g.onlyAtEdges(id) {
				unclear = append(unclear, id)
			}
		}
	}
	out.Entries = g.entries(sources, groups)
	if len(out.Entries) > 0 {
		out.Gaps, out.CoveredSeconds = g.gaps(out.Entries)
	}
	out.Parts = len(out.Entries) + len(out.Gaps)
	out.Appearances = g.others(users, groups, false)
	out.Shared = g.others(unclear, groups, true)
	return out
}

func (g *tracklistGraph) add(s data.SceneSegment) {
	m := g.byScene[s.SceneAID]
	if m == nil {
		m = map[uint][]TracklistPassage{}
		g.byScene[s.SceneAID] = m
	}
	for _, p := range m[s.SceneBID] {
		if p.SegmentIDs[0] == s.ID {
			return // read twice (both scenes are in the list)
		}
	}
	m[s.SceneBID] = append(m[s.SceneBID], TracklistPassage{Start: s.AStart, End: s.AEnd, SceneStart: s.BStart, SceneEnd: s.BEnd,
		MatchType: s.MatchType, Confidence: s.Confidence, SegmentIDs: []uint{s.ID}})
}

// pairCoverage is the share of scene a found in scene b.
func (g *tracklistGraph) pairCoverage(a, b uint) float64 {
	duration := float64(g.in.scenes[a].Duration)
	if duration <= 0 {
		return 0
	}
	// The limits of a passage are known within a second or so
	slack := min(2, duration*0.1)
	return min(1, (unionLength(g.byScene[a][b])+slack)/duration)
}

func (g *tracklistGraph) whole(a, b uint) bool {
	return len(g.byScene[a][b]) > 0 && g.pairCoverage(a, b) >= g.in.copyCoverage
}

// copies tells whether two scenes are the same video.
func (g *tracklistGraph) copies(a, b uint) bool { return g.whole(a, b) && g.whole(b, a) }

// copyGroups gives the scenes that are copies of each other the same number.
func (g *tracklistGraph) copyGroups(ids []uint) map[uint]uint {
	root := make(map[uint]uint, len(ids))
	for _, id := range ids {
		root[id] = id
	}
	find := func(id uint) uint {
		for root[id] != id {
			id = root[id]
		}
		return id
	}
	for _, a := range ids {
		for b := range g.byScene[a] {
			if _, ok := root[b]; ok && a < b && g.copies(a, b) {
				ra, rb := find(a), find(b)
				root[max(ra, rb)] = min(ra, rb)
			}
		}
	}
	out := make(map[uint]uint, len(ids))
	for _, id := range ids {
		out[id] = find(id)
	}
	return out
}

// sceneStats tells how much a scene looks like an assembly of others.
type sceneStats struct {
	coverage float64 // share of the scene found elsewhere, copies left out
	sources  int     // different scenes found at different places
}

func (g *tracklistGraph) stats(id uint) sceneStats {
	type part struct {
		TracklistPassage
		other uint
	}
	var parts []part
	var all []TracklistPassage
	for other, passages := range g.byScene[id] {
		if _, ok := g.in.scenes[other]; !ok || g.copies(id, other) {
			continue
		}
		for _, p := range passages {
			parts = append(parts, part{p, other})
			all = append(all, p)
		}
	}
	sort.Slice(parts, func(i, j int) bool {
		if parts[i].length() != parts[j].length() {
			return parts[i].length() > parts[j].length()
		}
		return parts[i].SegmentIDs[0] < parts[j].SegmentIDs[0]
	})
	seen := map[uint]bool{}
	var picked []TracklistPassage
	for _, p := range parts {
		if !seen[p.other] && !overlapsAny(p.TracklistPassage, picked) {
			seen[p.other] = true
			picked = append(picked, p.TracklistPassage)
		}
	}
	st := sceneStats{sources: len(picked)}
	if d := float64(g.in.scenes[id].Duration); d > 0 {
		st.coverage = min(1, unionLength(all)/d)
	}
	return st
}

// direction is 1 when the current scene uses the other one, -1 when the other one uses it,
// 0 when the passages don't tell.
func (g *tracklistGraph) direction(other uint, own sceneStats) int {
	a, aSaid := declaredCompilation(g.in.scenes[g.in.sceneID])
	b, bSaid := declaredCompilation(g.in.scenes[other])
	if a != b {
		if a {
			return 1
		}
		return -1
	}
	// A scene said not to be a compilation uses no other one
	theirs := g.stats(other)
	uses := !(aSaid && !a) && g.looksBuiltFrom(g.in.sceneID, other, own, theirs)
	used := !(bSaid && !b) && g.looksBuiltFrom(other, g.in.sceneID, theirs, own)
	switch {
	case uses && !used:
		return 1
	case used && !uses:
		return -1
	}
	return 0
}

// declaredCompilation tells whether a scene is declared as a compilation, and whether somebody
// said so or the contrary (an editor, else the type of the scene).
func declaredCompilation(s data.SegmentScene) (compilation, said bool) {
	if s.IsCompilation != nil {
		return *s.IsCompilation, true
	}
	compilation = s.Type == data.SceneTypeCompilation || s.Type == data.SceneTypePMV
	return compilation, compilation
}

// looksBuiltFrom tells whether a looks like an assembly that uses b.
func (g *tracklistGraph) looksBuiltFrom(a, b uint, sa, sb sceneStats) bool {
	wholeB, wholeA := g.whole(b, a), g.whole(a, b)
	if wholeB != wholeA {
		// One is entirely in the other: a full clip in a compilation, or a teaser cut from the
		// full video. Only a longer scene made of several ones settles it.
		return wholeB && sa.sources >= 2 && sa.coverage >= tracklistCompilationCover
	}
	if sa.coverage >= tracklistCompilationCover && sa.coverage >= 2*sb.coverage {
		return true
	}
	return sb.sources <= 1 && ((sa.sources >= 3 && sa.coverage >= tracklistCompilationCover) ||
		(sa.sources >= 2 && sa.coverage >= 2*sb.coverage))
}

func (g *tracklistGraph) relation(other uint) string {
	switch {
	case g.whole(other, g.in.sceneID):
		return TracklistContains
	case g.whole(g.in.sceneID, other):
		return TracklistContained
	}
	return TracklistPartial
}

// onlyAtEdges tells whether the common passages are at the start (or at the end) of both
// scenes: a shared intro or outro, not an excerpt.
func (g *tracklistGraph) onlyAtEdges(other uint) bool {
	here, there := float64(g.in.scenes[g.in.sceneID].Duration), float64(g.in.scenes[other].Duration)
	for _, p := range g.byScene[g.in.sceneID][other] {
		start := p.Start < tracklistEdgeSeconds && p.SceneStart < tracklistEdgeSeconds
		end := p.End > here-tracklistEdgeSeconds && p.SceneEnd > there-tracklistEdgeSeconds
		if !start && !end {
			return false
		}
	}
	return true
}

// entries picks the best source of each place, the other ones become copies or alternatives.
// What they cover beyond the picked ones is a part of its own, and the pieces of one excerpt are
// joined.
func (g *tracklistGraph) entries(sources []uint, groups map[uint]uint) []TracklistEntry {
	var all []TracklistMatch
	for _, id := range sources {
		for _, p := range g.byScene[g.in.sceneID][id] {
			all = append(all, TracklistMatch{TracklistPassage: p, Scene: g.card(id)})
		}
	}
	score := func(m TracklistMatch) float64 { return m.length() * m.Confidence }
	sort.Slice(all, func(i, j int) bool {
		if score(all[i]) != score(all[j]) {
			return score(all[i]) > score(all[j])
		}
		return all[i].SegmentIDs[0] < all[j].SegmentIDs[0]
	})

	entries := []TracklistEntry{}
	var attached []TracklistMatch
	for _, m := range all {
		best, bestOverlap := -1, 0.0
		for i := range entries {
			if o := overlapShareOf(m.TracklistPassage, entries[i].TracklistPassage); o >= tracklistOverlap && o > bestOverlap {
				best, bestOverlap = i, o
			}
		}
		if best < 0 {
			entries = append(entries, TracklistEntry{TracklistMatch: m, Copies: []TracklistMatch{}, Alternatives: []TracklistMatch{}})
			continue
		}
		entries[best].attach(m, groups)
		attached = append(attached, m)
	}
	for _, m := range attached {
		for _, rest := range uncovered(m, entries) {
			entries = append(entries, TracklistEntry{TracklistMatch: rest, Copies: []TracklistMatch{}, Alternatives: []TracklistMatch{}})
		}
	}
	for i := range entries {
		entries[i].preferBestCopy()
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Start < entries[j].Start })
	return joinEntries(entries, groups)
}

// uncovered cuts a match to the places no entry covers, the ones too short to be a part left out.
func uncovered(m TracklistMatch, entries []TracklistEntry) []TracklistMatch {
	var over []TracklistPassage
	for _, e := range entries {
		if e.End > m.Start && e.Start < m.End {
			over = append(over, e.TracklistPassage)
		}
	}
	sort.Slice(over, func(i, j int) bool { return over[i].Start < over[j].Start })
	var out []TracklistMatch
	at := m.Start
	add := func(until float64) {
		if until-at < tracklistMinGap {
			return
		}
		rest := m
		rest.Start, rest.End = at, until
		rest.SceneStart, rest.SceneEnd = m.SceneStart+at-m.Start, m.SceneEnd-(m.End-until)
		rest.SegmentIDs = append([]uint(nil), m.SegmentIDs...)
		out = append(out, rest)
	}
	for _, p := range over {
		add(p.Start)
		at = max(at, p.End)
	}
	add(m.End)
	return out
}

// joinEntries makes one entry of the consecutive ones (sorted by start) that are pieces of the
// same excerpt.
func joinEntries(entries []TracklistEntry, groups map[uint]uint) []TracklistEntry {
	out := entries[:0]
	for _, e := range entries {
		if n := len(out); n > 0 && continues(out[n-1].TracklistMatch, e.TracklistMatch, groups) {
			out[n-1].join(e, groups)
			continue
		}
		out = append(out, e)
	}
	return out
}

// continues tells whether b is the same excerpt as a, going on (maybe in another file of it).
func continues(a, b TracklistMatch, groups map[uint]uint) bool {
	return groups[a.Scene.ID] == groups[b.Scene.ID] && b.Start-a.End <= tracklistJoinHole &&
		math.Abs((b.SceneStart-b.Start)-(a.SceneEnd-a.End)) <= tracklistJoinOffset
}

func (e *TracklistEntry) join(next TracklistEntry, groups map[uint]uint) {
	if total := e.length() + next.length(); total > 0 {
		e.Confidence = (e.Confidence*e.length() + next.Confidence*next.length()) / total
	}
	if e.MatchType != next.MatchType {
		e.MatchType = matching.SegmentBoth
	}
	e.End, e.SceneEnd = max(e.End, next.End), max(e.SceneEnd, next.SceneEnd)
	for _, m := range slices.Concat([]TracklistMatch{next.TracklistMatch}, next.Copies, next.Alternatives) {
		e.attach(m, groups)
	}
}

// attach adds a match found at the place of the entry.
func (e *TracklistEntry) attach(m TracklistMatch, groups map[uint]uint) {
	if m.Scene.ID == e.Scene.ID {
		e.addSegments(m.SegmentIDs)
		return
	}
	list := &e.Alternatives
	if groups[m.Scene.ID] == groups[e.Scene.ID] {
		list = &e.Copies
	}
	for i := range *list {
		if (*list)[i].Scene.ID == m.Scene.ID {
			(*list)[i].addSegments(m.SegmentIDs)
			return
		}
	}
	if list == &e.Copies || len(*list) < tracklistMaxAlternatives {
		*list = append(*list, m)
	}
}

// preferBestCopy shows the best file of the source, the others stay as copies.
func (e *TracklistEntry) preferBestCopy() {
	for i := range e.Copies {
		if betterCopy(e.Copies[i].Scene, e.Scene) {
			e.TracklistMatch, e.Copies[i] = e.Copies[i], e.TracklistMatch
		}
	}
}

func betterCopy(a, b TracklistScene) bool {
	if x, y := min(a.Width, a.Height), min(b.Width, b.Height); x != y {
		return x > y
	}
	if a.Duration != b.Duration {
		return a.Duration > b.Duration
	}
	return a.ID < b.ID
}

func (g *tracklistGraph) gaps(entries []TracklistEntry) ([]TracklistGap, float64) {
	gaps, covered, at := []TracklistGap{}, 0.0, 0.0
	add := func(until float64) {
		if until-at >= tracklistMinGap {
			gaps = append(gaps, TracklistGap{Start: at, End: until})
		}
	}
	for _, e := range entries {
		add(e.Start)
		covered += max(0, e.End-max(at, e.Start))
		at = max(at, e.End)
	}
	add(float64(g.in.scenes[g.in.sceneID].Duration))
	return gaps, covered
}

// others lists scenes with their passages, the copies of a same video together.
func (g *tracklistGraph) others(ids []uint, groups map[uint]uint, withRelation bool) []TracklistOther {
	index := map[uint]int{}
	out := []TracklistOther{}
	for _, id := range ids {
		o := TracklistOther{Scene: g.card(id), Copies: []TracklistScene{}, Passages: append([]TracklistPassage{}, g.byScene[g.in.sceneID][id]...)}
		sort.Slice(o.Passages, func(i, j int) bool { return o.Passages[i].SceneStart < o.Passages[j].SceneStart })
		if withRelation {
			o.Relation = g.relation(id)
		}
		i, ok := index[groups[id]]
		if !ok {
			index[groups[id]] = len(out)
			out = append(out, o)
			continue
		}
		if betterCopy(o.Scene, out[i].Scene) {
			o.Copies = append(out[i].Copies, out[i].Scene)
			out[i] = o
		} else {
			out[i].Copies = append(out[i].Copies, o.Scene)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return unionLength(out[i].Passages) > unionLength(out[j].Passages) })
	return out
}

func (g *tracklistGraph) card(id uint) TracklistScene {
	s := g.in.scenes[id]
	return TracklistScene{ID: s.ID, Title: s.Title, Duration: s.Duration, Width: s.Width, Height: s.Height, ThumbnailPath: s.ThumbnailPath}
}

func overlapsAny(p TracklistPassage, others []TracklistPassage) bool {
	for _, o := range others {
		if overlapShareOf(p, o) >= tracklistOverlap {
			return true
		}
	}
	return false
}

// overlapShareOf is the common part of two passages, as a share of the shorter one.
func overlapShareOf(a, b TracklistPassage) float64 {
	shorter := min(a.length(), b.length())
	if shorter <= 0 {
		return 0
	}
	return max(0, min(a.End, b.End)-max(a.Start, b.Start)) / shorter
}

// unionLength is the time covered by passages, on the current scene side.
func unionLength(passages []TracklistPassage) float64 {
	sorted := append([]TracklistPassage(nil), passages...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].Start < sorted[j].Start })
	total, at := 0.0, math.Inf(-1)
	for _, p := range sorted {
		if p.End > at {
			total += p.End - max(at, p.Start)
			at = p.End
		}
	}
	return total
}

// ---------------------------------------------------------------------------------------
// Reading a tracklist, markers and playlists made from it
// ---------------------------------------------------------------------------------------

// GetTracklist returns the tracklist of a living scene. It only reads what was computed: it
// works without ClickHouse.
func (s *SegmentService) GetTracklist(sceneID uint) (*Tracklist, error) {
	own, err := s.repo.GetScenes([]uint{sceneID})
	if err != nil {
		return nil, apperrors.NewInternalError("failed to get the scene", err)
	}
	if len(own) == 0 {
		return nil, apperrors.ErrSceneNotFound(sceneID)
	}
	cfg, err := s.Settings()
	if err != nil {
		return nil, err
	}
	empty := buildTracklist(tracklistInput{sceneID: sceneID})
	if !cfg.Enabled {
		empty.Analysis = data.AnalysisSceneOff
		return empty, nil
	}
	empty.IsCompilation = own[0].IsCompilation
	if empty.Analysis, err = s.analysis.SceneStatus(s.kind(), sceneID); err != nil {
		return nil, apperrors.NewInternalError("failed to get the state of the analysis", err)
	}
	if s.index == nil && empty.Analysis != data.AnalysisDone {
		empty.Analysis = data.AnalysisSceneOff
	}

	segments, err := s.repo.ListTouching([]uint{sceneID}, tracklistMaxSegments)
	if err != nil {
		return nil, apperrors.NewInternalError("failed to list the shared passages", err)
	}
	if len(segments) == 0 {
		return empty, nil
	}
	partners := otherScenes(segments, sceneID)
	more, err := s.repo.ListTouching(partners, tracklistMaxPartnerSegments)
	if err != nil {
		return nil, apperrors.NewInternalError("failed to list the shared passages", err)
	}
	segments = append(segments, more...)
	rows, err := s.repo.GetScenes(append(otherScenes(segments, sceneID), sceneID))
	if err != nil {
		return nil, apperrors.NewInternalError("failed to get the scenes of the tracklist", err)
	}
	scenes := make(map[uint]data.SegmentScene, len(rows))
	for _, r := range rows {
		scenes[r.ID] = r
	}
	out := buildTracklist(tracklistInput{sceneID: sceneID, scenes: scenes, segments: segments, copyCoverage: cfg.CopyCoverage})
	out.Analysis, out.IsCompilation = empty.Analysis, empty.IsCompilation
	return out, nil
}

// SetCompilation records whether a scene is a compilation when the passages don't tell; nil
// goes back to the automatic decision.
func (s *SegmentService) SetCompilation(sceneID uint, isCompilation *bool, userID uint) error {
	scenes, err := s.repo.GetScenes([]uint{sceneID})
	if err != nil {
		return apperrors.NewInternalError("failed to get the scene", err)
	}
	if len(scenes) == 0 {
		return apperrors.ErrSceneNotFound(sceneID)
	}
	if err := s.repo.SetCompilation(sceneID, isCompilation, userID); err != nil {
		return apperrors.NewInternalError("failed to save", err)
	}
	return nil
}

// otherScenes lists the scenes of passages but one.
func otherScenes(segments []data.SceneSegment, but uint) []uint {
	seen := map[uint]bool{but: true}
	var out []uint
	for _, s := range segments {
		for _, id := range [2]uint{s.SceneAID, s.SceneBID} {
			if !seen[id] {
				seen[id] = true
				out = append(out, id)
			}
		}
	}
	return out
}

// tracklistMarkers is the part of MarkerService a tracklist uses.
type tracklistMarkers interface {
	ListMarkers(userID, sceneID uint) ([]data.MarkerWithTags, error)
	CreateMarker(userID, sceneID uint, timestamp int, endTimestamp *int, label, color string, canCreateLabel bool) (*data.UserSceneMarker, error)
}

// tracklistPlaylists is the part of PlaylistService a tracklist uses.
type tracklistPlaylists interface {
	Create(viewer *UserAccess, input CreatePlaylistInput) (*data.Playlist, error)
}

// TracklistMarkersResult counts the markers made from a tracklist.
type TracklistMarkersResult struct {
	Created int `json:"created"`
	// Existing parts already had a marker of the user, Refused ones are over the limit of
	// markers per scene
	Existing int `json:"existing"`
	Refused  int `json:"refused"`
}

const tracklistMarkerTolerance = 2 // seconds

// CreateMarkers adds a marker of the user on each entry of a compilation, except where the
// user already has one.
func (s *SegmentService) CreateMarkers(access *UserAccess, sceneID uint) (*TracklistMarkersResult, error) {
	list, err := s.tracklistWithEntries(sceneID)
	if err != nil {
		return nil, err
	}
	cfg, err := s.Settings()
	if err != nil {
		return nil, err
	}
	userID := viewerID(access)
	markers, err := s.markers.ListMarkers(userID, sceneID)
	if err != nil {
		return nil, err
	}
	taken := make([]int, len(markers))
	for i, m := range markers {
		taken[i] = m.Timestamp
	}
	label, canCreate := cfg.MarkerLabel, access.Has(PermMarkerLabelsManage)
	res := &TracklistMarkersResult{}
	for _, e := range list.Entries {
		start, end := int(e.Start), int(math.Round(e.End))
		if hasMarkerNear(taken, start) {
			res.Existing++
			continue
		}
		if len(taken) >= maxMarkersPerScene {
			res.Refused++
			continue
		}
		var endAt *int
		if end > start {
			endAt = &end
		}
		_, err := s.markers.CreateMarker(userID, sceneID, start, endAt, label, "", canCreate)
		if err != nil && label != "" && apperrors.IsValidation(err) {
			// The label does not exist and this user may not create it: markers without label
			label = ""
			_, err = s.markers.CreateMarker(userID, sceneID, start, endAt, label, "", canCreate)
		}
		if err != nil {
			return res, err
		}
		taken = append(taken, start)
		res.Created++
	}
	return res, nil
}

func hasMarkerNear(taken []int, at int) bool {
	for _, t := range taken {
		if t >= at-tracklistMarkerTolerance && t <= at+tracklistMarkerTolerance {
			return true
		}
	}
	return false
}

// CreatePlaylist makes a private playlist of the scenes a compilation is made of, in order.
func (s *SegmentService) CreatePlaylist(access *UserAccess, sceneID uint, name string) (*data.Playlist, error) {
	list, err := s.tracklistWithEntries(sceneID)
	if err != nil {
		return nil, err
	}
	if name == "" {
		scenes, err := s.repo.GetScenes([]uint{sceneID})
		if err != nil || len(scenes) == 0 {
			return nil, apperrors.NewInternalError("failed to get the scene", err)
		}
		name = truncateRunes("Tracklist: "+scenes[0].Title, 200)
	}
	seen := map[uint]bool{}
	var ids []uint
	for _, e := range list.Entries {
		if !seen[e.Scene.ID] {
			seen[e.Scene.ID] = true
			ids = append(ids, e.Scene.ID)
		}
	}
	return s.playlists.Create(access, CreatePlaylistInput{Name: name, SceneIDs: ids})
}

func (s *SegmentService) tracklistWithEntries(sceneID uint) (*Tracklist, error) {
	list, err := s.GetTracklist(sceneID)
	if err != nil {
		return nil, err
	}
	if len(list.Entries) == 0 {
		return nil, apperrors.NewValidationError(fmt.Sprintf("scene %d has no tracklist", sceneID))
	}
	return list, nil
}
