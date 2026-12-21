// Package pmv builds the edit of a PMV (docs/PMV.md): a music video made of short excerpts of
// scenes cut on the beat. Everything here is pure: no database, no file, no clock, and the
// same input always gives the same edit.
//
// An edit is a plain list of cuts covering the music without a hole, each with its source
// (scene, in and out points) and its place on the timeline, so that it can be played by the
// browser today and rendered to a file later.
package pmv

import (
	"fmt"
	"math"
	"sort"
	"strings"

	"goonhub/pkg/beat"
)

// Framings of an excerpt whose shape differs from the picture.
const (
	FitCrop    = "crop"
	FitBlur    = "blur"
	FitContain = "contain"
)

// Orders of the excerpts.
const (
	// OrderIntensity puts the strongest moments on the strongest parts of the music
	OrderIntensity = "intensity"
	// OrderTheme follows Settings.LabelOrder from the start to the end of the music
	OrderTheme = "theme"
	// OrderRandom ignores the strength of the moments
	OrderRandom = "random"
)

// Orientations kept.
const (
	OrientationAny       = "any"
	OrientationLandscape = "landscape"
	OrientationPortrait  = "portrait"
)

const (
	// MinCutLength is the shortest cut accepted (seconds)
	MinCutLength = 0.1
	// maxLabelOrder bounds Settings.LabelOrder
	maxLabelOrder = 100
	// maxMixSections bounds the per-section volumes
	maxMixSections = 100
)

// Cut is one excerpt on the timeline. Times are in seconds; In and Out are positions in the
// scene, Start and End positions in the music, and both ranges have the same length.
type Cut struct {
	ID       string `json:"id"`
	SceneID  uint   `json:"scene_id"`
	MarkerID uint   `json:"marker_id,omitempty"`
	// Label of the marker the excerpt comes from (information for the editor)
	Label  string  `json:"label,omitempty"`
	In     float64 `json:"src_in"`
	Out    float64 `json:"src_out"`
	Start  float64 `json:"start"`
	End    float64 `json:"end"`
	Locked bool    `json:"locked,omitempty"`
	// Fit overrides the framing of the project for this cut
	Fit string `json:"fit,omitempty"`
}

// Length is how long the cut lasts.
func (c Cut) Length() float64 { return c.End - c.Start }

// Section is a part of the music (beat.Section) with an identity kept through the edits.
type Section struct {
	ID     string  `json:"id"`
	Start  float64 `json:"start"`
	End    float64 `json:"end"`
	Kind   string  `json:"kind"`
	Energy float64 `json:"energy"`
}

// Rhythm is the beat grid and the sections the edit follows: the analysis of the track, or
// the user's corrections.
type Rhythm struct {
	BPM         float64   `json:"bpm"`
	Beats       []float64 `json:"beats"`
	BeatsPerBar int       `json:"beats_per_bar"`
	Downbeat    int       `json:"downbeat"`
	Sections    []Section `json:"sections"`
	// Edited: corrected by the user
	Edited bool `json:"edited"`
}

// RhythmFromAnalysis is the rhythm of a track as detected.
func RhythmFromAnalysis(a *beat.Analysis) Rhythm {
	r := Rhythm{BPM: a.BPM, Beats: a.Beats, BeatsPerBar: a.BeatsPerBar, Downbeat: a.Downbeat}
	for i, s := range a.Sections {
		r.Sections = append(r.Sections, Section{ID: fmt.Sprintf("s%d", i+1), Start: s.Start, End: s.End, Kind: s.Kind, Energy: s.Energy})
	}
	return r
}

// Pace is how many beats a cut lasts in each kind of section (0.5 to 32).
type Pace struct {
	Calm  float64 `json:"calm"`
	Build float64 `json:"build"`
	Drop  float64 `json:"drop"`
}

func (p Pace) of(kind string) float64 {
	switch kind {
	case beat.SectionCalm:
		return p.Calm
	case beat.SectionDrop:
		return p.Drop
	default:
		return p.Build
	}
}

// MixLevel is the volume (percent) of the music and of the original sound.
type MixLevel struct {
	Music    int `json:"music"`
	Original int `json:"original"`
}

// Mix is the sound of the project. Sections overrides it by section id, or by kind of section
// (the id wins).
type Mix struct {
	MixLevel
	Sections map[string]MixLevel `json:"sections,omitempty"`
}

