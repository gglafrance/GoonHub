package core

import (
	"strings"

	"goonhub/internal/data"
)

// AuditAction describes an action key of the audit log (docs/AUDIT_LOG.md): its category,
// a human label (the default summary) and its severity.
type AuditAction struct {
	Key      string `json:"key"`
	Category string `json:"category"`
	Label    string `json:"label"`
	Severity string `json:"severity"`
}

// AuditCategory groups actions (filters, webhook event picker).
type AuditCategory struct {
	Key   string `json:"key"`
	Label string `json:"label"`
}

const (
	sevInfo     = data.AuditSeverityInfo
	sevNotice   = data.AuditSeverityNotice
	sevWarning  = data.AuditSeverityWarning
	sevCritical = data.AuditSeverityCritical
)

// Action keys recorded by services (the API ones are in the route catalog,
// internal/api/audit_catalog.go).
const (
	AuditActionLogin           = "auth.login"
	AuditActionLoginFailed     = "auth.login_failed"
	AuditActionLoginBlocked    = "auth.login_blocked"
	AuditActionLockout         = "auth.lockout"
	AuditActionTrashAutoPurge  = "trash.auto_purge"
	AuditActionDupScheduledDel = "duplicates.scheduled_delete"
	AuditActionScanStarted     = "scan.started"
	AuditActionScanFinished    = "scan.finished"
	AuditActionSystemStarted   = "system.started"
	AuditActionAuditPurge      = "audit.retention_purge"
	auditActionDropped         = "audit.entries_dropped"
	AuditActionWebhookDisabled = "webhook.auto_disabled"
	// Generic entries of the API routes missing from the route catalog
	AuditActionAPICreate = "api.create"
	AuditActionAPIUpdate = "api.update"
	AuditActionAPIDelete = "api.delete"
)

// AuditCategories lists the categories, in display order. A new category is one line here.
var AuditCategories = []AuditCategory{
	{"auth", "Sign-in"},
	{"user", "Users"},
	{"role", "Roles"},
	{"invite", "Invites"},
	{"session", "Sessions"},
	{"settings", "Settings"},
	{"storage", "Storage paths"},
	{"scan", "Scans"},
	{"scene", "Scenes"},
	{"trash", "Trash"},
	{"duplicates", "Duplicates"},
	{"copies", "Copies"},
	{"tag", "Tags"},
	{"actor", "Actors"},
	{"studio", "Studios"},
	{"marker", "Markers"},
	{"playlist", "Playlists"},
	{"mosaic", "Mosaics"},
	{"swipe", "Swipe Match"},
	{"pmv", "PMVs"},
	{"duel", "Duels"},
	{"tier_list", "Tier lists"},
	{"tv", "TV channels"},
	{"share", "Share links"},
	{"jobs", "Jobs"},
	{"worker", "Remote workers"},
	{"library_health", "Library health"},
	{"analysis", "Fingerprint analyses"},
	{"import", "Import"},
	{"torrent", "Torrents"},
	{"together", "Goon2gether"},
	{"profile", "Profiles"},
	{"audit", "Audit log"},
	{"webhook", "Webhooks"},
	{"system", "System"},
	{"api", "Other requests"},
}

