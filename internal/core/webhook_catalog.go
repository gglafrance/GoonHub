package core

import (
	"fmt"
	"time"
)

// Webhook event severities (embed colors). "success" is for good news (new content).
const (
	WebhookSeverityInfo     = "info"
	WebhookSeveritySuccess  = "success"
	WebhookSeverityNotice   = "notice"
	WebhookSeverityWarning  = "warning"
	WebhookSeverityCritical = "critical"
)

// Webhook event filters (data.WebhookEventFilter fields an event type supports).
const (
	WebhookFilterOnlyFailures = "only_failures"
	WebhookFilterMinCount     = "min_count"
	WebhookFilterMinSeverity  = "min_severity"
	WebhookFilterActions      = "actions"
	WebhookFilterCategories   = "categories"
	WebhookFilterTypes        = "types"
)

// Webhook event types (docs/WEBHOOKS.md).
const (
	WebhookEventScenesAdded     = "scenes.added"
	WebhookEventScanStarted     = "scan.started"
	WebhookEventScanFinished    = "scan.finished"
	WebhookEventDuplicatesFound = "duplicates.found"
	WebhookEventTrashPurged     = "trash.purged"
	WebhookEventHealthProblems  = "library.health_problems"
	WebhookEventLowDiskSpace    = "storage.low_space"
	WebhookEventJobsFailed      = "jobs.failed"
	WebhookEventJobsDeadLetter  = "jobs.dead_lettered"
	WebhookEventWorkerOnline    = "worker.connected"
	WebhookEventWorkerOffline   = "worker.disconnected"
	WebhookEventSystemStarted   = "system.started"
	WebhookEventLoginFailed     = "security.login_failed"
	WebhookEventLockout         = "security.lockout"
	WebhookEventUserCreated     = "users.created"
	WebhookEventPublicLobby     = "together.public_lobby"
	WebhookEventAuditAction     = "audit.action"
	WebhookEventBusEvent        = "bus.event"
	// qBittorrent integration (docs/TORRENTS.md): torrent_webhooks.go
	WebhookEventTorrentCompleted = "torrents.completed"
	WebhookEventTorrentError     = "torrents.error"
	WebhookEventTorrentDiskGuard = "torrents.disk_guard"
)

// WebhookEventCategory groups the event types in the picker.
type WebhookEventCategory struct {
	Key   string `json:"key"`
	Label string `json:"label"`
}

// WebhookEventCategories lists the picker groups, in display order.
var WebhookEventCategories = []WebhookEventCategory{
	{"library", "Library"},
	{"processing", "Processing"},
	{"security", "Security"},
	{"community", "Community"},
	{"torrents", "Torrents"},
	{"system", "System"},
	{"advanced", "Advanced"},
}

// WebhookEventType describes an event a webhook can subscribe to.
type WebhookEventType struct {
	Key         string `json:"key"`
	Category    string `json:"category"`
	Label       string `json:"label"`
	Description string `json:"description"`
	// Severity is the default severity (embed color)
	Severity string `json:"severity"`
	// Digest events are gathered over the webhook's digest window and sent as one message
	Digest bool `json:"digest"`
	// Filters are the filter fields the type supports
	Filters []string `json:"filters"`
	// digestTitle titles a digest of count events
	digestTitle func(count int) string
	// sample is the event shown by the preview
	sample func() WebhookEvent
}

func plural(n int, one, many string) string {
	if n == 1 {
		return fmt.Sprintf("1 %s", one)
	}
	return fmt.Sprintf("%d %s", n, many)
}

