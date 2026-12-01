package api

import "goonhub/internal/api/middleware"

// Route catalog of the audit log (docs/AUDIT_LOG.md): "METHOD /api/v1/pattern" -> action,
// resource type, where the resource ID is, and which body fields go into the details.
// A mutating route missing here is still recorded with a generic entry (api.create,
// api.update, api.delete); a test checks that every key is a registered route and every
// action is in the core action catalog. Adding a route is one line.
type auditRoute = middleware.AuditRoute

const v1 = "/api/v1"

var auditRoutes = map[string]auditRoute{
	// Account
	"POST " + v1 + "/auth/logout":           {Action: "auth.logout"},
	"PUT " + v1 + "/settings/password":      {Action: "auth.password_change"},
	"PUT " + v1 + "/settings/username":      {Action: "auth.username_change", Fields: []string{"username"}},
	"PUT " + v1 + "/settings/parsing-rules": {Action: "settings.parsing_rules_update"},

	// Users and roles
	"POST " + v1 + "/admin/users":                  {Action: "user.create", Fields: []string{"username", "role"}},
	"PUT " + v1 + "/admin/users/:id/role":          {Action: "user.role_change", Resource: "user", IDParam: "id", Fields: []string{"role"}},
	"PUT " + v1 + "/admin/users/:id/share-markers": {Action: "user.share_markers_change", Resource: "user", IDParam: "id", Fields: []string{"share_markers"}},
	"PUT " + v1 + "/admin/users/:id/password":      {Action: "user.password_reset", Resource: "user", IDParam: "id"},
	"PUT " + v1 + "/admin/users/:id/permissions":   {Action: "user.permissions_change", Resource: "user", IDParam: "id", Fields: []string{"overrides"}},
	"DELETE " + v1 + "/admin/users/:id":            {Action: "user.delete", Resource: "user", IDParam: "id"},
	"POST " + v1 + "/admin/roles":                  {Action: "role.create", Fields: []string{"name", "description", "parent_ids"}},
	"PUT " + v1 + "/admin/roles/:id":               {Action: "role.update", Resource: "role", IDParam: "id", Fields: []string{"name", "description", "parent_ids"}},
	"DELETE " + v1 + "/admin/roles/:id":            {Action: "role.delete", Resource: "role", IDParam: "id"},
	"PUT " + v1 + "/admin/roles/:id/permissions":   {Action: "role.permissions_change", Resource: "role", IDParam: "id", Fields: []string{"settings"}},

	// App settings and search
	"PUT " + v1 + "/admin/app-settings":    {Action: "settings.update", Fields: []string{"trash_retention_days", "serve_og_metadata", "transcoding_enabled", "smart_playlist_max_items"}},
	"PUT " + v1 + "/admin/search/config":   {Action: "settings.search_config_update"},
	"POST " + v1 + "/admin/search/reindex": {Action: "settings.search_reindex"},

	// Storage paths and scans
	"POST " + v1 + "/admin/storage-paths":       {Action: "storage_path.create", Fields: []string{"name", "path", "is_default", "read_only"}},
	"PUT " + v1 + "/admin/storage-paths/:id":    {Action: "storage_path.update", Resource: "storage_path", IDParam: "id", Fields: []string{"name", "path", "is_default", "read_only"}},
	"DELETE " + v1 + "/admin/storage-paths/:id": {Action: "storage_path.delete", Resource: "storage_path", IDParam: "id"},
	"POST " + v1 + "/admin/scan":                {Action: "scan.start"},
	"POST " + v1 + "/admin/scan/cancel":         {Action: "scan.cancel"},

	// Scenes
	"POST " + v1 + "/scenes":                          {Action: "scene.upload"},
	"GET " + v1 + "/scenes/:id/reprocess":             {Action: "scene.reprocess", Resource: "scene", IDParam: "id"},
	"PUT " + v1 + "/scenes/:id/thumbnail":             {Action: "scene.thumbnail_change", Resource: "scene", IDParam: "id"},
	"POST " + v1 + "/scenes/:id/thumbnail/upload":     {Action: "scene.thumbnail_change", Resource: "scene", IDParam: "id"},
	"PUT " + v1 + "/scenes/:id/details":               {Action: "scene.update", Resource: "scene", IDParam: "id", Fields: []string{"title", "release_date"}},
	"DELETE " + v1 + "/scenes/:id":                    {Action: "scene.trash", Resource: "scene", IDParam: "id"},
	"PUT " + v1 + "/scenes/:id/tags":                  {Action: "scene.tags_change", Resource: "scene", IDParam: "id", Fields: []string{"tag_ids"}},
	"PUT " + v1 + "/scenes/:id/actors":                {Action: "scene.actors_change", Resource: "scene", IDParam: "id", Fields: []string{"actor_ids"}},
	"PUT " + v1 + "/scenes/:id/studio":                {Action: "scene.studio_change", Resource: "scene", IDParam: "id", Fields: []string{"studio_id"}},
	"PUT " + v1 + "/admin/scenes/:id/scene-metadata":  {Action: "scene.metadata_apply", Resource: "scene", IDParam: "id"},
	"POST " + v1 + "/admin/scenes/:id/process/:phase": {Action: "scene.process_phase", Resource: "scene", IDParam: "id"},
	"POST " + v1 + "/explorer/bulk/tags":              {Action: "scene.bulk_tags", Resource: "scene", IDsField: "scene_ids", Fields: []string{"tag_ids", "mode"}},
	"POST " + v1 + "/explorer/bulk/actors":            {Action: "scene.bulk_actors", Resource: "scene", IDsField: "scene_ids", Fields: []string{"actor_ids", "mode"}},
	"POST " + v1 + "/explorer/bulk/studio":            {Action: "scene.bulk_studio", Resource: "scene", IDsField: "scene_ids", Fields: []string{"studio"}},
	"DELETE " + v1 + "/explorer/bulk/scenes":          {Action: "scene.bulk_delete", Resource: "scene", IDsField: "scene_ids", Fields: []string{"permanent"}},

	// Trash
	"POST " + v1 + "/admin/trash/restore-bulk": {Action: "trash.restore_bulk", Resource: "scene", IDsField: "scene_ids"},
	"POST " + v1 + "/admin/trash/delete-bulk":  {Action: "trash.delete_bulk", Resource: "scene", IDsField: "scene_ids"},
	"POST " + v1 + "/admin/trash/:id/restore":  {Action: "trash.restore", Resource: "scene", IDParam: "id"},
	"DELETE " + v1 + "/admin/trash/:id":        {Action: "trash.delete_permanent", Resource: "scene", IDParam: "id"},
	"DELETE " + v1 + "/admin/trash":            {Action: "trash.empty"},

	// Duplicates and copies
	"POST " + v1 + "/admin/duplicates/:id/resolve":              {Action: "duplicates.resolve", Resource: "duplicate_group", IDParam: "id", Fields: []string{"best_scene_id", "merge_metadata"}},
	"POST " + v1 + "/admin/duplicates/resolve-bulk":             {Action: "duplicates.resolve_bulk", Resource: "duplicate_group", IDsField: "group_ids", Fields: []string{"auto_select", "merge_metadata"}},
	"POST " + v1 + "/admin/duplicates/:id/trash-all":            {Action: "duplicates.trash_all", Resource: "duplicate_group", IDParam: "id"},
	"POST " + v1 + "/admin/duplicates/trash-all-bulk":           {Action: "duplicates.trash_all_bulk", Resource: "duplicate_group", IDsField: "group_ids"},
	"POST " + v1 + "/admin/duplicates/:id/dismiss":              {Action: "duplicates.dismiss", Resource: "duplicate_group", IDParam: "id"},
	"POST " + v1 + "/admin/duplicates/:id/exclude":              {Action: "duplicates.exclude", Resource: "duplicate_group", IDParam: "id", Fields: []string{"scene_ids"}},
	"PUT " + v1 + "/admin/duplicates/:id/best":                  {Action: "duplicates.set_best", Resource: "duplicate_group", IDParam: "id", Fields: []string{"scene_id"}},
	"POST " + v1 + "/admin/duplicates/:id/cancel-deletion":      {Action: "duplicates.cancel_deletion", Resource: "duplicate_group", IDParam: "id", Fields: []string{"scene_id"}},
	"POST " + v1 + "/admin/duplicates/auto-select":              {Action: "duplicates.auto_select", Resource: "duplicate_group", IDsField: "group_ids"},
	"PUT " + v1 + "/admin/duplicates/config":                    {Action: "duplicates.config_update"},
	"POST " + v1 + "/admin/markers/deduplicate":                 {Action: "duplicates.markers_dedup", Fields: []string{"scene_ids", "all", "dry_run"}},
	"POST " + v1 + "/admin/duplicates/copies/forget-bulk":       {Action: "copies.forget_bulk", Resource: "copy", IDsField: "copy_ids"},
	"POST " + v1 + "/admin/duplicates/copies/delete-files-bulk": {Action: "copies.delete_files_bulk", Resource: "copy", IDsField: "copy_ids"},
	"POST " + v1 + "/admin/duplicates/copies/:id/make-main":     {Action: "copies.make_main", Resource: "copy", IDParam: "id"},
	"POST " + v1 + "/admin/duplicates/copies/:id/separate":      {Action: "copies.separate", Resource: "copy", IDParam: "id"},
	"POST " + v1 + "/admin/duplicates/copies/:id/forget":        {Action: "copies.forget", Resource: "copy", IDParam: "id"},
	"POST " + v1 + "/admin/duplicates/copies/:id/delete-file":   {Action: "copies.delete_file", Resource: "copy", IDParam: "id"},
	"POST " + v1 + "/admin/duplicates/copies/scenes/:id/keep":   {Action: "copies.keep", Resource: "scene", IDParam: "id", Fields: []string{"keep_copy_id", "copy_ids", "others"}},

	// Tags, actors, studios
	"POST " + v1 + "/tags":                   {Action: "tag.create", Fields: []string{"name", "color"}},
	"PUT " + v1 + "/tags/:id":                {Action: "tag.update", Resource: "tag", IDParam: "id", Fields: []string{"name", "color"}},
	"DELETE " + v1 + "/tags/:id":             {Action: "tag.delete", Resource: "tag", IDParam: "id"},
	"POST " + v1 + "/tags/merge":             {Action: "tag.merge", Resource: "tag", IDsField: "source_ids", Fields: []string{"target_id", "dry_run"}},
	"POST " + v1 + "/admin/actors":           {Action: "actor.create", Fields: []string{"name"}},
	"PUT " + v1 + "/admin/actors/:id":        {Action: "actor.update", Resource: "actor", IDParam: "id"},
	"DELETE " + v1 + "/admin/actors/:id":     {Action: "actor.delete", Resource: "actor", IDParam: "id"},
	"POST " + v1 + "/admin/actors/:id/image": {Action: "actor.image_upload", Resource: "actor", IDParam: "id"},
	"POST " + v1 + "/actors/:uuid/merge":     {Action: "actor.merge", Resource: "actor", IDParam: "uuid", Fields: []string{"source_uuid"}},
	"POST " + v1 + "/admin/studios":          {Action: "studio.create", Fields: []string{"name"}},
	"PUT " + v1 + "/admin/studios/:id":       {Action: "studio.update", Resource: "studio", IDParam: "id"},
	"DELETE " + v1 + "/admin/studios/:id":    {Action: "studio.delete", Resource: "studio", IDParam: "id"},
	"POST " + v1 + "/admin/studios/:id/logo": {Action: "studio.logo_upload", Resource: "studio", IDParam: "id"},
	"POST " + v1 + "/studios/:uuid/merge":    {Action: "studio.merge", Resource: "studio", IDParam: "uuid", Fields: []string{"source_uuid"}},

	// Markers and marker labels
	"POST " + v1 + "/scenes/:id/markers":             {Action: "marker.create", Resource: "scene", IDParam: "id", Fields: []string{"label", "timestamp", "end_timestamp"}},
	"PUT " + v1 + "/scenes/:id/markers/:markerID":    {Action: "marker.update", Resource: "scene", IDParam: "id", Fields: []string{"label", "timestamp", "end_timestamp"}},
	"DELETE " + v1 + "/scenes/:id/markers/:markerID": {Action: "marker.delete", Resource: "scene", IDParam: "id"},
	"PUT " + v1 + "/markers/:markerID/tags":          {Action: "marker.tags_change", Fields: []string{"tag_ids"}},
	"POST " + v1 + "/markers/:markerID/tags":         {Action: "marker.tags_change", Fields: []string{"tag_ids"}},
	"PUT " + v1 + "/markers/label-tags":              {Action: "marker_label.tags_change"},
	"POST " + v1 + "/marker-labels":                  {Action: "marker_label.create", Fields: []string{"name", "color"}},
	"POST " + v1 + "/marker-labels/merge":            {Action: "marker_label.merge", Resource: "marker_label", IDsField: "source_ids", Fields: []string{"target_id", "dry_run"}},
	"POST " + v1 + "/marker-labels/delete":           {Action: "marker_label.delete", Resource: "marker_label", IDsField: "ids"},
	"PUT " + v1 + "/marker-labels/:labelID":          {Action: "marker_label.update", Resource: "marker_label", IDParam: "labelID", Fields: []string{"name", "color"}},
	"DELETE " + v1 + "/marker-labels/:labelID":       {Action: "marker_label.delete", Resource: "marker_label", IDParam: "labelID"},
	"PUT " + v1 + "/marker-labels/:labelID/tags":     {Action: "marker_label.tags_change", Resource: "marker_label", IDParam: "labelID"},

	// Playlists and share links
	"POST " + v1 + "/playlists":                           {Action: "playlist.create", Fields: []string{"name", "visibility"}},
	"PUT " + v1 + "/playlists/:uuid":                      {Action: "playlist.update", Resource: "playlist", IDParam: "uuid", Fields: []string{"name", "visibility"}},
	"DELETE " + v1 + "/playlists/:uuid":                   {Action: "playlist.delete", Resource: "playlist", IDParam: "uuid"},
	"POST " + v1 + "/playlists/:uuid/scenes":              {Action: "playlist.items_change", Resource: "playlist", IDParam: "uuid"},
	"DELETE " + v1 + "/playlists/:uuid/scenes/:sceneId":   {Action: "playlist.items_change", Resource: "playlist", IDParam: "uuid"},
	"POST " + v1 + "/playlists/:uuid/scenes/remove":       {Action: "playlist.items_change", Resource: "playlist", IDParam: "uuid"},
	"PUT " + v1 + "/playlists/:uuid/scenes/reorder":       {Action: "playlist.items_change", Resource: "playlist", IDParam: "uuid"},
	"POST " + v1 + "/playlists/:uuid/markers":             {Action: "playlist.items_change", Resource: "playlist", IDParam: "uuid"},
	"POST " + v1 + "/playlists/:uuid/markers/from-filter": {Action: "playlist.items_change", Resource: "playlist", IDParam: "uuid"},
	"DELETE " + v1 + "/playlists/:uuid/markers/:markerId": {Action: "playlist.items_change", Resource: "playlist", IDParam: "uuid"},
	"POST " + v1 + "/playlists/:uuid/markers/remove":      {Action: "playlist.items_change", Resource: "playlist", IDParam: "uuid"},
	"PUT " + v1 + "/playlists/:uuid/markers/reorder":      {Action: "playlist.items_change", Resource: "playlist", IDParam: "uuid"},
	"PUT " + v1 + "/playlists/:uuid/tags":                 {Action: "playlist.tags_change", Resource: "playlist", IDParam: "uuid"},
	"POST " + v1 + "/playlists/:uuid/duplicate":           {Action: "playlist.duplicate", Resource: "playlist", IDParam: "uuid"},
	"PUT " + v1 + "/playlists/:uuid/shares":               {Action: "playlist.shares_change", Resource: "playlist", IDParam: "uuid", Fields: []string{"user_ids"}},
	"POST " + v1 + "/playlists/:uuid/unpublish":           {Action: "playlist.unpublish", Resource: "playlist", IDParam: "uuid"},
	"PUT " + v1 + "/playlists/:uuid/smart":                {Action: "playlist.rules_change", Resource: "playlist", IDParam: "uuid"},
	"POST " + v1 + "/scenes/:id/shares":                   {Action: "share.create", Resource: "scene", IDParam: "id", Fields: []string{"share_type", "expires_in", "start", "marker_id"}},
	"DELETE " + v1 + "/shares/:id":                        {Action: "share.delete"},

	// Jobs, processing and workers
	"PUT " + v1 + "/admin/pool-config":             {Action: "jobs.pool_config_update"},
	"PUT " + v1 + "/admin/job-schedule":            {Action: "jobs.schedule_update"},
	"PUT " + v1 + "/admin/processing-config":       {Action: "jobs.processing_config_update"},
	"PUT " + v1 + "/admin/trigger-config":          {Action: "jobs.trigger_config_update"},
	"PUT " + v1 + "/admin/retry-config":            {Action: "jobs.retry_config_update"},
	"DELETE " + v1 + "/admin/transcode-cache":      {Action: "jobs.transcode_cache_clear"},
	"POST " + v1 + "/admin/jobs/bulk":              {Action: "jobs.bulk_trigger", Fields: []string{"phase", "mode", "force_target", "include_failing"}},
	"POST " + v1 + "/admin/jobs/retry-all-failed":  {Action: "jobs.retry_all_failed"},
	"POST " + v1 + "/admin/jobs/retry-batch":       {Action: "jobs.retry_batch", Fields: []string{"job_ids"}},
	"DELETE " + v1 + "/admin/jobs/failed":          {Action: "jobs.clear_failed"},
	"POST " + v1 + "/admin/jobs/cancel-bulk":       {Action: "jobs.bulk_cancel", Fields: []string{"phase", "phases", "include_running"}},
	"POST " + v1 + "/admin/jobs/failing/bulk":      {Action: "jobs.failing_bulk", Resource: "scene", IDsField: "ids", Fields: []string{"action", "all", "phase"}},
	"POST " + v1 + "/admin/jobs/failing/:id/retry": {Action: "jobs.failing_retry", Resource: "scene", IDParam: "id"},
	"POST " + v1 + "/admin/jobs/failing/:id/clear": {Action: "jobs.failing_clear", Resource: "scene", IDParam: "id"},
	"POST " + v1 + "/admin/jobs/history-purge":     {Action: "jobs.history_purge"},
	"POST " + v1 + "/admin/jobs/:id/cancel":        {Action: "jobs.cancel", Resource: "job", IDParam: "id"},
	"POST " + v1 + "/admin/jobs/:id/retry":         {Action: "jobs.retry", Resource: "job", IDParam: "id"},
	"POST " + v1 + "/admin/dlq/:job_id/retry":      {Action: "jobs.dlq_retry", Resource: "job", IDParam: "job_id"},
	"POST " + v1 + "/admin/dlq/:job_id/abandon":    {Action: "jobs.dlq_abandon", Resource: "job", IDParam: "job_id"},
	"POST " + v1 + "/admin/workers":                {Action: "worker.create", Fields: []string{"name", "connection_mode"}},
	"PATCH " + v1 + "/admin/workers/:id":           {Action: "worker.update", Resource: "worker", IDParam: "id", Fields: []string{"name", "enabled", "draining"}},
	"DELETE " + v1 + "/admin/workers/:id":          {Action: "worker.delete", Resource: "worker", IDParam: "id"},
	"POST " + v1 + "/admin/workers/:id/token":      {Action: "worker.token_rotate", Resource: "worker", IDParam: "id"},
	"PUT " + v1 + "/admin/worker-routing":          {Action: "worker.routing_update"},

	// Other admin areas
	"POST " + v1 + "/admin/library-health/tasks":        {Action: "library_health.task_start", Fields: []string{"kind"}},
	"POST " + v1 + "/admin/library-health/tasks/cancel": {Action: "library_health.task_cancel"},
	"POST " + v1 + "/admin/import/scenes":               {Action: "import.scene"},
	"POST " + v1 + "/admin/import/markers":              {Action: "import.marker"},

	// Goon2gether
	"POST " + v1 + "/together/lobbies":       {Action: "together.lobby_create", Fields: []string{"name", "visibility"}},
	"DELETE " + v1 + "/together/lobbies/:id": {Action: "together.lobby_close", Resource: "lobby", IDParam: "id"},
	"POST " + v1 + "/together/emotes":        {Action: "together.emote_upload"},
	"PUT " + v1 + "/together/emotes/:id":     {Action: "together.emote_rename", Resource: "emote", IDParam: "id", Fields: []string{"name"}},
	"DELETE " + v1 + "/together/emotes/:id":  {Action: "together.emote_delete", Resource: "emote", IDParam: "id"},

	// Profile (one's own page; social relations and messages are never recorded)
	"PATCH " + v1 + "/profiles/me":      {Action: "profile.update"},
	"PUT " + v1 + "/profiles/me/editor": {Action: "profile.update"},

	// Invites (docs/INVITES.md), sessions (docs/SESSIONS.md), instance appearance (docs/THEMES.md)
	"POST " + v1 + "/invites":                        {Action: "invite.create", Fields: []string{"role", "max_uses", "expires_in", "auto_friend"}},
	"POST " + v1 + "/invites/:id/revoke":             {Action: "invite.revoke", Resource: "invite", IDParam: "id"},
	"DELETE " + v1 + "/invites/:id":                  {Action: "invite.delete", Resource: "invite", IDParam: "id"},
	"DELETE " + v1 + "/auth/sessions/:id":            {Action: "session.revoke_own"},
	"POST " + v1 + "/auth/sessions/revoke-others":    {Action: "session.revoke_others"},
	"DELETE " + v1 + "/admin/sessions/:id":           {Action: "session.revoke"},
	"DELETE " + v1 + "/admin/users/:id/sessions":     {Action: "session.revoke_user", Resource: "user", IDParam: "id"},
	"POST " + v1 + "/admin/sessions/revoke-everyone": {Action: "session.revoke_everyone"},
	"PUT " + v1 + "/admin/appearance":                {Action: "settings.appearance_default", Fields: []string{"theme", "accent_color"}},

	// Discord webhooks (the URL is never recorded)
	"POST " + v1 + "/admin/webhooks":          {Action: "webhook.create", Fields: []string{"name", "enabled", "events"}},
	"PUT " + v1 + "/admin/webhooks/:id":       {Action: "webhook.update", Resource: "webhook", IDParam: "id", Fields: []string{"name", "enabled", "events"}},
	"DELETE " + v1 + "/admin/webhooks/:id":    {Action: "webhook.delete", Resource: "webhook", IDParam: "id"},
	"POST " + v1 + "/admin/webhooks/:id/test": {Action: "webhook.test", Resource: "webhook", IDParam: "id"},

	// Audit log export (a read, recorded on purpose)
	"GET " + v1 + "/audit/export": {Action: "audit.export"},
}