// auditActionList is the action catalog. A new action is one line: key, category, label,
// severity. The category of a key is its prefix unless given.
var auditActionList = []AuditAction{
	// Sign-in (recorded by the login middleware, not by the route catalog)
	{AuditActionLogin, "auth", "Signed in", sevInfo},
	{AuditActionLoginFailed, "auth", "Failed sign-in", sevWarning},
	{AuditActionLoginBlocked, "auth", "Sign-in refused: account locked", sevWarning},
	{AuditActionLockout, "auth", "Account locked after failed sign-ins", sevCritical},
	{"auth.logout", "auth", "Signed out", sevInfo},
	{"auth.password_change", "auth", "Changed their password", sevNotice},
	{"auth.username_change", "auth", "Changed their username", sevNotice},

	// Invites and sessions
	{"invite.create", "invite", "Created an invitation link", sevNotice},
	{"invite.revoke", "invite", "Revoked an invitation link", sevInfo},
	{"invite.delete", "invite", "Deleted an invitation link", sevInfo},
	{"session.revoke_own", "session", "Signed out one of their devices", sevInfo},
	{"session.revoke_others", "session", "Signed out all their other devices", sevNotice},
	{"session.revoke", "session", "Signed out a user's device", sevWarning},
	{"session.revoke_user", "session", "Signed out all devices of a user", sevWarning},
	{"session.revoke_everyone", "session", "Signed out every user", sevCritical},

	// Users and roles
	{"user.create", "user", "Created a user", sevNotice},
	{"user.delete", "user", "Deleted a user", sevCritical},
	{"user.role_change", "user", "Changed a user's role", sevWarning},
	{"user.password_reset", "user", "Reset a user's password", sevWarning},
	{"user.permissions_change", "user", "Changed a user's permission overrides", sevWarning},
	{"user.share_markers_change", "user", "Changed a user's marker sharing", sevInfo},
	{"settings.appearance_default", "settings", "Changed the instance default theme", sevInfo},
	{"role.create", "role", "Created a role", sevNotice},
	{"role.update", "role", "Changed a role", sevWarning},
	{"role.delete", "role", "Deleted a role", sevWarning},
	{"role.permissions_change", "role", "Changed a role's permissions", sevWarning},

	// Settings
	{"settings.update", "settings", "Changed the app settings", sevWarning},
	{"settings.duels_update", "settings", "Changed the duel and tier list settings", sevNotice},
	{"settings.search_config_update", "settings", "Changed the search settings", sevNotice},
	{"settings.search_reindex", "settings", "Started a search reindex", sevNotice},
	{"settings.parsing_rules_update", "settings", "Changed the parsing rules", sevInfo},

	// Storage and scans
	{"storage_path.create", "storage", "Added a storage path", sevNotice},
	{"storage_path.update", "storage", "Changed a storage path", sevWarning},
	{"storage_path.delete", "storage", "Removed a storage path", sevCritical},
	{"scan.start", "scan", "Started a library scan", sevInfo},
	{"scan.cancel", "scan", "Cancelled the library scan", sevInfo},
	{AuditActionScanStarted, "scan", "Library scan started", sevInfo},
	{AuditActionScanFinished, "scan", "Library scan finished", sevInfo},

	// Scenes
	{"scene.upload", "scene", "Uploaded a scene", sevInfo},
	{"scene.update", "scene", "Edited a scene's details", sevInfo},
	{"scene.thumbnail_change", "scene", "Changed a scene's thumbnail", sevInfo},
	{"scene.tags_change", "scene", "Changed a scene's tags", sevInfo},
	{"scene.actors_change", "scene", "Changed a scene's actors", sevInfo},
	{"scene.studio_change", "scene", "Changed a scene's studio", sevInfo},
	{"scene.metadata_apply", "scene", "Applied PornDB metadata to a scene", sevInfo},
	{"scene.reprocess", "scene", "Reprocessed a scene", sevInfo},
	{"scene.process_phase", "scene", "Started a processing phase of a scene", sevInfo},
	{"scene.trash", "scene", "Moved a scene to the trash", sevNotice},
	{"scene.bulk_tags", "scene", "Changed the tags of several scenes", sevNotice},
	{"scene.bulk_actors", "scene", "Changed the actors of several scenes", sevNotice},
	{"scene.bulk_studio", "scene", "Changed the studio of several scenes", sevNotice},
	{"scene.bulk_delete", "scene", "Deleted scenes and their files", sevCritical},

	// Trash
	{"trash.restore", "trash", "Restored a scene from the trash", sevNotice},
	{"trash.restore_bulk", "trash", "Restored scenes from the trash", sevNotice},
	{"trash.delete_permanent", "trash", "Permanently deleted a scene and its file", sevCritical},
	{"trash.delete_bulk", "trash", "Permanently deleted scenes and their files", sevCritical},
	{"trash.empty", "trash", "Emptied the trash", sevCritical},
	{AuditActionTrashAutoPurge, "trash", "Trash auto-purge deleted expired scenes", sevWarning},

	// Duplicates and copies
	{"duplicates.resolve", "duplicates", "Resolved a duplicate group", sevWarning},
	{"duplicates.resolve_bulk", "duplicates", "Resolved duplicate groups", sevWarning},
	{"duplicates.trash_all", "duplicates", "Trashed every scene of a duplicate group", sevWarning},
	{"duplicates.trash_all_bulk", "duplicates", "Trashed every scene of duplicate groups", sevWarning},
	{"duplicates.dismiss", "duplicates", "Dismissed a duplicate group", sevInfo},
	{"duplicates.exclude", "duplicates", "Excluded scenes from a duplicate group", sevInfo},
	{"duplicates.set_best", "duplicates", "Chose the best scene of a duplicate group", sevInfo},
	{"duplicates.cancel_deletion", "duplicates", "Cancelled a scheduled deletion", sevNotice},
	{"duplicates.auto_select", "duplicates", "Auto-selected the best scenes", sevInfo},
	{"duplicates.config_update", "duplicates", "Changed the duplicate detection settings", sevWarning},
	{"duplicates.markers_dedup", "duplicates", "Folded duplicate markers", sevNotice},
	{AuditActionDupScheduledDel, "duplicates", "Scheduled deletion of resolved duplicates", sevWarning},
	{"copies.forget", "copies", "Forgot a copy", sevNotice},
	{"copies.forget_bulk", "copies", "Forgot copies", sevNotice},
	{"copies.delete_file", "copies", "Deleted the file of a copy", sevCritical},
	{"copies.delete_files_bulk", "copies", "Deleted the files of copies", sevCritical},
	{"copies.make_main", "copies", "Made a copy the main file", sevNotice},
	{"copies.separate", "copies", "Separated a copy into its own scene", sevNotice},
	{"copies.keep", "copies", "Kept one file of a scene and deleted the others", sevCritical},

	// Library metadata
	{"tag.create", "tag", "Created a tag", sevInfo},
	{"tag.update", "tag", "Changed a tag", sevInfo},
	{"tag.delete", "tag", "Deleted a tag", sevNotice},
	{"tag.merge", "tag", "Merged tags", sevWarning},
	{"actor.create", "actor", "Created an actor", sevInfo},
	{"actor.update", "actor", "Changed an actor", sevInfo},
	{"actor.delete", "actor", "Deleted an actor", sevNotice},
	{"actor.merge", "actor", "Merged actors", sevWarning},
	{"actor.image_upload", "actor", "Uploaded an actor image", sevInfo},
	{"studio.create", "studio", "Created a studio", sevInfo},
	{"studio.update", "studio", "Changed a studio", sevInfo},
	{"studio.delete", "studio", "Deleted a studio", sevNotice},
	{"studio.merge", "studio", "Merged studios", sevWarning},
	{"studio.logo_upload", "studio", "Uploaded a studio logo", sevInfo},

	// Markers
	{"marker.create", "marker", "Created a marker", sevInfo},
	{"marker.update", "marker", "Changed a marker", sevInfo},
	{"marker.delete", "marker", "Deleted a marker", sevInfo},
	{"marker.tags_change", "marker", "Changed a marker's tags", sevInfo},
	{"marker_label.create", "marker", "Created a marker label", sevInfo},
	{"marker_label.update", "marker", "Changed a marker label", sevInfo},
	{"marker_label.delete", "marker", "Deleted a marker label", sevNotice},
	{"marker_label.merge", "marker", "Merged marker labels", sevNotice},
	{"marker_label.tags_change", "marker", "Changed the default tags of marker labels", sevInfo},

	// Playlists and share links
	{"playlist.create", "playlist", "Created a playlist", sevInfo},
	{"playlist.update", "playlist", "Changed a playlist", sevInfo},
	{"playlist.delete", "playlist", "Deleted a playlist", sevInfo},
	{"playlist.items_change", "playlist", "Changed a playlist's items", sevInfo},
	{"playlist.tags_change", "playlist", "Changed a playlist's tags", sevInfo},
	{"playlist.duplicate", "playlist", "Duplicated a playlist", sevInfo},
	{"playlist.shares_change", "playlist", "Changed who a playlist is shared with", sevInfo},
	{"playlist.unpublish", "playlist", "Unpublished another user's public playlist", sevWarning},
	{"playlist.rules_change", "playlist", "Changed a smart playlist's rules", sevInfo},
	{"playlist.collaborator_invite", "playlist", "Invited a user to collaborate on a playlist", sevInfo},
	{"playlist.collaborator_role_change", "playlist", "Changed the role of a playlist collaborator", sevInfo},
	{"playlist.collaborator_remove", "playlist", "Removed a playlist collaborator or invitation", sevInfo},
	{"playlist.invitation_accept", "playlist", "Accepted an invitation to collaborate on a playlist", sevInfo},
	{"playlist.invitation_decline", "playlist", "Declined an invitation to collaborate on a playlist", sevInfo},
	{"playlist.leave", "playlist", "Left a collaborative playlist", sevInfo},
	{"settings.library_map_update", "settings", "Changed the library map settings", sevInfo},
	{"together.explore_together", "together", "Started a shared exploration of the library map", sevInfo},
	{"mosaic.create", "mosaic", "Created a mosaic", sevInfo},
	{"mosaic.delete", "mosaic", "Deleted a mosaic", sevInfo},
	{"mosaic.tiles_add", "mosaic", "Added to a mosaic", sevInfo},
	{"mosaic.tiles_remove", "mosaic", "Removed tiles from a mosaic", sevInfo},
	{"mosaic.duplicate", "mosaic", "Duplicated a mosaic", sevInfo},
	{"swipe.create", "swipe", "Created a Swipe Match session", sevInfo},
	{"swipe.end", "swipe", "Ended a Swipe Match session", sevInfo},
	{"swipe.delete", "swipe", "Deleted a Swipe Match session", sevInfo},
	{"swipe.settings_update", "swipe", "Changed the Swipe Match settings", sevNotice},
	{"pmv.create", "pmv", "Created a PMV", sevInfo},
	{"pmv.delete", "pmv", "Deleted a PMV", sevInfo},
	{"pmv.duplicate", "pmv", "Duplicated a PMV", sevInfo},
	{"pmv.visibility", "pmv", "Changed who sees a PMV", sevInfo},
	{"pmv.unpublish", "pmv", "Took a public PMV off the instance", sevWarning},
	{"pmv.track_upload", "pmv", "Uploaded music for a PMV", sevInfo},
	{"pmv.track_delete", "pmv", "Deleted the music of a PMV", sevInfo},
	{"pmv.settings_update", "pmv", "Changed the PMV settings", sevWarning},
	{"duel.start", "duel", "Started duels", sevInfo},
	{"duel.delete", "duel", "Deleted duels from their history", sevInfo},
	{"duel.ratings_apply", "duel", "Set star ratings from their duel ranking", sevNotice},
	{"tier_list.create", "tier_list", "Created a tier list", sevInfo},
	{"tier_list.update", "tier_list", "Changed a tier list", sevInfo},
	{"tier_list.delete", "tier_list", "Deleted a tier list", sevInfo},
	{"tier_list.items_add", "tier_list", "Added items to a tier list", sevInfo},
	{"tier_list.items_remove", "tier_list", "Removed items from a tier list", sevInfo},
	{"tier_list.refresh", "tier_list", "Refreshed a tier list from the duel ranking", sevInfo},
	{"tier_list.duplicate", "tier_list", "Duplicated a tier list", sevInfo},
	{"tier_list.playlist", "tier_list", "Made a playlist from a tier list", sevInfo},
	{"tier_list.unpublish", "tier_list", "Unpublished another user's public tier list", sevWarning},
	{"tv.settings_change", "tv", "Changed the TV settings", sevNotice},
	{"tv.schedules_rebuild", "tv", "Rebuilt every TV schedule", sevNotice},
	{"tv.channel_create", "tv", "Created a TV channel", sevInfo},
	{"tv.channel_update", "tv", "Changed a TV channel", sevInfo},
	{"tv.channel_delete", "tv", "Deleted a TV channel", sevNotice},
	{"tv.channel_duplicate", "tv", "Duplicated a TV channel", sevInfo},
	{"tv.channel_order", "tv", "Reordered the TV channels", sevInfo},
	{"tv.channel_rebuild", "tv", "Rebuilt the schedule of a TV channel", sevInfo},
	{"tv.channel_logo", "tv", "Changed the logo of a TV channel", sevInfo},
	{"tv.chat_moderate", "tv", "Deleted a message in the chat of a TV channel", sevNotice},
	{"share.create", "share", "Created a share link", sevNotice},
	{"share.delete", "share", "Deleted a share link", sevInfo},

	// Jobs and workers
	{"jobs.pool_config_update", "jobs", "Changed the worker pools", sevNotice},
	{"jobs.schedule_update", "jobs", "Changed the job schedule", sevNotice},
	{"jobs.processing_config_update", "jobs", "Changed the processing settings", sevNotice},
	{"jobs.trigger_config_update", "jobs", "Changed the triggers", sevNotice},
	{"jobs.retry_config_update", "jobs", "Changed the retry settings", sevNotice},
	{"jobs.bulk_trigger", "jobs", "Queued a phase for many scenes", sevNotice},
	{"jobs.retry_all_failed", "jobs", "Retried every failed job", sevNotice},
	{"jobs.retry_batch", "jobs", "Retried failed jobs", sevInfo},
	{"jobs.clear_failed", "jobs", "Cleared the failed jobs", sevNotice},
	{"jobs.bulk_cancel", "jobs", "Cancelled jobs in bulk", sevWarning},
	{"jobs.failing_bulk", "jobs", "Acted on failing scenes", sevInfo},
	{"jobs.failing_retry", "jobs", "Retried a failing scene", sevInfo},
	{"jobs.failing_clear", "jobs", "Cleared a failing scene", sevInfo},
	{"jobs.history_purge", "jobs", "Purged the job history", sevWarning},
	{"jobs.cancel", "jobs", "Cancelled a job", sevInfo},
	{"jobs.retry", "jobs", "Retried a job", sevInfo},
	{"jobs.transcode_cache_clear", "jobs", "Cleared the transcode cache", sevNotice},
	{"jobs.dlq_retry", "jobs", "Retried a dead-lettered job", sevInfo},
	{"jobs.dlq_abandon", "jobs", "Abandoned a dead-lettered job", sevNotice},
	{"worker.create", "worker", "Created a remote worker", sevNotice},
	{"worker.update", "worker", "Changed a remote worker", sevNotice},
	{"worker.delete", "worker", "Deleted a remote worker", sevWarning},
	{"worker.token_rotate", "worker", "Rotated a remote worker's token", sevWarning},
	{"worker.routing_update", "worker", "Changed the worker phase routing", sevNotice},

	// Other admin areas
	{"library_health.task_start", "library_health", "Started a library health task", sevNotice},
	{"library_health.task_cancel", "library_health", "Cancelled a library health task", sevInfo},
	{"integrity.check_scene", "library_health", "Queued an integrity check of a scene", sevInfo},
	{"integrity.run", "library_health", "Queued integrity checks", sevNotice},
	{"tracklist.settings_update", "analysis", "Changed the tracklist settings", sevNotice},
	{"tracklist.run_start", "analysis", "Started the tracklist analysis of the library", sevNotice},
	{"tracklist.run_pause", "analysis", "Paused the tracklist analysis", sevInfo},
	{"tracklist.run_resume", "analysis", "Resumed the tracklist analysis", sevInfo},
	{"tracklist.run_cancel", "analysis", "Cancelled the tracklist analysis", sevInfo},
	{"tracklist.analyze_scene", "analysis", "Queued the tracklist analysis of a scene", sevInfo},
	{"tracklist.hide", "analysis", "Hid tracklist entries", sevNotice},
	{"tracklist.restore", "analysis", "Restored tracklist entries", sevInfo},
	{"tracklist.compilation", "analysis", "Told whether a scene is a compilation", sevInfo},
	{"tracklist.markers", "analysis", "Created markers from a tracklist", sevInfo},
	{"tracklist.playlist", "analysis", "Created a playlist from a tracklist", sevInfo},
	{"import.scene", "import", "Imported a scene", sevInfo},
	{"import.marker", "import", "Imported a marker", sevInfo},
	{"together.lobby_create", "together", "Opened a watch lobby", sevInfo},
	{"together.lobby_close", "together", "Closed a watch lobby", sevInfo},
	{"together.emote_upload", "together", "Uploaded an emote", sevInfo},
	{"together.emote_rename", "together", "Renamed an emote", sevInfo},
	{"together.emote_delete", "together", "Deleted an emote", sevInfo},
	{"profile.update", "profile", "Changed their profile", sevInfo},

	// Torrents (docs/TORRENTS.md)
	{"torrent.add", "torrent", "Added torrents", sevNotice},
	{"torrent.start", "torrent", "Started torrents", sevInfo},
	{"torrent.stop", "torrent", "Stopped torrents", sevInfo},
	{"torrent.recheck", "torrent", "Rechecked torrents", sevInfo},
	{"torrent.reannounce", "torrent", "Reannounced torrents", sevInfo},
	{"torrent.toggle_sequential", "torrent", "Toggled sequential download of torrents", sevInfo},
	{"torrent.toggle_first_last", "torrent", "Toggled first and last pieces first of torrents", sevInfo},
	{"torrent.category_change", "torrent", "Changed the category of torrents", sevInfo},
	{"torrent.tags_change", "torrent", "Changed the tags of torrents", sevInfo},
	{"torrent.share_limits_change", "torrent", "Changed the share limits of torrents", sevInfo},
	{"torrent.delete", "torrent", "Removed torrents (with their files when asked)", sevCritical},
	{"torrent.category_create", "torrent", "Created a torrent category", sevInfo},
	{"torrent.category_update", "torrent", "Changed a torrent category", sevNotice},
	{"torrent.category_delete", "torrent", "Removed torrent categories", sevNotice},
	{"torrent.tag_create", "torrent", "Created torrent tags", sevInfo},
	{"torrent.tag_delete", "torrent", "Removed torrent tags", sevInfo},
	{"torrent.file_priorities", "torrent", "Changed the file selection of a torrent", sevInfo},
	{"torrent.settings_update", "torrent", "Changed the qBittorrent integration settings", sevWarning},
	{"torrent.client_preferences_update", "torrent", "Changed the qBittorrent preferences", sevWarning},
	{"torrent.link_run", "torrent", "Linked a torrent's files to the library", sevInfo},
	{"torrent.verify", "torrent", "Verified a torrent's files against the library", sevInfo},
	{"torrent.link", "torrent", "Linked a torrent file to a scene", sevInfo},
	{"torrent.unlink", "torrent", "Unlinked torrent files from their scenes", sevInfo},
	{"torrent.adopt", "torrent", "Adopted library files into a torrent", sevNotice},
	{"torrent.link_backfill", "torrent", "Started linking every torrent to the library", sevNotice},
	{"torrent.link_backfill_cancel", "torrent", "Cancelled the torrent library linking", sevInfo},
	{"torrent.link_settings_update", "torrent", "Changed the torrent library settings", sevNotice},
	{"torrent.health_run", "torrent", "Started a torrent health check", sevInfo},
	{"torrent.health_repair", "torrent", "Repaired torrent health issues", sevNotice},
	{"torrent.bulk", "torrent", "Ran a bulk action on torrents", sevWarning},
	{"torrent.disk_release", "torrent", "Restarted the torrents stopped by the disk guard", sevNotice},
	{"torrent.ops_settings_update", "torrent", "Changed the torrent operations settings", sevNotice},
	{"torrent.seeding_run", "torrent", "Ran the seeding rotation", sevInfo},
	{"torrent.seeding_override", "torrent", "Changed the seeding override of a torrent", sevInfo},
	{"torrent.seeding_settings_update", "torrent", "Changed the seeding rotation settings", sevNotice},
	{"torrent.seeding_policy_create", "torrent", "Created a tracker seeding policy", sevNotice},
	{"torrent.seeding_policy_update", "torrent", "Changed a tracker seeding policy", sevNotice},
	{"torrent.seeding_policy_delete", "torrent", "Deleted a tracker seeding policy", sevNotice},
	{"torrent.rss_feed_add", "torrent", "Added an RSS feed", sevNotice},
	{"torrent.rss_feed_remove", "torrent", "Removed an RSS feed", sevNotice},
	{"torrent.rss_feed_refresh", "torrent", "Refreshed RSS feeds", sevInfo},
	{"torrent.rss_article_add", "torrent", "Added a torrent from an RSS article", sevNotice},
	{"torrent.rss_rule_update", "torrent", "Saved an RSS download rule", sevNotice},
	{"torrent.rss_rule_remove", "torrent", "Removed an RSS download rule", sevNotice},
	{"torrent.rss_follow", "torrent", "Followed a performer for automatic downloads", sevNotice},
	{"torrent.rss_follows_sync", "torrent", "Synced the performer follows with the RSS rules", sevInfo},
	{"torrent.indexer_download", "torrent", "Downloaded a .torrent from a tracker for the Add dialog", sevInfo},
	{"torrent.indexer_account_update", "torrent", "Changed a tracker account", sevNotice},
	{"torrent.indexer_crawl", "torrent", "Controlled the indexing of a tracker", sevNotice},
	{"torrent.indexer_proxy_create", "torrent", "Added a tracker proxy", sevNotice},
	{"torrent.indexer_proxy_update", "torrent", "Changed a tracker proxy", sevNotice},
	{"torrent.indexer_proxy_delete", "torrent", "Deleted a tracker proxy", sevNotice},
	{"torrent.indexer_exclusion_add", "torrent", "Added a tracker exclusion rule", sevInfo},
	{"torrent.indexer_exclusion_delete", "torrent", "Removed a tracker exclusion rule", sevInfo},
	{"torrent.rss_unfollow", "torrent", "Stopped following a performer for downloads", sevInfo},
	{"torrent.preview_start", "torrent", "Fetched the previews of a torrent", sevInfo},
	{"torrent.preview_done", "torrent", "Finished previewing a torrent", sevInfo},
	{"torrent.preview_peek", "torrent", "Requested a video peek of a torrent file", sevInfo},
	{"torrent.preview_peek_cancel", "torrent", "Cancelled a video peek", sevInfo},
	{"torrent.preview_discard", "torrent", "Deleted the partial data of a video peek", sevWarning},
	{"torrent.preview_settings_update", "torrent", "Changed the torrent preview settings", sevNotice},

	// Webhooks (docs/WEBHOOKS.md)
	{"webhook.create", "webhook", "Created a webhook", sevNotice},
	{"webhook.update", "webhook", "Changed a webhook", sevNotice},
	{"webhook.delete", "webhook", "Deleted a webhook", sevNotice},
	{"webhook.test", "webhook", "Sent a webhook test message", sevInfo},
	{AuditActionWebhookDisabled, "webhook", "Webhook turned off: Discord says it no longer exists", sevWarning},

	// Audit log and system
	{"audit.export", "audit", "Exported the audit log", sevNotice},
	{AuditActionAuditPurge, "audit", "Audit log retention purge", sevInfo},
	{auditActionDropped, "audit", "Audit entries dropped (writer queue full)", sevWarning},
	{AuditActionSystemStarted, "system", "GoonHub started", sevInfo},
	{AuditActionAPICreate, "api", "API request (create)", sevInfo},
	{AuditActionAPIUpdate, "api", "API request (update)", sevInfo},
	{AuditActionAPIDelete, "api", "API request (delete)", sevInfo},
}

