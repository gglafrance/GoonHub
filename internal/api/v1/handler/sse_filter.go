package handler

import (
	"strings"

	"goonhub/internal/core"
)

// sseEventRule says who receives an event type and which data fields they see. Fields not
// listed are never sent (allowlist): a field added later to an event stays private until
// it is listed here.
type sseEventRule struct {
	// require is the permission needed to receive the event at all ("" = every user)
	require string
	// passAll sends the data as is (the required permission already covers all of it)
	passAll bool
	// fields maps an allowed data key to the permissions needed to see it (none = everyone)
	fields map[string][]string
	// targeted events are personal: only sent when published to one user (EventBus.
	// PublishToUser), never as a broadcast
	targeted bool
}

var (
	sseTechnical      = []string{core.PermFilesViewTech}
	sseTechnicalPaths = []string{core.PermFilesViewTech, core.PermFilesViewPaths}
	sseSize           = []string{core.PermFilesViewSize}
)

// sseEventRules lists every event type the server publishes (core.EventBus).
var sseEventRules = map[string]sseEventRule{
	// Processing of a scene
	"scene:metadata_complete":            {fields: map[string][]string{"duration": nil, "width": nil, "height": nil}},
	"scene:thumbnail_complete":           {fields: map[string][]string{"thumbnail_path": nil}},
	"scene:sprites_complete":             {fields: map[string][]string{"vtt_path": nil, "sprite_sheet_path": nil}},
	"scene:animated_thumbnails_complete": {},
	"scene:fingerprint_complete":         {fields: map[string][]string{"fingerprint_type": sseTechnical}},
	"scene:integrity_complete":           {require: core.PermIntegrityView, fields: map[string][]string{"scene_id": nil, "status": nil, "mode": nil, "error_count": nil}},
	"scene:completed":                    {},
	"scene:failed":                       {fields: map[string][]string{"phase": nil, "error": sseTechnicalPaths}},
	"scene:cancelled":                    {fields: map[string][]string{"phase": nil}},
	"scene:timed_out":                    {fields: map[string][]string{"phase": nil}},
	// Library changes
	"scene:trashed":       {fields: map[string][]string{"title": nil, "trashed_at": nil}},
	"scene:restored":      {fields: map[string][]string{"title": nil}},
	"scene:deleted":       {fields: map[string][]string{"title": nil}},
	"scenes_bulk_updated": {},
	"scenes_bulk_trashed": {},
	"scenes_bulk_deleted": {},
	// Job queue
	"scene:retry_scheduled": {require: core.PermJobsViewStatus, fields: map[string][]string{"job_id": nil, "phase": nil, "retry_count": nil, "max_retries": nil, "next_retry_at": nil}},
	"scene:dlq_added":       {require: core.PermJobsViewStatus, fields: map[string][]string{"job_id": nil, "phase": nil, "failure_count": nil}},
	"scene:dlq_retry":       {require: core.PermJobsViewStatus, fields: map[string][]string{"job_id": nil, "phase": nil}},
	"scene:dlq_abandoned":   {require: core.PermJobsViewStatus, fields: map[string][]string{"job_id": nil, "phase": nil}},
	"jobs:bulk_cancelled":   {require: core.PermJobsViewStatus, fields: map[string][]string{"phases": nil, "pending_cancelled": nil, "queued_skipped": nil, "running_cancelled": nil}},
	// Goon2gether: number of public lobbies (nav badge), no personal data
	"together:public_count": {require: core.PermTogetherUse, fields: map[string][]string{"count": nil}},
	// What's new: an announcement was published, edited or deleted (no data, docs/WHATS_NEW.md)
	core.AnnouncementsChangedEvent: {},
	// Instance default theme and accent changed (docs/THEMES.md): public, like GET /appearance
	core.AppearanceDefaultEvent: {fields: map[string][]string{"theme": nil, "accent_color": nil}},
	// Account created through an invite (docs/INVITES.md): the invite managers get it; the
	// inviter gets their own copy targeted at them
	core.EventInviteRedeemed: {require: core.PermInvitesManageAll, fields: map[string][]string{"invite_id": nil, "user_id": nil, "username": nil, "role": nil, "inviter_id": nil, "inviter_username": nil}},
	// qBittorrent integration (docs/TORRENTS.md): torrents:view; the byte counts need
	// files:view_size. No path is ever sent.
	core.TorrentStatusEvent:    {require: core.PermTorrentsView, fields: map[string][]string{"enabled": nil, "connected": nil, "error": nil, "busy": nil, "client_latency_ms": nil}},
	core.TorrentUpdatedEvent:   {require: core.PermTorrentsView, fields: map[string][]string{"torrents": nil, "sizes": sseSize}},
	core.TorrentAddedEvent:     {require: core.PermTorrentsView, fields: map[string][]string{"id": nil, "torrent_id": nil, "name": nil}},
	core.TorrentRemovedEvent:   {require: core.PermTorrentsView, fields: map[string][]string{"id": nil, "torrent_id": nil}},
	core.TorrentCompletedEvent: {require: core.PermTorrentsView, fields: map[string][]string{"id": nil, "torrent_id": nil, "name": nil}},
	core.TorrentResyncEvent:    {require: core.PermTorrentsView},
	core.TorrentTransferEvent:  {require: core.PermTorrentsView, fields: map[string][]string{"dl_speed": nil, "up_speed": nil, "dl_limit": nil, "up_limit": nil, "alt_speed": nil, "free_space": nil, "connection_status": nil}},
	// ops feature: notifications (toasts), health checks, disk guard, throttling
	core.TorrentErrorEvent:     {require: core.PermTorrentsView, fields: map[string][]string{"id": nil, "torrent_id": nil, "name": nil, "state": nil}},
	core.TorrentImportedEvent:  {require: core.PermTorrentsView, fields: map[string][]string{"id": nil, "torrent_id": nil, "name": nil, "count": nil, "scene_id": nil, "title": nil}},
	core.TorrentDiskGuardEvent: {require: core.PermTorrentsView, fields: map[string][]string{"action": nil, "storage_path_id": nil, "storage_name": nil, "free": nil, "count": nil, "names": nil}},
	core.TorrentHealthEvent:    {require: core.PermTorrentsView, fields: map[string][]string{"running": nil, "checked_at": nil, "counts": nil}},
	// TV channels (docs/TV_CHANNELS.md): read again, no data
	core.TVChangedEvent:       {require: core.PermTVWatch}, // the other tv: events are targeted
	core.TorrentThrottleEvent: {require: core.PermTorrentsView, fields: map[string][]string{"engaged": nil}},
}