// auditExcludedRoutes are the mutating routes never recorded: the noisy ones (playback
// progress, heartbeats, likes and ratings, typing...), the read-only POSTs (searches,
// validations, previews) and the personal social ones (relations, presence and messages are
// private to the users, docs/SOCIAL.md: an administrator must not read them through the
// log). audit.include_routes records some of them anyway, audit.exclude_routes adds more.
var auditExcludedRoutes = []string{
	// Playback and interactions
	"POST " + v1 + "/scenes/:id/watch",
	"POST " + v1 + "/scenes/:id/heatmap",
	"PUT " + v1 + "/scenes/:id/rating",
	"DELETE " + v1 + "/scenes/:id/rating",
	"POST " + v1 + "/scenes/:id/like",
	"POST " + v1 + "/scenes/:id/jizzed",
	"PUT " + v1 + "/actors/:uuid/rating",
	"DELETE " + v1 + "/actors/:uuid/rating",
	"POST " + v1 + "/actors/:uuid/like",
	"PUT " + v1 + "/studios/:uuid/rating",
	"DELETE " + v1 + "/studios/:uuid/rating",
	"POST " + v1 + "/studios/:uuid/like",
	"POST " + v1 + "/playlists/:uuid/like",
	"PUT " + v1 + "/playlists/:uuid/progress",
	// Watch later queue (personal, docs/WATCH_LATER.md)
	"POST " + v1 + "/watch-later",
	"POST " + v1 + "/watch-later/remove",
	"PUT " + v1 + "/watch-later/order",
	"DELETE " + v1 + "/watch-later",
	"POST " + v1 + "/watch-later/markers/:markerId/watched",
	// Personal preferences saved as the user goes (volume, layout...)
	"PATCH " + v1 + "/settings",
	"PUT " + v1 + "/settings",
	"PUT " + v1 + "/settings/navigation",
	"DELETE " + v1 + "/settings/navigation",
	"POST " + v1 + "/saved-searches",
	"PUT " + v1 + "/saved-searches/:uuid",
	"DELETE " + v1 + "/saved-searches/:uuid",
	"POST " + v1 + "/marker-filters",
	"PUT " + v1 + "/marker-filters/:uuid",
	"DELETE " + v1 + "/marker-filters/:uuid",
	// Read-only POSTs
	"POST " + v1 + "/admin/webhooks/preview",
	"POST " + v1 + "/playlists/smart/preview",
	"POST " + v1 + "/profiles/me/preview",
	"POST " + v1 + "/profiles/me/blocks/preview",
	"POST " + v1 + "/explorer/folder/scene-ids",
	"POST " + v1 + "/explorer/search",
	"POST " + v1 + "/explorer/scenes/match-info",
	"POST " + v1 + "/admin/storage-paths/validate",
	"POST " + v1 + "/admin/import/scenes/summary",
	// Goon2gether membership (join, leave, queue)
	"POST " + v1 + "/together/lobbies/:id/join",
	"POST " + v1 + "/together/lobbies/:id/leave",
	"POST " + v1 + "/together/lobbies/:id/queue",
	"POST " + v1 + "/together/lobbies/:id/invite-code",
	"POST " + v1 + "/together/join",
	// Social graph, presence and privacy (private to the users)
	"POST " + v1 + "/social/follows/:userId",
	"DELETE " + v1 + "/social/follows/:userId",
	"DELETE " + v1 + "/social/friends/:userId",
	"POST " + v1 + "/social/friend-requests",
	"POST " + v1 + "/social/friend-requests/:userId/accept",
	"POST " + v1 + "/social/friend-requests/:userId/decline",
	"DELETE " + v1 + "/social/friend-requests/:userId",
	"PUT " + v1 + "/social/privacy",
	"POST " + v1 + "/social/presence/heartbeat",
	"PUT " + v1 + "/social/presence/activity",
	"DELETE " + v1 + "/social/presence/activity",
	"PUT " + v1 + "/social/presence/settings",
	// Messages (private to the participants)
	"PUT " + v1 + "/messages/settings",
	"POST " + v1 + "/messages/share",
	"POST " + v1 + "/messages/direct/:userId/messages",
	"POST " + v1 + "/messages/conversations/:id/messages",
	"PATCH " + v1 + "/messages/conversations/:id/messages/:messageId",
	"DELETE " + v1 + "/messages/conversations/:id/messages/:messageId",
	"POST " + v1 + "/messages/conversations/:id/messages/:messageId/join-lobby",
	"POST " + v1 + "/messages/conversations/:id/messages/:messageId/reactions",
	"DELETE " + v1 + "/messages/conversations/:id/messages/:messageId/reactions",
	"POST " + v1 + "/messages/conversations/:id/read",
	"POST " + v1 + "/messages/conversations/:id/typing",
	"PUT " + v1 + "/messages/conversations/:id/mute",
}