// webhookEventList is the event catalog. Adding a type is one entry here plus one line in a
// source mapping (webhookAuditSources, webhookBusSources) or a call to WebhookService.Emit.
var webhookEventList = []WebhookEventType{
	{
		Key: WebhookEventScenesAdded, Category: "library", Label: "New scenes",
		Description: "Scenes added by scans, uploads and imports, as one digest per window (count and a few titles)",
		Severity:    WebhookSeveritySuccess, Digest: true, Filters: []string{WebhookFilterMinCount},
		digestTitle: func(n int) string { return plural(n, "new scene", "new scenes") },
		sample: func() WebhookEvent {
			return WebhookEvent{Type: WebhookEventScenesAdded, Count: 12, Items: []WebhookItem{
				{Title: "Sunset session", Path: "/watch/1201", Image: sceneImage("1201")},
				{Title: "Studio tour, part 2", Path: "/watch/1202", Image: sceneImage("1202")},
				{Title: "Behind the scenes", Path: "/watch/1203", Image: sceneImage("1203")},
			}}
		},
	},
	{
		Key: WebhookEventScanStarted, Category: "library", Label: "Scan started",
		Description: "A library scan started (manually or on schedule)", Severity: WebhookSeverityInfo,
		sample: func() WebhookEvent {
			return WebhookEvent{Type: WebhookEventScanStarted, Title: "Library scan started", Path: "/settings?tab=storage"}
		},
	},
	{
		Key: WebhookEventScanFinished, Category: "library", Label: "Scan finished",
		Description: "A library scan ended, with its numbers (added, removed, moved, errors)", Severity: WebhookSeverityInfo,
		Filters: []string{WebhookFilterOnlyFailures},
		sample: func() WebhookEvent {
			return WebhookEvent{Type: WebhookEventScanFinished, Title: "Library scan completed", Path: "/settings?tab=storage",
				Fields: []WebhookField{{"Added", "12", true}, {"Removed", "1", true}, {"Moved", "3", true}, {"Errors", "0", true}, {"Duration", "4m 12s", true}}}
		},
	},
	{
		Key: WebhookEventDuplicatesFound, Category: "library", Label: "Duplicates found",
		Description: "Scenes found to be duplicates of others, as one digest per window", Severity: WebhookSeverityNotice,
		Digest: true, Filters: []string{WebhookFilterMinCount},
		digestTitle: func(n int) string { return plural(n, "scene matched as a duplicate", "scenes matched as duplicates") },
		sample: func() WebhookEvent {
			return WebhookEvent{Type: WebhookEventDuplicatesFound, Count: 4, Path: "/duplicates", Items: []WebhookItem{{Title: "Sunset session", Path: "/watch/1201", Image: sceneImage("1201")}}}
		},
	},
	{
		Key: WebhookEventTrashPurged, Category: "library", Label: "Automatic deletions",
		Description: "The trash auto-purge or the scheduled deletion of resolved duplicates deleted scenes and their files",
		Severity:    WebhookSeverityWarning, Filters: []string{WebhookFilterMinCount},
		sample: func() WebhookEvent {
			return WebhookEvent{Type: WebhookEventTrashPurged, Title: "Trash auto-purge deleted 8 scenes", Count: 8,
				Fields: []WebhookField{{"Deleted", "8", true}, {"Freed", "14.2 GB", true}, {"Retention", "7 days", true}}}
		},
	},
	{
		Key: WebhookEventHealthProblems, Category: "library", Label: "Library health problems",
		Description: "A library health check found missing or unreadable files", Severity: WebhookSeverityWarning,
		Filters: []string{WebhookFilterMinCount},
		sample: func() WebhookEvent {
			return WebhookEvent{Type: WebhookEventHealthProblems, Title: "Library health check found 3 problems", Count: 3, Path: "/settings?tab=health",
				Fields: []WebhookField{{"Missing", "2", true}, {"Unreadable", "1", true}, {"Checked", "4,210", true}}}
		},
	},
	{
		Key: WebhookEventLowDiskSpace, Category: "system", Label: "Low disk space",
		Description: "A storage path has less free space than webhooks.low_disk_percent (sent once until it recovers)",
		Severity:    WebhookSeverityCritical,
		sample: func() WebhookEvent {
			return WebhookEvent{Type: WebhookEventLowDiskSpace, Title: "Low disk space on Main library", Path: "/settings?tab=storage",
				Fields: []WebhookField{{"Free", "41.0 GB (3.2%)", true}, {"Total", "1.3 TB", true}}}
		},
	},
	{
		Key: WebhookEventJobsFailed, Category: "processing", Label: "Failed jobs",
		Description: "Processing jobs that failed, as one digest per window (by phase)", Severity: WebhookSeverityWarning,
		Digest: true, Filters: []string{WebhookFilterMinCount},
		digestTitle: func(n int) string { return plural(n, "job failed", "jobs failed") },
		sample: func() WebhookEvent {
			return WebhookEvent{Type: WebhookEventJobsFailed, Count: 6, Path: "/settings?tab=jobs&subtab=history&status=failed", Items: []WebhookItem{{Title: "sprites"}, {Title: "thumbnail"}}}
		},
	},
	{
		Key: WebhookEventJobsDeadLetter, Category: "processing", Label: "Dead-lettered jobs",
		Description: "Jobs moved to the dead letter queue after their retries, as one digest per window; min_count is the growth threshold",
		Severity:    WebhookSeverityCritical, Digest: true, Filters: []string{WebhookFilterMinCount},
		digestTitle: func(n int) string {
			return plural(n, "job moved to the dead letter queue", "jobs moved to the dead letter queue")
		},
		sample: func() WebhookEvent {
			return WebhookEvent{Type: WebhookEventJobsDeadLetter, Count: 3, Path: "/settings?tab=jobs&subtab=dlq", Items: []WebhookItem{{Title: "fingerprint"}}}
		},
	},
	{
		Key: WebhookEventWorkerOnline, Category: "processing", Label: "Remote worker connected",
		Description: "A remote worker came online", Severity: WebhookSeveritySuccess,
		sample: func() WebhookEvent {
			return WebhookEvent{Type: WebhookEventWorkerOnline, Title: "Remote worker gpu-box is online", Path: "/settings?tab=workers"}
		},
	},
	{
		Key: WebhookEventWorkerOffline, Category: "processing", Label: "Remote worker disconnected",
		Description: "A remote worker stopped sending heartbeats", Severity: WebhookSeverityWarning,
		sample: func() WebhookEvent {
			return WebhookEvent{Type: WebhookEventWorkerOffline, Title: "Remote worker gpu-box is offline", Path: "/settings?tab=workers"}
		},
	},
	{
		Key: WebhookEventSystemStarted, Category: "system", Label: "GoonHub started",
		Description: "The server started (with its version)", Severity: WebhookSeverityInfo,
		sample: func() WebhookEvent {
			return WebhookEvent{Type: WebhookEventSystemStarted, Title: "GoonHub started", Fields: []WebhookField{{"Version", "a1b2c3d", true}}}
		},
	},
	{
		Key: WebhookEventLoginFailed, Category: "security", Label: "Failed sign-ins",
		Description: "Failed sign-ins and attempts on locked accounts, as one digest per window", Severity: WebhookSeverityWarning,
		Digest: true, Filters: []string{WebhookFilterMinCount},
		digestTitle: func(n int) string { return plural(n, "failed sign-in", "failed sign-ins") },
		sample: func() WebhookEvent {
			return WebhookEvent{Type: WebhookEventLoginFailed, Count: 5, Path: "/settings?tab=audit", Items: []WebhookItem{{Title: "admin from 203.0.113.7"}, {Title: "root from 203.0.113.7"}}}
		},
	},
	{
		Key: WebhookEventLockout, Category: "security", Label: "Account locked",
		Description: "An account was locked after repeated failed sign-ins", Severity: WebhookSeverityCritical,
		sample: func() WebhookEvent {
			return WebhookEvent{Type: WebhookEventLockout, Title: "Account admin locked after failed sign-ins", Path: "/settings?tab=audit",
				Fields: []WebhookField{{"IP", "203.0.113.7", true}}}
		},
	},
	{
		Key: WebhookEventUserCreated, Category: "community", Label: "New user",
		Description: "A user account was created", Severity: WebhookSeverityNotice,
		sample: func() WebhookEvent {
			return WebhookEvent{Type: WebhookEventUserCreated, Title: "New user: alice", Path: "/u/alice", Fields: []WebhookField{{"Role", "user", true}, {"By", "admin", true}}}
		},
	},
	{
		Key: WebhookEventPublicLobby, Category: "community", Label: "Public Goon2gether lobby",
		Description: "Someone opened a public watch lobby", Severity: WebhookSeverityInfo,
		sample: func() WebhookEvent {
			return WebhookEvent{Type: WebhookEventPublicLobby, Title: "alice opened a public lobby: Friday night", Path: "/together"}
		},
	},
	torrentWebhookCompleted,
	torrentWebhookError,
	torrentWebhookDiskGuard,
	// tracker index (docs/TRACKER_INDEX.md): tracker_index_wishlist.go
	trackerWebhookWishlistAdded,
	trackerWebhookWishlistRemoved,
	{
		Key: WebhookEventAuditAction, Category: "advanced", Label: "Audit log actions",
		Description: "Entries of the audit log: pick action keys and/or categories (docs/AUDIT_LOG.md), or a minimum severity",
		Severity:    WebhookSeverityInfo,
		Filters:     []string{WebhookFilterActions, WebhookFilterCategories, WebhookFilterMinSeverity, WebhookFilterOnlyFailures},
		sample: func() WebhookEvent {
			return WebhookEvent{Type: WebhookEventAuditAction, Severity: WebhookSeverityCritical, Title: "admin: Permanently deleted a scene and its file", Path: "/settings?tab=audit",
				Description: "Sunset session", Image: sceneImage("1201"), Fields: []WebhookField{{"Action", "`trash.delete_permanent`", true}, {"Result", "Succeeded", true}}}
		},
	},
	{
		Key: WebhookEventBusEvent, Category: "advanced", Label: "Live events",
		Description: "Raw live events of the event bus, by type (\"scene:trashed\", \"scan:*\"); their small fields are listed (they may hold titles and paths)",
		Severity:    WebhookSeverityInfo, Filters: []string{WebhookFilterTypes},
		sample: func() WebhookEvent {
			return WebhookEvent{Type: WebhookEventBusEvent, Title: "scene:trashed", Fields: []WebhookField{{"scene_id", "1201", true}, {"title", "Sunset session", true}}}
		},
	},
}

