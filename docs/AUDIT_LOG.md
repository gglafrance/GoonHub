# Audit log

The audit log records who did what: the changes made through the API, the sign-ins, and what
the background workers did on their own (trash auto-purge, scheduled deletion of resolved
duplicates, scans). The instance deletes media files (trash purge, duplicate resolution,
"keep" of the copies), so every deletion is traceable to a user or to a worker run.

Code: `internal/core/audit_service.go` (service, writer, retention, export),
`internal/core/audit_catalog.go` (actions and categories), `internal/core/audit_sanitize.go`
(details), `internal/api/middleware/audit.go` (HTTP capture), `internal/api/audit_catalog.go`
(route catalog and exclusions), `internal/api/v1/handler/audit.go` (API),
`internal/data/audit_repository.go`, table `audit_log` (migration 122, `docs/DATABASE.md`).
UI: Settings > People > Audit log (`web/app/components/settings/Audit.vue`, `settings/audit/`).

## What is recorded

An entry has: the actor (user ID, kept as `NULL` when the account is deleted, and a snapshot
of the username), the actor kind (`user`, `system` for the background workers, `anonymous`
for sign-in attempts), the action key and its category, a severity (`info`, `notice`,
`warning`, `critical`), the status (`success` or `failure`), the resource (type, ID and a
snapshot of its name taken **before** the action, so a deleted scene keeps its title), a
summary, small details (JSON object), the HTTP method, route pattern and status, the client
IP (`c.ClientIP()`, which follows `server.trusted_proxies`), the user agent and the request ID
(`X-Request-ID`).

### API requests (middleware)

`middleware.Audit` runs on the protected API after the auth middleware. For every `POST`,
`PUT`, `PATCH` and `DELETE` (and the few `GET` listed in the catalog, e.g. the export):

1. Excluded routes pass untouched (see below).
2. A route of the catalog (`internal/api/audit_catalog.go`, key `"METHOD /api/v1/pattern"`)
   gives the action, the resource type, where the resource ID is (a path parameter or a JSON
   body field holding an ID or a list of IDs) and the body fields copied into the details.
   The body is read once (at most 64 KiB, JSON only) and given back to the handler.
3. The resource names are looked up before the handler runs (one indexed query, 500 ms
   at most; 100 IDs at most). One ID gives `resource_id` and `resource_label`; several give
   `details.ids`, `details.count` and `details.labels` (`"id: name"`).
4. After the handler: status >= 400 is a failure, and the `error` message of the JSON answer
   goes into `details.error`. Denied attempts (`403`) are therefore recorded too.
5. A mutating route missing from the catalog is still recorded with a generic action
   (`api.create`, `api.update`, `api.delete`), the category from the first path segment
   (after `/admin`), the first path parameter as resource ID and `METHOD route` as summary.
   Routes added by other features are thus audited without any change; giving them a catalog
   line makes the entries meaningful.

A test (`internal/api/audit_catalog_test.go`) checks that every catalog route and every
exclusion is a registered route and that every action is in the core action catalog.

### Sign-ins

`middleware.AuditLogin` wraps `POST /auth/login` (before the rate limiter). It reads only the
`username` of the body (never the password) and records:

| Action | When |
|---|---|
| `auth.login` | success (`audit.record_login_success`, default true); actor = the account |
| `auth.login_failed` | wrong credentials or bad request (`details.unknown_user` when no such account) |
| `auth.lockout` | the failure that locked the account (`auth.lockout_threshold`) |
| `auth.login_blocked` | an attempt while the account is locked |

The resource is the account when it exists. Rate-limited attempts (`429`) are not recorded
(the rate limiter logs them). `auth.logout` comes from the route catalog.

### Background work (service entries)

| Action | Recorded by | Details |
|---|---|---|
| `trash.auto_purge` | `TrashCleanupWorker`, one entry per run that deleted or failed something | `deleted`, `scene_ids`, `titles` (20 first), `failed`, `failed_ids`, `size_bytes`, `expired`, `retention_days`, `interrupted` |
| `duplicates.scheduled_delete` | `DuplicateService.RunDeletionCleanup`, one entry per run | `deleted`, `scene_ids`, `failed`, `failed_ids`, `size_bytes` |
| `scan.started`, `scan.finished` | the audit service, from the `scan:*` events (manual and scheduled scans) | `status`, `files_found`, `videos_added`, `videos_removed`, `videos_moved`, `copies_found`, `errors`, `duration_seconds` |
| `system.started` | the audit service at startup | `version` |
| `audit.retention_purge` | the retention purge | `deleted`, `retention_days` |
| `audit.entries_dropped` | the writer, when the queue was full | `dropped` |

Any code can record an entry with `AuditService.Record(core.AuditRecord{...})` (or take the
`core.AuditRecorder` interface): only `Action` is required, the category, severity and summary
default to the action catalog. It never blocks and is safe on a nil service.

### Never recorded

The noisy and the private routes are excluded (`auditExcludedRoutes`): playback progress,
heatmaps, ratings, likes and "jizzed" toggles (also the bulk O of the mosaic and its undo), the answers of the duels and the moves inside a tier list, playlist progress, personal preferences saved
as one goes (`PUT`/`PATCH /settings`, navigation layout, saved searches and marker filters),
the read-only `POST` (explorer searches, path validation, import summary, torrent and RSS
article inspection, RSS rule preview, qBittorrent connection test), the PMV editor (autosave,
rhythm corrections, generator), Goon2gether
membership (join, leave, queue, invite code) and everything social: follows, friends,
privacy, presence and messages. Those are private to the users (`docs/SOCIAL.md`: privacy has
no administrator bypass) and must not be readable by an administrator through the log. Opening a
room from the library map (`together.explore_together`) is recorded without the friend it was
opened with.