// sseTargetedPrefixes are the event families that are always personal (targeted at one
// user): a broadcast of such an event is dropped. Presence and other per-user features add
// their prefix here. session:* (docs/SESSIONS.md) are broadcast for the server-side
// consumers only: they carry IP addresses and never reach a browser.
var sseTargetedPrefixes = []string{"social:", "presence:", "chat:", "settings:", "session:", "watch_later:", "feed:", "playlist:", "mosaic:", "swipe:", "library_map:", "tier_list:", "tv:"}

// sseRuleFor returns the rule of an event type. jobs:* need jobs:view_status, scan:* (absolute
// paths of the library files) need storage:manage, with their data as is; social:*,
// presence:*, chat:* (messages, docs/MESSAGES.md), settings:* (the header layout,
// docs/NAVIGATION.md), watch_later:* (the queue changed, docs/WATCH_LATER.md), feed:* (new
// activities, docs/ACTIVITY_FEED.md) and playlist:* (collaborative playlists,
// docs/COLLABORATIVE_PLAYLISTS.md), mosaic:* (saved mosaics, docs/MOSAIC.md), swipe:*
// (Swipe Match, docs/SWIPE_MATCH.md), library_map:* (the user watched something, docs/LIBRARY_MAP.md) and
// tier_list:* (docs/TIER_LISTS.md) are targeted, as the live side of the TV channels (tv:*,
// docs/TV_CHANNELS.md) but for tv:changed. An unknown type is sent without its data.
func sseRuleFor(eventType string) sseEventRule {
	if rule, ok := sseEventRules[eventType]; ok {
		return rule
	}
	for _, prefix := range sseTargetedPrefixes {
		if strings.HasPrefix(eventType, prefix) {
			return sseEventRule{targeted: true}
		}
	}
	switch {
	case strings.HasPrefix(eventType, "scan:"):
		return sseEventRule{require: core.PermStorageManage, passAll: true}
	case strings.HasPrefix(eventType, "jobs:"):
		return sseEventRule{require: core.PermJobsViewStatus}
	case strings.HasPrefix(eventType, "torrent:"):
		// torrent events of the features not listed above: torrents:view, data not sent
		// until listed here
		return sseEventRule{require: core.PermTorrentsView}
	}
	return sseEventRule{}
}

// eventForUser returns the event as a user may see it, false when it must not be sent. An
// event targeted at a user (core.SceneEvent.UserID) goes to that user only, data as is; a
// targeted event type that was broadcast is dropped. Otherwise a superuser gets every event
// as is.
func eventForUser(event core.SceneEvent, access *core.UserAccess) (core.SceneEvent, bool) {
	if access == nil {
		return event, false
	}
	if event.UserID != 0 {
		return event, event.UserID == access.UserID
	}
	rule := sseRuleFor(event.Type)
	if rule.targeted {
		return event, false
	}
	if access.Superuser {
		return event, true
	}
	if rule.require != "" && !access.Has(rule.require) {
		return event, false
	}
	if rule.passAll || event.Data == nil {
		return event, true
	}
	data, ok := event.Data.(map[string]any)
	if !ok || len(rule.fields) == 0 {
		event.Data = nil
		return event, true
	}
	out := make(map[string]any, len(data))
	for k, v := range data {
		needs, allowed := rule.fields[k]
		if !allowed {
			continue
		}
		visible := true
		for _, p := range needs {
			if !access.Has(p) {
				visible = false
				break
			}
		}
		if visible {
			out[k] = v
		}
	}
	event.Data = out
	return event, true
}