var webhookEventIndex = func() map[string]*WebhookEventType {
	m := make(map[string]*WebhookEventType, len(webhookEventList))
	for i := range webhookEventList {
		m[webhookEventList[i].Key] = &webhookEventList[i]
	}
	return m
}()

// WebhookEventTypes returns the event catalog in display order.
func WebhookEventTypes() []WebhookEventType {
	out := make([]WebhookEventType, len(webhookEventList))
	copy(out, webhookEventList)
	return out
}

// LookupWebhookEvent returns the catalog entry of an event type.
func LookupWebhookEvent(key string) (*WebhookEventType, bool) {
	t, ok := webhookEventIndex[key]
	return t, ok
}

// supportsFilter reports whether the event type has the filter field.
func (t *WebhookEventType) supportsFilter(name string) bool {
	for _, f := range t.Filters {
		if f == name {
			return true
		}
	}
	return false
}

// webhookAuditSources maps audit actions to the event types they produce (besides
// audit.action, which sees every entry). One line per mapping.
var webhookAuditSources = map[string]string{
	"scene.upload":             WebhookEventScenesAdded,
	"import.scene":             WebhookEventScenesAdded,
	AuditActionTrashAutoPurge:  WebhookEventTrashPurged,
	AuditActionDupScheduledDel: WebhookEventTrashPurged,
	AuditActionLoginFailed:     WebhookEventLoginFailed,
	AuditActionLoginBlocked:    WebhookEventLoginFailed,
	AuditActionLockout:         WebhookEventLockout,
	"user.create":              WebhookEventUserCreated,
	"together.lobby_create":    WebhookEventPublicLobby,
}