var auditActionIndex = func() map[string]AuditAction {
	m := make(map[string]AuditAction, len(auditActionList))
	for _, a := range auditActionList {
		m[a.Key] = a
	}
	return m
}()

// AuditActions returns the action catalog in display order.
func AuditActions() []AuditAction {
	out := make([]AuditAction, len(auditActionList))
	copy(out, auditActionList)
	return out
}

// LookupAuditAction returns the catalog entry of an action key.
func LookupAuditAction(key string) (AuditAction, bool) {
	a, ok := auditActionIndex[key]
	return a, ok
}

// auditCategoryOf returns the category of an action: its catalog category, else the key
// prefix before the first dot.
func auditCategoryOf(action string) string {
	if a, ok := auditActionIndex[action]; ok {
		return a.Category
	}
	if i := strings.IndexByte(action, '.'); i > 0 {
		return action[:i]
	}
	return "api"
}

// ValidAuditSeverity reports whether s is a severity of the audit log.
func ValidAuditSeverity(s string) bool {
	switch s {
	case sevInfo, sevNotice, sevWarning, sevCritical:
		return true
	}
	return false
}

// auditLinkableResources are the resource types whose current name and page can be looked
// up (data.AuditRepository.ResourceRefs).
var auditLinkableResources = map[string]bool{
	"scene": true, "user": true, "tag": true, "actor": true, "studio": true, "playlist": true,
	"duplicate_group": true, "storage_path": true, "role": true, "marker_label": true, "worker": true,
	"webhook": true,
}

// AuditResourceLinkable reports whether entries of the resource type can link to it.
func AuditResourceLinkable(resourceType string) bool {
	return auditLinkableResources[resourceType]
}
