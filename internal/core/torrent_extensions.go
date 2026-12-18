package core

import (
	"context"
	"sync"

	"goonhub/internal/infrastructure/qbittorrent"
	"goonhub/pkg/torrentmeta"
)

// Annotation tones (badge colors in the Add dialog).
const (
	AnnotationInfo    = "info"
	AnnotationSuccess = "success"
	AnnotationWarning = "warning"
	AnnotationDanger  = "danger"
)

// TorrentAnnotation is a badge shown in the Add dialog, on one file or on the whole torrent.
type TorrentAnnotation struct {
	// Source is the id of the annotator (set by the service)
	Source string `json:"source"`
	// Kind is a machine-readable kind ("duplicate", "on_disk"...), Label the badge text
	Kind  string `json:"kind"`
	Label string `json:"label"`
	// Tone: info, success, warning, danger
	Tone   string `json:"tone"`
	Detail string `json:"detail,omitempty"`
	// SceneID links the badge to a scene (shown only to users with scenes:view: the
	// annotator decides with InspectContext.Access)
	SceneID *uint          `json:"scene_id,omitempty"`
	Data    map[string]any `json:"data,omitempty"`
	// Deselect suggests not downloading the file: the dialog unticks it by default
	Deselect bool `json:"deselect,omitempty"`
}

// InspectAnnotator adds annotations to the result of an inspect (Add dialog). Registered
// with TorrentHooks.AddInspectAnnotator. Annotate runs once per inspected torrent, after the
// file tree is known; an error is logged and the other annotators still run.
type InspectAnnotator interface {
	// ID identifies the annotator (TorrentAnnotation.Source)
	ID() string
	Annotate(ctx context.Context, in *InspectContext) error
}

// InspectContext is what an annotator sees of one inspected torrent, and where it writes.
type InspectContext struct {
	// Access of the user inspecting (check permissions before revealing scenes or paths)
	Access *UserAccess
	// Meta is the parsed .torrent; nil for a magnet (then Magnet is set)
	Meta   *torrentmeta.Torrent
	Magnet *torrentmeta.Magnet
	// TorrentID is the qBittorrent id
	TorrentID string
	// AlreadyInClient is true when qBittorrent already has the torrent
	AlreadyInClient bool
	// Snapshot of qBittorrent and the path mapper (nil-safe)
	Snapshot *TorrentSnapshot
	Mapper   *TorrentPathMapper

	mu           sync.Mutex
	fileNotes    map[int][]TorrentAnnotation
	torrentNotes []TorrentAnnotation
	source       string
}

// AnnotateFile adds a badge to the file with the given qBittorrent index.
func (c *InspectContext) AnnotateFile(index int, a TorrentAnnotation) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.fileNotes == nil {
		c.fileNotes = map[int][]TorrentAnnotation{}
	}
	a.Source = c.source
	c.fileNotes[index] = append(c.fileNotes[index], a)
}

// AnnotateTorrent adds a badge to the whole torrent.
func (c *InspectContext) AnnotateTorrent(a TorrentAnnotation) {
	c.mu.Lock()
	defer c.mu.Unlock()
	a.Source = c.source
	c.torrentNotes = append(c.torrentNotes, a)
}

// TorrentAddMode is a start mode of the Add dialog, registered with
// TorrentHooks.RegisterAddMode (the built-in modes are "start" and "stopped"). Only for
// .torrent files (a magnet has no file list before its metadata arrives).
type TorrentAddMode struct {
	ID          string `json:"id"`
	Label       string `json:"label"`
	Description string `json:"description"`
	// Permission needed to choose the mode besides torrents:add ("" = none)
	Permission string `json:"permission,omitempty"`
	// Apply adjusts the plan (priorities, start) before anything is sent to qBittorrent.
	Apply func(ctx context.Context, plan *TorrentAddPlan) error `json:"-"`
	// AfterAdd runs once the torrent is in qBittorrent with its priorities applied (and
	// started when plan.Start). An error is reported to the user (the torrent stays added).
	AfterAdd func(ctx context.Context, client qbittorrent.Client, plan *TorrentAddPlan) error `json:"-"`
}

// TorrentAddPlan is what will be done for one torrent of an add request.
type TorrentAddPlan struct {
	UserID    uint
	Meta      *torrentmeta.Torrent
	TorrentID string
	// Priorities holds the priority of every file by index (0 = do not download), from the
	// user's selection
	Priorities map[int]int
	// Start: start the torrent once the priorities are applied
	Start bool
	Mode  string
	// SavePath (qBittorrent side) and StoragePathID: a mode's Apply may change them (the
	// "Seed what I already have" mode points the torrent at existing files)
	SavePath      string
	StoragePathID uint
	// UseDownloadPath nil = qBittorrent default; a mode may force it off (data written in
	// place, never moved on completion)
	UseDownloadPath *bool
	Category        string
	Tags            []string
}

// SelectedIndexes returns the indexes with a priority above 0, sorted.
func (p *TorrentAddPlan) SelectedIndexes() []int {
	out := make([]int, 0, len(p.Priorities))
	if p.Meta != nil {
		for _, f := range p.Meta.Files {
			if p.Priorities[f.Index] > 0 {
				out = append(out, f.Index)
			}
		}
	}
	return out
}