// webhookBusSources maps live events to the event types they produce (besides bus.event).
var webhookBusSources = map[string]string{
	"scan:scene_added": WebhookEventScenesAdded,
	"scan:started":     WebhookEventScanStarted,
	"scan:completed":   WebhookEventScanFinished,
	"scan:failed":      WebhookEventScanFinished,
	"scan:cancelled":   WebhookEventScanFinished,
	"scene:failed":     WebhookEventJobsFailed,
	"scene:dlq_added":  WebhookEventJobsDeadLetter,
	// qBittorrent integration
	TorrentCompletedEvent: WebhookEventTorrentCompleted,
	TorrentErrorEvent:     WebhookEventTorrentError,
	TorrentDiskGuardEvent: WebhookEventTorrentDiskGuard,
}

// webhookSeverityRank orders the severities (filters).
func webhookSeverityRank(s string) int {
	switch s {
	case WebhookSeverityCritical:
		return 4
	case WebhookSeverityWarning:
		return 3
	case WebhookSeverityNotice:
		return 2
	case WebhookSeveritySuccess, WebhookSeverityInfo:
		return 1
	}
	return 0
}

// WebhookField is a field of an embed.
type WebhookField struct {
	Name   string `json:"name"`
	Value  string `json:"value"`
	Inline bool   `json:"inline"`
}

// WebhookItem is one occurrence gathered by a digest (a scene, a failed phase...).
type WebhookItem struct {
	Title string `json:"title"`
	// Path is the app page of the item ("" = none)
	Path string `json:"path,omitempty"`
	// Image is the item's image (a scene thumbnail), attached in the image modes
	Image *WebhookImage `json:"image,omitempty"`
}

// WebhookEvent is an occurrence of an event type, before formatting.
type WebhookEvent struct {
	Type        string
	Severity    string
	Title       string
	Description string
	Fields      []WebhookField
	// Path is the app page the message links to ("" = none)
	Path string
	// Image is the event's image (before the items' ones)
	Image  *WebhookImage
	At     time.Time
	Failed bool
	// Count is what min_count compares (deleted scenes, problems; digest: the total)
	Count int
	// Items are the occurrences of a digest
	Items []WebhookItem
	// Action, Category and AuditSeverity are those of the audit entry (audit.action)
	Action        string
	Category      string
	AuditSeverity string
	// BusType is the live event type (bus.event)
	BusType string
}
