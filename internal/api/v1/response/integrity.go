package response

import (
	"time"

	"goonhub/internal/core"
)

// IntegrityItem is the integrity of a scene as a user may see it (docs/INTEGRITY_CHECK.md).
// The status needs integrity:view (checked by the route); the details follow the file
// information rules (docs/RBAC.md): the summary, the error lines, the decoded and declared
// durations, the suspect error and the modification time need files:view_technical, the file
// size files:view_size. Hidden fields are omitted.
type IntegrityItem struct {
	SceneID         uint       `json:"scene_id"`
	Title           string     `json:"title"`
	Duration        int        `json:"duration"`
	Status          *string    `json:"status"`
	Mode            *string    `json:"mode"`
	ErrorCount      *int       `json:"error_count"`
	CheckedAt       *time.Time `json:"checked_at"`
	CheckDurationMs *int64     `json:"check_duration_ms"`
	FileChanged     bool       `json:"file_changed"`
	Suspect         bool       `json:"suspect"`

	Summary         *string    `json:"summary,omitempty"`
	ErrorExcerpt    *string    `json:"error_excerpt,omitempty"`
	DecodedSeconds  *float64   `json:"decoded_seconds,omitempty"`
	ExpectedSeconds *float64   `json:"expected_seconds,omitempty"`
	FileModTime     *time.Time `json:"file_mod_time,omitempty"`
	SuspectError    *string    `json:"suspect_error,omitempty"`
	FileSize        *int64     `json:"file_size,omitempty"`
}

// ToIntegrityItem converts an item for a user with the given file visibility.
func ToIntegrityItem(it core.IntegrityItem, vis FileVisibility) IntegrityItem {
	out := IntegrityItem{
		SceneID:         it.SceneID,
		Title:           it.Title,
		Duration:        it.Duration,
		Status:          it.Status,
		Mode:            it.Mode,
		ErrorCount:      it.ErrorCount,
		CheckedAt:       it.CheckedAt,
		CheckDurationMs: it.CheckDurationMs,
		FileChanged:     it.FileChanged,
		Suspect:         it.SuspectError != nil && *it.SuspectError != "",
	}
	if vis.Technical {
		out.Summary = it.Summary
		out.ErrorExcerpt = it.ErrorExcerpt
		out.DecodedSeconds = it.DecodedSeconds
		out.ExpectedSeconds = it.ExpectedSeconds
		out.FileModTime = it.FileModTime
		out.SuspectError = it.SuspectError
	}
	if vis.Size {
		out.FileSize = it.FileSize
	}
	return out
}

// ToIntegrityItems converts a list of items.
func ToIntegrityItems(items []core.IntegrityItem, vis FileVisibility) []IntegrityItem {
	out := make([]IntegrityItem, len(items))
	for i := range items {
		out[i] = ToIntegrityItem(items[i], vis)
	}
	return out
}