// Effects are the visual effects synchronised on the beat.
type Effects struct {
	Flash bool `json:"flash"`
	Zoom  bool `json:"zoom"`
	Fade  bool `json:"fade"`
	// Strength in percent
	Strength int `json:"strength"`
}

// Settings are the choices of a project.
type Settings struct {
	// Seed of the random choices: the same seed gives the same edit
	Seed      uint32  `json:"seed"`
	Pace      Pace    `json:"pace"`
	Variation float64 `json:"variation"`
	MinShot   float64 `json:"min_shot"`
	MaxShot   float64 `json:"max_shot"`
	Order     string  `json:"order"`
	// LabelOrder lists the marker labels from soft to intense (OrderTheme)
	LabelOrder   []string `json:"label_order"`
	Orientation  string   `json:"orientation"`
	Fit          string   `json:"fit"`
	PreferDirect bool     `json:"prefer_direct"`
	Mix          Mix      `json:"mix"`
	Effects      Effects  `json:"effects"`
}

// DefaultSettings are those of a new project.
func DefaultSettings() Settings {
	return Settings{
		Seed: 1, Pace: Pace{Calm: 8, Build: 4, Drop: 2}, Variation: 0.3, MinShot: 0.4, MaxShot: 8,
		Order: OrderIntensity, LabelOrder: []string{}, Orientation: OrientationAny, Fit: FitBlur,
		PreferDirect: true, Mix: Mix{MixLevel: MixLevel{Music: 100}}, Effects: Effects{Zoom: true, Strength: 50},
	}
}

// Normalized returns the settings with every value within its bounds: unknown words become
// the default ones.
func (s Settings) Normalized() Settings {
	def := DefaultSettings()
	s.Pace.Calm = clampOr(s.Pace.Calm, 0.5, 32, def.Pace.Calm)
	s.Pace.Build = clampOr(s.Pace.Build, 0.5, 32, def.Pace.Build)
	s.Pace.Drop = clampOr(s.Pace.Drop, 0.5, 32, def.Pace.Drop)
	s.Variation = clamp(s.Variation, 0, 1)
	s.MinShot = clampOr(s.MinShot, 0.2, 30, def.MinShot)
	s.MaxShot = clampOr(s.MaxShot, 0.5, 60, def.MaxShot)
	if s.MaxShot < s.MinShot {
		s.MaxShot = s.MinShot
	}
	s.Order = oneOf(s.Order, def.Order, OrderIntensity, OrderTheme, OrderRandom)
	s.Orientation = oneOf(s.Orientation, def.Orientation, OrientationAny, OrientationLandscape, OrientationPortrait)
	s.Fit = oneOf(s.Fit, def.Fit, FitCrop, FitBlur, FitContain)
	labels := make([]string, 0, len(s.LabelOrder))
	for _, l := range s.LabelOrder {
		if l = strings.TrimSpace(l); l != "" && len(l) <= 400 && len(labels) < maxLabelOrder {
			labels = append(labels, l)
		}
	}
	s.LabelOrder = labels
	s.Mix.MixLevel = s.Mix.MixLevel.normalized()
	if len(s.Mix.Sections) > 0 {
		sections := map[string]MixLevel{}
		for _, id := range sortedNames(s.Mix.Sections) {
			if len(id) <= 32 && len(sections) < maxMixSections {
				sections[id] = s.Mix.Sections[id].normalized()
			}
		}
		s.Mix.Sections = sections
	}
	s.Effects.Strength = clampInt(s.Effects.Strength, 0, 100)
	return s
}

func (m MixLevel) normalized() MixLevel {
	return MixLevel{Music: clampInt(m.Music, 0, 100), Original: clampInt(m.Original, 0, 100)}
}

func sortedNames(m map[string]MixLevel) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func clamp(v, lo, hi float64) float64 {
	if math.IsNaN(v) {
		return lo
	}
	return math.Min(hi, math.Max(lo, v))
}

func clampOr(v, lo, hi, def float64) float64 {
	if v <= 0 || math.IsNaN(v) {
		return def
	}
	return clamp(v, lo, hi)
}

func clampInt(v, lo, hi int) int { return min(hi, max(lo, v)) }

func oneOf(v, def string, allowed ...string) string {
	for _, a := range allowed {
		if v == a {
			return v
		}
	}
	return def
}

func round3(v float64) float64 { return math.Round(v*1000) / 1000 }
