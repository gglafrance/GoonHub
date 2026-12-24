# Database Architecture

This document provides a comprehensive reference of the GoonHub database schema.

**Database:** PostgreSQL 18
**Migration Tool:** golang-migrate (embedded, runs automatically on startup)
**Migrations Path:** `internal/infrastructure/persistence/migrator/migrations/`

---

## Table of Contents

1. [Core Tables](#core-tables)
2. [RBAC (Role-Based Access Control)](#rbac-role-based-access-control) (and [Sessions](#sessions))
3. [Content Organization](#content-organization)
4. [Sharing](#sharing) (and [Invites](#invites))
5. [Playlists](#playlists) (and [Playlist Sharing](#playlist-sharing), [Duels and tier lists](#duels-and-tier-lists), [Collaborative Playlists](#collaborative-playlists), [Smart Playlists](#smart-playlists), [Playlist Views](#playlist-views), [Watch Later](#watch-later), [Saved Mosaics](#saved-mosaics), [PMV Generator, Library Map](#pmv-generator, #library-map))
6. [Social Graph](#social-graph) (and [Messages](#messages), [Activity Feed](#activity-feed))
7. [User Profiles](#user-profiles)
8. [User Interactions](#user-interactions)
9. [Job System](#job-system) (and [Integrity Checks](#integrity-checks))
10. [Storage & Scanning](#storage--scanning)
11. [Duplicate Detection](#duplicate-detection) (and [Fingerprint Analyses](#fingerprint-analyses))
12. [Goon2gether](#goon2gether) (and [Swipe Match](#swipe-match))
13. [TV Channels](#tv-channels)
14. [Application Settings](#application-settings) (and [Appearance](#appearance), [What's new](#whats-new), [Mini-player](#mini-player))
15. [Audit Log](#audit-log)
16. [Webhooks](#webhooks)
17. [Torrents](#torrents)
18. [Scene Text Search](#scene-text-search)
19. [Entity Relationship Diagram](#entity-relationship-diagram)
20. [Key Patterns & Conventions](#key-patterns--conventions)

---

## Core Tables

### `scenes`

Main content table storing video/scene metadata and processing state. Originally named `videos`, renamed in migration 034.

| Column | Type | Nullable | Default | Description |
|--------|------|----------|---------|-------------|
| `id` | BIGSERIAL | NO | auto | Primary key |
| `created_at` | TIMESTAMPTZ | NO | NOW() | Record creation timestamp |
| `updated_at` | TIMESTAMPTZ | NO | NOW() | Last update timestamp |
| `deleted_at` | TIMESTAMPTZ | YES | NULL | Soft delete timestamp |
| `trashed_at` | TIMESTAMPTZ | YES | NULL | When moved to trash (for retention) |
| `title` | VARCHAR(255) | YES | NULL | Display title |
| `description` | TEXT | NO | '' | Scene description |
| `original_filename` | VARCHAR(255) | YES | NULL | Original uploaded filename |
| `stored_path` | VARCHAR(512) | YES | NULL | Full filesystem path |
| `storage_path_id` | INTEGER | YES | NULL | FK to `storage_paths.id` |
| `size` | BIGINT | YES | 0 | File size in bytes |
| `view_count` | BIGINT | YES | 0 | Total view count |
| `duration` | INTEGER | YES | 0 | Duration in seconds |
| `width` | INTEGER | YES | 0 | Video width in pixels |
| `height` | INTEGER | YES | 0 | Video height in pixels |
| `frame_rate` | DOUBLE PRECISION | NO | 0 | Frames per second |
| `bit_rate` | BIGINT | NO | 0 | Bit rate in bps |
| `video_codec` | TEXT | NO | '' | Video codec (e.g., h264) |
| `audio_codec` | TEXT | NO | '' | Audio codec (e.g., aac) |
| `file_hash` | TEXT | NO | '' | SHA256 file hash |
| `file_created_at` | TIMESTAMPTZ | YES | NULL | Original file creation date |
| `release_date` | DATE | YES | NULL | Scene release date |
| `thumbnail_path` | VARCHAR(512) | YES | NULL | Path to thumbnail image |
| `thumbnail_width` | INTEGER | YES | 0 | Thumbnail width |
| `thumbnail_height` | INTEGER | YES | 0 | Thumbnail height |
| `sprite_sheet_path` | VARCHAR(512) | YES | NULL | Path to sprite sheet |
| `sprite_sheet_count` | INTEGER | YES | 0 | Number of sprites |
| `vtt_path` | VARCHAR(512) | YES | NULL | Path to VTT file |
| `cover_image_path` | TEXT | NO | '' | Path to cover image |
| `studio` | TEXT | NO | '' | Legacy studio name (deprecated) |
| `studio_id` | BIGINT | YES | NULL | FK to `studios.id` |
| `tags` | TEXT[] | NO | '{}' | Legacy tags array (deprecated) |
| `actors` | TEXT[] | NO | '{}' | Legacy actors array (deprecated) |
| `origin` | VARCHAR(100) | YES | NULL | Content origin (upload, scan, import) |
| `type` | VARCHAR(50) | YES | NULL | Content type classification |
| `porndb_scene_id` | TEXT | NO | '' | PornDB external scene ID |
| `source_url` | TEXT | NO | '' | Web page the scene comes from (http/https; '' = unknown). Migration 074 moved descriptions that were only a URL here |
| `processing_status` | VARCHAR(50) | YES | 'pending' | Processing pipeline status |
| `processing_error` | TEXT | YES | NULL | Last processing error message |
| `is_corrupted` | BOOLEAN | NO | FALSE | Video file failed integrity check |
| `preview_video_path` | VARCHAR(255) | NO | '' | Path to the preview video of the card ('' = none) |
| `audio_fingerprint` | BYTEA | YES | NULL | Chromaprint audio fingerprint (`docs/DUPLICATION_DETECTION.md`) |
| `visual_fingerprint` | BYTEA | YES | NULL | dHash visual fingerprint, one hash every 2 seconds |
| `fingerprint_type` | VARCHAR(10) | YES | NULL | What was computed: `audio`, `visual` or `dual` |
| `fingerprint_at` | TIMESTAMPTZ | YES | NULL | When the fingerprints were computed |

**Indexes:**
- `idx_scenes_deleted_at` on `deleted_at`
- `idx_scenes_trashed_at` on `trashed_at` WHERE trashed_at IS NOT NULL
- `idx_scenes_origin` on `origin` WHERE origin IS NOT NULL
- `idx_scenes_type` on `type` WHERE type IS NOT NULL
- `idx_scenes_stored_path` on `stored_path` WHERE deleted_at IS NULL
- `idx_scenes_size_filename` on `(size, original_filename)`
- `idx_scenes_live_studio` on `studio` WHERE deleted_at IS NULL AND studio <> '' (studio names of the search filters, migration 112)
- `idx_scenes_live_storage_path` on `storage_path_id` WHERE deleted_at IS NULL AND trashed_at IS NULL (scene counts per storage path, migration 112)
- `idx_scenes_explorer_path` on `(storage_path_id, stored_path text_pattern_ops)` INCLUDE `(id, duration, size)` WHERE deleted_at IS NULL AND trashed_at IS NULL (explorer folder views: `stored_path LIKE 'prefix%'`, the collation is not C; migration 112)
- `idx_scenes_studio_id` on `studio_id`
- `idx_scenes_title_trgm`, `idx_scenes_original_filename_trgm`, `idx_scenes_stored_path_trgm`, `idx_scenes_description_trgm`, `idx_scenes_studio_trgm`: GIN `gin_trgm_ops` WHERE deleted_at IS NULL AND trashed_at IS NULL (Exact text search, migration 135, see [Scene Text Search](#scene-text-search))
- Partial indexes of the homepage widgets and profile blocks (migration 111), read with index-only
  scans instead of the scenes heap. The queries repeat each predicate word for word
  (`internal/data/scene_live_sql.go`, `visibleScenesSQL`):
  - `idx_scenes_live` on `id` INCLUDE `(duration, width, height, size, storage_path_id, studio_id, studio, created_at)`
    WHERE deleted_at IS NULL AND trashed_at IS NULL (library counts and totals, widget filters)
  - `idx_scenes_gone` on `id` WHERE deleted_at IS NOT NULL OR trashed_at IS NOT NULL (the "scene of
    this row is live" check becomes an anti join on this small index)
  - `idx_scenes_visible` on `id` INCLUDE `(duration, created_at)` and `idx_scenes_visible_preview` on `id`
    INCLUDE `(created_at)`: live, not corrupted, with a thumbnail (and a preview video); random picks
    of the display widgets
  - `idx_scenes_incomplete` on `id`: live scenes missing a thumbnail, sprites, a preview or a
    fingerprint (curation and coverage counts)

---

### `users`

User accounts with authentication credentials.

| Column | Type | Nullable | Default | Description |
|--------|------|----------|---------|-------------|
| `id` | BIGSERIAL | NO | auto | Primary key |
| `created_at` | TIMESTAMPTZ | NO | NOW() | Account creation timestamp |
| `updated_at` | TIMESTAMPTZ | NO | NOW() | Last update timestamp |
| `username` | VARCHAR(255) | NO | - | Unique username |
| `password` | VARCHAR(255) | NO | - | Bcrypt hashed password |
| `role` | VARCHAR(50) | NO | 'user' | Role name, FK to `roles.name` (`ON UPDATE CASCADE ON DELETE RESTRICT`, migration 094) |
| `last_login_at` | TIMESTAMPTZ | YES | NULL | Last successful login |
| `share_markers` | BOOLEAN | NO | FALSE | The user's markers are visible (read-only) to every user (set by an admin) |

**Indexes:**
- `idx_users_role` on `role`

**Constraints:**
- `uni_users_username` UNIQUE on `username`
- `fk_users_role` FK `role` -> `roles(name)` ON UPDATE CASCADE (renaming a role follows) ON DELETE RESTRICT (a role held by users cannot be deleted)

---

### `user_settings`

Per-user application preferences.

| Column | Type | Nullable | Default | Description |
|--------|------|----------|---------|-------------|
| `id` | BIGSERIAL | NO | auto | Primary key |
| `created_at` | TIMESTAMPTZ | NO | NOW() | Record creation timestamp |
| `updated_at` | TIMESTAMPTZ | NO | NOW() | Last update timestamp |
| `user_id` | BIGINT | NO | - | FK to `users.id` (CASCADE) |
| `autoplay` | BOOLEAN | NO | false | Auto-play next scene |
| `default_volume` | INTEGER | NO | 100 | Default player volume (0-100) |
| `loop` | BOOLEAN | NO | true | Loop video playback |
| `default_marker_view` | VARCHAR(10) | NO | 'grouped' | Initial view of the markers page (`grouped` or `all`) |
| `advanced_marker_filters` | BOOLEAN | NO | false | Show the advanced filter panel (labels, scene tags/actors/studio, ranges only) on the marker pages |
| `pagination_position` | VARCHAR(10) | NO | 'bottom' | Page controls position on paginated pages: `top`, `bottom` or `both` |
| `grid_density` | VARCHAR(12) | NO | 'comfortable' | Card size of the scene grids (and actor/studio grids): `compact`, `comfortable` or `large` |
| `content_width` | VARCHAR(10) | NO | 'default' | Maximum width of the scene list pages (search, actor, studio, explorer, history, markers): `default` (usual width), `wide` or `full` (edge to edge); the grids add columns as it grows (migration 087) |
| `infinite_scroll` | BOOLEAN | NO | false | Scene list pages (search, actor, studio, explorer) load the next page on scroll instead of showing page controls |
| `date_format` | VARCHAR(20) | NO | 'auto' | Date display: `auto` (browser locale), `DD/MM/YYYY`, `MM/DD/YYYY`, `YYYY-MM-DD`, `DD.MM.YYYY`, `D MMM YYYY` or `MMM D, YYYY` |
| `player_gestures` | BOOLEAN | NO | true | Touch gestures on the video player: double-tap seek, swipes (scrub, volume, brightness) and long-press 2x speed |
| `gesture_seek_step` | INTEGER | NO | 10 | Seconds skipped by a double-tap on the sides of the player: 5, 10, 15 or 30 |
| `show_replay_heatmap` | BOOLEAN | NO | true | Show the "most replayed" heatmap (from `user_scene_heatmaps`) above the player progress bar |
| `record_replay_heatmap` | BOOLEAN | NO | true | Record which parts of a scene are watched into `user_scene_heatmaps` |
| `show_scrubber` | BOOLEAN | NO | false | Show the thumbnail scrubber strip (sprite sheet thumbnails and markers, drag to scroll, click to seek) under the player on the watch page (migration 084) |
| `scrubber_mode` | VARCHAR(10) | NO | 'free' | Behaviour of the scrubber strip: `free` (scrolled on its own, click to seek, follows playback) or `centered` (like Stash: the centre line is the playback position, dragging or wheeling the strip seeks the video) (migration 086) |
| `scrubber_wheel` | BOOLEAN | NO | false | The mouse wheel over the thumbnail scrubber scrolls the strip (free mode) or seeks (centered mode); off, wheel events over the strip are not handled and the page scrolls (migration 108) |
| `ambient_glow` | BOOLEAN | NO | true | Blurred glow in the video colours behind the watch page player; off, the glow is not computed nor rendered (migration 109) |
| `watch_later_auto_remove` | BOOLEAN | NO | true | An item leaves the Watch later queue once watched to the end; off, it is marked watched (`watch_later_items.watched_at`) (migration 116) |
| `watch_later_add_position` | VARCHAR(10) | NO | 'bottom' | Where new Watch later items go: `top` or `bottom` (migration 116) |
| `playlist_view` | VARCHAR(10) | NO | 'player' | View the playlist page opens in: `player`, `gallery`, `list` or `compact` (migration 124, `docs/PLAYLISTS.md` "Views") |
| `whats_new_auto_open` | BOOLEAN | NO | true | The What's new window opens on its own after an update when something is unread; off, only the dot (migration 119, `docs/WHATS_NEW.md`) |
| `card_watch_progress` | BOOLEAN | NO | true | Progress bar at the bottom of the scene cards for the scenes whose latest watch stopped partway (`GET /history/progress`, `stores/cardProgress.ts`); off, no bar on any card (migration 130) |
| `mini_player` | BOOLEAN | NO | true | A video playing on the watch page goes on in a floating mini-player when another page opens; off, leaving the page stops it (migration 131, see [Mini-player](#mini-player)) |
| `library_map_show_names` | BOOLEAN | NO | false | The library map names the zones and scenes never watched; off, they are "???" (migration 152, see [Library Map](#library-map)) |
| `marker_loop` | BOOLEAN | NO | false | Loop the marker range when clicking a marker that has an `end_timestamp` |
| `videos_per_page` | INTEGER | NO | 20 | Grid pagination size |
| `default_sort_order` | VARCHAR(50) | NO | 'created_at_desc' | Default sort order |
| `default_tag_sort` | VARCHAR(10) | NO | 'az' | Tag sorting (az, za, count) |
| `marker_thumbnail_cycling` | BOOLEAN | NO | true | Enable marker thumbnail cycling |
| `sort_preferences` | JSONB | NO | (JSON) | Sort of each listing: `actors`, `studios`, `markers`, `actor_scenes`, `studio_scenes` ('' = the default sort) |
| `parsing_rules` | JSONB | YES | (JSON) | Filename parsing presets: `presets`, `activePresetId` |
| `playlist_auto_advance` | VARCHAR(20) | NO | 'countdown' | End of a playlist item: `instant`, `countdown` or `manual` |
| `playlist_countdown_seconds` | INTEGER | NO | 5 | Countdown before the next playlist item |
| `show_page_size_selector` | BOOLEAN | NO | false | Show the page size selector next to the pagination |
| `scene_card_config` | JSONB | NO | (JSON) | Badges of the corners and content rows of the scene cards |
| `ab_loop_controls` | BOOLEAN | NO | false | Show the A-B loop controls of the player |
| `theme` | VARCHAR(32) | NO | '' | Theme id ('' = the theme of the instance, `docs/THEMES.md`) |
| `accent_color` | VARCHAR(7) | NO | '' | Accent color as hex ('' = the accent of the theme) |
| `homepage_config` | JSONB | NO | (see below) | Homepage section configuration |
| `scene_list_view` | JSONB | NO | (see below) | Scene list display: `pages` maps a page type (`search`, `actor`, `studio`, `playlist`, `explorer`) to `grid` or `table` (missing = `grid`); `columns` are the visible table columns in order (`thumbnail`, `title`, `duration`, `resolution`, `file_size`, `rating`, `views`, `studio`, `actors`, `release_date`, `added_at`) |

**Default `homepage_config`:**
```json
{
  "show_upload": true,
  "sections": [{
    "id": "default-latest",
    "type": "latest",
    "title": "Latest Uploads",
    "enabled": true,
    "limit": 12,
    "order": 0,
    "sort": "created_at_desc",
    "config": {}
  }]
}
```

**Default `scene_list_view`:**
```json
{
  "pages": {},
  "columns": ["thumbnail", "title", "duration", "resolution", "file_size", "rating", "views", "studio", "actors", "added_at"]
}
```

**Constraints:**
- `uni_user_settings_user_id` UNIQUE on `user_id`
- CHECK `chk_user_settings_scrubber_mode`: `scrubber_mode IN ('free', 'centered')`
- CHECK `chk_user_settings_content_width`: `content_width IN ('default', 'wide', 'full')`
- CHECK `chk_user_settings_watch_later_add_position`: `watch_later_add_position IN ('top', 'bottom')`
- CHECK `chk_user_settings_playlist_view`: `playlist_view IN ('player', 'gallery', 'list', 'compact')`
- FK to `users(id)` ON DELETE CASCADE

---

### `user_nav_layouts`

Per-account layout of the two header bars (migration 106, `docs/NAVIGATION.md`): where each
header item goes (bar and zone, or a folder), the user's folders and the hidden items. One row
per user who customized the header; no row = the default layout (today's header), so those users
follow the defaults of later versions. Reset to default deletes the row.

| Column | Type | Nullable | Default | Description |
|--------|------|----------|---------|-------------|
| `user_id` | BIGINT | NO | - | Primary key, FK to `users.id` (CASCADE) |
| `layout` | JSONB | NO | - | `{version: 1, bars: {top, nav: {left, center, right: [entry]}}, folders: [{id, name, icon, items: [item id]}], hidden: [item id]}`; an entry is an item id or `folder:<id>` |
| `updated_at` | TIMESTAMPTZ | NO | NOW() | Last save |

The layout is validated by the application (`core.NavLayoutService`): known item ids, each item
and folder once, items in the bars they allow, required items (logo, settings, logout) never
hidden, at most 12 folders, folder names of 1 to 32 characters. Items the user lacks the
permission for are never stored, and are left out when a layout is read.

**Constraints:**
- CHECK `chk_user_nav_layouts_layout`: `jsonb_typeof(layout) = 'object'`
- FK to `users(id)` ON DELETE CASCADE

---

## RBAC (Role-Based Access Control)

Roles with several parent roles, `allow`/`deny` settings, per-user overrides and a superuser
role. The resolution rules, the permission catalog and the API are described in
[`docs/RBAC.md`](RBAC.md). Effective permissions are resolved live by the application
(`core.RBACService`), never stored.

### `roles`

Role definitions for access control.

| Column | Type | Nullable | Default | Description |
|--------|------|----------|---------|-------------|
| `id` | BIGSERIAL | NO | auto | Primary key |
| `created_at` | TIMESTAMPTZ | NO | NOW() | Record creation timestamp |
| `updated_at` | TIMESTAMPTZ | NO | NOW() | Last update timestamp |
| `name` | VARCHAR(50) | NO | - | Unique role name (`users.role` references it) |
| `description` | VARCHAR(255) | YES | NULL | Role description |
| `is_system` | BOOLEAN | NO | FALSE | System role: cannot be deleted nor renamed (`admin`, `user`; migration 094) |
| `is_superuser` | BOOLEAN | NO | FALSE | Superuser role: every permission, nothing can be denied (`admin`; migration 094) |

**Seed Data:**
- `admin` - Full system access (system, superuser)
- `moderator` - Video management access
- `user` - Regular viewer, default role of new accounts (system)

**Constraints:**
- `uni_roles_name` UNIQUE on `name`

---

### `role_parents`

Parent roles: `role_id` inherits the permissions of `parent_id` (several parents per role,
cycles refused by the application). Migration 094.

| Column | Type | Nullable | Default | Description |
|--------|------|----------|---------|-------------|
| `role_id` | BIGINT | NO | - | FK to `roles.id` (CASCADE) |
| `parent_id` | BIGINT | NO | - | FK to `roles.id` (CASCADE: a deleted role is removed from its children's parents) |
| `created_at` | TIMESTAMPTZ | NO | NOW() | Record creation timestamp |

**Indexes:**
- `idx_role_parents_parent_id` on `parent_id`

**Constraints:**
- PRIMARY KEY `(role_id, parent_id)`
- CHECK `chk_role_parents_not_self`: `role_id <> parent_id`

---

### `permissions`

Permission definitions for granular access control. Synced at startup from the catalog
(`internal/core/rbac_catalog.go`): missing permissions are inserted with their default grants,
the group and description of the others are kept up to date. Permissions that left the catalog
stay in the table (deprecated: `users:create`, `users:delete`).

| Column | Type | Nullable | Default | Description |
|--------|------|----------|---------|-------------|
| `id` | BIGSERIAL | NO | auto | Primary key |
| `created_at` | TIMESTAMPTZ | NO | NOW() | Record creation timestamp |
| `name` | VARCHAR(100) | NO | - | Unique permission identifier |
| `description` | VARCHAR(255) | YES | NULL | Permission description |
| `group_name` | VARCHAR(50) | NO | '' | Group shown by the UI (`Scenes`, `Markers`, `Library`, `Playlists`, `File info`, `Processing`, `Admin`; migration 094) |

**Permissions:** see the catalog in [`docs/RBAC.md`](RBAC.md#catalog) (`scenes:*`,
`markers:create`, `tags:manage`, `actors:*`, `studios:*`, `playlists:*`, `files:view_size`,
`files:view_paths`, `files:view_technical`, `explorer:access`, `jobs:*`, `users:manage`,
`roles:manage`, `settings:manage`, `storage:manage`, `duplicates:manage`, `trash:manage`,
`library:health`, `library:insights`, `porndb:use`, `import:use`, `stats:view_streams`).

**Constraints:**
- `uni_permissions_name` UNIQUE on `name`

---

### `role_permissions`

A role's own setting for a permission: `allow` or `deny`. No row means "inherit from the
parents".

| Column | Type | Nullable | Default | Description |
|--------|------|----------|---------|-------------|
| `id` | BIGSERIAL | NO | auto | Primary key |
| `role_id` | BIGINT | NO | - | FK to `roles.id` (CASCADE) |
| `permission_id` | BIGINT | NO | - | FK to `permissions.id` (CASCADE) |
| `effect` | VARCHAR(5) | NO | 'allow' | `allow` or `deny` (migration 094; the rows before it are grants) |

**Indexes:**
- `idx_role_permissions_role_id` on `role_id`

**Constraints:**
- `uni_role_permissions` UNIQUE on `(role_id, permission_id)`
- CHECK `chk_role_permissions_effect`: `effect IN ('allow', 'deny')`

---

### `user_permission_overrides`

Per-user overrides: beat the role's effective value (except for a superuser role, which has
everything). Migration 094.

| Column | Type | Nullable | Default | Description |
|--------|------|----------|---------|-------------|
| `user_id` | BIGINT | NO | - | FK to `users.id` (CASCADE) |
| `permission_id` | BIGINT | NO | - | FK to `permissions.id` (CASCADE) |
| `effect` | VARCHAR(5) | NO | - | `allow` or `deny` |
| `created_at` | TIMESTAMPTZ | NO | NOW() | Record creation timestamp |

**Indexes:**
- `idx_user_permission_overrides_permission_id` on `permission_id`

**Constraints:**
- PRIMARY KEY `(user_id, permission_id)`
- CHECK `chk_user_permission_overrides_effect`: `effect IN ('allow', 'deny')`

---

### `revoked_tokens`

Tracks revoked authentication tokens for logout/invalidation.

| Column | Type | Nullable | Default | Description |
|--------|------|----------|---------|-------------|
| `id` | BIGSERIAL | NO | auto | Primary key |
| `created_at` | TIMESTAMPTZ | NO | NOW() | Revocation timestamp |
| `token_hash` | VARCHAR(64) | NO | - | SHA256 hash of token |
| `expires_at` | TIMESTAMPTZ | NO | - | Token expiration (for cleanup) |
| `reason` | VARCHAR(255) | YES | NULL | Revocation reason |

**Indexes:**
- `idx_revoked_tokens_expires_at` on `expires_at`

**Constraints:**
- `uni_revoked_tokens_token_hash` UNIQUE on `token_hash`

Since migration 121 a logout revokes the token's session (`user_sessions`); this table only
gets the logouts of the tokens issued before (no session ID) and is read on the first request
of such a token. Its expired rows are deleted by the session cleanup.

---

## Sessions

### `user_sessions`

One row per issued session token (migration 121, `docs/SESSIONS.md`). The token carries
`public_id` in its `sid` claim. The tokens issued before the migration are adopted on their
first request: a row is created from the token hash (`token_hash`, `legacy = true`).

| Column | Type | Nullable | Default | Description |
|--------|------|----------|---------|-------------|
| `id` | BIGSERIAL | NO | auto | Primary key |
| `public_id` | UUID | NO | - | Public ID: the token's `sid` claim and the API's session ID |
| `user_id` | BIGINT | NO | - | FK to `users.id` (`ON DELETE CASCADE`) |
| `token_hash` | VARCHAR(64) | YES | NULL | SHA-256 (hex) of the token, adopted legacy tokens only |
| `legacy` | BOOLEAN | NO | false | Adopted token: `created_at` is its issue time, the client was first seen after the update |
| `created_at` | TIMESTAMPTZ | NO | NOW() | Sign in time |
| `last_seen_at` | TIMESTAMPTZ | NO | NOW() | Last saved activity (at most every `auth.sessions.touch_interval`, never moves back) |
| `expires_at` | TIMESTAMPTZ | NO | - | Expiry of the token |
| `ip_address` | VARCHAR(64) | NO | '' | IP of the last saved request |
| `user_agent` | VARCHAR(512) | NO | '' | User agent of the last saved request (device label computed when listing) |
| `country` | VARCHAR(8) | NO | '' | Country code from the trusted proxy header (`auth.sessions.country_header`), '' = unknown |
| `revoked_at` | TIMESTAMPTZ | YES | NULL | Revocation time (NULL = active until `expires_at`) |
| `revoked_reason` | VARCHAR(32) | NO | '' | `logout`, `revoked`, `signed_out_others`, `revoked_by_admin`, `password_changed`, `password_reset`, `sign_out_everyone` |
| `revoked_by` | BIGINT | YES | NULL | FK to `users.id` (`ON DELETE SET NULL`): who revoked it |

**Indexes:**
- `idx_user_sessions_user_active` on `(user_id, last_seen_at DESC)` WHERE revoked_at IS NULL (a user's active sessions)
- `idx_user_sessions_expires_at` on `expires_at` (admin list, cleanup of the expired sessions)
- `idx_user_sessions_revoked_at` on `revoked_at` WHERE revoked_at IS NOT NULL (cleanup of the revoked sessions)

**Constraints:**
- `uq_user_sessions_public_id` UNIQUE on `public_id`
- `uq_user_sessions_token_hash` UNIQUE on `token_hash` (NULLs allowed: the sessions of new tokens have none)

**Cleanup:** rows expired or revoked more than `auth.sessions.retention` (default 30 days) ago
are deleted every `auth.sessions.cleanup_interval`, except the revoked legacy rows, kept until
their token expires (deleting them would let the token be adopted again).

---

## Content Organization

### `tags`

Tag definitions for categorizing scenes.

| Column | Type | Nullable | Default | Description |
|--------|------|----------|---------|-------------|
| `id` | SERIAL | NO | auto | Primary key |
| `name` | VARCHAR(100) | NO | - | Unique tag name |
| `color` | VARCHAR(7) | NO | '#6B7280' | Hex color code |
| `created_at` | TIMESTAMPTZ | NO | NOW() | Record creation timestamp |

**Constraints:**
- UNIQUE on `name`

---

### `scene_tags`

Junction table linking scenes to tags.

| Column | Type | Nullable | Default | Description |
|--------|------|----------|---------|-------------|
| `id` | SERIAL | NO | auto | Primary key |
| `scene_id` | BIGINT | NO | - | FK to `scenes.id` (CASCADE) |
| `tag_id` | BIGINT | NO | - | FK to `tags.id` (CASCADE) |

**Indexes:**
- `idx_scene_tags_scene_id` on `scene_id`
- `idx_scene_tags_tag_id` on `tag_id`

**Constraints:**
- UNIQUE on `(scene_id, tag_id)`

---

### `actors`

Actor/performer profiles with biographical data.

| Column | Type | Nullable | Default | Description |
|--------|------|----------|---------|-------------|
| `id` | BIGSERIAL | NO | auto | Primary key |
| `uuid` | UUID | NO | gen_random_uuid() | Public identifier |
| `created_at` | TIMESTAMPTZ | NO | NOW() | Record creation timestamp |
| `updated_at` | TIMESTAMPTZ | NO | NOW() | Last update timestamp |
| `deleted_at` | TIMESTAMPTZ | YES | NULL | Soft delete timestamp |
| `name` | VARCHAR(255) | NO | - | Actor name |
| `aliases` | TEXT[] | NO | '{}' | Other names of the actor (NOT NULL since migration 083) |
| `image_url` | VARCHAR(512) | YES | NULL | Profile image URL |
| `gender` | VARCHAR(50) | YES | NULL | Gender identity |
| `birthday` | DATE | YES | NULL | Date of birth |
| `date_of_death` | DATE | YES | NULL | Date of death (if applicable) |
| `astrology` | VARCHAR(50) | YES | NULL | Astrological sign |
| `birthplace` | VARCHAR(255) | YES | NULL | Place of birth |
| `ethnicity` | VARCHAR(100) | YES | NULL | Ethnicity |
| `nationality` | VARCHAR(100) | YES | NULL | Nationality |
| `career_start_year` | INTEGER | YES | NULL | Year career began |
| `career_end_year` | INTEGER | YES | NULL | Year career ended |
| `height_cm` | INTEGER | YES | NULL | Height in centimeters |
| `weight_kg` | INTEGER | YES | NULL | Weight in kilograms |
| `measurements` | VARCHAR(50) | YES | NULL | Body measurements |
| `cupsize` | VARCHAR(10) | YES | NULL | Cup size |
| `hair_color` | VARCHAR(50) | YES | NULL | Hair color |
| `eye_color` | VARCHAR(50) | YES | NULL | Eye color |
| `tattoos` | TEXT | YES | NULL | Tattoo descriptions |
| `piercings` | TEXT | YES | NULL | Piercing descriptions |
| `fake_boobs` | BOOLEAN | NO | false | Enhanced breasts flag |
| `same_sex_only` | BOOLEAN | NO | false | Same-sex content only flag |

**Indexes:**
- `idx_actors_uuid` on `uuid`
- `idx_actors_name` on `name`
- `idx_actors_name_lower` on `lower(name)` WHERE deleted_at IS NULL
- `idx_actors_aliases` GIN on `aliases`
- `idx_actors_deleted_at` on `deleted_at`

**Names and aliases:** names are not unique (import clients create same-name actors). Aliases
are trimmed, deduplicated case-insensitively and never equal the actor's own name; the
application keeps an alias from being another actor's name or alias (rejected with 409 in
strict mode, dropped otherwise), there is no database constraint because existing data may
already overlap. Resolution by name (`GET /actors/resolve`, PornDB matching) is an exact,
case-insensitive match on the name or an alias.

**Actors split by alias (migration 083):** the up migration merges every actor B into actor A
when B's name (trimmed, case-insensitive) equals an alias of exactly one other non-deleted
actor A, the way the merge tool does (scene credits, ratings and likes, homepage sections,
saved filters, aliases, photo; B is soft-deleted). The plan is computed once on the data
before any merge: a name that is an alias of several actors is skipped; with mutual aliases
the oldest actor (lowest id) is kept; a chain (C -> B -> A) is merged into its final target A;
loops of three or more actors, and chains leading into them, are skipped. Studios follow the
same rule (also scenes and child/network studios). The down migration only reverts the
schema: the merges are not undone.

**Constraints:**
- UNIQUE on `uuid`

---

### `scene_actors`

Junction table linking scenes to actors.

| Column | Type | Nullable | Default | Description |
|--------|------|----------|---------|-------------|
| `id` | BIGSERIAL | NO | auto | Primary key |
| `scene_id` | BIGINT | NO | - | FK to `scenes.id` (CASCADE) |
| `actor_id` | BIGINT | NO | - | FK to `actors.id` (CASCADE) |

**Indexes:**
- `idx_scene_actors_scene_id` on `scene_id`
- `idx_scene_actors_actor_id` on `actor_id`

**Constraints:**
- UNIQUE on `(scene_id, actor_id)`

---

### `studios`

Studio/network entities for content organization.

| Column | Type | Nullable | Default | Description |
|--------|------|----------|---------|-------------|
| `id` | BIGSERIAL | NO | auto | Primary key |
| `uuid` | UUID | NO | gen_random_uuid() | Public identifier |
| `created_at` | TIMESTAMPTZ | NO | NOW() | Record creation timestamp |
| `updated_at` | TIMESTAMPTZ | NO | NOW() | Last update timestamp |
| `deleted_at` | TIMESTAMPTZ | YES | NULL | Soft delete timestamp |
| `name` | VARCHAR(255) | NO | - | Studio name |
| `aliases` | TEXT[] | NO | '{}' | Other names of the studio (migration 083), same rules as `actors.aliases` |
| `short_name` | VARCHAR(100) | YES | NULL | Abbreviated name |
| `url` | VARCHAR(512) | YES | NULL | Studio website |
| `description` | TEXT | YES | NULL | Studio description |
| `rating` | DECIMAL(3,1) | YES | NULL | Average rating |
| `logo` | VARCHAR(512) | YES | NULL | Logo image path |
| `favicon` | VARCHAR(512) | YES | NULL | Favicon path |
| `poster` | VARCHAR(512) | YES | NULL | Poster image path |
| `porndb_id` | VARCHAR(100) | YES | NULL | PornDB external ID |
| `parent_id` | BIGINT | YES | NULL | FK to parent `studios.id` |
| `network_id` | BIGINT | YES | NULL | FK to network `studios.id` |

**Indexes:**
- `idx_studios_uuid` on `uuid`
- `idx_studios_name` on `name`
- `idx_studios_name_lower` on `lower(name)` WHERE deleted_at IS NULL
- `idx_studios_aliases` GIN on `aliases`
- `idx_studios_deleted_at` on `deleted_at`
- `idx_studios_porndb_id` on `porndb_id`

**Constraints:**
- UNIQUE on `uuid`

---

## Sharing

### `share_links`

Shareable links for scenes with configurable visibility and expiration.

| Column | Type | Nullable | Default | Description |
|--------|------|----------|---------|-------------|
| `id` | BIGSERIAL | NO | auto | Primary key |
| `token` | VARCHAR(32) | NO | - | URL-safe random token (22 chars, base64url) |
| `scene_id` | BIGINT | NO | - | FK to `scenes.id` (CASCADE) |
| `user_id` | BIGINT | NO | - | FK to `users.id` (CASCADE) |
| `share_type` | VARCHAR(20) | NO | 'public' | Link visibility type |
| `expires_at` | TIMESTAMPTZ | YES | NULL | Expiration timestamp (NULL = never) |
| `view_count` | BIGINT | NO | 0 | Number of times link was accessed |
| `start_s` | INTEGER | YES | NULL | Where the shared player starts, seconds (migration 102, `docs/MESSAGES.md` "Share links") |
| `end_s` | INTEGER | YES | NULL | End of a shared marker range (the share page loops it) |
| `label` | VARCHAR(100) | YES | NULL | Label of a shared marker (copied) |
| `marker_id` | BIGINT | YES | NULL | FK to `user_scene_markers.id` (SET NULL): the marker the range came from (never sent) |
| `created_at` | TIMESTAMPTZ | NO | NOW() | Link creation timestamp |

**Valid `share_type` values:** `public`, `auth_required`

**Indexes:**
- `idx_share_links_token` UNIQUE on `token`
- `idx_share_links_scene_user` on `(scene_id, user_id)`
- `idx_share_links_user_id` on `user_id`

**Constraints:**
- CHECK `share_type IN ('public', 'auth_required')`
- CHECK `chk_share_links_start` (`start_s >= 0`), `chk_share_links_range` (`end_s > start_s`, needs a start)
- FK to `scenes(id)` ON DELETE CASCADE
- FK to `users(id)` ON DELETE CASCADE

---

## Invites

Invitation links to create accounts (migration 118, `docs/INVITES.md`).

### `invites`

| Column | Type | Nullable | Default | Description |
|--------|------|----------|---------|-------------|
| `id` | BIGSERIAL | NO | auto | Primary key |
| `code_hash` | VARCHAR(64) | NO | - | SHA-256 (hex) of the code; the code itself is only shown at creation |
| `code_prefix` | VARCHAR(8) | NO | - | First 6 characters of the code, to tell the invites apart in the lists |
| `created_by` | BIGINT | NO | - | FK to `users.id` (CASCADE): the inviter |
| `role` | VARCHAR(50) | YES | - | FK to `roles.name` (ON UPDATE CASCADE, ON DELETE SET NULL): role of the accounts; NULL once the role was deleted (the invite no longer works) |
| `permissions` | JSONB | NO | `'[]'` | Permission overrides given to the accounts: `[{"permission": "<name>", "effect": "allow"\|"deny"}]` (by name; unknown names skipped at redemption) |
| `max_uses` | INTEGER | YES | NULL | Accounts the invite can create (NULL = unlimited) |
| `uses` | INTEGER | NO | 0 | Accounts created so far |
| `expires_at` | TIMESTAMPTZ | YES | NULL | Expiry (NULL = never) |
| `note` | VARCHAR(200) | YES | NULL | Private note of the inviter |
| `username` | VARCHAR(64) | YES | NULL | Username preset for the (single) account |
| `auto_friend` | BOOLEAN | NO | TRUE | The inviter and each new account become friends |
| `revoked_at` | TIMESTAMPTZ | YES | NULL | Revocation time (NULL = not revoked) |
| `revoked_by` | BIGINT | YES | NULL | FK to `users.id` (SET NULL) |
| `created_at`, `updated_at` | TIMESTAMPTZ | NO | NOW() | |

**Indexes:** `idx_invites_code_hash` UNIQUE on `code_hash`, `idx_invites_created_by` on `(created_by, created_at DESC)`, `idx_invites_created_at` on `created_at DESC`.

**Constraints:**
- CHECK `chk_invites_max_uses` (`max_uses > 0` when set)
- CHECK `chk_invites_uses` (`uses >= 0` and `uses <= max_uses` when limited): the last guard against an over-use
- CHECK `chk_invites_username_single_use` (a preset username needs `max_uses = 1`)
- CHECK `chk_invites_permissions` (`permissions` is a JSON array)

A redemption locks the invite row (`SELECT ... FOR UPDATE`), checks it (revoked, used up, expired, no role), creates the user and its overrides, increments `uses` and records the redemption in one transaction: concurrent sign-ups on the last use are serialized, only one succeeds.

### `invite_redemptions`

The account created through an invite (one row per account).

| Column | Type | Nullable | Default | Description |
|--------|------|----------|---------|-------------|
| `user_id` | BIGINT | NO | - | Primary key, FK to `users.id` (CASCADE): the new account |
| `invite_id` | BIGINT | YES | - | FK to `invites.id` (SET NULL): deleting the invite keeps who invited |
| `inviter_id` | BIGINT | YES | - | FK to `users.id` (SET NULL) |
| `created_at` | TIMESTAMPTZ | NO | NOW() | |

**Indexes:** `idx_invite_redemptions_invite_id`, `idx_invite_redemptions_inviter_id`.

---

## Playlists

Playlists of scenes or of markers (migrations 046, 096; see `docs/MARKER_PLAYLISTS.md`). The
kind is fixed at creation; the items live in `playlist_scenes` or `playlist_markers`. Who sees a
playlist (its audience, shares by name): migration 114, `docs/PLAYLISTS.md`.

### `playlists`

| Column | Type | Nullable | Default | Description |
|--------|------|----------|---------|-------------|
| `id` | BIGSERIAL | NO | auto | Primary key |
| `uuid` | UUID | NO | gen_random_uuid() | Public identifier (unique) |
| `user_id` | BIGINT | NO | - | Owner, FK to `users.id` (CASCADE) |
| `name` | VARCHAR(255) | NO | - | Name |
| `description` | TEXT | YES | NULL | Description |
| `visibility` | VARCHAR(20) | NO | 'private' | Audience: `private`, `friends`, `mutuals`, `followers` or `public` (every user; migration 114, before: `private` or `public`) |
| `kind` | VARCHAR(20) | NO | 'scenes' | `scenes` or `markers` (migration 096), or `smart` (migration 115) |
| `smart_filters` | JSONB | YES | NULL | Rules of a smart playlist: the JSON of `saved_searches.filters`, sort included (migration 115) |
| `smart_limit` | INT | YES | NULL | Most scenes a smart playlist lists (NULL: the server cap, `app_settings.smart_playlist_max_items` or `playlists.smart_max_items`) |
| `smart_seed` | BIGINT | NO | 0 | Seed of the random sort of a smart playlist |
| `items_version` | BIGINT | NO | 0 | Version of the items, bumped by every add, removal and reorder (migration 134, see [Collaborative Playlists](#collaborative-playlists)) |
| `created_at` | TIMESTAMPTZ | NO | NOW() | Creation timestamp |
| `updated_at` | TIMESTAMPTZ | NO | NOW() | Last update timestamp |

**Indexes:** `idx_playlists_uuid` UNIQUE on `uuid`, `idx_playlists_user_id` on `user_id`,
`idx_playlists_visibility` on `visibility` WHERE `visibility = 'public'`, `idx_playlists_kind`
on `kind`.

**Constraints:** CHECK `chk_playlists_visibility`: `visibility IN ('private', 'friends',
'mutuals', 'followers', 'public')` (migration 114; it replaced `playlists_visibility_check`),
CHECK `chk_playlists_kind`: `kind IN ('scenes', 'markers', 'smart')` (`smart` since migration
115), CHECK `chk_playlists_smart_filters`: `(kind = 'smart') = (smart_filters IS NOT NULL)`, CHECK
`chk_playlists_smart_limit`: `smart_limit IS NULL OR smart_limit > 0`.

---

### `playlist_scenes`

Scenes of a scene playlist.

| Column | Type | Nullable | Default | Description |
|--------|------|----------|---------|-------------|
| `id` | BIGSERIAL | NO | auto | Primary key |
| `playlist_id` | BIGINT | NO | - | FK to `playlists.id` (CASCADE) |
| `scene_id` | BIGINT | NO | - | FK to `scenes.id` (CASCADE) |
| `position` | INT | NO | - | Order in the playlist |
| `added_at` | TIMESTAMPTZ | NO | NOW() | When the scene was added |
| `added_by` | BIGINT | YES | NULL | Who added it, FK to `users.id` (SET NULL; migration 134). NULL: added before 134 (by the owner) or by a deleted account |

**Indexes:** UNIQUE `(playlist_id, scene_id)`, `(playlist_id)`, `(playlist_id, position)`,
`idx_playlist_scenes_added_by` on `added_by` WHERE `added_by IS NOT NULL` (migration 134).

---

### `playlist_markers`

Markers of a marker playlist (migration 096). A marker is in a playlist once; a deleted marker
leaves every playlist. Markers of trashed or deleted scenes are kept but not listed.

| Column | Type | Nullable | Default | Description |
|--------|------|----------|---------|-------------|
| `id` | BIGSERIAL | NO | auto | Primary key |
| `playlist_id` | BIGINT | NO | - | FK to `playlists.id` (CASCADE) |
| `marker_id` | BIGINT | NO | - | FK to `user_scene_markers.id` (CASCADE) |
| `position` | INT | NO | - | Order in the playlist |
| `added_at` | TIMESTAMPTZ | NO | NOW() | When the marker was added |
| `added_by` | BIGINT | YES | NULL | Who added it, FK to `users.id` (SET NULL; migration 134), as in `playlist_scenes` |

**Indexes:** `idx_playlist_markers_unique` UNIQUE on `(playlist_id, marker_id)`,
`idx_playlist_markers_position` on `(playlist_id, position)`, `idx_playlist_markers_marker_id`
on `marker_id`, `idx_playlist_markers_added_by` on `added_by` WHERE `added_by IS NOT NULL`
(migration 134).

---

### `playlist_tags`

Tags of a playlist (the `tags` table). UNIQUE `(playlist_id, tag_id)`, both FK CASCADE.

### `playlist_likes`

| Column | Type | Nullable | Default | Description |
|--------|------|----------|---------|-------------|
| `user_id` | BIGINT | NO | - | FK to `users.id` (CASCADE) |
| `playlist_id` | BIGINT | NO | - | FK to `playlists.id` (CASCADE) |
| `created_at` | TIMESTAMPTZ | NO | NOW() | Like timestamp |

**Indexes:** UNIQUE `(user_id, playlist_id)`, `idx_playlist_likes_playlist_id` on
`playlist_id` (like counts, "most liked" sort; migration 114).

### `playlist_progress`

Resume point of a user in a playlist (one row per user and playlist).

| Column | Type | Nullable | Default | Description |
|--------|------|----------|---------|-------------|
| `user_id` | BIGINT | NO | - | FK to `users.id` (CASCADE) |
| `playlist_id` | BIGINT | NO | - | FK to `playlists.id` (CASCADE) |
| `last_scene_id` | BIGINT | YES | NULL | Scene played, FK to `scenes.id` (SET NULL) |
| `last_marker_id` | BIGINT | YES | NULL | Marker played (marker playlists), FK to `user_scene_markers.id` (SET NULL; migration 096) |
| `last_position_s` | DOUBLE PRECISION | NO | 0 | Time in the scene, in seconds |
| `updated_at` | TIMESTAMPTZ | NO | NOW() | Last save |

**Indexes:** UNIQUE `(user_id, playlist_id)` (upsert target).

---

## Playlist Sharing

Who sees a playlist besides its owner (migration 114, `docs/PLAYLISTS.md`): its audience
(`playlists.visibility`: `private`, `friends`, `mutuals`, `followers`, `public`, the privacy
audiences of `docs/SOCIAL.md`) and the friends it is shared with by name. The visibility check
is `data.PlaylistVisibleSQL` (friendships and follows of the Social Graph tables). Migration 114
also adds `idx_playlist_likes_playlist_id` (like counts, "most liked" sort).

### `playlist_user_shares`

Friends a playlist is shared with by name, on top of its audience (migration 114,
`docs/PLAYLISTS.md`). A share only counts while the owner and the user are friends (checked
when read, `data.PlaylistOthersVisibleSQL`).

| Column | Type | Nullable | Default | Description |
|--------|------|----------|---------|-------------|
| `playlist_id` | BIGINT | NO | - | FK to `playlists.id` (CASCADE) |
| `user_id` | BIGINT | NO | - | The friend, FK to `users.id` (CASCADE) |
| `created_at` | TIMESTAMPTZ | NO | NOW() | When it was shared |

**Primary key:** `(playlist_id, user_id)`. **Indexes:** `idx_playlist_user_shares_user_id` on
`user_id`.

Migration 114 down: the `friends`, `mutuals` and `followers` playlists become `private`, the
shares are dropped.

## Collaborative Playlists

Several users edit a playlist with its owner (migration 134, `docs/COLLABORATIVE_PLAYLISTS.md`).
Besides the table below, migration 134 adds `playlist_scenes.added_by` and
`playlist_markers.added_by` (who added each item) and `playlists.items_version` (columns above).

### `playlist_collaborators`

A user invited to collaborate on a playlist (`pending`) or collaborating (`accepted`). The owner
has no row. Smart playlists never get rows (refused by the application).

| Column | Type | Nullable | Default | Description |
|--------|------|----------|---------|-------------|
| `playlist_id` | BIGINT | NO | - | FK to `playlists.id` (CASCADE) |
| `user_id` | BIGINT | NO | - | The collaborator, FK to `users.id` (CASCADE) |
| `role` | VARCHAR(10) | NO | 'editor' | `editor` (items) or `manager` (items, name, description, tags, editors) |
| `status` | VARCHAR(10) | NO | 'pending' | `pending` (invited) or `accepted` |
| `invited_by` | BIGINT | YES | NULL | Who sent the invitation (the owner or a manager), FK to `users.id` (SET NULL) |
| `created_at` | TIMESTAMPTZ | NO | NOW() | When the invitation was sent |
| `accepted_at` | TIMESTAMPTZ | YES | NULL | When it was accepted |

**Primary key:** `(playlist_id, user_id)` (one row per user and playlist: a second invitation is
refused). **Indexes:** `idx_playlist_collaborators_user` on `(user_id, status)` (the playlists a
user collaborates on, their pending invitations).

**Constraints:** CHECK `chk_playlist_collaborators_role`: `role IN ('editor', 'manager')`, CHECK
`chk_playlist_collaborators_status`: `status IN ('pending', 'accepted')`, CHECK
`chk_playlist_collaborators_accepted`: `(status = 'accepted') = (accepted_at IS NOT NULL)`.

Declining an invitation, leaving a playlist and removing a collaborator delete the row.
`data.PlaylistVisibleSQL` lets an accepted collaborator see the playlist whatever its audience
(`data.PlaylistCollaboratorSQL`).

Every change of the items runs `UPDATE playlists SET items_version = items_version + 1` first in
its transaction, which also locks the playlist row (concurrent changes run one after the other);
a reorder or bulk removal sent with an `expected_version` adds `AND items_version = ?` and is
refused (409) when no row matches. GORM never writes the column back (`->` read-only field), so
saving the name or the visibility does not undo a concurrent bump.

Migration 134 down drops the table and the three columns (the collaborations, who added which
item and the versions are lost).

---

## Watch Later

The personal "Watch later" queue of each user (migration 116, `docs/WATCH_LATER.md`), separate
from the playlists.

### `watch_later_items`

One row per queued scene or marker. A row whose scene is trashed or deleted, or whose marker the
user no longer sees (`VisibleMarkersSQL`), is kept but not listed by the application.

| Column | Type | Nullable | Default | Description |
|--------|------|----------|---------|-------------|
| `id` | BIGSERIAL | NO | auto | Primary key |
| `user_id` | BIGINT | NO | - | Owner, FK to `users.id` (CASCADE) |
| `scene_id` | BIGINT | YES | NULL | Queued scene, FK to `scenes.id` (CASCADE); NULL for a marker |
| `marker_id` | BIGINT | YES | NULL | Queued marker, FK to `user_scene_markers.id` (CASCADE); NULL for a scene. Its scene is read through the marker (markers can move to another scene) |
| `position` | INT | NO | - | Order in the queue (ascending; items added at the top get lower, possibly negative, positions; a reorder renumbers from 0) |
| `added_at` | TIMESTAMPTZ | NO | NOW() | When the item was added |
| `watched_at` | TIMESTAMPTZ | YES | NULL | Watched to the end while `user_settings.watch_later_auto_remove` is off; cleared when the item is added again |

**Indexes:** `idx_watch_later_items_user_scene` UNIQUE on `(user_id, scene_id)` WHERE `scene_id
IS NOT NULL`, `idx_watch_later_items_user_marker` UNIQUE on `(user_id, marker_id)` WHERE
`marker_id IS NOT NULL`, `idx_watch_later_items_user_position` on `(user_id, position)`,
`idx_watch_later_items_scene_id` on `scene_id` and `idx_watch_later_items_marker_id` on
`marker_id` (partial, for the deletion cascades).

**Constraints:** CHECK `chk_watch_later_items_one_ref`: exactly one of `scene_id` and
`marker_id` is set.

Adds take a transaction-level advisory lock per user (`pg_advisory_xact_lock`), so the size limit
(`watch_later.max_items`) and the positions hold under concurrent adds.

---

## Saved Mosaics

The mosaics each user keeps (migrations 136 and 137, `docs/MOSAIC.md`): a grid of up to 9 tiles (a
scene, a marker or a range of a scene) playing at once, each with its own sound.

### `user_mosaics`

| Column | Type | Nullable | Default | Description |
|--------|------|----------|---------|-------------|
| `id` | BIGSERIAL | NO | auto | Primary key |
| `uuid` | UUID | NO | - | Public identifier (`/mosaic/<uuid>`), set by the application |
| `user_id` | BIGINT | NO | - | Owner, FK to `users.id` (CASCADE) |
| `name` | VARCHAR(100) | NO | - | Name (not blank) |
| `tiles` | JSONB | NO | `'[]'` | Tiles in grid order: `[{kind: scene\|marker\|range, scene_id, marker_id, start, end, volume (0-100), muted}]` (a marker tile has no scene: it is read through the marker, markers can move). Written as a whole; no foreign key: a tile whose scene or marker is gone stays until removed (the application shows it unavailable) |
| `master_volume` | SMALLINT | NO | 100 | Master volume in percent |
| `focus_index` | SMALLINT | NO | -1 | Index of the big tile, -1 for the plain grid |
| `layout` | VARCHAR(10) | NO | `'smart'` | `smart` (every video as big as possible) or `grid` (uniform cells); added by migration 137 |
| `version` | BIGINT | NO | 1 | Bumped by every change; a change sent with an older `expected_version` is refused (409) |
| `created_at` | TIMESTAMPTZ | NO | NOW() | Creation time |
| `updated_at` | TIMESTAMPTZ | NO | NOW() | Last change |
| `last_used_at` | TIMESTAMPTZ | NO | NOW() | Last change or opening: the "Add to mosaic" menus list the most recently used first |

**Indexes:** `idx_user_mosaics_uuid` UNIQUE on `uuid`, `idx_user_mosaics_user_last_used` on
`(user_id, last_used_at DESC)`.

**Constraints:** CHECK `chk_user_mosaics_tiles_array` (`tiles` is a JSON array),
`chk_user_mosaics_master_volume` (0 to 100), `chk_user_mosaics_focus_index` (>= -1),
`chk_user_mosaics_name` (not blank), `chk_user_mosaics_layout` (`smart` or `grid`).

Creations take a transaction-level advisory lock per user (`pg_advisory_xact_lock`), so the
limit (`app_settings.mosaic_max_per_user`, else `mosaic.max_per_user`) holds under concurrent creations; changes lock the row
(`SELECT ... FOR UPDATE`) and bump `version`.

---

## Duels and tier lists

Pairwise comparisons, the personal ranking they give and the tier lists (migration 150,
`docs/DUELS.md`, `docs/TIER_LISTS.md`). An item is `item_type` (`scene`, `actor`, `studio`,
`marker`, CHECK) + `item_id`, **without a foreign key** (four tables, and the duels of a deleted
item made the ratings of its opponents). The statement-level triggers `trg_scenes_forget_ranked`,
`trg_actors_forget_ranked`, `trg_studios_forget_ranked` and `trg_user_scene_markers_forget_ranked`
(AFTER DELETE, function `forget_ranked_items`) delete the ratings, hidden marks and tier list
entries of deleted items. Trashed scenes keep everything and are filtered when read.

### `duel_ratings`

Current rating per account, type and item: a row exists once the item has a counted duel. Always
computable again from `duels`.

| Column | Type | Nullable | Default | Description |
|--------|------|----------|---------|-------------|
| `user_id` | BIGINT | NO | - | FK to `users.id` (CASCADE) |
| `item_type`, `item_id` | VARCHAR(10), BIGINT | NO | - | The item |
| `rating`, `deviation` | DOUBLE PRECISION | NO | - | Glicko rating (1500 = average) and its uncertainty (> 0) |
| `duels`, `wins`, `losses`, `ties` | INTEGER | NO | 0 | Counts, CHECK `duels = wins + losses + ties` |
| `last_duel_at` | TIMESTAMPTZ | NO | - | Last counted duel |

**Primary key:** `(user_id, item_type, item_id)`. **Indexes:** `idx_duel_ratings_rank` on
`(user_id, item_type, rating DESC, item_id)`, `idx_duel_ratings_item` on `(item_type, item_id)`.

### `duel_sessions`

| Column | Type | Nullable | Default | Description |
|--------|------|----------|---------|-------------|
| `id` | BIGSERIAL | NO | auto | Primary key |
| `uuid` | UUID | NO | - | Public identifier (`/duels/<uuid>`), UNIQUE |
| `user_id` | BIGINT | NO | - | FK to `users.id` (CASCADE) |
| `item_type` | VARCHAR(10) | NO | - | Type of the items |
| `mode` | VARCHAR(10) | NO | - | `endless` or `bracket` |
| `pool` | JSONB | NO | - | Where the items were taken from: `{source, id, uuid, scope, order, limit}` |
| `label` | VARCHAR(200) | NO | '' | Name of the source at the start |
| `item_ids` | BIGINT[] | NO | - | The items, frozen at the start |
| `bracket` | JSONB | YES | NULL | `{entrants: [ids], winners: [ids, 0 = to play]}`, only in mode `bracket` (CHECK) |
| `finished_at` | TIMESTAMPTZ | YES | NULL | End of the tournament |
| `created_at`, `updated_at` | TIMESTAMPTZ | NO | NOW() | |

**Indexes:** `idx_duel_sessions_uuid` UNIQUE, `idx_duel_sessions_user` on `(user_id, updated_at DESC)`.
The last 30 of an account are kept.

### `duels`

Every answer, in order (`id`).

| Column | Type | Nullable | Default | Description |
|--------|------|----------|---------|-------------|
| `id` | BIGSERIAL | NO | auto | Primary key, the order of the replay |
| `user_id` | BIGINT | NO | - | FK to `users.id` (CASCADE) |
| `item_type` | VARCHAR(10) | NO | - | Type of the items |
| `session_id` | BIGINT | YES | NULL | FK to `duel_sessions.id` (SET NULL: the duel still counts) |
| `client_id` | UUID | NO | - | Given by the client, UNIQUE per user: an answer sent twice counts once |
| `left_id`, `right_id` | BIGINT | NO | - | The items (CHECK: different) |
| `result` | VARCHAR(12) | NO | - | `left`, `right`, `tie`, `skip`, `hide_left`, `hide_right` (the last three are not counted) |
| `left_rating`, `left_deviation`, `right_rating`, `right_deviation` | DOUBLE PRECISION | NO | - | State of both items before the answer: restored by an undo |
| `match_index` | SMALLINT | YES | NULL | Match of the bracket |
| `created_at` | TIMESTAMPTZ | NO | NOW() | |

**Indexes:** `idx_duels_client_id` UNIQUE on `(user_id, client_id)`, `idx_duels_user_type` on
`(user_id, item_type, id)`, `idx_duels_user_left` and `idx_duels_user_right` on `(user_id, item_type,
left_id|right_id)`, `idx_duels_left` and `idx_duels_right` on `(item_type, left_id|right_id)` (merges),
`idx_duels_session` on `(session_id, id)`.

Every change of the duels of a user and type runs under `pg_advisory_xact_lock`, so the ids follow
the order in which the answers were counted.

### `duel_hidden_items`

"Never show again": `user_id` (FK, CASCADE), `item_type`, `item_id`, `created_at`. Primary key on the
first three, index `idx_duel_hidden_items_item` on `(item_type, item_id)`.

### `tier_lists`

| Column | Type | Nullable | Default | Description |
|--------|------|----------|---------|-------------|
| `id` | BIGSERIAL | NO | auto | Primary key |
| `uuid` | UUID | NO | - | Public identifier (`/tier-lists/<uuid>`), UNIQUE |
| `user_id` | BIGINT | NO | - | Owner, FK to `users.id` (CASCADE) |
| `item_type` | VARCHAR(10) | NO | - | Type of the items |
| `name` | VARCHAR(120) | NO | - | Not blank (CHECK) |
| `description` | TEXT | NO | '' | |
| `visibility` | VARCHAR(16) | NO | 'private' | `private`, `friends`, `mutuals`, `followers`, `public` |
| `tiers` | JSONB | NO | - | Best first: `[{key, name, color, share, min_rating}]` |
| `auto_by` | VARCHAR(10) | NO | 'share' | How a refresh cuts the ranking: `share` or `rating` |
| `pool` | JSONB | YES | NULL | What a refresh takes the items from (as `duel_sessions.pool`) |
| `version` | BIGINT | NO | 1 | Bumped by every change |
| `refreshed_at` | TIMESTAMPTZ | YES | NULL | Last refresh |
| `created_at`, `updated_at` | TIMESTAMPTZ | NO | NOW() | |

**Indexes:** `idx_tier_lists_uuid` UNIQUE, `idx_tier_lists_user` on `(user_id, updated_at DESC)`,
`idx_tier_lists_visible` on `(updated_at DESC)` WHERE `visibility <> 'private'`.

### `tier_list_items`

| Column | Type | Nullable | Default | Description |
|--------|------|----------|---------|-------------|
| `tier_list_id` | BIGINT | NO | - | FK to `tier_lists.id` (CASCADE) |
| `item_id` | BIGINT | NO | - | The item (type of the list) |
| `tier_key` | VARCHAR(16) | YES | NULL | Key of its tier, NULL in the tray |
| `position` | INTEGER | NO | 0 | Place in the tier |
| `manual` | BOOLEAN | NO | false | Placed by hand: a refresh does not move it |
| `from_pool` | BOOLEAN | NO | false | Taken from the pool by a refresh: leaves with it |
| `added_at` | TIMESTAMPTZ | NO | NOW() | |

**Primary key:** `(tier_list_id, item_id)`. **Index:** `idx_tier_list_items_item` on `item_id`.

### `duel_settings`

One row (`id = 1`): `duels_enabled`, `tier_lists_enabled` (true), `max_pool_items` (1000),
`reliable_min_duels` (5), `reliable_max_deviation` (150), `max_lists_per_user` (50, 0 = no limit),
`max_items_per_list` (500), `updated_at`.

---

## PMV Generator

Music videos made of short excerpts cut on the beat (migration 151, `docs/PMV.md`).

### `pmv_settings`

Instance settings (singleton table).

| Column | Type | Nullable | Default | Description |
|--------|------|----------|---------|-------------|
| `id` | SMALLINT | NO | 1 | Primary key, CHECK `id = 1` |
| `enabled` | BOOLEAN | NO | true | Whether the generator is offered |
| `max_track_mb` | INTEGER | NO | 150 | Largest file accepted (1 to 2000) |
| `max_track_minutes` | INTEGER | NO | 15 | Longest music accepted (1 to 60) |
| `max_projects_per_user` | INTEGER | NO | 50 | PMVs per account (0 = no limit) |
| `max_storage_mb_per_user` | INTEGER | NO | 1000 | Music storage per account (0 = no limit) |
| `max_cuts_per_project` | INTEGER | NO | 1500 | Cuts per PMV (10 to 10000) |
| `updated_at` | TIMESTAMPTZ | NO | NOW() | Last change |

### `pmv_tracks`

The musics of each account. The files are GoonHub's own copies in `pmv.music_dir`.

| Column | Type | Nullable | Default | Description |
|--------|------|----------|---------|-------------|
| `id` | BIGSERIAL | NO | auto | Primary key |
| `uuid` | UUID | NO | - | Public identifier |
| `user_id` | BIGINT | NO | - | Owner, FK to `users.id` (CASCADE) |
| `name` | VARCHAR(200) | NO | - | Name (not blank) |
| `filename` | VARCHAR(80) | NO | - | File in `pmv.music_dir` (random name) |
| `size_bytes` | BIGINT | NO | 0 | Size of the copy, counted in the storage of the account |
| `duration` | DOUBLE PRECISION | NO | - | Seconds (> 0) |
| `analysis` | JSONB | NO | - | What the beat detection found (tempo, beats, sections, energy, waveform), done once |
| `rhythm` | JSONB | NO | - | The beats and sections in use: those detected, or the corrections of the user |
| `created_at`, `updated_at` | TIMESTAMPTZ | NO | NOW() | |

**Indexes:** `idx_pmv_tracks_uuid` UNIQUE on `uuid`, `idx_pmv_tracks_user` on
`(user_id, created_at DESC)`.

### `pmv_projects`

| Column | Type | Nullable | Default | Description |
|--------|------|----------|---------|-------------|
| `id` | BIGSERIAL | NO | auto | Primary key |
| `uuid` | UUID | NO | - | Public identifier (`/pmv/<uuid>`) |
| `user_id` | BIGINT | NO | - | Owner, FK to `users.id` (CASCADE) |
| `track_id` | BIGINT | NO | - | Music, FK to `pmv_tracks.id` (a music in use is not deleted) |
| `name` | VARCHAR(100) | NO | - | Name (not blank) |
| `visibility` | VARCHAR(10) | NO | `'private'` | `private`, `friends`, `mutuals`, `followers` or `public` |
| `sources` | JSONB | NO | `'[]'` | Where the excerpts come from: `[{kind: markers\|playlist\|actor\|tag\|picked, ...}]` |
| `settings` | JSONB | NO | `'{}'` | Seed, pace, shot lengths, order, framing, mix, effects |
| `cuts` | JSONB | NO | `'[]'` | The edit: `[{id, scene_id, marker_id, label, src_in, src_out, start, end, locked, fit}]`, seconds, covering the music. No foreign key: a cut whose scene is gone is shown as broken |
| `cut_count` | INTEGER | NO | 0 | Number of cuts |
| `scene_ids` | BIGINT[] | NO | `'{}'` | Distinct scenes of the cuts in order of appearance (covers, missing scenes) |
| `version` | BIGINT | NO | 1 | Bumped by every change; a save with an older `expected_version` is refused (409) |
| `created_at`, `updated_at` | TIMESTAMPTZ | NO | NOW() | |

**Indexes:** `idx_pmv_projects_uuid` UNIQUE on `uuid`, `idx_pmv_projects_user` on
`(user_id, updated_at DESC)`, `idx_pmv_projects_track` on `track_id`, `idx_pmv_projects_shared` on
`updated_at DESC` where `visibility <> 'private'`.

## Library Map

The library map (`docs/LIBRARY_MAP.md`, migration 152) is computed from the scenes and
`user_scene_watches`; only its settings are stored, with `user_settings.library_map_show_names`.

### `library_map_settings`

| Column | Type | Nullable | Default | Description |
|--------|------|----------|---------|-------------|
| `id` | SMALLINT | NO | 1 | Primary key, always 1 |
| `settings` | JSONB | NO | `'{}'` | Instance settings (`core.LibraryMapConfig`); a missing key keeps its default |
| `updated_by` | BIGINT | YES | NULL | Last editor, FK to `users.id` (SET NULL) |
| `updated_at` | TIMESTAMPTZ | NO | NOW() | Last change |

**Constraints:** CHECK `chk_library_map_settings_singleton` (`id = 1`),
`chk_library_map_settings_object` (`settings` is a JSON object).

---

## Smart Playlists

Playlists of kind `smart` (migration 115, `docs/SMART_PLAYLISTS.md`) store rules in
`playlists.smart_filters` (same JSON as `saved_searches.filters`), `smart_limit` and
`smart_seed` (columns above) instead of rows in `playlist_scenes`: their scenes are resolved by
the scene search when read, for the viewer. Their likes, progress, tags and shares use the usual
playlist tables. Migration 115 down deletes the smart playlists (and, by cascade, their likes,
progress, tags and shares) and drops the columns.

---

## Playlist Views

Migration 124 (`docs/PLAYLISTS.md` "Views", `docs/SMART_PLAYLISTS.md` "Cap"):

- `user_settings.playlist_view` (VARCHAR(10), NOT NULL, default `'player'`, CHECK
  `chk_user_settings_playlist_view`): the view the playlist page opens in for the account. The
  migration sets `compact` for the accounts whose `scene_list_view.pages.playlist` was `table`
  (the compact view is that table), `player` for the others.
- `app_settings.smart_playlist_max_items` (INTEGER, NULL, CHECK
  `chk_app_settings_smart_playlist_max_items`: NULL or 1 to 100000): the cap of the smart
  playlists set by an administrator; NULL keeps the config value `playlists.smart_max_items`.

Down drops both columns (the accounts' views and the admin cap are lost, the config value
applies again).

---

## Social Graph

Follows, friendships, friend requests and privacy settings (migration 095, `docs/SOCIAL.md`),
presence (migration 098, `docs/PRESENCE.md`). Every table cascades on user deletion.

### `user_follows`

One-way follows (no approval). Two users following each other are "mutuals".

| Column | Type | Nullable | Default | Description |
|--------|------|----------|---------|-------------|
| `follower_id` | BIGINT | NO | - | FK to `users.id` (CASCADE), the user who follows |
| `followed_id` | BIGINT | NO | - | FK to `users.id` (CASCADE), the user followed |
| `created_at` | TIMESTAMPTZ | NO | NOW() | Follow date |

**Indexes:**
- `idx_user_follows_followed_id` on `(followed_id, created_at DESC)` (followers of a user)

**Constraints:**
- PRIMARY KEY `(follower_id, followed_id)`
- CHECK `chk_user_follows_not_self`: `follower_id <> followed_id`

---

### `user_friendships`

Friendships, one row per pair with the smaller user id first.

| Column | Type | Nullable | Default | Description |
|--------|------|----------|---------|-------------|
| `user_low_id` | BIGINT | NO | - | FK to `users.id` (CASCADE), the smaller id of the pair |
| `user_high_id` | BIGINT | NO | - | FK to `users.id` (CASCADE), the larger id |
| `created_at` | TIMESTAMPTZ | NO | NOW() | Friendship date (request accepted) |

**Indexes:**
- `idx_user_friendships_user_high_id` on `user_high_id`

**Constraints:**
- PRIMARY KEY `(user_low_id, user_high_id)`
- CHECK `chk_user_friendships_ordered`: `user_low_id < user_high_id` (a pair is stored once)

**View `user_friends`:** `(user_id, friend_id, created_at)`, both directions of every
friendship (`UNION ALL` of the two orders): `SELECT friend_id FROM user_friends WHERE user_id
= ?` lists the friends of a user.

---

### `friend_requests`

Pending friend requests only: accepting, declining or cancelling deletes the row. A request
from B to A when A already asked B is an acceptance (application rule, under a per-pair
advisory lock).

| Column | Type | Nullable | Default | Description |
|--------|------|----------|---------|-------------|
| `id` | BIGSERIAL | NO | auto | Primary key |
| `sender_id` | BIGINT | NO | - | FK to `users.id` (CASCADE) |
| `receiver_id` | BIGINT | NO | - | FK to `users.id` (CASCADE) |
| `created_at` | TIMESTAMPTZ | NO | NOW() | Request date |

**Indexes:**
- `idx_friend_requests_receiver_id` on `(receiver_id, created_at DESC)`

**Constraints:**
- `uni_friend_requests_pair` UNIQUE on `(sender_id, receiver_id)`
- CHECK `chk_friend_requests_not_self`: `sender_id <> receiver_id`

---

### `user_privacy_settings`

Explicit privacy choices: who can see an information item of the user. The items are declared
in code (`core/privacy_catalog.go`); no row = the item's catalog default (follows a change of
default), rows of unknown items are ignored.

| Column | Type | Nullable | Default | Description |
|--------|------|----------|---------|-------------|
| `user_id` | BIGINT | NO | - | FK to `users.id` (CASCADE) |
| `item` | VARCHAR(64) | NO | - | Privacy item key (`profile`, `friends_list`, `stats`...) |
| `audience` | VARCHAR(16) | NO | - | `public`, `followers`, `mutuals`, `friends` or `private` |
| `updated_at` | TIMESTAMPTZ | NO | NOW() | Last change |

**Indexes:**
- `idx_user_privacy_settings_item` on `item`

**Constraints:**
- PRIMARY KEY `(user_id, item)`
- CHECK `chk_user_privacy_settings_audience`: `audience IN ('public', 'followers', 'mutuals', 'friends', 'private')`

---

### `user_presence`

What outlives the in-memory presence of a user (migration 098, `docs/PRESENCE.md`). The online
state itself is never stored. No row = never seen online, visible.

| Column | Type | Nullable | Default | Description |
|--------|------|----------|---------|-------------|
| `user_id` | BIGINT | NO | - | Primary key, FK to `users.id` (CASCADE) |
| `last_seen_at` | TIMESTAMPTZ | YES | NULL | Last moment the user was seen online by the others: saved on disconnection (after the grace period), every `presence.last_seen_interval` while online and at shutdown; never moved back, not updated while invisible |
| `invisible` | BOOLEAN | NO | false | Invisible mode: the user appears offline to everyone |
| `updated_at` | TIMESTAMPTZ | NO | NOW() | Last change |

---

### `user_social_settings`

Social preferences of a user. No row = the defaults.

| Column | Type | Nullable | Default | Description |
|--------|------|----------|---------|-------------|
| `user_id` | BIGINT | NO | - | Primary key, FK to `users.id` (CASCADE) |
| `friend_request_policy` | VARCHAR(16) | NO | 'everyone' | Who may send friend requests: `everyone`, `mutuals`, `nobody` |
| `message_policy` | VARCHAR(16) | NO | 'friends' | Who may send messages (migration 102, `docs/MESSAGES.md`): `everyone`, `mutuals` (friends and mutuals), `friends`, `nobody` |
| `message_toasts` | BOOLEAN | NO | true | Show a toast for incoming messages (migration 102) |
| `updated_at` | TIMESTAMPTZ | NO | NOW() | Last change |

**Constraints:**
- CHECK `chk_user_social_settings_friend_request_policy`: `friend_request_policy IN ('everyone', 'mutuals', 'nobody')`
- CHECK `chk_user_social_settings_message_policy`: `message_policy IN ('everyone', 'mutuals', 'friends', 'nobody')`

---

## Messages

Conversations between users and shares (migration 102, `docs/MESSAGES.md`), reactions on the
messages (migration 104). Only direct
(one-to-one) conversations exist; the participants table lets group conversations come later.
Messages are only read by the participants (no admin access).

### `conversations`

| Column | Type | Nullable | Default | Description |
|--------|------|----------|---------|-------------|
| `id` | BIGSERIAL | NO | auto | Primary key |
| `kind` | VARCHAR(10) | NO | 'direct' | `direct` only for now |
| `direct_low_id` | BIGINT | YES | NULL | FK to `users.id` (SET NULL): smaller id of the pair of a direct conversation |
| `direct_high_id` | BIGINT | YES | NULL | FK to `users.id` (SET NULL): larger id |
| `last_message_at` | TIMESTAMPTZ | YES | NULL | Date of the last message (orders the lists) |
| `created_at`, `updated_at` | TIMESTAMPTZ | NO | NOW() | |

**Indexes:** `idx_conversations_direct_pair` UNIQUE on `(direct_low_id, direct_high_id)` WHERE `kind = 'direct'` (one conversation per pair; NULLs after a user deletion never conflict).
**Constraints:** CHECK `chk_conversations_kind` (`direct`), `chk_conversations_direct_pair` (`direct_low_id < direct_high_id`).

A conversation is created with its two participants on the first message. Once nobody takes
part in it anymore (both users deleted), the periodic cleanup deletes it.

### `conversation_participants`

| Column | Type | Nullable | Default | Description |
|--------|------|----------|---------|-------------|
| `conversation_id` | BIGINT | NO | - | FK to `conversations.id` (CASCADE) |
| `user_id` | BIGINT | NO | - | FK to `users.id` (CASCADE) |
| `last_read_message_id` | BIGINT | YES | NULL | FK to `messages.id` (SET NULL): last message read (unread counts, "seen"); only moves forward |
| `muted` | BOOLEAN | NO | false | No header badge count nor toast |
| `joined_at` | TIMESTAMPTZ | NO | NOW() | |

**Indexes:** PRIMARY KEY `(conversation_id, user_id)`, `idx_conversation_participants_user_id`.

### `messages`

| Column | Type | Nullable | Default | Description |
|--------|------|----------|---------|-------------|
| `id` | BIGSERIAL | NO | auto | Primary key (orders the history) |
| `conversation_id` | BIGINT | NO | - | FK to `conversations.id` (CASCADE) |
| `sender_id` | BIGINT | YES | NULL | FK to `users.id` (SET NULL): NULL = deleted user, the other side keeps the history |
| `body` | TEXT | NO | '' | Text (at most `messages.max_length` characters, enforced by the app) |
| `attachment_kind` | VARCHAR(16) | YES | NULL | What is shared: `scene`, `marker`, `playlist`, `lobby`, `swipe`, `tier_list` |
| `attachment_scene_id` | BIGINT | YES | NULL | FK to `scenes.id` (SET NULL) |
| `attachment_marker_id` | BIGINT | YES | NULL | FK to `user_scene_markers.id` (SET NULL) |
| `attachment_playlist_id` | BIGINT | YES | NULL | FK to `playlists.id` (SET NULL) |
| `attachment_lobby_uuid` | UUID | YES | NULL | Lobby invited to (no FK: lobbies are deleted when they close) |
| `attachment_swipe_uuid` | UUID | YES | NULL | Swipe Match session invited to |
| `attachment_tier_list_id` | BIGINT | YES | NULL | Tier list shared (`tier_lists.id`) |
| `attachment_time_s` | DOUBLE PRECISION | YES | NULL | A scene shared at a time (seconds) |
| `edited_at` | TIMESTAMPTZ | YES | NULL | Last edit |
| `deleted_at` | TIMESTAMPTZ | YES | NULL | Soft delete: body and attachment cleared, shown as "message deleted" |
| `created_at` | TIMESTAMPTZ | NO | NOW() | |

**Indexes:** `idx_messages_conversation_id` on `(conversation_id, id DESC)` (history pages, unread counts), `idx_messages_sender_id`, `idx_messages_created_at` (retention).
**Constraints:** CHECK `chk_messages_attachment_kind`, `chk_messages_attachment_time` (`>= 0`), `chk_messages_body_length` (`<= 10000`).

The attachment stores references, resolved for each reader at read time: an item deleted later
leaves the kind with a NULL id ("no longer exists"). Retention: none by default
(`messages.retention_days`).

### `message_reactions`

| Column | Type | Nullable | Default | Description |
|--------|------|----------|---------|-------------|
| `message_id` | BIGINT | NO | - | FK to `messages.id` (CASCADE) |
| `user_id` | BIGINT | NO | - | FK to `users.id` (CASCADE): who reacted |
| `emoji` | VARCHAR(64) | NO | - | The key: a Unicode emoji, or `:name:` of a server emote (text: a deleted emote shows as its `:name:`) |
| `created_at` | TIMESTAMPTZ | NO | NOW() | Orders the users of a key, and the keys by their first reaction |

**Indexes:** PRIMARY KEY `(message_id, user_id, emoji)` (one reaction per user and key; also the lookups by message), `idx_message_reactions_user_id`.
**Constraints:** CHECK `chk_message_reactions_emoji` (`char_length(emoji) BETWEEN 1 AND 64`).

The soft delete of a message deletes its reactions (same transaction); the caps (distinct keys
per message, reactions per user) are checked by the application with the message row locked
(`SELECT ... FOR UPDATE`). Goon2gether chat reactions are not stored (in memory).

---

## Activity Feed

The friends activity feed (migration 133, `docs/ACTIVITY_FEED.md`): one row per action of a
user, written by the services when it happens, filtered for each viewer when the feed is read
(privacy of the author, relation, permissions, visibility of the content). Both tables cascade
on user deletion.

### `user_activities`

| Column | Type | Nullable | Default | Description |
|--------|------|----------|---------|-------------|
| `id` | BIGSERIAL | NO | auto | Primary key |
| `user_id` | BIGINT | NO | - | FK to `users.id` (CASCADE): who did it (the actor) |
| `kind` | VARCHAR(32) | NO | - | `scene_liked`, `scene_rated`, `scene_jizzed`, `marker_created`, `playlist_published`, `playlist_updated`, `list_created`, `friendship`, `follow`, `lobby_opened` |
| `subject_type` | VARCHAR(16) | NO | - | `scene`, `marker`, `playlist`, `list` (`user_profile_lists`), `user` or `lobby` |
| `subject_id` | BIGINT | NO | - | Id of the subject (no foreign key: several tables; a deleted subject is left out when read) |
| `scene_id` | BIGINT | YES | NULL | FK to `scenes.id` (CASCADE): the scene shown (likes, ratings, O, markers) |
| `payload` | JSONB | NO | '{}' | Snapshot: `rating`, `count` (O), `added` (playlist items), `title`, `uuid` |
| `created_at` | TIMESTAMPTZ | NO | NOW() | When it happened; moved to the last time by the coalescing |
| `updated_at` | TIMESTAMPTZ | NO | NOW() | Last write |

**Indexes:** `idx_user_activities_user_created` on `(user_id, created_at DESC, id DESC)` (the
feed, keyset pagination), `idx_user_activities_user_kind_subject` on `(user_id, kind,
subject_id, created_at DESC)` (coalescing and retraction), `idx_user_activities_created` on
`created_at` (retention), `idx_user_activities_scene_id` on `scene_id` WHERE NOT NULL (scene
deletion cascade).

**Constraints:** CHECK `chk_user_activities_kind`, CHECK `chk_user_activities_subject_type`
(the values above).

Rows older than `social.activity_retention_days` (90) are deleted by a periodic cleanup. The
migration backfills the last 30 days (likes, ratings, O grouped per scene and hour, markers,
playlists not private, profile lists not private, friendships, follows), at most 50 rows per
user and kind.

### `user_feed_state`

| Column | Type | Nullable | Default | Description |
|--------|------|----------|---------|-------------|
| `user_id` | BIGINT | NO | - | Primary key, FK to `users.id` (CASCADE) |
| `seen_at` | TIMESTAMPTZ | NO | NOW() | When the user last opened their feed (unread count of the Feed entry) |

---

## User Profiles

Profile pages (migration 100, `docs/PROFILES.md`). Every table cascades on user deletion. Who
sees what is decided by the privacy settings (`user_privacy_settings`), not here.

### `user_profiles`

One row per user who edited their profile; no row = the defaults (no display name nor bio,
initials avatar, no banner, default layout).

| Column | Type | Nullable | Default | Description |
|--------|------|----------|---------|-------------|
| `user_id` | BIGINT | NO | - | Primary key, FK to `users.id` (CASCADE) |
| `display_name` | VARCHAR(64) | NO | '' | Shown instead of the username ('' = the username) |
| `bio` | TEXT | NO | '' | Plain text (links rendered by the frontend), length capped by `profiles.bio_max_length` |
| `avatar_version` | BIGINT | NO | 0 | Unix ms of the avatar upload, appended to its URLs; 0 = no avatar. Files `<user_id>_<size>.jpg` in `profiles.image_dir/avatars` |
| `banner_type` | VARCHAR(16) | NO | 'none' | `none`, `scene` (thumbnail of `banner_scene_id`) or `upload` |
| `banner_scene_id` | BIGINT | YES | NULL | FK to `scenes.id` (SET NULL), for the `scene` banner |
| `banner_version` | BIGINT | NO | 0 | Version of the uploaded banner (files in `profiles.image_dir/banners`) |
| `layout` | JSONB | YES | NULL | Ordered blocks `[{type, visible, locked_placeholder, config}]`, validated by the server (`core/profile_blocks.go`); NULL = the default layout. Read only while `tabs` is NULL |
| `tabs` | JSONB | YES | NULL | Migration 103: tabs `[{id, kind, title, icon, slug, visible, sections: [{id, template, columns: [[block]]}]}]`, validated by the server (`core/profile_tabs.go`); NULL = derived from `layout` |
| `created_at` | TIMESTAMPTZ | NO | NOW() | Row creation |
| `updated_at` | TIMESTAMPTZ | NO | NOW() | Last change |

**Indexes:**
- `idx_user_profiles_banner_scene_id` on `banner_scene_id` WHERE NOT NULL

**Constraints:**
- CHECK `chk_user_profiles_banner_type`: `banner_type IN ('none', 'scene', 'upload')`
- CHECK `chk_user_profiles_bio_length`: `char_length(bio) <= 5000`
- CHECK `chk_user_profiles_layout_array`: `layout IS NULL OR jsonb_typeof(layout) = 'array'`
- CHECK `chk_user_profiles_tabs_array`: `tabs IS NULL OR jsonb_typeof(tabs) = 'array'`

---

### `user_profile_lists`

Custom lists of the profiles (migration 103, `docs/PROFILES.md`): search criteria run with the
owner's interactions. At most `profiles.max_lists` per user (application rule).

| Column | Type | Nullable | Default | Description |
|--------|------|----------|---------|-------------|
| `id` | BIGSERIAL | NO | auto | Primary key |
| `user_id` | BIGINT | NO | - | FK to `users.id` (CASCADE) |
| `title` | VARCHAR(80) | NO | - | 1-80 characters |
| `filters` | JSONB | NO | '{}' | The saved search filters shape (`data.Filters`), validated by the server |
| `saved_search_uuid` | UUID | YES | NULL | A saved search of the owner the list follows (its current filters while it exists); no FK, a missing one falls back to `filters` |
| `audience` | VARCHAR(16) | NO | 'public' | Who may see the list (besides the items its criteria depend on) |
| `figures` | VARCHAR(16) | NO | 'auto' | Owner figures under the cards (migration 105): `auto` (from the sort and filters), `none`, `jizz`, `rating`, `liked`, `views`; each one is sent only to viewers passing its privacy item |
| `created_at` | TIMESTAMPTZ | NO | NOW() | Creation |
| `updated_at` | TIMESTAMPTZ | NO | NOW() | Last change |

**Indexes:**
- `idx_user_profile_lists_user_id` on `user_id`

**Constraints:**
- CHECK `chk_user_profile_lists_audience`: `audience IN ('public', 'followers', 'mutuals', 'friends', 'private')`
- CHECK `chk_user_profile_lists_filters_object`: `jsonb_typeof(filters) = 'object'`
- CHECK `chk_user_profile_lists_title`: `char_length(title) BETWEEN 1 AND 80`
- CHECK `chk_user_profile_lists_figures`: `figures IN ('auto', 'none', 'jizz', 'rating', 'liked', 'views')`

---

### `user_profile_favorite_scenes`

The favorite videos showcase, ordered (`profiles.max_showcase_items` at most, application rule).
Trashed and deleted scenes stay stored but are skipped when read.

| Column | Type | Nullable | Default | Description |
|--------|------|----------|---------|-------------|
| `user_id` | BIGINT | NO | - | FK to `users.id` (CASCADE) |
| `scene_id` | BIGINT | NO | - | FK to `scenes.id` (CASCADE) |
| `position` | SMALLINT | NO | - | Order, 0 first |

**Indexes:**
- `idx_user_profile_favorite_scenes_scene_id` on `scene_id`

**Constraints:**
- PRIMARY KEY `(user_id, scene_id)`
- `uni_user_profile_favorite_scenes_position` UNIQUE on `(user_id, position)`
- CHECK `chk_user_profile_favorite_scenes_position`: `position >= 0`

---

### `user_profile_favorite_markers`

The favorite markers showcase, ordered: markers the user sees (their own or shared with them,
checked when saved and when read).

| Column | Type | Nullable | Default | Description |
|--------|------|----------|---------|-------------|
| `user_id` | BIGINT | NO | - | FK to `users.id` (CASCADE) |
| `marker_id` | INTEGER | NO | - | FK to `user_scene_markers.id` (CASCADE) |
| `position` | SMALLINT | NO | - | Order, 0 first |

**Indexes:**
- `idx_user_profile_favorite_markers_marker_id` on `marker_id`

**Constraints:**
- PRIMARY KEY `(user_id, marker_id)`
- `uni_user_profile_favorite_markers_position` UNIQUE on `(user_id, position)`
- CHECK `chk_user_profile_favorite_markers_position`: `position >= 0`

---

## User Interactions

### `user_scene_ratings`

User ratings for scenes (0.5 to 5.0 stars).

| Column | Type | Nullable | Default | Description |
|--------|------|----------|---------|-------------|
| `id` | SERIAL | NO | auto | Primary key |
| `user_id` | BIGINT | NO | - | FK to `users.id` (CASCADE) |
| `scene_id` | BIGINT | NO | - | FK to `scenes.id` (CASCADE) |
| `rating` | DECIMAL(2,1) | NO | - | Rating value (0.5-5.0) |
| `created_at` | TIMESTAMP | NO | NOW() | Rating creation timestamp |
| `updated_at` | TIMESTAMP | NO | NOW() | Last update timestamp |

**Indexes:**
- `idx_user_scene_ratings_scene` on `scene_id`

**Constraints:**
- UNIQUE on `(user_id, scene_id)`
- CHECK `rating >= 0.5 AND rating <= 5.0`

---

### `user_scene_likes`

User likes/favorites for scenes.

| Column | Type | Nullable | Default | Description |
|--------|------|----------|---------|-------------|
| `id` | SERIAL | NO | auto | Primary key |
| `user_id` | BIGINT | NO | - | FK to `users.id` (CASCADE) |
| `scene_id` | BIGINT | NO | - | FK to `scenes.id` (CASCADE) |
| `created_at` | TIMESTAMP | NO | NOW() | Like timestamp |

**Indexes:**
- `idx_user_scene_likes_scene` on `scene_id`

**Constraints:**
- UNIQUE on `(user_id, scene_id)`

---

### `user_scene_jizzed`

Tracks "jizz count" per user per scene.

| Column | Type | Nullable | Default | Description |
|--------|------|----------|---------|-------------|
| `id` | SERIAL | NO | auto | Primary key |
| `user_id` | BIGINT | NO | - | FK to `users.id` (CASCADE) |
| `scene_id` | BIGINT | NO | - | FK to `scenes.id` (CASCADE) |
| `count` | INTEGER | NO | 0 | Number of times |
| `created_at` | TIMESTAMP | NO | NOW() | First occurrence timestamp |
| `updated_at` | TIMESTAMP | NO | NOW() | Last occurrence timestamp |

**Indexes:**
- `idx_user_scene_jizzed_scene` on `scene_id`

**Constraints:**
- UNIQUE on `(user_id, scene_id)`

---

### `user_scene_watches`

Watch history with position tracking for resume functionality.

| Column | Type | Nullable | Default | Description |
|--------|------|----------|---------|-------------|
| `id` | SERIAL | NO | auto | Primary key |
| `user_id` | BIGINT | NO | - | FK to `users.id` (CASCADE) |
| `scene_id` | BIGINT | NO | - | FK to `scenes.id` (CASCADE) |
| `watched_at` | TIMESTAMPTZ | NO | NOW() | Watch session timestamp |
| `watch_duration` | INTEGER | NO | 0 | Duration watched (seconds) |
| `last_position` | INTEGER | NO | 0 | Last playback position (seconds) |
| `completed` | BOOLEAN | NO | false | Watched to completion flag |
| `created_at` | TIMESTAMPTZ | NO | NOW() | Record creation timestamp |
| `updated_at` | TIMESTAMPTZ | NO | NOW() | Last update timestamp |

**Indexes:**
- `idx_user_scene_watches_user_scene` on `(user_id, scene_id)`
- `idx_user_scene_watches_user_date` on `(user_id, watched_at DESC)`

---

### `user_scene_heatmaps`

"Most replayed" histogram per user and scene (migration 079). The scene is split into 100
equal buckets; each element of `buckets` is the watched time in milliseconds that fell into
that bucket, summed over every viewing. The player reports the ranges it actually played
(seeking over a part does not count it) and the server adds their overlap with each bucket in
a single upsert (element-wise sum, saturating at the INTEGER maximum). Bucket bounds use
`scenes.duration`, or the player's duration while it is unknown.

| Column | Type | Nullable | Default | Description |
|--------|------|----------|---------|-------------|
| `user_id` | BIGINT | NO | - | FK to `users.id` (CASCADE) |
| `scene_id` | BIGINT | NO | - | FK to `scenes.id` (CASCADE) |
| `buckets` | INTEGER[] | NO | - | Watched milliseconds per bucket (100 elements) |
| `created_at` | TIMESTAMPTZ | NO | NOW() | Record creation timestamp |
| `updated_at` | TIMESTAMPTZ | NO | NOW() | Last report |

**Indexes:** primary key `(user_id, scene_id)`, `idx_user_scene_heatmaps_scene` on `scene_id`.

---

### `user_scene_view_counts`

Deduplication table for 24-hour view count increment logic.

| Column | Type | Nullable | Default | Description |
|--------|------|----------|---------|-------------|
| `id` | BIGSERIAL | NO | auto | Primary key |
| `user_id` | BIGINT | NO | - | FK to `users.id` (CASCADE) |
| `scene_id` | BIGINT | NO | - | FK to `scenes.id` (CASCADE) |
| `last_counted_at` | TIMESTAMPTZ | NO | NOW() | Last view count increment |
| `created_at` | TIMESTAMPTZ | NO | NOW() | First view timestamp |

**Indexes:**
- `idx_user_scene_view_counts_user_id` on `user_id`
- `idx_user_scene_view_counts_scene_id` on `scene_id`

**Constraints:**
- UNIQUE on `(user_id, scene_id)`

---

### `user_scene_jizz_events`

Dated "o" (jizz) events; `user_scene_jizzed.count` stays the per-scene total.

| Column | Type | Nullable | Default | Description |
|--------|------|----------|---------|-------------|
| `id` | BIGSERIAL | NO | auto | Primary key |
| `user_id` | BIGINT | NO | - | FK to `users.id` (CASCADE) |
| `scene_id` | BIGINT | NO | - | FK to `scenes.id` (CASCADE) |
| `jizzed_at` | TIMESTAMPTZ | NO | - | When it happened |
| `created_at` | TIMESTAMPTZ | NO | NOW() | Record creation |

**Indexes:** `(user_id, jizzed_at)`, `scene_id`. **Constraints:** UNIQUE `(user_id, scene_id, jizzed_at)`.

---

### `user_scene_markers`

Video bookmarks/markers created by users. A user sees their own markers plus those of the users with `users.share_markers`; only the owner can edit a marker.

| Column | Type | Nullable | Default | Description |
|--------|------|----------|---------|-------------|
| `id` | SERIAL | NO | auto | Primary key |
| `user_id` | BIGINT | NO | - | FK to `users.id` (CASCADE) |
| `scene_id` | BIGINT | NO | - | FK to `scenes.id` (CASCADE) |
| `timestamp` | INTEGER | NO | - | Position in seconds |
| `end_timestamp` | INTEGER | YES | NULL | Optional end of the marked range in seconds (looped on click when `user_settings.marker_loop` is on; played up to it in a marker playlist) |
| `label_id` | BIGINT | YES | NULL | FK to `marker_labels.id` (SET NULL): the marker's label, NULL without label. Source of truth (migration 097) |
| `label` | VARCHAR(100) | NO | '' | Name of the label, a copy kept by the trigger `trg_user_scene_markers_sync_label` (`''` without label). A write of the text alone is resolved to the label of that name (ignoring case), created when missing |
| `color` | VARCHAR(7) | NO | '#FFFFFF' | Hex color code |
| `thumbnail_path` | VARCHAR(255) | YES | NULL | Generated thumbnail path |
| `animated_thumbnail_path` | VARCHAR(255) | YES | '' | Generated animated thumbnail path ('' = none) |
| `created_at` | TIMESTAMPTZ | NO | NOW() | Marker creation timestamp |
| `updated_at` | TIMESTAMPTZ | NO | NOW() | Last update timestamp |

**Indexes:**
- `idx_user_scene_markers_user_scene` on `(user_id, scene_id)`
- `idx_user_scene_markers_timestamp` on `(scene_id, timestamp)`
- `idx_user_scene_markers_user_label` on `(user_id, label)` (named `idx_user_video_markers_user_label`)
- `idx_user_scene_markers_label_id` on `label_id`

**Constraints:**
- CHECK `timestamp >= 0`
- CHECK `chk_user_scene_markers_end_after_start`: `end_timestamp IS NULL OR end_timestamp > timestamp`

---

### `saved_marker_filters`

Named filters of the marker pages (advanced marker filters), per user.

| Column | Type | Nullable | Default | Description |
|--------|------|----------|---------|-------------|
| `id` | BIGSERIAL | NO | auto | Primary key |
| `uuid` | UUID | NO | - | Public identifier (unique) |
| `user_id` | BIGINT | NO | - | FK to `users.id` (CASCADE) |
| `name` | VARCHAR(100) | NO | - | Display name |
| `filters` | JSONB | NO | '{}' | `labels`, `marker_tags`, `tags`, `actors`, `studio`, `ranges_only`, `sort`, `view` |
| `created_at` | TIMESTAMPTZ | NO | NOW() | Creation timestamp |
| `updated_at` | TIMESTAMPTZ | NO | NOW() | Last update timestamp |

**Indexes:**
- `idx_saved_marker_filters_user_id` on `user_id`

---

### `marker_tags`

Tags associated with individual markers.

| Column | Type | Nullable | Default | Description |
|--------|------|----------|---------|-------------|
| `id` | SERIAL | NO | auto | Primary key |
| `marker_id` | BIGINT | NO | - | FK to `user_scene_markers.id` (CASCADE) |
| `tag_id` | BIGINT | NO | - | FK to `tags.id` (CASCADE) |
| `is_from_label` | BOOLEAN | NO | false | Inherited from label defaults |
| `created_at` | TIMESTAMPTZ | NO | NOW() | Association timestamp |

**Indexes:**
- `idx_marker_tags_marker_id` on `marker_id`
- `idx_marker_tags_tag_id` on `tag_id`

**Constraints:**
- UNIQUE on `(marker_id, tag_id)`

---

### `marker_labels`

Server-wide marker labels (migration 097, `docs/MARKER_LABELS.md`), managed with
`marker_labels:manage`.

| Column | Type | Nullable | Default | Description |
|--------|------|----------|---------|-------------|
| `id` | BIGSERIAL | NO | auto | Primary key |
| `name` | VARCHAR(100) | NO | - | Label name, trimmed, unique ignoring case |
| `color` | VARCHAR(7) | NO | '#FFFFFF' | Hex color |
| `description` | TEXT | NO | '' | Optional description |
| `created_at` | TIMESTAMPTZ | NO | NOW() | Creation timestamp |
| `updated_at` | TIMESTAMPTZ | NO | NOW() | Last update timestamp |

**Indexes:**
- `idx_marker_labels_name_lower` UNIQUE on `lower(name)`

**Constraints:**
- CHECK `chk_marker_labels_name_not_blank`: `btrim(name) <> ''`

**Triggers:** `trg_marker_labels_propagate_name` (AFTER UPDATE OF name) renames the
`user_scene_markers.label` copy of the label's markers.

---

### `marker_label_tags`

Default tags of the marker labels, the same for every user (migration 097; per user before).
Every marker of the label carries them as `marker_tags.is_from_label = true`.

| Column | Type | Nullable | Default | Description |
|--------|------|----------|---------|-------------|
| `id` | SERIAL | NO | auto | Primary key |
| `label_id` | BIGINT | NO | - | FK to `marker_labels.id` (CASCADE) |
| `tag_id` | BIGINT | NO | - | FK to `tags.id` (CASCADE) |
| `created_at` | TIMESTAMPTZ | NO | NOW() | Association timestamp |

**Indexes:**
- `idx_marker_label_tags_tag_id` on `tag_id`

**Constraints:**
- UNIQUE `uq_marker_label_tags_label_tag` on `(label_id, tag_id)`

---

### `user_actor_ratings`

User ratings for actors (0.5 to 5.0 stars).

| Column | Type | Nullable | Default | Description |
|--------|------|----------|---------|-------------|
| `id` | SERIAL | NO | auto | Primary key |
| `user_id` | BIGINT | NO | - | FK to `users.id` (CASCADE) |
| `actor_id` | BIGINT | NO | - | FK to `actors.id` (CASCADE) |
| `rating` | DECIMAL(2,1) | NO | - | Rating value (0.5-5.0) |
| `created_at` | TIMESTAMP | NO | NOW() | Rating creation timestamp |
| `updated_at` | TIMESTAMP | NO | NOW() | Last update timestamp |

**Indexes:**
- `idx_user_actor_ratings_actor` on `actor_id`

**Constraints:**
- UNIQUE on `(user_id, actor_id)`
- CHECK `rating >= 0.5 AND rating <= 5.0`

---

### `user_actor_likes`

User likes/favorites for actors.

| Column | Type | Nullable | Default | Description |
|--------|------|----------|---------|-------------|
| `id` | SERIAL | NO | auto | Primary key |
| `user_id` | BIGINT | NO | - | FK to `users.id` (CASCADE) |
| `actor_id` | BIGINT | NO | - | FK to `actors.id` (CASCADE) |
| `created_at` | TIMESTAMP | NO | NOW() | Like timestamp |

**Indexes:**
- `idx_user_actor_likes_actor` on `actor_id`

**Constraints:**
- UNIQUE on `(user_id, actor_id)`

---

### `user_studio_ratings`

User ratings for studios (0.5 to 5.0 stars).

| Column | Type | Nullable | Default | Description |
|--------|------|----------|---------|-------------|
| `id` | SERIAL | NO | auto | Primary key |
| `user_id` | BIGINT | NO | - | FK to `users.id` (CASCADE) |
| `studio_id` | BIGINT | NO | - | FK to `studios.id` (CASCADE) |
| `rating` | DECIMAL(2,1) | NO | - | Rating value (0.5-5.0) |
| `created_at` | TIMESTAMPTZ | NO | NOW() | Rating creation timestamp |
| `updated_at` | TIMESTAMPTZ | NO | NOW() | Last update timestamp |

**Indexes:**
- `idx_user_studio_ratings_studio` on `studio_id`

**Constraints:**
- UNIQUE on `(user_id, studio_id)`
- CHECK `rating >= 0.5 AND rating <= 5.0`

---

### `user_studio_likes`

User likes/favorites for studios.

| Column | Type | Nullable | Default | Description |
|--------|------|----------|---------|-------------|
| `id` | SERIAL | NO | auto | Primary key |
| `user_id` | BIGINT | NO | - | FK to `users.id` (CASCADE) |
| `studio_id` | BIGINT | NO | - | FK to `studios.id` (CASCADE) |
| `created_at` | TIMESTAMPTZ | NO | NOW() | Like timestamp |

**Indexes:**
- `idx_user_studio_likes_studio` on `studio_id`

**Constraints:**
- UNIQUE on `(user_id, studio_id)`

---

### `saved_searches`

User-saved search filter configurations.

| Column | Type | Nullable | Default | Description |
|--------|------|----------|---------|-------------|
| `id` | BIGSERIAL | NO | auto | Primary key |
| `uuid` | UUID | NO | gen_random_uuid() | Public identifier |
| `user_id` | BIGINT | NO | - | FK to `users.id` (CASCADE) |
| `name` | VARCHAR(255) | NO | - | Saved search name |
| `filters` | JSONB | NO | '{}' | Search filter configuration |
| `created_at` | TIMESTAMPTZ | NO | NOW() | Record creation timestamp |
| `updated_at` | TIMESTAMPTZ | NO | NOW() | Last update timestamp |

**Indexes:**
- `idx_saved_searches_uuid` UNIQUE on `uuid`
- `idx_saved_searches_user_id` on `user_id`

---

## Job System

### `job_history`

Processing job records for the worker pool system.

| Column | Type | Nullable | Default | Description |
|--------|------|----------|---------|-------------|
| `id` | BIGSERIAL | NO | auto | Primary key |
| `job_id` | VARCHAR(36) | NO | - | UUID job identifier |
| `scene_id` | BIGINT | NO | - | FK to `scenes.id` |
| `scene_title` | VARCHAR(255) | NO | '' | Scene title at job creation |
| `phase` | VARCHAR(20) | NO | - | Processing phase |
| `status` | VARCHAR(20) | NO | 'running' | Job status |
| `priority` | INTEGER | NO | 0 | Job priority (higher = first) |
| `force_target` | VARCHAR(20) | NO | '' | Option of the phase: what to regenerate for `animated_thumbnails` (`markers`, `previews`, `both`), the mode for `integrity` |
| `error_message` | TEXT | YES | NULL | Error details if failed |
| `progress` | INTEGER | NO | 0 | Progress percentage (0-100) |
| `retry_count` | INTEGER | NO | 0 | Number of retries attempted |
| `max_retries` | INTEGER | NO | 0 | Maximum retries allowed |
| `next_retry_at` | TIMESTAMPTZ | YES | NULL | Scheduled retry time |
| `is_retryable` | BOOLEAN | NO | true | Whether job can be retried |
| `started_at` | TIMESTAMPTZ | NO | NOW() | Job start timestamp |
| `completed_at` | TIMESTAMPTZ | YES | NULL | Job completion timestamp |
| `created_at` | TIMESTAMPTZ | NO | NOW() | Record creation timestamp |
| `worker_id` | BIGINT | YES | NULL | FK to `workers.id` (ON DELETE SET NULL): remote worker holding (or that held) the lease; NULL = local job (migration 088) |
| `lease_generation` | BIGINT | NO | 0 | Fencing token of the remote lease: + 1 on every claim, expiry, release and cancel of a remote lease |
| `lease_expires_at` | TIMESTAMPTZ | YES | NULL | Remote lease expiry (renewed by heartbeats) |
| `last_heartbeat_at` | TIMESTAMPTZ | YES | NULL | Last heartbeat of the lease (set at claim) |
| `committed_generation` | BIGINT | YES | NULL | Generation whose complete was committed (idempotent complete) |
| `commit_started_generation` | BIGINT | YES | NULL | Generation whose commit started (fingerprint indexed at most once) |
| `input_mode` | VARCHAR(10) | YES | NULL | `direct` or `indirect`, reported by the worker |
| `worker_stage` | VARCHAR(20) | YES | NULL | `downloading`, `computing`, `uploading`, `completing`, reported by the worker |
| `lease_params` | JSONB | YES | NULL | Phase parameters prepared at claim; the complete is validated against them |
| `startup_requeues` | INTEGER | NO | 0 | Times the job was put back to pending at startup after an interruption while it ran (migration 092) |

**Valid `phase` values:** `metadata`, `thumbnail`, `sprites`, `animated_thumbnails`, `fingerprint`, `integrity`, `scan`

**Valid `status` values:** `pending`, `running`, `completed`, `failed`

**Indexes:**
- `idx_job_history_job_id` UNIQUE on `job_id`
- `idx_job_history_started_at` on `started_at`
- `idx_job_history_status` on `status`
- `idx_job_history_next_retry` on `next_retry_at` WHERE next_retry_at IS NOT NULL AND status = 'failed'
- `idx_job_history_failed_completed` on `completed_at` INCLUDE `phase` WHERE status = 'failed' (recent failures of the job status header, latest failed jobs; migration 113)
- `idx_job_history_pending_poll` on `(phase, priority DESC, created_at ASC)` WHERE status = 'pending'
- `idx_job_history_scene_phase_active` UNIQUE on `(scene_id, phase)` WHERE status IN ('pending', 'running')
- `idx_job_history_remote_running` on `worker_id` WHERE status = 'running' AND worker_id IS NOT NULL (expiry sweep; migration 161. `lease_expires_at` is in no index: a heartbeat does not write the indexes of the table)
- `idx_job_history_worker_id` on `(worker_id, status)` WHERE worker_id IS NOT NULL
- `idx_job_history_scene_phase_created` on `(scene_id, phase, created_at)` (latest job of a (scene, phase), startup re-queue)

**Storage:** `fillfactor = 85` (migration 161), room in the page for the next version of a running job.

**Startup re-queue (migration 092):** at startup, after the orphan and stuck pending recovery, the
failed jobs the previous run interrupted (`error_message` "Job interrupted by server shutdown",
"Orphaned job recovered after server restart" or "Stuck pending job recovered after server
restart") go back to `pending`, with their retry count, priority and `created_at` kept. Only the
latest job of its (scene, phase), never when the pair has an active job, never when
`is_retryable` is false (retried by hand) or the scene is deleted or in the trash. A job that ran
is put back once (`startup_requeues`): interrupted again, it stays failed. During the shutdown, the
jobs that fail or are cancelled are recorded with the shutdown message.

The attempt of a job (remote workers) is its `retry_count`. See `docs/REMOTE_WORKERS.md`
section 6 for the lease state machine.

---

### `workers`

Remote workers (goonhub-worker), migration 088. The token itself is never stored.

| Column | Type | Nullable | Default | Description |
|--------|------|----------|---------|-------------|
| `id` | BIGSERIAL | NO | auto | Primary key (part of the token `ghw_<id>_<secret>`) |
| `name` | VARCHAR(100) | NO | - | Display name |
| `token_hash` | VARCHAR(64) | YES | NULL | sha256 hex of the token; NULL = revoked |
| `enabled` | BOOLEAN | NO | true | Disabled workers are refused (403) |
| `draining` | BOOLEAN | NO | false | Admin asked the worker to stop claiming |
| `connection_mode` | VARCHAR(10) | NO | 'pull' | `pull` or `push` (CHECK) |
| `push_url` | VARCHAR(500) | NO | '' | Push endpoint of the worker |
| `push_token` | VARCHAR(200) | NO | '' | Secret the server sends to the push worker (given by the worker at register) |
| `session_id` | VARCHAR(64) | NO | '' | Current session (register) |
| `server_url` | VARCHAR(500) | NO | '' | Base URL the worker used (signed media URLs) |
| `capabilities` | JSONB | NO | '{}' | `workerproto.Capabilities` (phases, slots, input modes, accel...) |
| `path_mappings` | JSONB | NO | '[]' | Verified server prefix -> local mount mappings |
| `allowed_phases` | TEXT[] | NO | all three | Phases the admin allows |
| `max_concurrency` | INTEGER | NO | 0 | Jobs held at once across phases (0 = the worker's own slots, CHECK >= 0) |
| `version`, `hostname`, `os`, `arch` | VARCHAR | NO | '' | Reported at register |
| `free_disk_bytes` | BIGINT | NO | 0 | Reported by heartbeats |
| `worker_draining` | BOOLEAN | NO | false | The worker said it is shutting down |
| `last_seen_at` | TIMESTAMPTZ | YES | NULL | Last call or push status (online/offline is computed from it) |
| `registered_at` | TIMESTAMPTZ | YES | NULL | Last register |
| `jobs_completed`, `jobs_failed`, `leases_expired`, `leases_released` | BIGINT | NO | 0 | Counters |
| `last_error` | TEXT | NO | '' | Last failure reported or push error |
| `last_error_at` | TIMESTAMPTZ | YES | NULL | |
| `created_at`, `updated_at` | TIMESTAMPTZ | NO | NOW() | |

**Indexes:**
- `idx_workers_token_hash` UNIQUE on `token_hash` WHERE token_hash IS NOT NULL

---

### `worker_settings`

Remote worker settings (singleton table, migration 088).

| Column | Type | Nullable | Default | Description |
|--------|------|----------|---------|-------------|
| `id` | INTEGER | NO | 1 | Primary key (always 1, CHECK) |
| `media_secret` | VARCHAR(128) | NO | '' | HMAC secret of the signed media URLs, generated at the first start (unless `workers.media_secret` is set) |
| `phase_routing` | JSONB | NO | '{}' | Admin routing overrides: `{"sprites": "local" \| "remote" \| "both"}` |
| `updated_at` | TIMESTAMPTZ | NO | NOW() | |

---

### `scene_phase_failures`

Consecutive failures of a processing phase on a scene (migration 092). A job failure of the
phase adds one (shutdown interruptions and cancellations do not count), a success deletes the
row. When the file changed (size or modification time) since the last failure, the counter
restarts at 1. A (scene, phase) is **failing** when `failures` >= `processing.failing_threshold`
(default 3, 0 = never) and the file still has `file_size` and `file_mod_time`: the "missing" bulk
runs (unless `include_failing`) and the automatic retries skip it. Listed, retried and cleared in
Settings > Jobs > Failing (`/api/v1/admin/jobs/failing`). Bookkeeping only, no file is touched.

| Column | Type | Nullable | Default | Description |
|--------|------|----------|---------|-------------|
| `id` | BIGSERIAL | NO | auto | Primary key |
| `scene_id` | BIGINT | NO | - | FK to `scenes.id` (ON DELETE CASCADE) |
| `phase` | VARCHAR(30) | NO | - | Processing phase |
| `failures` | INTEGER | NO | 1 | Failures in a row |
| `last_error` | TEXT | NO | '' | Error of the last failure |
| `last_failed_at` | TIMESTAMPTZ | NO | NOW() | Date of the last failure |
| `file_size` | BIGINT | YES | NULL | File size at the last failure (NULL: file unreadable) |
| `file_mod_time` | TIMESTAMPTZ | YES | NULL | File modification time at the last failure (microseconds) |
| `created_at` | TIMESTAMPTZ | NO | NOW() | First failure of the streak |

**Indexes:**
- `uq_scene_phase_failures_scene_phase` UNIQUE on `(scene_id, phase)`
- `idx_scene_phase_failures_phase_failures` on `(phase, failures)`

---

### `dead_letter_queue`

Failed jobs that exceeded retry limits for manual review.

| Column | Type | Nullable | Default | Description |
|--------|------|----------|---------|-------------|
| `id` | BIGSERIAL | NO | auto | Primary key |
| `job_id` | VARCHAR(36) | NO | - | Original job UUID |
| `scene_id` | BIGINT | NO | - | Scene ID |
| `scene_title` | VARCHAR(255) | NO | '' | Scene title |
| `phase` | VARCHAR(20) | NO | - | Processing phase |
| `original_error` | TEXT | NO | - | First failure error message |
| `failure_count` | INTEGER | NO | 1 | Total failure count |
| `last_error` | TEXT | NO | - | Most recent error message |
| `status` | VARCHAR(20) | NO | 'pending_review' | DLQ entry status |
| `created_at` | TIMESTAMPTZ | NO | NOW() | Entry creation timestamp |
| `updated_at` | TIMESTAMPTZ | NO | NOW() | Last update timestamp |
| `abandoned_at` | TIMESTAMPTZ | YES | NULL | When marked abandoned |

**Valid `status` values:** `pending_review`, `retrying`, `abandoned`

**Indexes:**
- UNIQUE on `job_id`
- `idx_dlq_status` on `status`
- `idx_dlq_scene_id` on `scene_id`

---

### `pool_config`

Worker pool configuration (singleton table).

| Column | Type | Nullable | Default | Description |
|--------|------|----------|---------|-------------|
| `id` | INTEGER | NO | 1 | Primary key (always 1) |
| `metadata_workers` | INTEGER | NO | 3 | Metadata extraction workers |
| `thumbnail_workers` | INTEGER | NO | 1 | Thumbnail generation workers |
| `sprites_workers` | INTEGER | NO | 1 | Sprite sheet generation workers |
| `animated_thumbnails_workers` | INTEGER | NO | 1 | Animated marker thumbnail and scene preview workers |
| `fingerprint_workers` | INTEGER | NO | 1 | Fingerprint extraction workers |
| `integrity_workers` | INTEGER | NO | 1 | Integrity check workers (migration 132, `docs/INTEGRITY_CHECK.md`) |
| `updated_at` | TIMESTAMPTZ | NO | NOW() | Last update timestamp |

**Constraints:**
- CHECK `id = 1` (singleton enforcement)

---

### `processing_config`

Processing quality settings (singleton table).

| Column | Type | Nullable | Default | Description |
|--------|------|----------|---------|-------------|
| `id` | INTEGER | NO | 1 | Primary key (always 1) |
| `max_frame_dimension_sm` | INTEGER | NO | 320 | Small thumbnail max dimension |
| `max_frame_dimension_lg` | INTEGER | NO | 1280 | Large thumbnail max dimension |
| `frame_quality_sm` | INTEGER | NO | 85 | Small thumbnail JPEG quality |
| `frame_quality_lg` | INTEGER | NO | 85 | Large thumbnail JPEG quality |
| `frame_quality_sprites` | INTEGER | NO | 75 | Sprite sheet JPEG quality |
| `sprites_concurrency` | INTEGER | NO | 0 | Parallel sprite generation (0=auto) |
| `marker_thumbnail_type` | VARCHAR(10) | NO | 'static' | Marker thumbnails: `static` or `animated` |
| `marker_animated_duration` | INTEGER | NO | 10 | Length of an animated marker thumbnail (seconds) |
| `scene_preview_enabled` | BOOLEAN | NO | FALSE | Generate the preview video of the scene cards |
| `scene_preview_segments` | INTEGER | NO | 12 | Passages sampled for a scene preview |
| `scene_preview_segment_duration` | REAL | NO | 1.0 | Length of each passage (seconds) |
| `marker_preview_crf` | INTEGER | NO | 32 | CRF of the animated marker thumbnails (higher = smaller) |
| `scene_preview_crf` | INTEGER | NO | 27 | CRF of the scene previews |
| `updated_at` | TIMESTAMPTZ | NO | NOW() | Last update timestamp |

**Constraints:**
- CHECK `id = 1` (singleton enforcement)

---

### `trigger_config`

Job trigger configuration (when phases execute).

| Column | Type | Nullable | Default | Description |
|--------|------|----------|---------|-------------|
| `id` | SERIAL | NO | auto | Primary key |
| `phase` | VARCHAR(20) | NO | - | Processing phase |
| `trigger_type` | VARCHAR(20) | NO | 'on_import' | Trigger type |
| `after_phase` | VARCHAR(20) | YES | NULL | Phase to trigger after |
| `cron_expression` | VARCHAR(100) | YES | NULL | Cron schedule (if scheduled) |
| `updated_at` | TIMESTAMPTZ | NO | NOW() | Last update timestamp |

**Valid `phase` values:** `metadata`, `thumbnail`, `sprites`, `animated_thumbnails`, `fingerprint`, `integrity` (migration 132, `manual` by default), `scan`

**Valid `trigger_type` values:** `on_import`, `after_job`, `manual`, `scheduled`

**Constraints:**
- UNIQUE on `phase`
- CHECK `phase IN ('metadata', 'thumbnail', 'sprites', 'animated_thumbnails', 'fingerprint', 'integrity', 'scan')` (since migration 132)
- CHECK `trigger_type IN ('on_import', 'after_job', 'manual', 'scheduled')`
- CHECK `after_phase IS NULL OR after_phase IN ('metadata', 'thumbnail', 'sprites', 'animated_thumbnails', 'fingerprint', 'integrity')` (since migration 132)
- CHECK `(trigger_type = 'after_job' AND after_phase IS NOT NULL) OR (trigger_type != 'after_job')`
- CHECK `(trigger_type = 'scheduled' AND cron_expression IS NOT NULL) OR (trigger_type != 'scheduled')`
- CHECK `phase != after_phase` (no self-reference)

**Default Configuration:**
| Phase | Trigger Type | After Phase |
|-------|--------------|-------------|
| metadata | on_import | NULL |
| thumbnail | after_job | metadata |
| sprites | manual | NULL |
| scan | manual | NULL |

---

### `retry_config`

Per-phase retry policy configuration.

| Column | Type | Nullable | Default | Description |
|--------|------|----------|---------|-------------|
| `id` | SERIAL | NO | auto | Primary key |
| `phase` | VARCHAR(20) | NO | - | Processing phase |
| `max_retries` | INTEGER | NO | 3 | Maximum retry attempts |
| `initial_delay_seconds` | INTEGER | NO | 30 | First retry delay |
| `max_delay_seconds` | INTEGER | NO | 3600 | Maximum retry delay |
| `backoff_factor` | DECIMAL(3,1) | NO | 2.0 | Exponential backoff multiplier |
| `updated_at` | TIMESTAMPTZ | NO | NOW() | Last update timestamp |

**Constraints:**
- UNIQUE on `phase`
- CHECK `phase IN ('metadata', 'thumbnail', 'sprites', 'scan')`

**Default Configuration:**
| Phase | Max Retries | Initial Delay | Max Delay | Backoff |
|-------|-------------|---------------|-----------|---------|
| metadata | 3 | 30s | 3600s | 2.0 |
| thumbnail | 3 | 60s | 3600s | 2.0 |
| sprites | 2 | 120s | 7200s | 2.0 |
| scan | 3 | 60s | 3600s | 2.0 |

---

### `job_schedule_config`

Global job scheduling settings (singleton table). Scheduling only decides when pending jobs start; job creation is not affected.

| Column | Type | Nullable | Default | Description |
|--------|------|----------|---------|-------------|
| `id` | INTEGER | NO | 1 | Primary key (always 1) |
| `timezone` | VARCHAR(64) | NO | 'UTC' | IANA timezone of the time windows and quiet hours |
| `quiet_hours_start` | VARCHAR(5) | NO | '01:00' | Quiet hours start (`HH:MM`) |
| `quiet_hours_end` | VARCHAR(5) | NO | '07:00' | Quiet hours end (`HH:MM`, before the start = crosses midnight) |
| `max_concurrent_jobs` | INTEGER | NO | 0 | Maximum jobs running at once across all phases (0 = no limit) |
| `new_scenes_first` | BOOLEAN | NO | false | Claim the jobs of recently created scenes first |
| `new_scenes_window_hours` | INTEGER | NO | 24 | What "recently created" means (1-720 hours, on `scenes.created_at`) |
| `updated_at` | TIMESTAMPTZ | NO | NOW() | Last update timestamp |

**Constraints:**
- CHECK `id = 1` (singleton enforcement)
- CHECK `quiet_hours_start`, `quiet_hours_end` match `HH:MM` (00:00-23:59)
- CHECK `max_concurrent_jobs >= 0`
- CHECK `new_scenes_window_hours BETWEEN 1 AND 720`

---

### `job_phase_schedules`

Per-phase job scheduling settings.

| Column | Type | Nullable | Default | Description |
|--------|------|----------|---------|-------------|
| `id` | SERIAL | NO | auto | Primary key |
| `phase` | VARCHAR(20) | NO | - | Processing phase |
| `priority` | INTEGER | NO | 0 | 0-100, higher gets the next free slot when `max_concurrent_jobs` is reached |
| `window_enabled` | BOOLEAN | NO | false | Restrict the phase to its daily window |
| `window_start` | VARCHAR(5) | NO | '01:00' | Window start (`HH:MM`) |
| `window_end` | VARCHAR(5) | NO | '07:00' | Window end (`HH:MM`, before the start = crosses midnight) |
| `quiet_workers` | INTEGER | NO | 0 | Pool size during the quiet hours (0 = the `pool_config` size) |
| `updated_at` | TIMESTAMPTZ | NO | NOW() | Last update timestamp |

**Constraints:**
- UNIQUE on `phase`
- CHECK `phase IN ('metadata', 'thumbnail', 'sprites', 'animated_thumbnails', 'fingerprint')`
- CHECK `priority BETWEEN 0 AND 100`
- CHECK `window_start`, `window_end` match `HH:MM`, and `window_start <> window_end`
- CHECK `quiet_workers BETWEEN 0 AND 32`

**Default Configuration:** no window, no quiet hours size; priorities metadata 50, thumbnail 40, animated_thumbnails 30, sprites 20, fingerprint 10.

---

## Integrity Checks

### `scene_integrity_checks`

Result of the last integrity check of each scene (migration 132, `docs/INTEGRITY_CHECK.md`).
Written by the `integrity` job phase, which only **reads** the media file (ffprobe, then ffmpeg
decoding to the null muxer). A corrupt file is a result, not a job failure; nothing here ever
modifies, moves or deletes a file nor trashes a scene. One row per scene, replaced by each check.

| Column | Type | Nullable | Default | Description |
|--------|------|----------|---------|-------------|
| `scene_id` | BIGINT | NO | - | PK, FK to `scenes.id` (ON DELETE CASCADE) |
| `status` | VARCHAR(16) | NO | - | `ok`, `warning`, `corrupt`, `unreadable` (CHECK) |
| `mode` | VARCHAR(8) | NO | - | `quick` or `full` (CHECK) |
| `error_count` | INTEGER | NO | 0 | Decode errors counted |
| `summary` | TEXT | NO | '' | Why, in one sentence (path removed) |
| `error_excerpt` | TEXT | NO | '' | First ffmpeg/ffprobe error lines (path replaced by `<file>`) |
| `decoded_seconds` | DOUBLE PRECISION | NO | 0 | Media decoded (full mode: how far the decode went) |
| `expected_seconds` | DOUBLE PRECISION | NO | 0 | Duration the container declares (0 = unknown) |
| `file_size` | BIGINT | YES | NULL | File size at check time (NULL: unreadable) |
| `file_mod_time` | TIMESTAMPTZ | YES | NULL | File modification time at check time (microseconds) |
| `checked_at` | TIMESTAMPTZ | NO | NOW() | When the check ended |
| `check_duration_ms` | BIGINT | NO | 0 | How long the check took |

A result is **stale** (the scene counts as unchecked again) when `file_size` differs from
`scenes.size` (database, used by the "missing" runs and the counts) or when the file on disk
has another size or modification time (one stat, when a page of the list or a scene is shown).

**Indexes:**
- `idx_scene_integrity_checks_status_checked` on `(status, checked_at DESC)`

Migration 132 also adds `integrity` to the phase CHECKs of `trigger_config` (`phase`,
`after_phase`), `retry_config` and `job_phase_schedules`, with the rows `trigger_config`
(`manual`), `retry_config` (1 retry: a failed integrity job is a system error) and
`job_phase_schedules` (priority 5), and `pool_config.integrity_workers`.

---

## Storage & Scanning

### `storage_paths`

Configured storage locations for video files.

| Column | Type | Nullable | Default | Description |
|--------|------|----------|---------|-------------|
| `id` | SERIAL | NO | auto | Primary key |
| `name` | VARCHAR(100) | NO | - | Display name |
| `path` | VARCHAR(500) | NO | - | Filesystem path |
| `is_default` | BOOLEAN | NO | false | Default storage flag |
| `read_only` | BOOLEAN | NO | false | GoonHub never deletes, moves, renames or writes media files under this path (migration 075) |
| `created_at` | TIMESTAMPTZ | NO | NOW() | Record creation timestamp |
| `updated_at` | TIMESTAMPTZ | NO | NOW() | Last update timestamp |

**Read-only paths:** a scene's file is protected when its `storage_path_id` points to a read-only path or when its `stored_path` lies under one (prefix check). Permanently deleting such a scene (trash, empty trash, explorer bulk delete, resolved duplicates) deletes the row and the generated files (thumbnails, sprites, VTT) but keeps the video file, so the next scan adds it again. Uploads into a read-only path are refused. The decision is made in one place, `core.MediaFileGuard`.

**Indexes:**
- `idx_storage_paths_single_default` UNIQUE on `is_default` WHERE is_default = TRUE

**Constraints:**
- UNIQUE on `path`

**Default Data:**
- `Default` at `./data/videos` (is_default=true)

---

### `scan_history`

File scan operation records.

| Column | Type | Nullable | Default | Description |
|--------|------|----------|---------|-------------|
| `id` | SERIAL | NO | auto | Primary key |
| `status` | VARCHAR(20) | NO | 'running' | Scan status |
| `started_at` | TIMESTAMPTZ | NO | NOW() | Scan start timestamp |
| `completed_at` | TIMESTAMPTZ | YES | NULL | Scan completion timestamp |
| `paths_scanned` | INT | NO | 0 | Number of paths scanned |
| `files_found` | INT | NO | 0 | Total files discovered |
| `videos_added` | INT | NO | 0 | New scenes added |
| `videos_skipped` | INT | NO | 0 | Duplicate files skipped |
| `videos_removed` | INT | NO | 0 | Missing files removed |
| `videos_moved` | INT | NO | 0 | Relocated files updated |
| `copies_found` | INT | NO | 0 | Files recognised as copies of an existing scene, new or already recorded in `scene_copies` (migration 091) |
| `errors` | INT | NO | 0 | Error count |
| `error_message` | TEXT | YES | NULL | Error details |
| `current_path` | VARCHAR(500) | YES | NULL | Currently scanning path |
| `current_file` | VARCHAR(500) | YES | NULL | Currently processing file |
| `created_at` | TIMESTAMPTZ | NO | NOW() | Record creation timestamp |

**Valid `status` values:** `running`, `completed`, `failed`

**Indexes:**
- `idx_scan_history_status` on `status`
- `idx_scan_history_started_at` on `started_at DESC`

---

### `scene_copies`

Files with the same content as a scene's file at another path (migration 091). A Stash import
kept one file per scene, so the other files of a Stash scene were seen as new videos by the
library scan; the scan now records such a file here instead of creating a scene for it.

How the scan uses it (`ScanService.runScan`):
1. A path that is a scene's `stored_path` is skipped; a path recorded here is skipped too and
   counted in `scan_history.copies_found` (its `last_seen_at` is updated in one batched
   `UPDATE` at the end of the scan).
2. Move detection (same size + same filename, original path gone) keeps priority.
3. Otherwise, when live scenes (not trashed, not soft-deleted) have exactly the same size, the
   oshash of the new file and of each candidate's file is computed (each file at most once per
   scan); on a match the file is recorded here for that scene. A candidate whose file is missing
   or unreadable is never matched: the file becomes a scene as before. A file identical to a
   scene created earlier in the same scan becomes a copy of that scene.

Rows are bookkeeping only: GoonHub never deletes, moves or writes the file of a copy. Trashing a
scene keeps its rows (the copies stay skipped); permanently deleting it removes them through the
cascade, never the files, so the next scan sees those files as new videos again. Listed
read-only by `GET /api/v1/scenes/:id/copies`.

Triage (Duplicates page > Copies, `/api/v1/admin/duplicates/copies...`, `SceneCopyService`):
- **Make main file**: in one transaction the scene takes the copy's `stored_path` and storage
  path (size kept, a scene marked missing is restored) and the copy row takes the old main
  path (same `oshash`). The scene ID does not change; the scene is re-indexed.
- **Separate scene**: the copy row is deleted and a scene is created for the file (as the scan
  creates scenes), then indexed and submitted for processing.
- **Forget**: the row is deleted; the file stays (the next scan records it again).
- **Delete file**: the only action that deletes a file. Refused for a read-only storage path
  (`MediaFileGuard`), for the scene's main file (same path or same file on disk), and unless
  the copy and the scene's main file still have the same oshash, both re-read right before
  (an unreadable main file refuses). The copy's file name is then recorded in
  `scene_alternative_titles` (unless it is the main file's name; when it cannot be recorded
  nothing is deleted), the file is removed through `MediaFileGuard.RemoveMediaFile` (on a
  failure the title just recorded is removed again) and the row deleted. Bulk forget/delete: 500 copies max,
  per-copy results.
- **Keep one file** (fast sort, `POST .../copies/scenes/:id/keep`): the request carries the
  copy IDs the user saw and is refused (409) unless they are exactly the scene's copies. A
  kept copy is first made the main file (as above), then every other copy row of the scene is
  deleted with the checks of "Delete file" (a refused one is kept and reported) or forgotten.
  The list endpoint takes `all_copies=true` so the fast sort shows every file of a scene.

| Column | Type | Nullable | Default | Description |
|--------|------|----------|---------|-------------|
| `id` | BIGSERIAL | NO | auto | Primary key |
| `scene_id` | BIGINT | NO | - | FK to `scenes.id` (CASCADE), the scene the file is a copy of |
| `stored_path` | TEXT | NO | - | Full filesystem path of the copy |
| `storage_path_id` | INTEGER | YES | NULL | FK to `storage_paths.id` (SET NULL), the storage path the copy was found under |
| `size` | BIGINT | NO | - | File size in bytes |
| `oshash` | VARCHAR(16) | NO | - | OpenSubtitles hash as Stash computes it: 64-bit sum of the size and of the little-endian uint64 words of the first and last 64 KiB, 16 hex digits (`pkg/oshash`) |
| `created_at` | TIMESTAMPTZ | NO | NOW() | When the scan recorded the copy |
| `last_seen_at` | TIMESTAMPTZ | NO | NOW() | Last scan that saw the file |

**Indexes:**
- `idx_scene_copies_scene_id` on `scene_id`

**Constraints:**
- UNIQUE `uq_scene_copies_stored_path` on `stored_path` (a path is recorded once)

---

### `scene_alternative_titles`

Names of the files of the deleted copies of a scene (migration 110), so that what a file
name told (performer, studio, title) is never lost when a duplicate file is deleted. Recorded
by `SceneCopyService` right before a copy's file is removed (Delete file, bulk delete, Keep one
file with `others=delete`, the old main file included when a copy is kept): the title is the
file name without its last extension, as valid UTF-8. Forgetting a copy or separating it into
its own scene records nothing (the file stays). A name equal to the kept main file's name is
not recorded.

Listed by `GET /api/v1/scenes/:id/alternative-titles` (`files:view_paths`), shown in the
"Alternative titles" dropdown under the title on the watch page. Indexed with the scene in
Meilisearch (`alternative_titles`, a file attribute: not searched without `files:view_paths`);
the scene is re-indexed when a title is added. Deleting the scene removes its titles (CASCADE).

| Column | Type | Nullable | Default | Description |
|--------|------|----------|---------|-------------|
| `id` | BIGSERIAL | NO | auto | Primary key |
| `scene_id` | BIGINT | NO | - | FK to `scenes.id` (CASCADE), the scene the deleted copy belonged to |
| `title` | TEXT | NO | - | File name of the deleted copy, without its extension |
| `created_at` | TIMESTAMPTZ | NO | NOW() | When the copy was deleted |

**Constraints:**
- UNIQUE `uq_scene_alternative_titles_scene_title` on `(scene_id, title)` (also serves the
  lookups by scene)

---

### `library_health_checks`

Runs of the background tasks of the admin library health page (migration 077): the
missing-file check (`missing_files`, stats every active scene file) and the size fix
(`fix_sizes`, re-reads from disk the size of scenes stored with size 0). Both only read the
media files.

| Column | Type | Nullable | Default | Description |
|--------|------|----------|---------|-------------|
| `id` | BIGSERIAL | NO | auto | Primary key |
| `kind` | VARCHAR(30) | NO | - | `missing_files` or `fix_sizes` |
| `status` | VARCHAR(20) | NO | 'running' | Task status |
| `started_at` | TIMESTAMPTZ | NO | NOW() | Start timestamp |
| `completed_at` | TIMESTAMPTZ | YES | NULL | End timestamp |
| `total` | INT | NO | 0 | Scenes to look at |
| `checked` | INT | NO | 0 | Scenes looked at so far |
| `missing` | INT | NO | 0 | Files that do not exist |
| `unreadable` | INT | NO | 0 | Files that could not be stat'ed (permission, I/O error, not a regular file) |
| `fixed` | INT | NO | 0 | `fix_sizes`: scenes whose size was updated |
| `unchanged` | INT | NO | 0 | `fix_sizes`: files found but still 0 bytes, or scene changed meanwhile |
| `error_message` | TEXT | YES | NULL | Failure details |
| `created_at` | TIMESTAMPTZ | NO | NOW() | Record creation timestamp |

**Valid `status` values:** `running`, `completed`, `cancelled`, `failed` (a task left
`running` by a restart is marked `failed` on startup)

**Indexes:**
- `idx_library_health_checks_kind_started` on `(kind, started_at DESC)`

**Constraints:**
- CHECK `kind IN ('missing_files', 'fix_sizes')`
- CHECK `status IN ('running', 'completed', 'cancelled', 'failed')`

---

### `library_health_check_items`

Files a missing-file check found missing or unreadable. Only the items of the latest
completed check are kept: completing a check drops the items of the earlier ones, and a
cancelled or failed check drops its own partial items. The health page only lists the items
whose scene is still active and still at the checked path.

| Column | Type | Nullable | Default | Description |
|--------|------|----------|---------|-------------|
| `id` | BIGSERIAL | NO | auto | Primary key |
| `check_id` | BIGINT | NO | - | FK to library_health_checks (CASCADE) |
| `scene_id` | BIGINT | NO | - | FK to scenes (CASCADE) |
| `stored_path` | TEXT | NO | - | Path that was checked |
| `reason` | VARCHAR(20) | NO | - | `missing` or `unreadable` |
| `detail` | TEXT | NO | '' | Error text for `unreadable` |

**Indexes:**
- `idx_library_health_check_items_check_reason` on `(check_id, reason, scene_id)`
- `idx_library_health_check_items_scene_id` on `scene_id`

**Constraints:**
- CHECK `reason IN ('missing', 'unreadable')`

---

## Duplicate Detection

Scenes whose audio (chromaprint) or visual (dHash) fingerprints match are grouped; the
fingerprints themselves live in ClickHouse. A scene belongs to at most one group.

### `duplicate_groups`

| Column | Type | Nullable | Default | Description |
|--------|------|----------|---------|-------------|
| `id` | BIGSERIAL | NO | auto | Primary key |
| `status` | VARCHAR(20) | NO | 'unresolved' | `unresolved`, `resolved` or `dismissed` |
| `scene_count` | INTEGER | NO | 0 | Number of members |
| `best_scene_id` | BIGINT | YES | NULL | FK to scenes (SET NULL): the variant kept at resolution |
| `created_at` | TIMESTAMPTZ | NO | NOW() | Record creation timestamp |
| `updated_at` | TIMESTAMPTZ | NO | NOW() | Last update timestamp |
| `resolved_at` | TIMESTAMPTZ | YES | NULL | When the group was resolved |

**Indexes:**
- `idx_duplicate_groups_status` on `status`

---

### `duplicate_group_members`

| Column | Type | Nullable | Default | Description |
|--------|------|----------|---------|-------------|
| `id` | BIGSERIAL | NO | auto | Primary key |
| `group_id` | BIGINT | NO | - | FK to duplicate_groups (CASCADE) |
| `scene_id` | BIGINT | NO | - | FK to scenes (CASCADE) |
| `is_best` | BOOLEAN | NO | false | Member chosen as the variant to keep |
| `confidence_score` | DOUBLE PRECISION | NO | 0 | Match confidence |
| `match_type` | VARCHAR(10) | NO | 'audio' | `audio` or `visual` |
| `match_start`, `match_end` | REAL | YES | NULL | Matching segment in this scene, seconds (migration 066). Migration 089 cleared the segments a bug stored as "0 to one fingerprint step"; members without segment are recomputed at startup from the stored fingerprints (`MatchingService.BackfillMemberSegments`) |
| `ref_scene_id` | BIGINT | YES | NULL | FK to scenes (SET NULL): the scene this member was matched against |
| `ref_start`, `ref_end` | REAL | YES | NULL | Corresponding segment in `ref_scene_id`, seconds |
| `relation` | VARCHAR(10) | NO | 'unknown' | Relation to `ref_scene_id` (migration 085, see below) |
| `delete_after` | TIMESTAMPTZ | YES | NULL | Scheduled permanent deletion of a scene not kept at resolution |
| `created_at` | TIMESTAMPTZ | NO | NOW() | Record creation timestamp |

**Relation (`relation`):** derived from the two segments and the scene durations by
`core.ClassifyDuplicateRelation`. A scene is "mostly covered" by the match when the match spans
at least 90 % of it, or leaves at most 45 s of it out while spanning at least 75 % (intros,
outros, trimmed ends). Values: `identical` (both scenes mostly covered), `contained` (this scene
is mostly covered, the reference is not: this scene is a clip of it), `contains` (the reference
is mostly covered, this scene is not: e.g. a compilation), `partial` (neither) and `unknown` (no
segment, a missing duration or an empty segment). It is written with the segment at fingerprint
time; rows that have a segment but are still `unknown` (recorded before migration 085, or whose
durations were missing) are classified by the application at startup.

**Group kind (computed, not stored):** `identical` when every member is identical, else
`containment` when a member is `contained`/`contains`, else `partial`, else `unverified`. Only
`identical` groups are resolved by the automatic actions (auto-select best, bulk auto-resolve);
the others are resolved by hand.

**Indexes:**
- `idx_duplicate_group_members_unique_scene` UNIQUE on `scene_id` (one group per scene)
- `idx_duplicate_group_members_group_id` on `group_id`
- `idx_duplicate_group_members_scene_id` on `scene_id`
- `idx_duplicate_group_members_delete_after` on `delete_after` WHERE delete_after IS NOT NULL
- `idx_duplicate_group_members_group_relation` on `(group_id, relation)`

**Constraints:**
- UNIQUE on `(group_id, scene_id)`
- CHECK `relation IN ('identical', 'contained', 'contains', 'partial', 'unknown')`

---

### `duplicate_exclusions`

Pairs of scenes marked as **not duplicates** of each other (migration 090). Written by
`POST /admin/duplicates/:id/exclude`: each scene removed from the group gets a pair with each
member that stays. Fingerprint matching (`MatchingService.ProcessMatches`) ignores a match
between the two scenes of a pair, and does not add to a group a new scene excluded with one of
its members, so a later fingerprint run never puts them back together; the segment backfill
(`BackfillMemberSegments`) never takes its segment from an excluded scene. Two scenes removed
from the same group have no pair between them and can group again.

| Column | Type | Nullable | Default | Description |
|--------|------|----------|---------|-------------|
| `scene_id_a` | BIGINT | NO | - | FK to scenes (CASCADE), the lower scene ID of the pair |
| `scene_id_b` | BIGINT | NO | - | FK to scenes (CASCADE), the higher scene ID of the pair |
| `created_at` | TIMESTAMPTZ | NO | NOW() | When the pair was recorded |

**Indexes:**
- PRIMARY KEY `(scene_id_a, scene_id_b)` (a pair is stored once)
- `idx_duplicate_exclusions_scene_id_b` on `scene_id_b`

**Constraints:**
- CHECK `chk_duplicate_exclusions_ordered`: `scene_id_a < scene_id_b`

---

### `duplication_config`

Matching thresholds and resolution options of the duplicates (singleton table, no row = the
defaults). Meaning of the thresholds: `docs/DUPLICATION_DETECTION.md`.

| Column | Type | Nullable | Default | Description |
|--------|------|----------|---------|-------------|
| `id` | INTEGER | NO | - | Primary key (always 1) |
| `fingerprint_mode` | VARCHAR(20) | NO | 'audio_only' | What the fingerprint phase computes: `audio_only` or `dual` |
| `audio_density_threshold` | DOUBLE PRECISION | NO | 0.50 | Share of aligned hashes needed over the matched span |
| `audio_min_hashes` | INTEGER | NO | 40 | Fewest aligned audio hashes of a match |
| `audio_max_hash_occurrences` | INTEGER | NO | 10 | Hashes found in more scenes are ignored |
| `audio_min_span` | INTEGER | NO | 160 | Shortest matched audio span (hashes) |
| `visual_hamming_max` | INTEGER | NO | 5 | Largest distance of two similar frames (bits) |
| `visual_min_frames` | INTEGER | NO | 20 | Fewest similar frames of a match |
| `visual_min_span` | INTEGER | NO | 30 | Shortest matched visual span (frames) |
| `delta_tolerance` | INTEGER | NO | 2 | Drift allowed along an alignment |
| `best_selection_criteria` | TEXT | NO | '' | Ordered, comma-separated criteria picking the best variant ('' = the default order, `core.AllBestCriteria`) |
| `delete_resolved_files` | BOOLEAN | NO | FALSE | Permanently delete the scenes not kept, `deletion_delay_hours` after the resolution |
| `deletion_delay_hours` | INTEGER | NO | 72 | Delay of that deletion (the scenes stay in the trash meanwhile) |
| `updated_at` | TIMESTAMPTZ | NO | NOW() | Last update timestamp |

---

## Fingerprint Analyses

Features computed from the stored fingerprints, apart from the duplicate groups (migration 146,
`docs/TRACKLISTS.md`).

Migration 147 created the tables of a skip intro feature that was removed since: migration 153
drops them, with `user_settings.skip_intro_mode`.

### `scene_segments`

Passages shared by two scenes, stored once per pair with the lowest scene ID first. Times are
seconds. A new analysis of a scene replaces all its passages except the hidden ones.

| Column | Type | Nullable | Default | Description |
|--------|------|----------|---------|-------------|
| `id` | BIGSERIAL | NO | auto | Primary key |
| `scene_a_id`, `scene_b_id` | BIGINT | NO | - | FK to `scenes.id` (ON DELETE CASCADE) |
| `a_start`, `a_end`, `b_start`, `b_end` | DOUBLE PRECISION | NO | - | The passage in each scene |
| `match_type` | VARCHAR(10) | NO | - | `audio`, `visual` or `both` |
| `confidence` | DOUBLE PRECISION | NO | - | 0 to 1 |
| `hidden_at` | TIMESTAMPTZ | YES | NULL | Hidden for good by an editor |
| `hidden_by` | BIGINT | YES | NULL | FK to `users.id` (ON DELETE SET NULL) |
| `created_at` | TIMESTAMPTZ | NO | NOW() | |

**Indexes:** `idx_scene_segments_scene_a_id` on `(scene_a_id, scene_b_id)`,
`idx_scene_segments_scene_b_id` on `scene_b_id`, `idx_scene_segments_hidden_at` (partial, hidden rows).

**Constraints:** CHECK `scene_a_id < scene_b_id`, ends after starts, known `match_type`.

### `scene_compilation_flags`

What an editor said a scene is: `scene_id` (PK, FK to `scenes.id`, ON DELETE CASCADE),
`is_compilation` BOOLEAN, `set_by` (FK to `users.id`, ON DELETE SET NULL), `updated_at`. No row:
decided from the passages and `scenes.type`.

### `segment_settings`

Settings of the tracklists (singleton table), listed in `docs/TRACKLISTS.md`.

### `fingerprint_analysis_states`

State of an analysis for a scene, also its queue. PK `(kind, scene_id)`; `kind` is `segments`.

| Column | Type | Nullable | Default | Description |
|--------|------|----------|---------|-------------|
| `kind` | VARCHAR(20) | NO | - | Analysis |
| `scene_id` | BIGINT | NO | - | FK to `scenes.id` (ON DELETE CASCADE) |
| `status` | VARCHAR(10) | NO | - | `pending`, `done` or `failed` |
| `fingerprint_at` | TIMESTAMPTZ | YES | NULL | `scenes.fingerprint_at` when analyzed: different means outdated |
| `attempts`, `error` | INTEGER, TEXT | NO | 0, '' | Failures |
| `updated_at` | TIMESTAMPTZ | NO | NOW() | |

### `fingerprint_analysis_runs`

Last library run of each analysis (PK `kind`): `status` (`running`, `paused`, `cancelled`,
`completed`), `scope` (`missing`, `all`), `last_scene_id` (resume point), `total`, `processed`,
`failed`, `found`, `active_ms`, `message`, `started_by`, `started_at`, `updated_at`, `finished_at`.
Only an administrator starts a run.

---

## Goon2gether

Synchronized watch lobbies and custom emotes (migrations 099, 101 and 107, `docs/GOON2GETHER.md`). The live
state (connections, buffering, holds, chat) is in memory; these tables keep what must survive a
restart.

### `lobbies`

| Column | Type | Nullable | Default | Description |
|--------|------|----------|---------|-------------|
| `id` | BIGSERIAL | NO | auto | Primary key |
| `uuid` | UUID | NO | - | Public identifier (unique) |
| `invite_code` | VARCHAR(16) | NO | - | Code of the invite link `/together/join/<code>` (unique, 8 characters without ambiguous ones; can be changed by the host) |
| `name` | VARCHAR(100) | NO | - | Display name |
| `visibility` | VARCHAR(10) | NO | 'private' | `public` (listed) or `private` (invite only) |
| `host_user_id` | BIGINT | YES | NULL | FK to `users.id` (SET NULL): the host (handed over when the host leaves or is away) |
| `created_by` | BIGINT | YES | NULL | FK to `users.id` (SET NULL) |
| `control_open` | BOOLEAN | NO | FALSE | Every member controls playback and the queue |
| `queue_open` | BOOLEAN | NO | FALSE | Every member adds to the queue (else suggestions) |
| `wait_for_all` | BOOLEAN | NO | FALSE | Hold playback while members buffer |
| `max_members` | INTEGER | NO | 0 | Most online members (0 = `goon2gether.max_members`) |
| `current_item_id` | BIGINT | YES | NULL | FK to `lobby_queue_items.id` (SET NULL): item playing, last saved |
| `position_s` | DOUBLE PRECISION | NO | 0 | Last saved position in the current item (seconds) |
| `playback_rate` | DOUBLE PRECISION | NO | 1 | Last saved playback rate |
| `auto_next` | VARCHAR(16) | NO | 'next' | What happens at the end of an item: `stop`, `next`, `repeat_one`, `repeat_queue` (migration 101) |
| `anon_seq` | INTEGER | NO | 0 | Last anonymous number given in the lobby ("Anonymous #N", never reused; migration 101) |
| `play_started_at` | TIMESTAMPTZ | YES | NULL | When the current item first played (NULL: not yet), saved with the playback; its history entry is written when the item changes (migration 107) |
| `play_completed` | BOOLEAN | NO | FALSE | The current item reached its end at least once (history outcome; migration 107) |
| `last_active_at` | TIMESTAMPTZ | NO | NOW() | Last time someone was connected; unloaded lobbies with nobody connected for `goon2gether.empty_close_after` (else `idle_timeout`) are deleted, also after a restart |
| `created_at`, `updated_at` | TIMESTAMPTZ | NO | NOW() | |

**Indexes:** `idx_lobbies_uuid` UNIQUE, `idx_lobbies_invite_code` UNIQUE, `idx_lobbies_public_active` on `last_active_at DESC` WHERE `visibility = 'public'`, `idx_lobbies_host_user_id`, `idx_lobbies_last_active_at`.

**Constraints:** CHECK `chk_lobbies_visibility` (`public`, `private`), `chk_lobbies_max_members` (`>= 0`), `chk_lobbies_playback_rate` (`> 0`), `chk_lobbies_auto_next`, `chk_lobbies_anon_seq` (`>= 0`); `fk_lobbies_current_item` ON DELETE SET NULL.

A closed lobby (by its host, a moderator, or automatically for inactivity) is deleted with its
members, queue and history (CASCADE): it is lobby state, never a media file.

### `lobby_members`

| Column | Type | Nullable | Default | Description |
|--------|------|----------|---------|-------------|
| `lobby_id` | BIGINT | NO | - | FK to `lobbies.id` (CASCADE) |
| `user_id` | BIGINT | NO | - | FK to `users.id` (CASCADE) |
| `can_control` | BOOLEAN | NO | FALSE | Control given by the host |
| `anonymous` | BOOLEAN | NO | FALSE | Joined anonymously (public lobbies): the other members see "Anonymous #`anon_number`" (migration 101) |
| `anon_number` | INTEGER | YES | NULL | Number of an anonymous member, from `lobbies.anon_seq` (migration 101) |
| `banned_at` | TIMESTAMPTZ | YES | NULL | Banned from the lobby (the row stays, the user cannot join again) |
| `joined_at` | TIMESTAMPTZ | NO | NOW() | Join date (orders the host hand-over) |

**Indexes:** PRIMARY KEY `(lobby_id, user_id)`, `idx_lobby_members_user_id`, `idx_lobby_members_anon_number` UNIQUE on `(lobby_id, anon_number)` WHERE `anon_number IS NOT NULL`. **Constraints:** CHECK `chk_lobby_members_anon` (`anonymous` with a positive `anon_number`, else no number).

### `lobby_queue_items`

| Column | Type | Nullable | Default | Description |
|--------|------|----------|---------|-------------|
| `id` | BIGSERIAL | NO | auto | Primary key |
| `lobby_id` | BIGINT | NO | - | FK to `lobbies.id` (CASCADE) |
| `scene_id` | BIGINT | NO | - | FK to `scenes.id` (CASCADE) |
| `status` | VARCHAR(10) | NO | 'queued' | `queued` (in the queue; the first one is playing) or `suggested` (waiting for the host or a controller) |
| `position` | INTEGER | NO | 0 | Order within its status |
| `start_s`, `end_s` | DOUBLE PRECISION | YES | NULL | Optional range (a marker) in seconds |
| `label` | VARCHAR(100) | YES | NULL | Optional label (e.g. the marker label) |
| `added_by` | BIGINT | YES | NULL | FK to `users.id` (SET NULL) |
| `added_by_anon` | INTEGER | YES | NULL | Anonymous number of the member who added it (NULL: added under their name), so the adder stays hidden after leaving (migration 101) |
| `created_at` | TIMESTAMPTZ | NO | NOW() | |

An item that finished playing is deleted (auto-next `next`; with `repeat_queue` it goes back to the end of the queue). **Indexes:** `idx_lobby_queue_items_lobby_status_position` on `(lobby_id, status, position)`, `idx_lobby_queue_items_scene_id`. **Constraints:** CHECK `chk_lobby_queue_items_status`, `chk_lobby_queue_items_start` (`start_s >= 0`), `chk_lobby_queue_items_range` (`end_s > COALESCE(start_s, 0)`), `chk_lobby_queue_items_added_by_anon` (`> 0`).

### `lobby_history`

The items a lobby played, one row per play (migration 107, `docs/GOON2GETHER.md` "History"):
the newest `goon2gether.history_max` rows per lobby are kept (each insert trims the older ones).

| Column | Type | Nullable | Default | Description |
|--------|------|----------|---------|-------------|
| `id` | BIGSERIAL | NO | auto | Primary key (insertion order = order of the plays) |
| `lobby_id` | BIGINT | NO | - | FK to `lobbies.id` (CASCADE) |
| `scene_id` | BIGINT | NO | - | FK to `scenes.id` (CASCADE) |
| `start_s`, `end_s` | DOUBLE PRECISION | YES | NULL | Range of the item (a marker) in seconds |
| `label` | VARCHAR(100) | YES | NULL | Label of the item |
| `added_by` | BIGINT | YES | NULL | FK to `users.id` (SET NULL): who added the item to the queue |
| `added_by_anon` | INTEGER | YES | NULL | Anonymous number of the adder (NULL: added under their name) |
| `started_at` | TIMESTAMPTZ | NO | - | When the play started |
| `ended_at` | TIMESTAMPTZ | NO | - | When another item took its place |
| `outcome` | VARCHAR(10) | NO | - | `completed` (reached its end at least once) or `skipped` |

**Indexes:** `idx_lobby_history_lobby_id` on `(lobby_id, id DESC)`, `idx_lobby_history_scene_id`. **Constraints:** CHECK `chk_lobby_history_outcome`, `chk_lobby_history_start` (`start_s >= 0`), `chk_lobby_history_range` (`end_s > COALESCE(start_s, 0)`), `chk_lobby_history_added_by_anon` (`> 0`).


### `emotes`

Server custom emotes (`:name:` in the chat). The image is stored in `goon2gether.emote_dir`
under `filename` (random hex name, never a media directory) and served at `/emotes/<filename>`.

| Column | Type | Nullable | Default | Description |
|--------|------|----------|---------|-------------|
| `id` | BIGSERIAL | NO | auto | Primary key |
| `name` | VARCHAR(32) | NO | - | `^[A-Za-z0-9_]{2,32}$`, unique without regard to case |
| `filename` | VARCHAR(64) | NO | - | Stored file name (unique) |
| `content_type` | VARCHAR(32) | NO | - | `image/png`, `image/gif` or `image/webp` |
| `width`, `height` | INTEGER | NO | - | Pixels |
| `size_bytes` | INTEGER | NO | - | File size |
| `animated` | BOOLEAN | NO | FALSE | Animated GIF, WebP or APNG |
| `created_by` | BIGINT | YES | NULL | FK to `users.id` (SET NULL) |
| `created_at`, `updated_at` | TIMESTAMPTZ | NO | NOW() | |

**Indexes:** `idx_emotes_name_lower` UNIQUE on `LOWER(name)`, `idx_emotes_filename` UNIQUE. **Constraints:** CHECK `chk_emotes_name`, `chk_emotes_content_type`.

---

## Swipe Match

Decks of scenes swiped by several users (`docs/SWIPE_MATCH.md`), migration 149.

### `swipe_settings`

One row (`id = 1`): `enabled`, `max_participants` (8), `max_deck_size` (200), `default_deck_size`
(30), `default_min_duration` (60 s), `session_lifetime_hours` (168), `max_active_sessions` (5),
`retention_days` (30, 0 = forever), `updated_by`, `updated_at`. Bounds in CHECK constraints.

### `swipe_sessions`

| Column | Type | Description |
|--------|------|-------------|
| `id` / `uuid` | `BIGSERIAL` / `UUID` UNIQUE | the API uses the UUID |
| `creator_id` | `BIGINT` FK users CASCADE | |
| `name` | `VARCHAR(100)` | |
| `rule` | `VARCHAR(10)` | `all` or `majority` |
| `source` | `JSONB` | kind, filters, playlist, durations: read again for "more cards" |
| `status`, `end_reason` | `VARCHAR(10)` | `active` / `ended`; `ended`, `expired`, `alone` |
| `expires_at`, `ended_at` | `TIMESTAMPTZ` | `ended_at` set if and only if `status = 'ended'` |
| `room_lobby_uuid`, `room_user_id` | `UUID`, `BIGINT` FK users SET NULL | Goon2gether room of the matches and who opened it. No foreign key on the lobby: it is deleted when it closes |

### `swipe_participants`

PK `(session_id, user_id)`: `status` (`invited`, `joined`, `left`), `seed` (the member's own order
of the cards), `invited_at`, `joined_at`, `left_at`. The row of somebody who left is kept.

### `swipe_cards`

PK `(session_id, scene_id)`, `batch` (0, then one more per "more cards"). Deleted with the scene.

### `swipe_votes`

`session_id`, `scene_id` (FK to the card, CASCADE), `user_id` (SET NULL: the votes of a deleted
account still count), `vote` (0 no, 1 yes, 2 super), UNIQUE `(session_id, scene_id, user_id)`.
**Private to their author**: never expose them to another user, nor anything computed from the
refusals.

### `swipe_matches`

PK `(session_id, scene_id)`, `matched_at`. The primary key makes a match happen once whatever the
concurrency.

Migration 149 also adds `messages.attachment_swipe_uuid` (no foreign key) and `swipe` to
`chk_messages_attachment_kind`.

---

## TV Channels

Linear channels computed by the server (migration 148, `docs/TV_CHANNELS.md`): a channel is a
stored schedule, not a running stream.

### `tv_settings`

Single row (`id = 1`, CHECK `chk_tv_settings_singleton`), created by the migration.

| Column | Type | Nullable | Default | Description |
|--------|------|----------|---------|-------------|
| `id` | SMALLINT | NO | 1 | Primary key, always 1 |
| `settings` | JSONB | NO | `'{}'` | Settings of the instance (`core.TVSettings`); a missing key has its default, so the TV is off until `enabled` is set |
| `updated_by` | BIGINT | YES | - | Last user who changed them, FK to `users.id` (SET NULL) |
| `updated_at` | TIMESTAMPTZ | NO | NOW() | Last change |

### `tv_channels`

| Column | Type | Nullable | Default | Description |
|--------|------|----------|---------|-------------|
| `id` | BIGSERIAL | NO | auto | Primary key |
| `owner_user_id` | BIGINT | YES | - | NULL: a channel of the instance. Else a personal channel, FK to `users.id` (CASCADE), only seen by its owner |
| `number` | INTEGER | NO | - | Channel number, 1 to 9999, unique among the instance channels and per owner |
| `position` | INTEGER | NO | 0 | Order in the lists |
| `name` | VARCHAR(60) | NO | - | Name (not blank) |
| `description` | VARCHAR(500) | NO | `''` | Description |
| `icon` | VARCHAR(64) | NO | `''` | Icon (`heroicons:...`), used without a logo |
| `color` | VARCHAR(7) | NO | `''` | `#rrggbb`, empty for the accent of the theme |
| `enabled` | BOOLEAN | NO | TRUE | On the TV |
| `chat_enabled`, `reactions_enabled` | BOOLEAN | NO | TRUE | Live chat and live reactions of the channel (migration 154), on top of the switches of the instance. The messages are in memory, not stored |
| `audience` | VARCHAR(10) | NO | `'everyone'` | `everyone`, or `roles` (those of `tv_channel_roles`; none left: nobody) |
| `rules` | JSONB | NO | `'{}'` | What it airs: `{filters, min_year, max_year, orientation, order}` (`filters` as `saved_searches.filters`, nothing personal) |
| `slots` | JSONB | NO | `'[]'` | Time slots with their own rules: `[{name, days, start, end, rules}]` |
| `options` | JSONB | NO | `'{}'` | Settings replacing those of the instance |
| `seed` | BIGINT | NO | - | Seed of the schedule |
| `version` | BIGINT | NO | 1 | Bumped by every change: a schedule computed for an older version is not stored |
| `outdated` | BOOLEAN | NO | FALSE | What it airs changed since its schedule was made |
| `schedule_error` | VARCHAR(255) | NO | `''` | Why the last generation failed |
| `generated_at` | TIMESTAMPTZ | YES | - | Last generation |
| `created_by` | BIGINT | YES | - | FK to `users.id` (SET NULL) |
| `created_at`, `updated_at` | TIMESTAMPTZ | NO | NOW() | Creation, last change |

**Indexes:** `idx_tv_channels_instance_number` UNIQUE on `number` WHERE `owner_user_id IS NULL`,
`idx_tv_channels_owner_number` UNIQUE on `(owner_user_id, number)` WHERE `owner_user_id IS NOT NULL`.

**Constraints:** CHECK on the number, the name, the audience and the JSON types (`chk_tv_channels_*`).

### `tv_channel_roles`

`channel_id` (FK to `tv_channels.id`, CASCADE), `role_name` (VARCHAR(50), FK to `roles.name`,
`ON UPDATE CASCADE ON DELETE CASCADE`), primary key on both, index on `role_name`.

### `tv_channel_logos`

`channel_id` (primary key, FK to `tv_channels.id`, CASCADE), `image` (BYTEA, a 256 px JPEG re-encoded
by the server), `updated_at`.

### `tv_programmes`

The schedules: a rolling window generated ahead, pruned once the repeat delay no longer needs it.

| Column | Type | Nullable | Default | Description |
|--------|------|----------|---------|-------------|
| `id` | BIGSERIAL | NO | auto | Primary key |
| `channel_id` | BIGINT | NO | - | FK to `tv_channels.id` (CASCADE) |
| `scene_id` | BIGINT | YES | - | FK to `scenes.id` (SET NULL: the place of a deleted scene still to come is filled again) |
| `starts_at`, `ends_at` | TIMESTAMPTZ | NO | - | On air from, to (CHECK `ends_at > starts_at`) |
| `block` | BIGINT | NO | 0 | Shared by the short videos of one block, 0 out of a block |

**Indexes:** `uq_tv_programmes_channel_start` UNIQUE on `(channel_id, starts_at)`, DEFERRABLE (moving
the rest of a schedule is one `UPDATE`), `idx_tv_programmes_channel_end` on `(channel_id, ends_at)`,
`idx_tv_programmes_scene` on `scene_id`, `idx_tv_programmes_end` on `ends_at`.

Schedules are written under a lock of the channel row (`SELECT ... FOR UPDATE`) after a check of its
`version`.

---

## Application Settings

### `app_settings`

Global application settings (singleton table).

| Column | Type | Nullable | Default | Description |
|--------|------|----------|---------|-------------|
| `id` | INTEGER | NO | 1 | Primary key (always 1) |
| `trash_retention_days` | INTEGER | NO | 7 | Days before trash auto-delete |
| `serve_og_metadata` | BOOLEAN | NO | true | Serve OpenGraph tags to link preview crawlers |
| `transcoding_enabled` | BOOLEAN | NO | true | Convert scenes browsers can't play (AVI, MKV, HEVC, ...) on the fly with ffmpeg (migration 076) |
| `smart_playlist_max_items` | INTEGER | YES | NULL | Most scenes a smart playlist lists, set in Settings > General > Playback & limits; NULL: the config value `playlists.smart_max_items` (migration 124) |
| `mosaic_max_per_user` | INTEGER | YES | NULL | Most mosaics per account, set in Settings > General > Playback & limits (0: no limit); NULL: the config value `mosaic.max_per_user` (migration 157) |
| `updated_at` | TIMESTAMPTZ | YES | NOW() | Last update timestamp |

**Constraints:**
- CHECK `id = 1` (singleton enforcement)
- CHECK `chk_app_settings_mosaic_max_per_user`: NULL or 0 to 100000
- CHECK `chk_app_settings_smart_playlist_max_items`: `smart_playlist_max_items IS NULL OR smart_playlist_max_items BETWEEN 1 AND 100000`

---

### `search_config`

Meilisearch configuration (singleton table).

| Column | Type | Nullable | Default | Description |
|--------|------|----------|---------|-------------|
| `id` | INTEGER | NO | 1 | Primary key (always 1) |
| `max_total_hits` | INTEGER | NO | 100000 | Maximum search results |
| `updated_at` | TIMESTAMPTZ | YES | NOW() | Last update timestamp |

**Constraints:**
- CHECK `id = 1` (singleton enforcement)

---

## Appearance

Per-account color theme and accent color, and the instance default (migration 120,
`docs/THEMES.md`). The colors themselves live in the frontend (`web/app/utils/themes.ts`); the
database only stores ids and accent colors.

**Columns of `user_settings`:**

| Column | Type | Nullable | Default | Description |
|--------|------|----------|---------|-------------|
| `theme` | VARCHAR(32) | NO | '' | Theme id (`deep-space`, `oled`, `graphite`, `ember`, `contrast`, validated by `core.AppearanceThemes`); '' follows the instance default. An unknown id is read as the default |
| `accent_color` | VARCHAR(7) | NO | '' | Accent color `#rrggbb` (lower case); '' follows the instance default |

**Constraints:** CHECK `chk_user_settings_accent_color`: `accent_color = '' OR accent_color ~ '^#[0-9a-f]{6}$'`.

### `instance_appearance`

The instance default theme and accent (singleton): what the accounts that did not pick their own
get, and the login page. Created with Deep Space and Lava (today's look).

| Column | Type | Nullable | Default | Description |
|--------|------|----------|---------|-------------|
| `id` | SMALLINT | NO | 1 | Primary key (always 1) |
| `theme` | VARCHAR(32) | NO | 'deep-space' | Theme id |
| `accent_color` | VARCHAR(7) | NO | '#ff4d4d' | Accent color `#rrggbb` (lower case) |
| `updated_by` | BIGINT | YES | NULL | FK to `users.id` (SET NULL): the admin who set it |
| `updated_at` | TIMESTAMPTZ | NO | NOW() | Last change |

**Constraints:** CHECK `chk_instance_appearance_singleton` (`id = 1`),
`chk_instance_appearance_theme` (`theme <> ''`), `chk_instance_appearance_accent_color`
(`accent_color ~ '^#[0-9a-f]{6}$'`).

The server keeps the row in memory (`core.AppearanceService`): it is read on every settings load
and only changes through `PUT /api/v1/admin/appearance`.

## What's new

The What's new changelog is embedded in the binary (`internal/changelog/releases/*.yaml`); the
database keeps what each user has read and the announcements (migration 119,
`docs/WHATS_NEW.md`).

### `whats_new_reads`

Items a user has read in the What's new window or page. No row needed for new accounts nor, on
the first deploy, for existing ones: entries older than the account and history releases never
count as unread.

| Column | Type | Nullable | Default | Description |
|--------|------|----------|---------|-------------|
| `user_id` | BIGINT | NO | - | FK to `users.id` (CASCADE) |
| `item_key` | VARCHAR(80) | NO | - | Changelog entry id, or `announcement:<id>` |
| `read_at` | TIMESTAMPTZ | NO | NOW() | |

**Primary key:** `(user_id, item_key)`. Deleting an announcement deletes its rows
(`item_key = 'announcement:<id>'`) in the same transaction.

### `announcements`

Announcements published by the users holding `announcements:publish`, shown to every user.

| Column | Type | Nullable | Default | Description |
|--------|------|----------|---------|-------------|
| `id` | BIGSERIAL | NO | auto | Primary key |
| `title` | VARCHAR(120) | NO | - | One line, not blank |
| `body` | TEXT | NO | '' | Markdown subset, stored as typed (at most 5000 characters) |
| `author_id` | BIGINT | YES | NULL | FK to `users.id` (SET NULL) |
| `created_at`, `updated_at` | TIMESTAMPTZ | NO | NOW() | `created_at` is the publication date |

**Indexes:** `idx_announcements_created_at` on `created_at DESC`. **Constraints:** CHECK
`chk_announcements_title` (not blank), `chk_announcements_body` (length).

---

## Mini-player

Per-account switch of the floating mini-player (migration 131, `docs/MINI_PLAYER.md`): leaving
the watch page while the video plays keeps it playing in a corner of the app. Read and written
through the user settings API (`GET/PUT/PATCH /api/v1/settings`, field `mini_player`); the
player itself is frontend only, nothing else is stored (the corner it was dropped in is kept in
the browser's localStorage).

**Columns of `user_settings`:**

| Column | Type | Nullable | Default | Description |
|--------|------|----------|---------|-------------|
| `mini_player` | BOOLEAN | NO | true | Mini-player on; existing rows get it on. No gorm default on the model so that `false` is written when the row is created (like `ambient_glow`) |

---

## Audit Log

### `audit_log`

Who did what (migration 122, `docs/AUDIT_LOG.md`): API changes, sign-ins and what the
background workers did. Written in batches by the audit service, deleted after
`audit.retention_days` (default 365) by `id` batches. `details` never holds secrets.

| Column | Type | Nullable | Default | Description |
|--------|------|----------|---------|-------------|
| `id` | BIGSERIAL | NO | auto | Primary key |
| `created_at` | TIMESTAMPTZ | NO | NOW() | When it happened |
| `actor_user_id` | BIGINT | YES | NULL | FK to `users.id` (SET NULL: the entries outlive the account); NULL for the system and failed sign-ins |
| `actor_username` | VARCHAR(100) | NO | '' | Username snapshot (the attempted name for a sign-in) |
| `actor_kind` | VARCHAR(16) | NO | 'user' | `user`, `system` or `anonymous` (CHECK) |
| `action` | VARCHAR(100) | NO | - | Action key (`trash.delete_permanent`, `auth.login`...) |
| `category` | VARCHAR(50) | NO | - | Category (`trash`, `auth`...) |
| `severity` | VARCHAR(16) | NO | 'info' | `info`, `notice`, `warning`, `critical` (CHECK) |
| `status` | VARCHAR(16) | NO | 'success' | `success` or `failure` (CHECK) |
| `resource_type` | VARCHAR(50) | NO | '' | `scene`, `user`, `tag`... ('' = none) |
| `resource_id` | VARCHAR(100) | NO | '' | ID or UUID of the resource |
| `resource_label` | VARCHAR(255) | NO | '' | Name of the resource before the action (snapshot) |
| `summary` | VARCHAR(500) | NO | '' | Human summary |
| `details` | JSONB | NO | '{}' | Small facts (IDs, counts, fields), object (CHECK), sanitized |
| `http_method`, `http_route` | VARCHAR | NO | '' | Request method and route pattern ('' for service entries) |
| `http_status` | SMALLINT | YES | NULL | Response status |
| `ip` | VARCHAR(64) | NO | '' | Client IP (trusted proxies honored) |
| `user_agent` | VARCHAR(512) | NO | '' | Client user agent |
| `request_id` | VARCHAR(64) | NO | '' | `X-Request-ID` of the request |

**Indexes:** `idx_audit_log_created_at` (`created_at DESC, id DESC`: listing, export keyset,
purge, date range), `idx_audit_log_actor_created` (`actor_user_id, created_at DESC`, partial
`actor_user_id IS NOT NULL`), `idx_audit_log_action_created`, `idx_audit_log_category_created`,
`idx_audit_log_resource` (`resource_type, resource_id, created_at DESC`, partial
`resource_type <> ''`), `idx_audit_log_failures` (`created_at DESC`, partial
`status = 'failure'`). **Constraints:** CHECK `chk_audit_log_actor_kind`,
`chk_audit_log_severity`, `chk_audit_log_status`, `chk_audit_log_details`.

---

## Webhooks

Discord webhooks (migration 123, `docs/WEBHOOKS.md`).

### `webhooks`

| Column | Type | Nullable | Default | Description |
|--------|------|----------|---------|-------------|
| `id` | BIGSERIAL | NO | auto | Primary key |
| `name` | VARCHAR(100) | NO | - | Display name |
| `kind` | VARCHAR(16) | NO | 'discord' | `discord` (CHECK) |
| `url` | TEXT | NO | - | Webhook URL with its token: a secret, never returned by the API nor logged |
| `enabled` | BOOLEAN | NO | TRUE | Off: nothing is sent |
| `events` | JSONB | NO | '[]' | Selected event types (array, CHECK) |
| `filters` | JSONB | NO | '{}' | Per event type: `only_failures`, `min_count`, `min_severity`, `actions`, `categories`, `types` (object, CHECK) |
| `mention` | VARCHAR(100) | NO | '' | `<@&role>`, `<@user>`, `@here`, `@everyone` |
| `username`, `avatar_url` | VARCHAR | NO | '' | Message look overrides |
| `digest_minutes` | INTEGER | NO | 10 | Digest window, 1-1440 (CHECK) |
| `image_mode` | VARCHAR(16) | NO | 'off' | Images attached to the messages: `off`, `thumbnail`, `large` (CHECK, migration 141) |
| `created_by` | BIGINT | YES | NULL | FK to `users.id` (SET NULL) |
| `created_at`, `updated_at` | TIMESTAMPTZ | NO | NOW() | |
| `disabled_reason` | VARCHAR(255) | NO | '' | Why it was turned off automatically (404/401 from Discord) |
| `disabled_at` | TIMESTAMPTZ | YES | NULL | When |
| `consecutive_failures` | INTEGER | NO | 0 | Failed deliveries in a row (reset by a success) |
| `last_success_at`, `last_failure_at` | TIMESTAMPTZ | YES | NULL | Last delivery results |

**Constraints:** CHECK `chk_webhooks_kind`, `chk_webhooks_events`, `chk_webhooks_filters`,
`chk_webhooks_digest_minutes`, `chk_webhooks_image_mode`.

### `webhook_deliveries`

The last deliveries of each webhook (pruned to `webhooks.delivery_log_size` at each insert).

| Column | Type | Nullable | Default | Description |
|--------|------|----------|---------|-------------|
| `id` | BIGSERIAL | NO | auto | Primary key |
| `webhook_id` | BIGINT | NO | - | FK to `webhooks.id` (CASCADE) |
| `event_type` | VARCHAR(100) | NO | - | Event type (`test` for a test message) |
| `title` | VARCHAR(255) | NO | '' | Embed title |
| `status` | VARCHAR(16) | NO | - | `success` or `failed` (CHECK) |
| `http_status` | SMALLINT | YES | NULL | Last answer of Discord |
| `attempts` | SMALLINT | NO | 1 | Tries (rate limit waits not counted) |
| `error` | VARCHAR(500) | NO | '' | What went wrong (never the URL) |
| `duration_ms` | INTEGER | NO | 0 | Time spent, waits included |
| `test` | BOOLEAN | NO | FALSE | Sent by "Send test" |
| `created_at` | TIMESTAMPTZ | NO | NOW() | |

**Indexes:** `idx_webhook_deliveries_webhook` (`webhook_id, id DESC`). **Constraints:** CHECK
`chk_webhook_deliveries_status`.

---

## Torrents

qBittorrent integration (migration 125, `docs/TORRENTS.md`): its settings, the torrents known
to GoonHub and their files. Migrations 126 to 129 are reserved for the torrent features (link,
preview, ops, seed).

### `qbittorrent_settings`

The integration settings (singleton, created disabled by the migration). Written by
`PUT /api/v1/admin/torrents/settings` (`core.TorrentSettingsService`), applied at once
(`TorrentIntegration.Reload`).

| Column | Type | Nullable | Default | Description |
|--------|------|----------|---------|-------------|
| `id` | SMALLINT | NO | 1 | Primary key (always 1) |
| `enabled` | BOOLEAN | NO | FALSE | Integration on |
| `base_url` | TEXT | NO | '' | WebUI URL (`http(s)://host:port`, no trailing slash) |
| `username` | TEXT | NO | '' | WebUI user |
| `password` | TEXT | NO | '' | WebUI password: write-only through the API, never returned nor logged; `GOONHUB_QBITTORRENT_PASSWORD` overrides it |
| `poll_interval_ms` | INTEGER | NO | 2000 | `sync/maindata` poll interval (500 to 60000) |
| `default_category` | TEXT | NO | 'goonhub' | Category of the torrents added through GoonHub ('' = none) |
| `default_storage_path_id` | INTEGER | YES | NULL | FK to `storage_paths.id` (SET NULL): default target of new torrents (must be mapped) |
| `path_mappings` | JSONB | NO | '[]' | `[{"qbit_path": "/downloads2", "storage_path_id": 3}]`: qBittorrent path roots to storage paths, longest prefix wins |
| `updated_by` | BIGINT | YES | NULL | FK to `users.id` (SET NULL) |
| `updated_at` | TIMESTAMPTZ | NO | NOW() | Last change |

**Constraints:** CHECK `chk_qbittorrent_settings_singleton` (`id = 1`),
`chk_qbittorrent_settings_poll` (500 to 60000), `chk_qbittorrent_settings_mappings`
(`path_mappings` is an array).

### `torrents`

The torrents known to GoonHub. Rows are written by the sync worker (new torrents at once, the
live columns of the changed ones every 10 s in batched upserts; a torrent whose stored state
is already the one read is not written, so `last_synced_at` is the last time its state changed) and by the add flow; they are
**never deleted** by the integration: a torrent that leaves qBittorrent keeps its row and its
archive (`removed_from_client_at`, cleared if it comes back).

| Column | Type | Nullable | Default | Description |
|--------|------|----------|---------|-------------|
| `id` | BIGSERIAL | NO | auto | Primary key (the id of the API) |
| `torrent_id` | VARCHAR(40) | NO | - | qBittorrent id: the v1 info hash, or the v2 info hash truncated to 40 hex digits for torrents with a v2 part (pure v2 and hybrid) |
| `info_hash_v1` | VARCHAR(40) | NO | '' | SHA-1 info hash (v1 and hybrid) |
| `info_hash_v2` | VARCHAR(64) | NO | '' | SHA-256 info hash (v2 and hybrid) |
| `name` | TEXT | NO | '' | Torrent name |
| `metainfo` | BYTEA | YES | NULL | Archived `.torrent` (exported from qBittorrent; NULL until known for a magnet). Carries the passkeys: `torrents:trackers` only, never selected by the lists |
| `comment` | TEXT | NO | '' | Comment of the `.torrent` |
| `created_by` | TEXT | NO | '' | Creator program |
| `creation_date` | TIMESTAMPTZ | YES | NULL | Creation date of the `.torrent` |
| `is_private` | BOOLEAN | NO | FALSE | Private flag |
| `piece_length` | BIGINT | NO | 0 | Piece length (bytes) |
| `total_size` | BIGINT | NO | 0 | Size of the content (padding excluded) |
| `file_count` | INTEGER | NO | 0 | Files (padding excluded) |
| `tracker_host` | TEXT | NO | '' | Host of the main tracker, without scheme, port nor passkey |
| `category` | TEXT | NO | '' | qBittorrent category |
| `tags` | TEXT[] | NO | '{}' | qBittorrent tags |
| `save_path` | TEXT | NO | '' | qBittorrent save path (container side) |
| `storage_path_id` | INTEGER | YES | NULL | FK to `storage_paths.id` (SET NULL): the storage path the save path maps to |
| `state` | VARCHAR(32) | NO | '' | qBittorrent state (`stoppedUP`, `downloading`...) |
| `progress` | DOUBLE PRECISION | NO | 0 | 0 to 1 (wanted files) |
| `ratio` | DOUBLE PRECISION | NO | 0 | Share ratio |
| `uploaded`, `downloaded` | BIGINT | NO | 0 | Bytes (all time) |
| `seeding_time` | BIGINT | NO | 0 | Seconds |
| `completed_at` | TIMESTAMPTZ | YES | NULL | Completion (qBittorrent) |
| `added_at` | TIMESTAMPTZ | YES | NULL | Added to qBittorrent |
| `added_by_user_id` | BIGINT | YES | NULL | FK to `users.id` (SET NULL): who added it through GoonHub |
| `last_synced_at` | TIMESTAMPTZ | YES | NULL | Last write of the live state |
| `removed_from_client_at` | TIMESTAMPTZ | YES | NULL | When it left qBittorrent |
| `created_at`, `updated_at` | TIMESTAMPTZ | NO | NOW() | |

**Indexes:** `idx_torrents_info_hash_v1`, `idx_torrents_info_hash_v2` (partial, non-empty),
`idx_torrents_storage_path_id`, `idx_torrents_present` (partial, `removed_from_client_at IS NULL`).

**Constraints:** UNIQUE `uq_torrents_torrent_id`; CHECK `chk_torrents_progress` (0 to 1).

### `torrent_files`

The files of a torrent, by qBittorrent index (padding files excluded). Structure (offset,
pieces, pieces root) from the archived `.torrent`, path, priority and progress from qBittorrent
(the sync updates only what changed). The link columns are written by the link feature only.

| Column | Type | Nullable | Default | Description |
|--------|------|----------|---------|-------------|
| `id` | BIGSERIAL | NO | auto | Primary key |
| `torrent_id` | BIGINT | NO | - | FK to `torrents.id` (CASCADE) |
| `file_index` | INTEGER | NO | - | qBittorrent file index |
| `path` | TEXT | NO | - | Path relative to the save path, `/` separated, as qBittorrent names it (includes the root folder of a multi-file torrent) |
| `size` | BIGINT | NO | 0 | Bytes |
| `offset` | BIGINT | NO | 0 | Offset in the v1 piece space (padding accounted for) |
| `first_piece`, `last_piece` | INTEGER | NO | 0 | Pieces touched by the file |
| `pieces_root` | VARCHAR(64) | YES | NULL | BEP 52 pieces root (hex), v2 and hybrid torrents |
| `priority` | SMALLINT | NO | 1 | 0 (skip), 1, 6, 7 |
| `progress` | DOUBLE PRECISION | NO | 0 | 0 to 1 |
| `scene_id` | BIGINT | YES | NULL | FK to `scenes.id` (SET NULL): the scene of the file |
| `link_method` | VARCHAR(16) | YES | NULL | `path`, `pieces`, `pieces_root`, `oshash`, `manual` |
| `linked_at` | TIMESTAMPTZ | YES | NULL | When it was linked |
| `created_at`, `updated_at` | TIMESTAMPTZ | NO | NOW() | |

**Indexes:** `idx_torrent_files_scene_id` (partial, linked files), `idx_torrent_files_size`.

**Constraints:** UNIQUE `uq_torrent_files_torrent_index` (`torrent_id`, `file_index`); CHECK
`chk_torrent_files_link_method`, `chk_torrent_files_progress` (0 to 1).

**Link columns (migration 126, link feature, written by `data.TorrentLinkRepository` only):**

| Column | Type | Nullable | Default | Description |
|--------|------|----------|---------|-------------|
| `link_level` | VARCHAR(16) | YES | NULL | Piece verification reached for the link: `sampled` (a few pieces), `full` (every piece lying in the file, or the whole v2 merkle root, or qBittorrent's own recheck after an adoption); NULL = not piece-verified |
| `linked_path` | TEXT | YES | NULL | GoonHub path of the library file the link points at (the scene's file or one of its copies): the deletion sync finds the torrent file by it, also after the scene row is gone |
| `link_checked_at` | TIMESTAMPTZ | YES | NULL | Last deep automatic match (oshash, pieces) that found nothing: the backfill skips the file unless asked to recheck |

Indexes `idx_torrent_files_linked_path` (partial, non-null) and `idx_torrent_files_unlinked`
(`torrent_id` where `scene_id IS NULL`); CHECK `chk_torrent_files_link_level`. Migration 126
also adds `idx_scenes_file_hash` (partial, non-empty), `idx_scene_copies_size` and
`idx_scene_copies_oshash` for the matching by size and oshash.

### `torrent_link_settings`

Settings of the link feature (singleton created by migration 126). Written by
`PUT /api/v1/admin/torrents/link-settings` (`torrents:link`), cached 30 s by
`core.TorrentLinkService`.

| Column | Type | Nullable | Default | Description |
|--------|------|----------|---------|-------------|
| `id` | SMALLINT | NO | 1 | Primary key (always 1) |
| `auto_link` | BOOLEAN | NO | TRUE | Link the files of new and changed torrents by path during the sync |
| `auto_import` | BOOLEAN | NO | TRUE | Import completed torrent files into the library |
| `import_extensions` | TEXT[] | NO | the scanner's video extensions | Extensions imported (lowercase, with the dot) |
| `inheritance` | JSONB | NO | see below | `{category_as_tag, tags_as_tags, tag_prefix, tracker_rules: [{host, tags, studio}], comment_as_source_url, torrent_name: off/title/description}` (default: comment as source URL, torrent name as title) |
| `deletion_sync` | VARCHAR(16) | NO | 'deselect' | `off`, `deselect`, `deselect_stop` |
| `updated_by` | BIGINT | YES | NULL | FK to `users.id` (SET NULL) |
| `updated_at` | TIMESTAMPTZ | NO | NOW() | Last change |

**Constraints:** CHECK `chk_torrent_link_settings_singleton`, `chk_torrent_link_settings_deletion`,
`chk_torrent_link_settings_inheritance` (an object).

### `torrent_deselect_queue`

Files to deselect (priority 0) in qBittorrent because GoonHub trashed or deleted the library
file they are linked to. Processed every 30 s (and at once when something is queued) while the
integration runs; retried with a backoff (1 min doubling up to 6 h) while qBittorrent is
unreachable; dropped when the torrent left qBittorrent. Nothing is ever deleted in qBittorrent.

| Column | Type | Nullable | Default | Description |
|--------|------|----------|---------|-------------|
| `id` | BIGSERIAL | NO | auto | Primary key |
| `torrent_id` | VARCHAR(40) | NO | - | qBittorrent id of the torrent |
| `file_index` | INTEGER | NO | - | File index |
| `scene_id` | BIGINT | YES | NULL | Informative, no foreign key (the scene may be gone) |
| `reason` | VARCHAR(16) | NO | - | `trashed` or `deleted` |
| `stop_when_empty` | BOOLEAN | NO | FALSE | Stop the torrent when no wanted file is left (`deselect_stop`) |
| `attempts` | INTEGER | NO | 0 | Failed attempts |
| `last_error` | TEXT | NO | '' | Last error |
| `next_attempt_at` | TIMESTAMPTZ | NO | NOW() | When to try (again) |
| `created_at` | TIMESTAMPTZ | NO | NOW() | |

**Indexes:** `idx_torrent_deselect_queue_due` (`next_attempt_at`). **Constraints:** UNIQUE
`uq_torrent_deselect_queue` (`torrent_id`, `file_index`).

---

### `torrent_ops_settings`

Settings of the torrent ops feature (migration 128, `docs/TORRENTS.md` "Health, bulk actions,
disk guard, throttling, notifications"; singleton, created by the migration). Written by
`PUT /api/v1/admin/torrents/ops-settings` (`core.TorrentOpsSettingsService`) and by the
throttling (its state).

| Column | Type | Nullable | Default | Description |
|--------|------|----------|---------|-------------|
| `id` | SMALLINT | NO | 1 | Primary key (always 1) |
| `settings` | JSONB | NO | '{}' | `core.TorrentOpsConfig`: health intervals, disk reserve/refusal/auto-pick, disk guard thresholds, throttling limits, toasts; a missing key keeps its default |
| `throttle_engaged` | BOOLEAN | NO | FALSE | GoonHub turned qBittorrent's alternative speed limits on (streams): only then does it turn them off, also after a restart |
| `throttle_engaged_at` | TIMESTAMPTZ | YES | NULL | When it did |
| `updated_by` | BIGINT | YES | NULL | FK to `users.id` (SET NULL) |
| `updated_at` | TIMESTAMPTZ | NO | NOW() | Last change of the settings |

**Constraints:** CHECK `chk_torrent_ops_settings_singleton` (`id = 1`),
`chk_torrent_ops_settings_object` (`settings` is an object).

The disk guard keeps no table: the torrents it stopped carry the qBittorrent tag
`goonhub:disk-guard`.
### Seeding, tracker history and RSS follows (migration 129)

Seed feature (`docs/TORRENTS.md`, "Seeding policies, trackers and RSS"):
`internal/data/torrent_seed_models.go`, `torrent_seed_repository.go`.

#### `torrent_seeding_settings`

Rotation settings, one row (`id = 1`, created by the migration, rotation off).

| Column | Type | Default | Description |
|--------|------|---------|-------------|
| `enabled` | BOOLEAN | FALSE | Rotation switch |
| `interval_seconds` | INTEGER | 300 | Run interval (30 s to 1 day) |
| `max_active` | INTEGER | 180 | Global cap of seeding torrents (every running complete torrent counts) |
| `min_active_minutes` | INTEGER | 60 | A torrent the rotation started is not rotated out before |
| `max_changes_per_run` | INTEGER | 50 | Starts and stops per run (1 to 5000) |
| `managed_tag` | TEXT | `goonhub:seeding` | qBittorrent tag of the managed torrents (no comma) |
| `tracker_check_minutes` | INTEGER | 15 | Interval of the tracker message reads |
| `snapshot_retention_days`, `log_retention_days` | INTEGER | 365, 30 | Retention (1 to 3650) |
| `updated_by` | BIGINT | NULL | FK `users.id` (SET NULL) |
| `updated_at` | TIMESTAMPTZ | NOW() | |

#### `torrent_seeding_policies`

One policy per tracker host; `tracker_host = ''` is the default policy (created by the
migration, cannot be deleted). UNIQUE `uq_torrent_seeding_policies_host`; CHECK
`chk_torrent_seeding_policies_values` (no negative value, `max_seeding_minutes >=
min_seeding_minutes`).

| Column | Type | Default | Description |
|--------|------|---------|-------------|
| `id` | BIGSERIAL | auto | Primary key |
| `tracker_host` | TEXT | - | Lower-case host, `''` for the default |
| `enabled` | BOOLEAN | TRUE | FALSE: the rotation never touches the tracker's torrents |
| `min_seeding_minutes` | INTEGER | 4320 | Hit-and-run minimum seeding time |
| `target_ratio` | DOUBLE PRECISION | 1 | 0: none |
| `max_seeding_minutes` | INTEGER | NULL | Stop once the targets are met and this is reached (NULL: never) |
| `max_active` | INTEGER | 0 | Per-tracker cap (0: global cap only) |
| `seed_satisfied` | BOOLEAN | TRUE | Keep seeding the torrents that met their targets on free slots |
| `idle_minutes` | INTEGER | 360 | Rotate out managed torrents without upload for this long (0: never) |
| `cooldown_minutes` | INTEGER | 1440 | Delay before a rotated-out torrent is started again |
| `priority_order` | TEXT[] | `{hnr,ratio,leechers,oldest}` | Criteria inside a priority group (`core.SeedCriteria`) |
| `exclude_categories`, `exclude_tags` | TEXT[] | `{}` | Never managed |
| `created_at`, `updated_at` | TIMESTAMPTZ | NOW() | |

#### `torrent_seeding_states`

Rotation state of a torrent (row created on the first action or toggle).

| Column | Type | Default | Description |
|--------|------|---------|-------------|
| `torrent_id` | BIGINT | - | Primary key, FK `torrents.id` (CASCADE) |
| `pinned` | BOOLEAN | FALSE | Always seeded (above the caps) |
| `excluded` | BOOLEAN | FALSE | Never started nor stopped by the rotation |
| `override` | VARCHAR(16) | `''` | `stopped` / `started`: the user stopped or started the managed torrent by hand; left alone until re-enabled |
| `override_at` | TIMESTAMPTZ | NULL | |
| `last_action`, `last_action_at` | VARCHAR(16), TIMESTAMPTZ | `''`, NULL | Last `start` / `stop` of the rotation (override detection, minimum active time) |
| `rotated_out_at` | TIMESTAMPTZ | NULL | Last stop by the rotation (cooldown) |
| `updated_at` | TIMESTAMPTZ | NOW() | |

CHECK `chk_torrent_seeding_states_override`, `chk_torrent_seeding_states_action`.

#### `torrent_seeding_log`

Actions of the rotation and of the users on the seeding toggles. Bounded: older than
`log_retention_days` deleted daily, and at most 20000 rows.

| Column | Type | Description |
|--------|------|-------------|
| `id` | BIGSERIAL | Primary key |
| `torrent_id` | BIGINT | FK `torrents.id` (SET NULL) |
| `torrent_name`, `tracker_host` | TEXT | Copied at the time of the action |
| `action` | VARCHAR(16) | `start`, `stop`, `override`, `error` |
| `reason` | TEXT | Planner reason code (`selected_hnr`, `global_cap`, `idle`...) or `user: pinned`... |
| `user_id` | BIGINT | FK `users.id` (SET NULL); NULL for the scheduled rotation |
| `created_at` | TIMESTAMPTZ | |

**Indexes:** `idx_torrent_seeding_log_created` (`created_at DESC`),
`idx_torrent_seeding_log_torrent` (partial, `torrent_id, created_at DESC`).

#### `torrent_tracker_snapshots`

Daily statistics per tracker host (the row of the day is rewritten every hour). PRIMARY KEY
(`day`, `tracker_host`). Retention `snapshot_retention_days`.

| Column | Type | Description |
|--------|------|-------------|
| `day` | DATE | UTC day |
| `tracker_host` | TEXT | `''` for torrents without tracker |
| `torrents`, `seeding`, `hnr_risk` | INTEGER | Counts (seeding now, below the minimum and not seeding) |
| `total_size`, `uploaded`, `downloaded`, `seeding_time` | BIGINT | Sums (bytes, seconds) |
| `updated_at` | TIMESTAMPTZ | |

#### `torrent_rss_follows`

"Follow a performer": the qBittorrent RSS rule kept in sync with an actor's name and aliases.
UNIQUE `uq_torrent_rss_follows_actor` (one follow per actor), `uq_torrent_rss_follows_rule`.

| Column | Type | Description |
|--------|------|-------------|
| `id` | BIGSERIAL | Primary key |
| `actor_id` | BIGINT | FK `actors.id` (CASCADE) |
| `rule_name` | TEXT | Name of the qBittorrent rule (stable when the actor is renamed) |
| `synced_names` | TEXT[] | Names the rule was last built from |
| `synced_at` | TIMESTAMPTZ | |
| `sync_error` | TEXT | Last sync problem (`''` when fine), e.g. the rule was removed in qBittorrent |
| `created_by` | BIGINT | FK `users.id` (SET NULL) |
| `created_at`, `updated_at` | TIMESTAMPTZ | |

---

### Tracker index (migration 138)

The user's accounts on private trackers and the local index of their torrents
(`docs/TRACKER_INDEX.md`).

#### `tracker_proxies`

Outgoing proxies of the tracker requests. Unique `lower(name)`.

| Column | Type | Description |
|--------|------|-------------|
| `id` | BIGSERIAL | Primary key |
| `name` | TEXT | Label |
| `scheme` | TEXT | `socks5h` (default), `socks5`, `http`, `https` |
| `host`, `port` | TEXT, INTEGER | Address (port 1-65535) |
| `username`, `password` | TEXT | Credentials (password write-only through the API) |
| `created_at`, `updated_at` | TIMESTAMPTZ | |

#### `tracker_accounts`

One account per tracker (`tracker` = driver id, UNIQUE). Password and cookies are write-only
through the API.

| Column | Type | Description |
|--------|------|-------------|
| `id` | BIGSERIAL | Primary key |
| `tracker` | TEXT | Driver id (`gaytor`, `gaytorrents`) |
| `enabled` | BOOLEAN | Off: no crawl, no search |
| `auth_kind` | TEXT | `cookie` or `credentials` |
| `username`, `password` | TEXT | Credentials (credentials accounts) |
| `cookies` | TEXT | Cookie header of a signed-in browser, or the session GoonHub got by signing in |
| `user_agent` | TEXT | User-Agent sent (the browser's for cookie accounts) |
| `proxy_id` | BIGINT | FK `tracker_proxies.id` (RESTRICT: a used proxy cannot be deleted); NULL = direct |
| `index_enabled` | BOOLEAN | Off: nothing stored, the search asks the tracker live |
| `request_interval_ms` | INTEGER | Pause between two background requests (1,000-600,000, default 3,000) |
| `refresh_minutes` | INTEGER | Newest torrents read every (5-10,080, default 30) |
| `details_mode` | TEXT | Details pages read in the background: `off`, `new` (default), `all` |
| `resync_days` | INTEGER | Full re-read after (0-365, 0 = never, default 14) |
| `account_name`, `status`, `last_error`, `last_check_at` | | Last sign-in check (`status`: `''`, `ok`, `signed_out`, `error`) |
| `updated_by` | BIGINT | FK `users.id` (SET NULL) |
| `created_at`, `updated_at` | TIMESTAMPTZ | |

#### `tracker_crawl_states`

Progress of the crawl of an account (PK `account_id`, FK CASCADE): `paused`, `backfill_cursor`
(next page of the full read), `backfill_done`, `backfill_pages`, `backfill_started_at`,
`backfill_finished_at`, `remote_total` (torrents the tracker says it has), `last_refresh_at`,
`last_refresh_new`, `last_error`, `last_error_at`, `updated_at`.

#### `tracker_torrents`

The indexed torrents. UNIQUE `(account_id, external_id)`. `meta_text` and `search_tsv` are
written by the trigger `trg_tracker_torrents_search_text` (function
`tracker_torrents_search_text`). Indexes: GIN `search_tsv`, GIN trigram `lower(title)` and
`meta_text`, GIN `tags`, `added_at DESC`, `(account_id, added_at DESC)`, partial
`(account_id, details_wanted DESC, added_at DESC)` of the torrents whose details are pending.
`fillfactor = 80` (migration 162): a torrent seen again only gets its live columns, in its page.

| Column | Type | Description |
|--------|------|-------------|
| `id` | BIGSERIAL | Primary key |
| `account_id` | BIGINT | FK `tracker_accounts.id` (CASCADE) |
| `external_id` | TEXT | Id of the torrent on the tracker |
| `title`, `category`, `category_name` | TEXT | |
| `subcategories`, `tags` | TEXT[] | Tags in lower case |
| `tags_known` | BOOLEAN | The tags come from the details page |
| `description` | TEXT | Plain text (20,000 characters at most) |
| `size_bytes`, `size_exact` | BIGINT, BOOLEAN | Exact when the details gave the bytes |
| `file_count`, `seeders`, `leechers`, `snatched` | INTEGER | |
| `uploader` | TEXT | |
| `added_at` | TIMESTAMPTZ | Upload date on the tracker |
| `freeleech` | BOOLEAN | |
| `images` | JSONB | `[{thumb, full}]` tracker addresses (shown through the image proxy, never stored) |
| `extra` | JSONB | Tracker facts (`studio`, `starring`, `info_url`, `resolution`...) |
| `files`, `files_fetched_at` | JSONB, TIMESTAMPTZ | `[{path, size}]`, NULL until read |
| `details_wanted`, `details_fetched_at`, `details_failed_at` | | Details queue of the crawl |
| `excluded` | BOOLEAN | Tombstone of an index exclusion rule (content emptied) |
| `first_seen_at`, `last_seen_at` | TIMESTAMPTZ | |
| `meta_text`, `search_tsv` | TEXT, TSVECTOR | Search text (trigger) |

#### `tracker_saved_searches`

Saved searches of Torrents > Search (migration 139): `id`, `user_id` (FK `users.id` CASCADE),
`name` (1-100, unique per user case-insensitively), `params` (JSONB, the URL query of the page),
`is_default` (one per user, partial unique index), `created_at`, `updated_at`.

#### `tracker_wishlist`

Wishlist of tracker torrents (migration 140): `id`, `user_id` (FK `users.id` CASCADE),
`account_id` (FK `tracker_accounts.id` CASCADE), `external_id` (UNIQUE with the user and the
account), `title`, `size_bytes`, `category_name` (copied at add time), `note` (500 characters at
most), `status` (`wanted`, `gone`: deleted on the tracker), `gone_at`, `last_checked_at` (partial
index of the wanted items for the checker), `created_at`.

#### `tracker_exclusions`

Exclusion rules. Unique `(COALESCE(account_id, 0), field, value)`.

| Column | Type | Description |
|--------|------|-------------|
| `id` | BIGSERIAL | Primary key |
| `account_id` | BIGINT | FK `tracker_accounts.id` (CASCADE); NULL = every tracker |
| `field` | TEXT | `tag`, `category` (also the subcategories), `keyword` (title substring), `uploader` |
| `value` | TEXT | Lower case |
| `scope` | TEXT | `search` (hidden from the results) or `index` (never stored, tombstones) |
| `created_by` | BIGINT | FK `users.id` (SET NULL) |
| `created_at` | TIMESTAMPTZ | |

---

### `torrent_preview_settings`

Settings of the torrent previews (migration 127, singleton created with the defaults, `docs/TORRENTS.md`
"Previews"). Written by `PUT /api/v1/admin/torrents/preview-settings` (`core.TorrentPreviewService`).

| Column | Type | Nullable | Default | Description |
|--------|------|----------|---------|-------------|
| `id` | SMALLINT | NO | 1 | Primary key (always 1) |
| `peek_head_mib` | INTEGER | NO | 32 | Beginning of a video a peek downloads (1 to 1024) |
| `peek_tail_mib` | INTEGER | NO | 8 | End of an MP4-family video a peek waits for (0 to 256), capped to qBittorrent's first/last pieces (1% of the file) |
| `peek_frames` | INTEGER | NO | 6 | Frames extracted per peek (1 to 24) |
| `max_concurrent_peeks` | INTEGER | NO | 2 | Peeks downloading or extracting at once (1 to 16) |
| `peek_timeout_minutes` | INTEGER | NO | 30 | A peek without its pieces by then fails and is undone (1 to 1440) |
| `cache_max_mib` | INTEGER | NO | 2048 | Bound of the resized image cache (64 to 1048576) |
| `image_extensions` | TEXT[] | NO | jpg, jpeg, png, gif, webp, bmp, tif, tiff, avif, jfif, heic | Extensions treated as images (lower case, no dot) |
| `updated_by` | BIGINT | YES | NULL | FK to `users.id` (SET NULL) |
| `updated_at` | TIMESTAMPTZ | NO | NOW() | |

**Constraints:** CHECK singleton and the ranges above.

### `torrent_preview_states`

What the previews changed on a torrent and must undo: the images first session (the priorities
of the images it raised, the Add dialog selection) and the torrent-wide changes of the peeks.
One row per torrent with preview activity, removed when the previews end.

| Column | Type | Nullable | Default | Description |
|--------|------|----------|---------|-------------|
| `torrent_id` | BIGINT | NO | - | Primary key, FK to `torrents.id` (CASCADE) |
| `images_active` | BOOLEAN | NO | FALSE | An images first session runs |
| `images_mode` | VARCHAR(8) | NO | '' | `add` (Add dialog start mode), `fetch` (Fetch previews) |
| `images_user_id` | BIGINT | YES | NULL | FK to `users.id` (SET NULL): who started it |
| `images_started_at` | TIMESTAMPTZ | YES | NULL | |
| `saved_priorities` | JSONB | NO | `{}` | `{"<file index>": priority}` of the images raised, restored by Done |
| `wanted_indexes` | JSONB | YES | NULL | Add mode: the files ticked in the Add dialog, applied by Done |
| `was_stopped` | BOOLEAN | NO | FALSE | A preview started the torrent: stopped again at the end when nothing else is wanted |
| `sequential_before`, `first_last_before` | BOOLEAN | YES | NULL | Sequential download / first-last piece priority before the peeks changed them (NULL = untouched) |
| `created_at`, `updated_at` | TIMESTAMPTZ | NO | NOW() | |

**Constraints:** CHECK `chk_torrent_preview_states_mode`, `chk_torrent_preview_states_saved`
(object).

### `torrent_peeks`

Video peeks: the beginning (and end) of a video downloaded to extract frames (cached in the
preview cache directory, not in the database).

| Column | Type | Nullable | Default | Description |
|--------|------|----------|---------|-------------|
| `id` | BIGSERIAL | NO | auto | Primary key |
| `torrent_id` | BIGINT | NO | - | FK to `torrents.id` (CASCADE) |
| `file_index` | INTEGER | NO | - | qBittorrent file index |
| `user_id` | BIGINT | YES | NULL | FK to `users.id` (SET NULL): who asked |
| `status` | VARCHAR(16) | NO | `queued` | `queued`, `downloading`, `extracting`, `ready`, `failed` |
| `error` | TEXT | NO | '' | Why it failed |
| `original_priority` | SMALLINT | NO | 0 | Priority of the file before the peek (set back) |
| `raised` | BOOLEAN | NO | FALSE | The priority is raised and not set back yet (retried by the worker) |
| `head_bytes`, `tail_bytes` | BIGINT | NO | 0 | Sizes awaited (from the settings) |
| `frame_count` | INTEGER | NO | 0 | Frames extracted |
| `started_at`, `finished_at` | TIMESTAMPTZ | YES | NULL | |
| `created_at`, `updated_at` | TIMESTAMPTZ | NO | NOW() | |

**Indexes:** `idx_torrent_peeks_active` (partial: running or raised, by `created_at`).

**Constraints:** UNIQUE `uq_torrent_peeks_file` (`torrent_id`, `file_index`); CHECK
`chk_torrent_peeks_status`.

---

## Scene Text Search

The "Exact text" mode of the scene search (`docs/SEARCH.md`) looks for a literal,
case-insensitive substring with `ILIKE '%text%' ESCAPE '\'` (`%`, `_`, `\` of the text escaped)
in the scene fields: `scenes.title`, `original_filename`, `stored_path`, `description`,
`studio`, `scene_alternative_titles.title`, and the names and aliases of the scene's actors and
tags (`data/scene_text_repository.go`). The other modes run in Meilisearch.

Migration 135 (`000135_scene_text_trigram_indexes`) enables the `pg_trgm` extension and adds
trigram GIN indexes so that these patterns (3 characters or more) do not read the whole table:

| Index | Table | Expression | Predicate |
|---|---|---|---|
| `idx_scenes_title_trgm` | `scenes` | `title gin_trgm_ops` | live scenes |
| `idx_scenes_original_filename_trgm` | `scenes` | `original_filename gin_trgm_ops` | live scenes |
| `idx_scenes_stored_path_trgm` | `scenes` | `stored_path gin_trgm_ops` | live scenes |
| `idx_scenes_description_trgm` | `scenes` | `description gin_trgm_ops` | live scenes |
| `idx_scenes_studio_trgm` | `scenes` | `studio gin_trgm_ops` | live scenes |
| `idx_scene_alternative_titles_title_trgm` | `scene_alternative_titles` | `title gin_trgm_ops` | - |

"Live scenes" is `deleted_at IS NULL AND trashed_at IS NULL`, the condition of the queries.
`CREATE EXTENSION` needs a role allowed to create it (superuser, or the database owner since
`pg_trgm` is a trusted extension). When it fails, the migration does not fail: it raises a
NOTICE and creates no index; the exact search still works with sequential scans. The down
migration drops the indexes and leaves the extension installed. No table or column is added.

---

## Entity Relationship Diagram

```
                                    +------------------+
                                    |      users       |
                                    +------------------+
                                    | id (PK)          |
                                    | username         |
                                    | password         |
                                    | role             |
                                    +------------------+
                                           |
          +--------------------------------+--------------------------------+
          |                                |                                |
          v                                v                                v
+------------------+            +------------------+            +--------------------+
|  user_settings   |            |  saved_searches  |            | revoked_tokens     |
+------------------+            +------------------+            +--------------------+
| user_id (FK)     |            | user_id (FK)     |
| autoplay         |            | name             |
| homepage_config  |            | filters (JSONB)  |
+------------------+            +------------------+

+------------------+                    +------------------+
|     scenes       |<------------------>|     studios      |
+------------------+                    +------------------+
| id (PK)          |                    | id (PK)          |
| title            |                    | uuid             |
| stored_path      |                    | name             |
| studio_id (FK)   |                    | parent_id (FK)   |
| processing_status|                    | network_id (FK)  |
+------------------+                    +------------------+
     |      |
     |      +----------------+
     |                       |
     v                       v
+------------------+   +------------------+
|   scene_tags     |   |  scene_actors    |
+------------------+   +------------------+
| scene_id (FK)    |   | scene_id (FK)    |
| tag_id (FK)      |   | actor_id (FK)    |
+------------------+   +------------------+
     |                       |
     v                       v
+------------------+   +------------------+
|      tags        |   |     actors       |
+------------------+   +------------------+
| id (PK)          |   | id (PK)          |
| name             |   | uuid             |
| color            |   | name             |
+------------------+   +------------------+

Sharing:
+------------------+
|   share_links    |
+------------------+
| token (unique)   |
| scene_id (FK)    |
| user_id (FK)     |
| share_type       |
| expires_at       |
| view_count       |
+------------------+

User Interactions (scenes):
+------------------------+   +------------------------+   +------------------------+
| user_scene_ratings     |   | user_scene_likes       |   | user_scene_jizzed      |
+------------------------+   +------------------------+   +------------------------+
| user_id (FK)           |   | user_id (FK)           |   | user_id (FK)           |
| scene_id (FK)          |   | scene_id (FK)          |   | scene_id (FK)          |
| rating                 |   +------------------------+   | count                  |
+------------------------+                                +------------------------+

+------------------------+   +------------------------+
| user_scene_watches     |   | user_scene_markers     |-------> marker_tags
+------------------------+   +------------------------+         marker_labels <- marker_label_tags
| user_id (FK)           |   | user_id (FK)           |
| scene_id (FK)          |   | scene_id (FK)          |
| last_position          |   | timestamp              |
| completed              |   | label_id (FK), label   |
+------------------------+   +------------------------+

Job System:
+------------------+   +------------------+   +------------------+
|   job_history    |   | dead_letter_queue|   |   retry_config   |
+------------------+   +------------------+   +------------------+
| scene_id (FK)    |   | job_id           |   | phase            |
| phase            |   | scene_id         |   | max_retries      |
| status           |   | phase            |   | backoff_factor   |
| priority         |   | status           |   +------------------+
+------------------+   +------------------+

Configuration (Singletons):
+------------------+   +------------------+   +------------------+
|   pool_config    |   | processing_config|   |  trigger_config  |
+------------------+   +------------------+   +------------------+
| id=1             |   | id=1             |   | phase (unique)   |
| *_workers        |   | frame_quality_*  |   | trigger_type     |
+------------------+   +------------------+   +------------------+

+------------------+   +------------------+
|   app_settings   |   |  search_config   |
+------------------+   +------------------+
| id=1             |   | id=1             |
| trash_retention_ |   | max_total_hits   |
+------------------+   +------------------+
```

---

## Key Patterns & Conventions

### Naming Conventions

- **Tables:** snake_case, plural nouns (`scenes`, `users`, `scene_tags`)
- **Junction tables:** `{entity1}_{entity2}` (e.g., `scene_tags`, `role_permissions`)
- **User interaction tables:** `user_{entity}_{interaction}` (e.g., `user_scene_ratings`)
- **Columns:** snake_case (e.g., `created_at`, `storage_path_id`)
- **Foreign keys:** `{entity}_id` (e.g., `user_id`, `scene_id`)
- **Indexes:** `idx_{table}_{columns}` (e.g., `idx_scenes_deleted_at`)

### Timestamps

- All tables use `TIMESTAMPTZ` for timezone-aware timestamps
- Standard columns: `created_at`, `updated_at`
- Soft delete: `deleted_at` (NULL = active)
- Trash feature: `trashed_at` (separate from soft delete)

### Soft Delete Pattern

Tables with soft delete support:
- `scenes` - `deleted_at` column
- `actors` - `deleted_at` column
- `studios` - `deleted_at` column

Queries should filter `WHERE deleted_at IS NULL` unless specifically querying deleted records.

### Singleton Tables

Configuration tables use `id = 1` with CHECK constraint:
- `pool_config`
- `processing_config`
- `job_schedule_config`
- `app_settings`
- `search_config`
- `worker_settings`
- `qbittorrent_settings`, `torrent_ops_settings`
- `tv_settings`

Use `INSERT ... ON CONFLICT DO UPDATE` or `UPDATE WHERE id = 1`.

### UUID Public Identifiers

Entities exposed via API use UUID for public identification:
- `actors.uuid`
- `studios.uuid`
- `saved_searches.uuid`

Internal references still use BIGSERIAL `id` for performance.

### Foreign Key Cascade Rules

- User-owned data: `ON DELETE CASCADE` (settings, sessions, header layouts, What's new read state, invites (of their creator) and invite redemptions, interactions, markers, share_links, playlists, playlist shares by name, follows, friendships, friend requests, privacy settings, presence, conversation participants, message reactions)
- Messages: `ON DELETE SET NULL` on the sender and the shared items (the other side keeps the history and the card says "not available")
- Playlist items: `ON DELETE CASCADE` (`playlist_scenes`, `playlist_markers`: a deleted scene or marker leaves the playlists)
- Watch later items: `ON DELETE CASCADE` on the user, the scene and the marker (`watch_later_items`)
- Saved mosaics: `ON DELETE CASCADE` on the user (`user_mosaics`); their tiles are JSON without foreign keys
- Duels and tier lists: `ON DELETE CASCADE` on the user; the items have no foreign key, triggers forget the deleted ones (`docs/DUELS.md`)
- PMVs and their music: `ON DELETE CASCADE` on the user (`pmv_projects`, `pmv_tracks`); the cuts are JSON without foreign keys
- TV: `ON DELETE CASCADE` from the channel (`tv_channel_roles`, `tv_channel_logos`, `tv_programmes`) and from the owner of a personal channel; `ON DELETE SET NULL` from the scene (`tv_programmes`)
- Content associations: `ON DELETE CASCADE` (scene_tags, scene_actors, share_links)
- Fingerprint analyses: `ON DELETE CASCADE` on the scenes (`scene_segments`, `scene_compilation_flags`, `fingerprint_analysis_states`)
- Optional references: `ON DELETE SET NULL` (scenes.studio_id)

### JSONB Columns

Used for flexible, user-configurable data:
- `user_settings.homepage_config` - Homepage section configuration
- `user_nav_layouts.layout` - Header bars layout (`docs/NAVIGATION.md`)
- `saved_searches.filters` - Search filter parameters
- `user_mosaics.tiles` - Tiles of a saved mosaic (`docs/MOSAIC.md`)
- `duel_sessions.pool`, `duel_sessions.bracket` - Source of the items and tournament (`docs/DUELS.md`)
- `tier_lists.tiers`, `tier_lists.pool` - Tiers and source of the items (`docs/TIER_LISTS.md`)
- `pmv_tracks.analysis`, `pmv_tracks.rhythm`, `pmv_projects.sources`, `pmv_projects.settings`, `pmv_projects.cuts` - PMV generator (`docs/PMV.md`)
- `library_map_settings.settings` - Settings of the library map (`docs/LIBRARY_MAP.md`)
- `tv_settings.settings`, `tv_channels.rules`, `slots`, `options` - TV settings and what the channels air (`docs/TV_CHANNELS.md`)
- `webhooks.events`, `webhooks.filters` - Discord webhook events and their filters (`docs/WEBHOOKS.md`)
- `playlists.smart_filters` - Rules of a smart playlist (same shape as `saved_searches.filters`)
- `torrent_ops_settings.settings` - Torrent health, disk guard, throttling and toast settings (`docs/TORRENTS.md`)

### Partial Indexes

Performance optimization for common query patterns:
- `idx_scenes_stored_path` WHERE deleted_at IS NULL
- `idx_scenes_trashed_at` WHERE trashed_at IS NOT NULL
- `idx_job_history_pending_poll` WHERE status = 'pending'
- `idx_job_history_scene_phase_active` WHERE status IN ('pending', 'running')
- `idx_job_history_failed_completed` WHERE status = 'failed'
- `idx_audit_log_failures` WHERE status = 'failure'

### Job Queue Pattern

The `job_history` table serves as a persistent job queue:
1. Jobs created with `status = 'pending'`
2. `JobQueueFeeder` claims jobs using `FOR UPDATE SKIP LOCKED`
3. Unique index on `(scene_id, phase)` for active jobs prevents duplicates
4. Priority ordering: `priority DESC, created_at ASC`; with "new scenes first" (`job_schedule_config`), jobs of scenes created recently come right after the higher priorities: `priority DESC, (scene created recently) DESC, created_at ASC`
5. A phase outside its time window (`job_phase_schedules`) claims nothing; its pending jobs stay pending and are not failed by the startup stuck-pending recovery
6. Bulk cancel (`POST /admin/jobs/cancel-bulk`): one `UPDATE` sets every pending job of the phase(s) to `cancelled` (`is_retryable = false`) while the feeder of those phases is held, then the jobs claimed but not started (rows `running`, still in a worker pool queue) are taken out of the queue and set to `cancelled` too
7. Remote workers (`docs/REMOTE_WORKERS.md`): a worker claims with the same `FOR UPDATE SKIP LOCKED` statement shape (plus scene affinity, path prefixes and the no-audio filter), sets `worker_id`, `lease_generation + 1` and `lease_expires_at`. Every worker call is a compare-and-set on `(job_id, lease_generation, worker_id, status = 'running')`. Expired leases go back to pending with `retry_count + 1` (or fail when the retries are exhausted). The orphan recovery, the shutdown interruption and the reset to pending only touch `worker_id IS NULL` rows
8. History purge: finished rows are deleted by `id` batches (`processing.job_history_purge_batch_size`, default 5000 rows per `DELETE`), `completed`/`cancelled` after `processing.job_history_retention` (default 30d) and `failed`/`timed_out` after `processing.job_history_failed_retention` (default 90d), by `started_at`. `pending` and `running` rows, failed rows with a retry still scheduled (`next_retry_at`), `dead_letter_queue` and other tables are never touched