## Secrets

Details never hold secrets. The middleware only copies the listed body fields, and every
details object goes through `SanitizeAuditDetails`: any key whose name looks like a secret
(`password`, `secret`, `token`, `api_key`, `key`, `*_key`, `authorization`, `cookie`,
`credential`, `webhook`, `url`, `signature`, `private`) is replaced by `[redacted]`, at any
depth. Strings are cut at 300 bytes, lists at 200 items (`<key>_total` keeps the count), maps
at 50 keys, nesting at 4 levels and the whole object at 16 KiB (beyond, only its keys are
kept). The password change and reset routes record no body at all.

The torrent routes (category `torrent`, actions `torrent.*`, `docs/TORRENTS.md`) copy only
small non-secret fields: never the WebUI password, a feed or tracker URL (passkeys), a magnet
link, an RSS article ID (often a URL) nor the raw qBittorrent preferences. Adding torrents
records no body; RSS feeds and rules are recorded by their name. A test checks that every
mutating torrent route has a catalog line or an exclusion.

## Writer

`Record` builds the row and puts it in a buffered queue (`audit.queue_size`, default 4096):
it never blocks a request. When the queue is full the entry is dropped and counted; the next
write adds an `audit.entries_dropped` entry with the count. One writer goroutine inserts the
entries in batches (`audit.batch_size`, default 200) at least every `audit.flush_interval`
(default 1 s). The server starts it first and stops it after the HTTP shutdown, so the last
requests and worker runs are written (the lifecycle manager waits up to 10 s).

Each stored entry (with its ID) is given to the subscribers (`AuditService.Subscribe`): the
Discord webhooks (`docs/WEBHOOKS.md`) turn them into `audit.action` messages and into typed
events (lockouts, failed sign-ins, automatic deletions, new users...). Subscribers are called
from the writer and must not block.

## Retention

Entries older than `audit.retention_days` (default 365, `0` = kept forever) are deleted by a
periodic purge (`audit.purge_interval`, default 6 h, first run one minute after the start),
`audit.purge_batch_size` rows per statement. Each purge that deleted something records an
`audit.retention_purge` entry.

## Permissions

| Permission | Gives | Default |
|---|---|---|
| `audit:view` | every entry: all users, sign-ins, system entries; the user filter | none (admins: superuser) |
| `audit:view_own` | the entries the user is the actor of (their own actions and successful sign-ins; failed sign-ins on their account are not theirs) | `user`, `moderator` |
| `audit:export` | the CSV export of the entries the user can see (same filters) | none |

The scope is applied by the server: with `audit:view_own` only, every query is restricted to
`actor_user_id = me` (an `actor_id` parameter is ignored), another user's entry answers
`404`, and the facets carry no user list. The details of an entry may hold scene titles,
sizes and storage paths (storage path changes record their path): `audit:view` is an
administrator permission and the entries are not redacted with the `files:view_*` rules.

## API

All under the protected API, `audit:view` or `audit:view_own`:

- `GET /api/v1/audit`: `{data: [entry], pagination, scope}` newest first. Parameters:
  `page`, `limit` (max `pagination.max_items_per_page`), `actor_id`, `actor_kind`
  (`user`/`system`/`anonymous`), `action`, `category`, `resource_type`, `resource_id`,
  `severity`, `failures=true`, `since`, `until` (RFC 3339, or `YYYY-MM-DD`: `until` is then
  inclusive), `q` (substring of the summary, resource name, username, action, IP, or exact
  resource ID). An entry is the `audit_log` row plus `action_label`, and for the resource
  types that can be looked up: `resource_exists`, `resource_path` (app page, while it
  exists) and `resource_current_label` (when it was renamed since).
- `GET /api/v1/audit/:id`: one entry (same shape).
- `GET /api/v1/audit/facets`: `{scope, actions: [{key, category, label, severity}],
  categories: [{key, label}], actors: [{user_id, username}] (audit:view only), can_export,
  retention_days, enabled}`.
- `GET /api/v1/audit/export` (`audit:export` too): CSV (`goonhub-audit-<UTC time>.csv`), same
  filters, at most `audit.export_max_rows` (default 100000) rows. Cells starting with
  `= + - @` are prefixed with `'` (spreadsheet formulas). The export itself is recorded
  (`audit.export`).

Resource pages: scene `/watch/:id`, user `/u/:username`, tag `/search?tags=`, actor, studio
and playlist `/<kind>/:uuid`, duplicate group `/duplicates`, storage path, role, marker
label and worker their settings tab.

## Configuration

```yaml
audit:
  enabled: true              # false: nothing is recorded (the log stays readable)
  retention_days: 365        # 0 = kept forever
  purge_interval: 6h
  purge_batch_size: 5000
  queue_size: 4096
  batch_size: 200
  flush_interval: 1s
  record_login_success: true
  export_max_rows: 100000
  exclude_routes: []         # more routes never recorded, e.g. ["POST /api/v1/scenes/:id/markers"]
  include_routes: []         # default exclusions recorded anyway, e.g. ["POST /api/v1/scenes/:id/like"]
```

## Adding an action

- A route: one line in `auditRoutes` (`internal/api/audit_catalog.go`) and, for a new
  action key, one line in `auditActionList` (`internal/core/audit_catalog.go`).
- A service entry: one line in `auditActionList`, then `audit.Record(core.AuditRecord{Action:
  ..., ResourceType: ..., Details: ...})` where it happens.
- A category: one line in `AuditCategories`.
