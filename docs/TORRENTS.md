# qBittorrent integration (Torrents)

GoonHub manages a qBittorrent instance (5.x, WebAPI v2) from its own UI: a live list of the
torrents, their details, files and trackers, adding `.torrent` files and magnet links with a
file selection, the usual actions, the qBittorrent preferences, and extension points for the
features built on top (linking to scenes, previews, health, seeding policies, RSS). The
integration is turned on and configured in **Settings > Torrents**; when it is off, nothing
runs and the Torrents entry of the header is hidden.

## Safety rules (non negotiable)

1. GoonHub never deletes, moves, renames, truncates or overwrites a media file on its own.
   Every destructive action needs a dedicated permission, an explicit `confirm` flag in the
   request and a confirmation dialog naming what will be deleted. Removing a torrent keeps its
   files by default; "delete with files" needs `torrents:delete_files` + `confirm: true`, and
   is refused when the data is not under a mapped, writable storage path.
2. The client has **no** `setLocation` (move storage) and **no** `setAutoManagement`: GoonHub
   never moves torrent data. New torrents are added with an explicit save path computed from
   the path mappings and `autoTMM=false` (manual mode), always. Actions that would make
   qBittorrent move the files of torrents in automatic management mode are refused
   (`409 TORRENT_UNSAFE`): changing the category of such a torrent, editing or removing a
   category one of them uses, turning on a relocation option (`torrent_changed_tmm_enabled`,
   `save_path_changed_tmm_enabled`, `category_changed_tmm_enabled`), or changing a default
   path (`save_path`, `temp_path`, `temp_path_enabled`, `use_subcategories`) while a
   relocation option is on and such torrents exist.
3. `RenameFile` / `RenameFolder` rename on disk: only for torrents GoonHub adds itself, before
   any data exists, never on existing media. The foundation never calls them; the only caller
   is the adoption of the link feature, on entries without data (checked right before each
   call), see "Adoption".
4. Secrets stay server side: the WebUI password is write-only (`has_password`), and can be
   given by `GOONHUB_QBITTORRENT_PASSWORD` instead; tracker URLs (passkeys) and the archived
   `.torrent` files need `torrents:trackers`; preferences holding secrets (`*password*`,
   `*api_key*`, `*secret*`, `*_token`) are never returned; nothing of this is logged. The
   client never puts the password, the cookies or URLs in its errors.
5. WebUI connection preferences (`web_ui_*`, `use_https`, `bypass_*`...) cannot be changed
   from GoonHub (they would cut its own connection), and a share limit action that deletes
   the files (`max_ratio_act` 3, "Remove torrent and its files", or `RemoveWithContent`) is
   refused (`409 TORRENT_UNSAFE`): qBittorrent would delete media on its own.

## Architecture

| Layer | Files |
|---|---|
| Bencode, `.torrent` and magnet parsing, builder | `pkg/bencode`, `pkg/torrentmeta` |
| WebAPI client | `internal/infrastructure/qbittorrent` (`Client` interface, `HTTPClient`, typed errors), fake server `qbittorrent/qbtfake`, mock `internal/mocks/mock_qbittorrent_client.go` |
| Storage | migration 125, `internal/data/torrent_models.go`, `torrent_repository.go` (`docs/DATABASE.md`, "Torrents") |
| Runtime | `core/torrent_integration.go` (client, mapper, worker lifecycle, status, guard), `torrent_sync_worker.go`, `torrent_snapshot.go`, `torrent_paths.go`, `torrent_guard.go`, `torrent_hooks.go`, `torrent_extensions.go` |
| Services | `core/torrent_service.go` (list, details, files, trackers, pieces, archive, actions, delete), `torrent_add_service.go` (inspect, add, magnets), `torrent_settings_service.go`, `torrent_client_settings_service.go` (preferences, categories, tags) |
| API | `api/v1/handler/torrent.go`, `torrent_add.go`, `torrent_settings.go`, `torrent_routes.go` |
| Link feature | `core/torrent_link_*.go`, `core/scan_import.go`, `data/torrent_link_*.go`, `handler/torrent_link.go`, migration 126 (see "Linking, adoption and import") |
| Frontend | `pages/torrents/*`, `components/torrents/*`, `components/settings/torrents/*`, `stores/torrents.ts`, `composables/api/useApiTorrents.ts`, `types/torrents.ts`, `utils/torrent*.ts` |

### pkg/torrentmeta

`Parse` reads v1, v2 and hybrid `.torrent` files: info hashes (SHA-1 / SHA-256 of the raw
`info` dictionary), name, files in qBittorrent index order (padding files skipped but counted
in the offsets; pure v2 files aligned on piece boundaries as libtorrent does), offsets in the v1
piece space, first/last piece, v2 `pieces root` and piece layers, trackers, web seeds, comment,
creator, creation date, private flag. `ParseMagnet` reads `btih` (hex or base32), `btmh`, `dn`,
`tr`, `ws`, `x.pe`. Helpers: `PieceHashV1`, `VerifyPieceV1`, `PieceLayer`, `VerifyPieceV2`,
`File.FullPieces` / `FullPiecesOf` (pieces lying entirely inside one file), `PiecesRoot`,
`TrackerHost`.

**qBittorrent id** (`ID()`): qBittorrent built with libtorrent 2 identifies every torrent that
has a v2 part (pure v2 **and hybrid**) by its v2 info hash truncated to 40 hex digits, and pure
v1 torrents by their v1 hash (checked on 5.2.3). `torrents.torrent_id` holds that id.

`Build` / `BuildFromPath` create `.torrent` files (v1, v2, hybrid with BEP 47 padding) from
memory or from files on disk: used by the tests of every feature, never in production.

### Client

`qbittorrent.Client` (`client.go`) covers app (versions, preferences, default save path),
`sync/maindata`, torrents (info, properties, files, trackers, piece states and hashes, add
multipart, file priorities, start/stop, recheck, reannounce, delete, category, tags, share
limits, per-torrent limits, sequential and first/last piece toggles, rename, export),
categories and tags, transfer (info, alternative speeds, global limits), RSS and the log.
Behaviour: lazy login, the session cookie kept whatever its name (`SID`, `QBT_SID_<port>` on
5.2), `Referer`/`Origin` sent (CSRF), one transparent re-login on `403` (concurrent requests
share it), every call is a POST, `torrents/start|stop` on WebAPI >= 2.11 else `resume|pause`,
`stopped` and `paused` sent together on add, `autoTMM=false` always, `shareLimitAction=Default`
with share limits (5.2 requires it). Errors: `ErrUnauthorized`, `ErrBanned`, `ErrNotFound`,
`ErrConflict` (duplicate add), `ErrUnreachable`, `ErrUnsupported`, `*APIError`; services map
them with `mapClientError` (`502 QBITTORRENT_*`, `404`, `409`).

A feature needing another endpoint adds it in its own file of the package
(`client_<feature>.go`) as a method of `*HTTPClient`, plus a small interface of its own for
its services (type-assert the client, or wrap it).

### Runtime

- **Settings** (singleton `qbittorrent_settings`): enabled, base URL, username, password
  (write-only), poll interval (500 ms to 60 s, 2 s by default), default category (`goonhub`),
  default storage path for new torrents, path mappings `[{qbit_path, storage_path_id}]`.
  Saving them applies them at once (`TorrentIntegration.Reload`): the worker and the
  background tasks are stopped and started again, no restart needed.
- **Path mappings** (`TorrentPathMapper`): a qBittorrent path maps to a GoonHub path through
  the longest matching `qbit_path` (component boundary, cleaned first so `..` cannot escape);
  the reverse mapping takes the longest storage path. `QbitRoot(storagePathID)` is the save
  path of new torrents (the shortest qBittorrent path mapped to it). Production: `/downloads`
  -> storage path 2, `/downloads2` -> storage path 3.
- **Sync worker** (`TorrentSyncWorker`, one goroutine while enabled): polls
  `sync/maindata` with the last `rid`, merges the partial objects field by field, builds an
  immutable `TorrentSnapshot` per poll (unchanged torrents share their `*LiveTorrent`), and:
  - writes new torrents at once (their database id is needed), the live state of the changed
    ones every 10 s (batched upserts of 500), marks the torrents that left qBittorrent
    (`removed_from_client_at`, row and archive kept; cleared if it comes back), and after a
    GoonHub restart marks those that left meanwhile;
  - fetches the files of the torrents that changed (progress, size, state, metadata; at most
    every 10 s for a torrent that keeps downloading, at once on completion or state change),
    then fills the files of the others while qBittorrent answers quickly (backfill); after a
    restart the stored files are reused (see "Load on qBittorrent");
  - archives the `.torrent` of every torrent (`torrents/export`) and writes its files
    (`torrent_files`: structure from the archive, path/priority/progress from qBittorrent);
  - fires the hooks and publishes the live events (below);
  - survives qBittorrent restarts (an unknown `rid` gives a full update, diffed against the
    previous snapshot: no spurious added/removed) and backs off when unreachable (interval
    doubled per failure up to 60 s; 5 minutes after refused credentials, qBittorrent bans an
    address after a few failed logins). The status (`connected`, `error`, versions, last
    sync) is in `GET /torrents/status` and the `torrent:status` event.
- **Scanner guard**: the library scan (`ScanService.runScan`) skips the video files that belong
  to a torrent file whose progress is below 1 (wanted or not: libtorrent writes the boundary
  pieces of unwanted files, leaving partial files), under the save path and, for incomplete
  torrents, the separate download path; before the files of an incomplete torrent are known,
  its whole content path is skipped. They are counted as skipped and picked up by a later scan
  once complete. `TorrentIntegration.IsIncomplete` implements `core.TorrentFileGuard`; a no-op
  when the integration is disabled.

### Live events (SSE)

Received by `torrents:view` holders (`handler/sse_filter.go`); never a path; byte counts need
`files:view_size`:

| Event | Data |
|---|---|
| `torrent:status` | `enabled`, `connected`, `error`, `busy`, `client_latency_ms` |
| `torrent:updated` | `torrents`: compact items of the changed torrents (`id`, `torrent_id`, `name`, `state`, `progress`, `dlspeed`, `upspeed`, `eta`, `ratio`, `num_seeds`, `num_leechs`, `category`, `tags`, `seeding_time`, `availability`, `completion_on`); `sizes` (`files:view_size`): `{torrent_id: {size, total_size, downloaded, uploaded, amount_left}}` |
| `torrent:added` / `torrent:completed` | `id`, `torrent_id`, `name` |
| `torrent:removed` | `id`, `torrent_id` |
| `torrent:resync` | none: more than 400 torrents changed at once, reload the list |
| `torrent:transfer` | `dl_speed`, `up_speed`, `dl_limit`, `up_limit`, `alt_speed`, `free_space`, `connection_status` |

Any other `torrent:*` event (features) needs `torrents:view` and is sent **without data**
until its fields are listed in `sseEventRules`.

## Permissions

Group "Torrents" (`docs/RBAC.md`). `admin` has them all; `moderator` gets `torrents:view`.

| Permission | Gives |
|---|---|
| `torrents:view` | Torrents pages: list, details, files, trackers (hosts), pieces, status, scene Source tab |
| `torrents:add` | Add dialog: options, inspect, add |
| `torrents:manage` | start/stop, recheck, reannounce, toggles, file priorities, category, tags, share limits, bulk actions, categories and tags management |
| `torrents:delete` | remove torrents from qBittorrent (files kept) |
| `torrents:delete_files` | remove WITH files (`delete_files` + `confirm`) |
| `torrents:link` | link/unlink scenes, linking and import jobs, adopt files (link feature) |
| `torrents:preview` | images first, gallery, video peek, discard peek data (preview feature, see "Previews") |
| `torrents:trackers` | full tracker URLs, magnet URI, archived `.torrent` download |
| `torrents:client_settings` | qBittorrent preferences |
| `torrents:integration` | Settings > Torrents (integration) |
| `torrents:policies` | seeding policies (seed feature); Settings > Torrents > Operations, starting what the disk guard stopped (ops feature) |
| `torrents:rss` | RSS feeds and rules (seed feature) |
| `torrents:health` | Torrents > Health and its repairs (ops feature) |
| `torrents:indexer` | Torrents > Search: the tracker index (docs/TRACKER_INDEX.md) |
| `torrents:indexer_manage` | Settings > Torrents > Trackers: tracker accounts, proxies, exclusions |

Sizes (`size`, `total_size`, `downloaded`, `uploaded`, `amount_left`, file sizes, session and
all-time totals) need `files:view_size`; paths (`save_path`, `storage_path_id`,
`local_content_path`, `local_path`, storage path paths in the add options, properties paths)
need `files:view_paths`. Without them the fields are omitted.

## API

All routes need a session. `/torrents/*` answer `409 TORRENTS_DISABLED` while the integration
is off, except `GET /torrents/status`. Bulk bodies take database ids (`torrents.id`, the `id`
of the list), 5000 at most.

| Route | Permission | |
|---|---|---|
| `GET /torrents/status` | view | `{enabled, configured, connected, error, version, webapi_version, last_sync_at, torrent_count, client_latency_ms, busy, poll_interval_ms, files_pending}` |
| `GET /torrents?include_removed=true` | view | `{torrents, categories, tags, trackers (hosts), transfer, status}` (all torrents, newest first; filter, sort and page client side) |
| `GET /torrents/:id` | view | list item + `comment`, `created_by`, `creation_date`, `piece_length`, `has_metainfo`, `has_metadata`, limits, toggles, live `properties`, `local_content_path` (paths), `magnet_uri` (trackers) |
| `GET /torrents/:id/files` | view | `{files: [{index, path, progress, priority, availability, first_piece, last_piece, scene_id, link_method, size?, local_path?}], live, source, synced_at?}` (`source`: `live`, `snapshot` or `stored`, see "Load on qBittorrent") |
| `PUT /torrents/:id/files/priority` | manage | `{indexes, priority}` (0, 1, 6, 7; 0 never deletes data) |
| `GET /torrents/:id/trackers` | view | `{trackers: [{url, host, status, tier, num_*, msg}]}` (`url` = host without trackers) |
| `GET /torrents/:id/pieces` | view | `{piece_length, states}` (one digit per piece: 0 missing, 1 downloading, 2 have) |
| `GET /torrents/:id/metainfo` | trackers | the archived `.torrent` (exported and archived when missing) |
| `POST /torrents/start`, `/stop`, `/recheck`, `/reannounce`, `/toggle-sequential`, `/toggle-first-last` | manage | `{ids}` |
| `POST /torrents/category` | manage | `{ids, category}` (`""` clears; refused for automatic torrents) |
| `POST /torrents/tags` | manage | `{ids, add, remove}` |
| `POST /torrents/share-limits` | manage | `{ids, ratio_limit, seeding_time_limit, inactive_seeding_time_limit}` (-2 global, -1 unlimited, minutes) |
| `POST /torrents/delete` | delete | `{ids, delete_files, confirm}` (see safety rules) |
| `GET/POST/PUT /torrents/category-list`, `POST /torrents/category-list/delete` | view / manage | categories `{name, save_path}`, `{names}` |
| `GET/POST /torrents/tag-list`, `POST /torrents/tag-list/delete` | view / manage | `{tags}` |
| `GET /torrents/add-options` | add | `{storage_paths: [{id, name, read_only, path?, qbit_path?}], default_storage_path_id, categories, default_category, tags, modes: [{id, label, description, permission}]}` |
| `POST /torrents/inspect` | add | multipart `files` (repeated `.torrent`, 16 MiB each) and `magnets` (repeated or one per line), 50 items: `{items: [...]}` (below) |
| `POST /torrents/add` | add | `{items: [{token \| magnet, selected, storage_path_id, category, tags, mode, sequential_download, first_last_piece_prio}]}` -> `{results: [{token, magnet, ok, error, id, torrent_id, name}]}` |
| `GET/PUT /admin/torrents/settings` | integration | `{settings, status}`; PUT `{enabled, base_url, username, password?, clear_password, poll_interval_ms, default_category, default_storage_path_id, path_mappings}` (password omitted or empty = keep) |
| `POST /admin/torrents/settings/test` | integration | `{base_url, username, password}` (empty password = stored one) -> `{ok, error, version, webapi_version, default_save_path, categories}` |
| `GET/PATCH /admin/torrents/preferences` | client_settings | `{preferences, secret_keys, locked_keys}`; PATCH `{preferences: {key: value}}` (only known keys) |

**Inspect item**: `token` (the `.torrent` kept server side 30 minutes for the add, only usable
by the same user), `source` (`file`/`magnet`), `error`, `torrent_id`, hashes, `name`,
`version` (1, 2, 3 = hybrid), `has_metadata`, `total_size`, `piece_length`, `file_count`,
`private`, `tracker_host`, `comment`, `created_by`, `creation_date`, `files: [{index, path,
size?, first_piece, last_piece}]`, `already_in_client` + `existing_id`, `annotations:
{torrent: [...], files: {index: [...]}}`.

**Add flow** (`.torrent`): the torrent is uploaded **stopped** with the save path of the chosen
storage path (`QbitRoot`), the category, the tags, the Original content layout and
`autoTMM=false` (a missing category is created first, without a save path); GoonHub waits until qBittorrent lists it (20 s max), sets priority 0 on the
unselected files (other priorities from the start mode), then starts it unless the mode is
`stopped`, records its row (archive, who added it), runs the mode's `AfterAdd` and the
`OnUserAdd` hooks. A read-only storage path, an unmapped one, an unknown file index, an empty
selection or a duplicate are refused before anything reaches qBittorrent (the token stays
usable). **Magnets**: added running with the stop condition `MetadataReceived`; once
qBittorrent stopped it with the metadata, GoonHub starts it (mode `start`, every file) or
leaves it stopped for the user to pick the files (mode `stopped`). Custom modes and file
selections need the `.torrent`.

## Extension points

Features plug in without editing each other's files. Backend registrations happen in the
feature's constructor (it receives `*core.TorrentHooks` or `*core.TorrentIntegration`), and
the feature handler (or a hook-only service) is added as a parameter of
`provideTorrentRouteModules` in `internal/wire/wire.go`, which makes wire build it.

### Hooks (`core.TorrentHooks`, `core/torrent_hooks.go`)

```go
func NewTorrentLinkService(integration *core.TorrentIntegration, ...) *TorrentLinkService {
	s := &TorrentLinkService{...}
	h := integration.Hooks()
	h.OnTorrentCompleted(s.onCompleted)              // func(ctx, *LiveTorrent)
	h.OnFileCompleted(s.onFileCompleted)             // func(ctx, *LiveTorrent, qbittorrent.TorrentFile)
	h.AddInspectAnnotator(s)                         // InspectAnnotator
	h.AddSceneLinkLookup(s.torrentFilesOfScene)      // func(ctx, sceneID) ([]TorrentFileRef, error)
	h.AddBackgroundTask("torrent_link", s.run)       // func(ctx): runs while enabled
	return s
}
```

| Registration | Called |
|---|---|
| `OnTorrentAdded(fn(ctx, t))` | a torrent appears (also at the first sync for torrents GoonHub did not know; not again after a restart) |
| `OnTorrentRemoved(fn(ctx, t))` | it leaves qBittorrent (row kept) |
| `OnTorrentCompleted(fn(ctx, t))` | progress reaches 1 (not for torrents already complete when first seen) |
| `OnFileCompleted(fn(ctx, t, file))` | a file's progress reaches 1 between two file syncs |
| `OnStateChanged(fn(ctx, t, oldState))` | the state changes |
| `OnSync(fn(ctx, snapshot))` | after every poll (2 s): throttle your work |
| `OnUserAdd(fn(ctx, *TorrentUserAdd))` | a user added a torrent through GoonHub (sync, end of the request; magnets once their metadata arrived) |
| `AddInspectAnnotator(InspectAnnotator)` | per inspected torrent (Add dialog badges) |
| `RegisterAddMode(TorrentAddMode)` | adds a start mode to the Add dialog |
| `AddBackgroundTask(name, fn(ctx))` | goroutine started when the integration starts, ctx cancelled when it stops |
| `AddSceneLinkLookup(fn)` | `hooks.SceneLinks(ctx, sceneID)` asks every lookup (scene Source tab, deletion sync) |

Sync hooks run in order on one dispatcher goroutine (queue of 1024, back pressure on the sync
when full), panics recovered; keep them short and hand long work to your own bounded worker.
`*LiveTorrent` and `*TorrentSnapshot` are immutable: copy before changing. `LiveTorrent` has
`Info` (qBittorrent fields), `DBID`, `LocalSavePath`, `StoragePathID`, `Files` (nil until
fetched), `Complete()`, `Stopped()`.

### Inspect annotators (Add dialog badges)

```go
type InspectAnnotator interface {
	ID() string
	Annotate(ctx context.Context, in *core.InspectContext) error
}
// in.Meta (*torrentmeta.Torrent, nil for a magnet), in.Magnet, in.TorrentID, in.Access,
// in.AlreadyInClient, in.Snapshot, in.Mapper
in.AnnotateFile(index, core.TorrentAnnotation{Kind: "duplicate", Label: "In library", Tone: core.AnnotationWarning, SceneID: &id, Deselect: true})
in.AnnotateTorrent(core.TorrentAnnotation{...})
```

Tones: `info`, `success`, `warning`, `danger`. `Deselect` unticks the file by default. Check
`in.Access` before revealing a scene (`scenes:view`) or a path (`files:view_paths`). An
error is logged; the other annotators still run.

### Start modes

```go
hooks.RegisterAddMode(core.TorrentAddMode{
	ID: "images_first", Label: "Images first", Description: "...", Permission: core.PermTorrentsPreview,
	Apply:    func(ctx context.Context, plan *core.TorrentAddPlan) error { /* plan.Priorities[i] = 7; plan.Start */ },
	AfterAdd: func(ctx context.Context, c qbittorrent.Client, plan *core.TorrentAddPlan) error { ... },
})
```

`plan.Priorities` holds every file (0 = skip, from the user's selection); `Apply` runs before
anything is sent, `AfterAdd` once the torrent is in qBittorrent with its priorities (and
started when `plan.Start`). The dialog lists the modes the user may choose
(`GET /torrents/add-options`).

### Routes

```go
// handler/torrent_<feature>.go
func (h *TorrentLinkHandler) RegisterTorrentRoutes(r handler.TorrentRoutes) {
	r.Torrents.GET("/:id/library", r.Perm(core.PermTorrentsView), h.Library) // /api/v1/torrents/...
	r.Torrents.POST("/link/run", r.Perm(core.PermTorrentsLink), h.Run)
	r.Admin.PUT("/link-settings", r.Perm(core.PermTorrentsLink), h.Save)    // /api/v1/admin/torrents/...
}
// wire.go
func provideTorrentRouteModules(link *handler.TorrentLinkHandler) []handler.TorrentRouteModule {
	return []handler.TorrentRouteModule{link}
}
```

`r.Torrents` is behind the session and the enabled check; `r.Admin` only behind the session.
Use `:id` for a torrent id (gin refuses another param name at the same place); static
segments next to `:id` are fine. Scene routes can live under `r.Torrents` too
(`/torrents/scenes/:sceneId/source`).

### Services and data

- `TorrentIntegration`: `Client()` (or `ErrTorrentsDisabled`), `Snapshot()`, `Mapper()`,
  `Settings()`, `Status()`, `RequestSync()`, `RefreshFiles(torrentID)`, `Enabled()`.
- `TorrentService.Integration()`, `mapClientError` (same package), the safety helpers
  `refuseAutoTMM`, `setPrioritiesChunked`.
- `data.TorrentRepository` covers the foundation; a feature adds its queries in its own
  repository file and interface (`torrent_link_repository.go`...). `torrent_files.scene_id`,
  `link_method` (`path`, `pieces`, `pieces_root`, `oshash`, `manual`), `linked_at` are written
  by the link feature only (the sync never touches them).
- Events: publish `torrent:<feature>_*` with `EventBus.Publish` and list its fields in
  `handler/sse_filter.go` (else sent without data).

### Frontend

- `utils/torrentPages.ts`: sub-navigation of the torrent pages. Add one entry to
  `TORRENT_PAGES` (`{id, label, icon, to, permission?, order}`, e.g. `{id: 'health', label:
  'Health', icon: 'heroicons:heart', to: '/torrents/health', permission: 'torrents:health',
  order: 20}`), create `pages/torrents/<page>.vue` with `<TorrentsPageNav />` at its top (the
  nav shows once 2 pages are visible).
- `utils/torrentTabs.ts`: tabs of `/torrents/[id]` (`?tab=`). Add one entry to `TORRENT_TABS`
  (`{id, label, icon, permission?, order, component: () => import('~/components/torrents/tabs/X.vue')}`;
  Files 10, Info 20, Trackers 30); the component gets the prop `torrent: TorrentDetail` and
  emits `changed` to reload the page.
- `components/torrents/FileTree.vue`: scoped slot `#badges="{ file }"` per file row (`file` =
  `{index, path, size?, progress?, priority?}`; link status...); without the slot it shows the
  inspect annotations of the index. Badge colors: `annotationToneClasses(tone)`
  (`utils/torrentAnnotations.ts`). The Add dialog needs no frontend registry: annotations and
  start modes come from the server (`deselect: true` unticks a file).
- Settings: features add their own sections to `components/settings/Torrents.vue`, or a
  sub-tab to the `torrents` entry of `utils/settingsTabs.ts`.
- Live events: a feature `torrent:*` event must be added to `TORRENT_SSE_EVENTS`
  (`utils/torrentList.ts`) and to the list of `public/workers/sse-worker.js` to reach the
  page, then `onSSEEvent`.
- Nav: the Torrents entry is hidden while the integration is disabled through
  `NAV_FEATURE_PERMISSIONS` / `navPermissionCheck` (`utils/navRegistry.ts`) and the status of
  `stores/torrents.ts` (started in `header/LiveSources.vue`).
- `useApiTorrents()` errors carry `status` and `body.code` (`TORRENT_UNSAFE`,
  `TORRENTS_DISABLED`, `CONFIRM_REQUIRED`).

## Tracker index

Linked accounts on private trackers (gaytor.rent, gay-torrents.net), a local index of their
torrents searched with the smart search (or the trackers searched live), proxied pictures,
exclusion rules, proxies, and **Add** straight into the Add dialog: see `docs/TRACKER_INDEX.md`.

## Linking, adoption and import

The link feature (`core/torrent_link_*.go`, `core/scan_import.go`, `data/torrent_link_*.go`,
`handler/torrent_link.go`, migration 126) ties torrent files to scenes, keeps qBittorrent and
the library consistent, and never writes a media file: library files are only opened for
reading.

### Linking

A torrent file is linked to a scene (`torrent_files.scene_id`), with the method that found it
and the piece verification reached (`link_level`: `sampled`, `full`, or none):

| Method | How | Cost |
|---|---|---|
| `path` | the torrent file's GoonHub path (save path + name through the path mapper) is a scene's file or one of its copies (`scene_copies`), same size | queries only |
| `oshash` | the torrent's own local file is complete: its oshash (64 KiB head + tail + size) matches `scenes.file_hash` / `scene_copies.oshash` | 128 KiB read |
| `pieces` | library files of the same size (scenes and copies, trashed excluded, 8 candidates at most): SHA-1 of the pieces lying entirely inside the file (v1, hybrid) or the v2 piece layer, read from the candidate. Sampled = the first, the last and evenly spaced pieces (4); full = every such piece, plus the boundary pieces when the neighbouring files are available | 4 pieces, or the whole file |
| `pieces_root` | v2 and hybrid: BEP 52 merkle root of the whole file (full verification) | whole file |
| `manual` | linked by hand in the Library tab | none |

- **On sync** (`auto_link`, default on): the torrents whose files changed get a path pass (at
  most every 2 minutes per downloading torrent), on the link worker (one goroutine, queue of
  4096).
- **Find matches** (`POST /torrents/:id/link/run`, `deep` adds oshash and sampled pieces) and
  **verify** (`POST /torrents/:id/files/verify`, sampled or full; a mismatch clears the level and
  is reported, the link is kept) run on the link worker; the Library tab polls their state.
- **Backfill** (`POST /torrents/link/backfill`, Settings > Torrents > Library): every torrent
  still in qBittorrent with unlinked files, path first; `deep` adds oshash and sampled pieces.
  Resumable: linked files are skipped, and so are the files a deep pass found nothing for
  (`link_checked_at`) unless `recheck`. Disk reads are bounded to two files at a time (the
  library is on NFS). Progress by polling `GET /torrents/link/backfill`.
- The links are kept when the sync rewrites the file structure; a scene deleted for good sets
  `scene_id` to NULL but keeps `linked_path` (deletion sync).

### Add dialog

The `library` inspect annotator marks every file of a `.torrent`:

- `in_library` (success, `deselect: true`): a scene or copy at the exact place the file would
  be downloaded to (default storage path), or a library file of the same size whose sampled
  pieces match (20 s budget per torrent). `scene_id` and the title only with `scenes:view`, the
  path (`data.path`) only with `files:view_paths`; `data.method`, `data.level`, `data.is_copy`.
- `in_other_torrent` (info): a file of another known torrent with the same size and the same
  merkle root (or the same name when one is missing); `data.torrent_db_id`.
- `new` (info).

A torrent-level `library_summary` (`data.indexes`, `data.count`, `data.bytes` with
`files:view_size`) drives the "Skip files I already have" button of the dialog.

### Adoption ("Seed what I already have")

qBittorrent seeds files that already exist in the library instead of downloading them again,
without moving, renaming or rewriting any media file. Two entry points (`torrents:link`):

- the start mode `seed_existing` of the Add dialog (`.torrent` only): the selection becomes
  exactly the files found in the library (piece-verified or at their exact place);
- `POST /torrents/:id/adopt` on a torrent already in qBittorrent whose files are missing at
  their location (deleted duplicates...): `{dry_run, start, deselect_failed, deselect_missing}`
  (defaults false, true, true, true) -> the plan (`ok`, `applied`, `refusals`, `warnings`,
  `save_path` with `files:view_paths`, `files` with `rename` and `target`, `skipped`). The
  Library tab shows it first as a dry run.

How (`core/torrent_link_adopt.go`, `planTorrentAdoption`):

1. Each adopted file needs a library file verified by its pieces (sampled at least) or at its
   exact place, existing on disk, under a path mapped to qBittorrent.
2. Save path: a new torrent gets the root where every file already is with the torrent's own
   names (no rename), else the deepest directory holding every library file; an existing torrent
   keeps its save path (never moved): library files outside it are skipped.
3. The entries whose name differs are renamed **inside qBittorrent** (`renameFile`) to the
   library file's path relative to the save path (no `..`, no absolute path).
4. The torrent is (added) stopped, with only the adopted files wanted, then rechecked.
5. When the check ends, the adopted files that are not complete are deselected
   (`deselect_failed`), and the torrent is started only when every wanted file is complete. The
   adopted links get level `full` (qBittorrent hashed every piece of them). The outcome is in the
   Library tab (`adoption`: `checking`, `seeding`, `stopped`, `failed`; kept in memory).

Refused, with the reason: files under different storage paths or roots no single save path
covers, not under a mapped path, outside the save path of an existing torrent, not verified,
two entries pointing at the same file, an unrelated file at a renamed entry's location, a
running torrent (stop it first), automatic management, a separate download path, qBittorrent
appending `.!qB` to incomplete files.

**Why it is safe:**

- `renameFile` only renames on disk when the source file exists. GoonHub calls it only on the
  torrent's own entries while they have no data (a torrent it just added stopped, or an entry of
  a stopped torrent whose file is missing), and checks right before each call that nothing
  exists at the entry's current location (else it stops: a rename onto the library file would
  replace it). The library file is never the source of a rename.
- No download path (`useDownloadPath=false` on add, existing torrents using one are refused):
  qBittorrent would move the data on completion. No automatic management. Adoption is refused
  while `incomplete_files_ext` is on (qBittorrent would rename the library file to `.!qB`).
- A recheck only reads. GoonHub starts the torrent only when every wanted byte is there:
  libtorrent then has nothing to download and only reads (seeds).
- **Boundary pieces**: a v1 piece can span two files. When the neighbour of an adopted file is
  not available, that piece fails the check, so the adopted file is not 100%: it is deselected
  (or the torrent stays stopped without `deselect_failed`). Starting such a torrent by hand would
  download the piece and write its bytes into the existing file: GoonHub never does it. Pure v2
  and hybrid torrents align files on pieces (no shared piece).
- Checked against a real qBittorrent 5.2.3 (`core/torrent_link_qbittorrent_integration_test.go`):
  the files keep their size, mtime and content, nothing is downloaded, no file is created at
  the torrent's own paths; a file with a boundary piece ends deselected and the torrent stopped.

### Auto-import on completion

`OnFileCompleted` / `OnTorrentCompleted` (`auto_import`, default on; `import_extensions`, default
the scanner's video extensions) queue the completed wanted files; the import worker maps them
to GoonHub paths and calls `ScanService.ImportFiles`: a targeted import doing for these files
exactly what a scan does (known path left alone, same size and oshash as a live scene recorded as
its copy, else a new scene indexed and submitted with the `on_import` triggers; incomplete
downloads and files outside the storage paths skipped). It holds the scan lock (a scan cannot
start in the middle) and is retried every minute while a scan runs (30 attempts). The file is
then linked (`path`). Moved-file detection of the scan (a missing scene found again) is not
done by the targeted import.

### Metadata inheritance

Only for scenes the import **created** (never on existing scenes, never over user edits), from
`torrent_link_settings.inheritance`: the qBittorrent category and tags as tags (with an optional
prefix), tracker host rules (the host or a subdomain) giving tags and/or a studio (created when
missing), the comment as source URL when it is a plain `http(s)` URL, and the torrent name as
title (one video: the name without extension; several: `name - file title`) or as description
(`Torrent: name`, only when empty). Applied through the scene, tag and studio services (search
index kept up to date).

### Deletion sync

`MediaFileGuard` tells its listeners when a media file is removed (permanent delete, trash purge
worker, explorer delete, copy deleted by the copies triage or the duplicate resolution) and
`SceneService` / `ExplorerService` when a scene is trashed. The link service queues the linked
torrent files (by `linked_path`, and by scene for a trashed scene) in `torrent_deselect_queue`
according to `deletion_sync`: `off`, `deselect` (default: priority 0, so qBittorrent neither
re-downloads it nor errors) or `deselect_stop` (also stops the torrent when no wanted file is
left). Processed every 30 s and at once when something is queued, retried with a backoff while
qBittorrent is unreachable, dropped when the torrent left qBittorrent. Nothing is ever deleted
in qBittorrent. Restoring a scene from the trash does not select the file again.

### Scene Source tab

`GET /torrents/scenes/:id/source` (`torrents:view`): the torrents holding the scene's file and
copies (through `TorrentHooks.SceneLinks`), with the live state, ratio, seeding time, tracker
host, category, `in_client`, and per file the link method and level, priority and progress;
`uploaded` and sizes with `files:view_size`, `local_path` with `files:view_paths`. The watch page
shows the tab when the scene has torrents; start / stop through `POST /torrents/start|stop`
(`torrents:manage`).

### API (link)

| Route | Permission | |
|---|---|---|
| `GET /torrents/:id/library` | view | `{files: [{index, path, size?, progress, priority, scene_id, scene_title?, scene_trashed, link_method, link_level, linked_at, linked_path?, is_copy, checked_at}], summary: {file_count, linked, unlinked, verified_full}, task, adoption, has_metainfo}` |
| `POST /torrents/:id/link/run` | link | `{deep, recheck}` -> `{task}` |
| `POST /torrents/:id/files/verify` | link | `{indexes, level: sampled or full}` -> `{task}` |
| `POST /torrents/:id/files/link` | link | `{index, scene_id}` -> `{file}` |
| `POST /torrents/:id/files/unlink` | link | `{indexes}` -> `{unlinked}` |
| `POST /torrents/:id/adopt` | link | see Adoption |
| `GET/POST /torrents/link/backfill`, `POST /torrents/link/backfill/cancel` | link | `{running, deep, cancelled, started_at, finished_at, total_torrents, done_torrents, files_checked, linked: {path, pieces, pieces_root, oshash}, errors, last_error}`; POST `{deep, recheck}` |
| `GET /torrents/scenes/:id/source` | view | `{torrents: [...]}` |
| `GET/PUT /admin/torrents/link-settings` | link | `{auto_link, auto_import, import_extensions, deletion_sync, inheritance}` (+ `default_extensions`, `trackers` in the answer) |

Extension points used: `OnSync`, `OnStateChanged`, `OnFileCompleted`, `OnTorrentCompleted`,
`AddInspectAnnotator`, `RegisterAddMode` (a mode's `Apply` may now change `plan.SavePath`,
`plan.StoragePathID` and `plan.UseDownloadPath`), `AddSceneLinkLookup`, `AddBackgroundTask`
(`torrent_link`, `torrent_import`, `torrent_deselect`), `MediaFileGuard.AddListener`. Frontend:
`TORRENT_TABS` (Library, order 40), the Files tab badges, the Add dialog skip button,
`components/watch/Source.vue`, Settings > Torrents > Library (`components/settings/torrents/Library.vue`).
## Health, bulk actions, disk guard, throttling, notifications

The ops feature (migration 128, table `torrent_ops_settings`). Code:
`core/torrent_health_service.go` and `torrent_health_detectors.go` (checks),
`torrent_bulk_service.go`, `torrent_disk_service.go` (free space, pre-add check, auto-pick, disk
guard), `torrent_throttle_service.go`, `torrent_notify_service.go`, `torrent_webhooks.go`,
`torrent_ops_settings_service.go`, `data/torrent_ops_repository.go`, `handler/torrent_ops.go`;
frontend `pages/torrents/health.vue`, `components/torrents/health/*`,
`components/torrents/list/BulkBar.vue` (+ `BulkShareLimits.vue`, `DeleteModal.vue`),
`components/torrents/add/DiskSpace.vue`, `components/torrents/Toasts.vue`
(`stores/torrentToasts.ts`), `components/settings/torrents/Operations.vue`,
`composables/api/useApiTorrentOps.ts`, `types/torrentOps.ts`, `utils/torrentHealth.ts`.

Nothing here deletes, moves or renames a file: the checks only list directories, the repairs
are qBittorrent actions (priority 0, stop, recheck, reannounce) or a library scan, the orphan
files are listed only.

### Settings (Settings > Torrents > Operations, `torrents:policies`)

One JSON object (`core.TorrentOpsConfig`, a missing key keeps its default):

| Key | Default | |
|---|---|---|
| `health_interval_minutes` | 60 | background check (0 = only from the Health page) |
| `health_concurrency` | 4 | directories listed at once (NFS friendly) |
| `stall_minutes` | 60 | a download without progress for this long is "stalled" |
| `orphan_interval_hours`, `orphan_max_entries` | 24, 300000 | orphan scan at most this often (0 = on demand), stopped after this many entries (marked partial) |
| `disk_reserve_gib` | 50 | kept free on every mapped storage path |
| `disk_refuse_add` | false | refuse an add whose selected files do not fit (free - reserve); else the Add dialog warns |
| `disk_auto_pick` | false | a torrent added without a storage path goes to the writable mapped one with the most free space |
| `disk_guard_enabled` | **false** | the disk guard (below) |
| `disk_guard_stop_below_gib`, `disk_guard_resume_above_gib`, `disk_guard_interval_seconds` | 20, 40, 60 | thresholds (resume must be above stop: hysteresis) and round interval |
| `throttle_enabled` | **false** | stream-aware throttling (below) |
| `throttle_alt_dl_kib`, `throttle_alt_up_kib` | 10240, 5120 | qBittorrent's alternative limits (KiB/s, 0 = unlimited), written to its preferences (`alt_dl_limit`, `alt_up_limit`, in bytes/s; qBittorrent stores KiB) on save while the throttling is on |
| `throttle_idle_seconds` | 120 | back to the normal limits after this long without streams |
| `notify_completed`, `notify_imported`, `notify_error`, `notify_disk_guard` | true | live toasts |

### Health (Torrents > Health, `torrents:health`)

`TorrentHealthService` runs as a background task (`AddBackgroundTask("torrent_health")`): a first
check 2 minutes after the integration starts (the sync has fetched the file lists by then),
then every `health_interval_minutes`, and on demand (`POST /torrents/health/run`). One check at
a time; the result is kept in memory, and `torrent:health` is published when a check starts
(`running`) and ends (`counts`).

| Kind | Detected from |
|---|---|
| `errored` | state `error` or `missingFiles` |
| `missing_files` | selected (priority > 0) files at progress 1 whose local path (mapping) is missing: one `os.ReadDir` per directory (no stat per file, `health_concurrency` at a time). An unreadable directory is skipped, and the files of a mapped save root that cannot be listed or is empty (unmounted share) are not checked (an error is shown instead) |
| `not_imported` | the same files present on disk, videos (`isVideoExtension`), without `torrent_files.scene_id` and whose path is neither a scene (`scenes.stored_path`, not deleted) nor a copy (`scene_copies`) |
| `stalled` | downloading states (`downloading`, `stalledDL`, `forcedDL`, `metaDL`) whose `completed`/`progress` did not change for `stall_minutes` (tracked in memory from `OnSync` every 30 s; a restart starts the clocks again) |
| `unmapped` | the save path is under no mapping (`StoragePathID` nil) |
| `auto_tmm` | automatic management mode (information only: GoonHub never changes it) |
| `orphans` | files under the local roots of the mappings that belong to no torrent of qBittorrent (any file, selected or not; `name.!qB` partial files count as their torrent file), `filepath.WalkDir`, bounded by `orphan_max_entries`, cached until the next orphan scan; listed only |

File lists come from the live snapshot (`LiveTorrent.Files`) or, before the sync fetched them,
the stored `torrent_files` rows (the link columns are only read).

**Repairs** (`POST /torrents/health/repair {action, kind, keys | all}`, per-item results, only
on items of the last check: a stale key answers `409`):

| Action | Kinds | Effect |
|---|---|---|
| `deselect_missing` | `missing_files` | priority 0 on those files (`setPrioritiesChunked`): qBittorrent stops expecting them; the items leave the list |
| `stop`, `recheck`, `reannounce` | torrent kinds | qBittorrent action on the torrents of the items, 200 hashes per call |
| `import` | `not_imported` | the importer: by default a library scan (`ScanService.StartScan`, which imports every new file; `409` while a scan runs). The link feature can plug a targeted import with `TorrentHealthService.SetImporter(func(ctx, paths) error)` |

`orphans` and `auto_tmm` have no repair.

### Bulk actions (`POST /torrents/bulk`)

The bulk bar of the list sends `{action, ids, category?, tags?, share_limits?, delete_files?,
confirm?, expected_count?}` and shows the per-torrent results (`{id, name, ok, error}` in the
order of the request, with `succeeded` and `failed`). Actions: `start`, `stop`, `recheck`,
`reannounce`, `set_category`, `add_tags`, `remove_tags`, `share_limits` (`torrents:manage`),
`remove` (`torrents:delete`, files kept). "Select all N matching" sends the ids of every
torrent matching the list filters (5000 at most). Torrents missing from qBittorrent fail
alone, a category change is refused per torrent in automatic mode, the others go to
qBittorrent in chunks of 200 hashes. **Remove with files** needs `torrents:delete_files`,
`confirm: true` and `expected_count` equal to the number of ids (the dialog asks to type
`DELETE <count>` and shows the total size); a torrent whose data is not under a writable
mapped storage path fails alone (`TORRENT_UNSAFE`). The single-action endpoints of the
foundation stay.

### Disk space and disk guard (`TorrentDiskService`)

- Free space: `statfs` on each mapped storage path (cached 10 s): `GET /torrents/disk`
  (`torrents:add`, `torrents:health` or `torrents:policies`), the Health page and the Add
  dialog (`components/torrents/add/DiskSpace.vue`: free space of the target against the
  selected size, "Most free space" when auto-pick is on, which sends no storage path).
- Inspect annotator `disk_space`: a torrent-level badge with the free space of the default
  target, warning (danger when refusing) when the whole torrent does not fit.
- Pre-add check (`TorrentHooks.AddPreAddCheck`): refuses a `.torrent` whose selected files do
  not fit when `disk_refuse_add`. Magnets are not checked (size unknown).
- Auto-pick (`TorrentHooks.SetStoragePathPicker`): used by the add flow when the item has no
  `storage_path_id`, before the default of the settings.
- **Disk guard** (background task, every `disk_guard_interval_seconds`, off by default): for
  each mapped storage path whose free space is below `disk_guard_stop_below_gib`, the
  incomplete torrents of that path in a downloading state (`downloading`, `stalledDL`,
  `forcedDL`, `queuedDL`, `metaDL`, `allocating`) are tagged `goonhub:disk-guard` (first), then
  stopped; above `disk_guard_resume_above_gib`, the stopped torrents carrying the tag are
  started and untagged (a tagged torrent already running again is only untagged). Between the
  thresholds nothing changes. Seeding, user-stopped and untagged torrents are never touched.
  The tag is the record (it survives restarts). `POST /torrents/disk/release
  {storage_path_id?}` (`torrents:policies`, "Start them" on the Health page) starts them
  whatever the space. Event `torrent:disk_guard` `{action: stopped|resumed, storage_path_id,
  storage_name, free, count, names (5)}`.

### Stream-aware throttling (`TorrentThrottleService`)

Every 5 s (background task) it reads the stream limiter
(`streaming.StreamLimiter.StreamActivity()`: logical streams being served and the time of the
last stream request; every video request of `/scenes/:id/stream` and of share links goes
through it). Streaming = a stream now, or a request within `throttle_idle_seconds`. State
machine (`decideThrottle`):

- streams start, alternative limits off: GoonHub turns them on
  (`transfer/toggleSpeedLimitsMode`) and records it (`throttle_engaged`, so that a restart
  can still undo it);
- no stream for the idle delay and GoonHub turned them on: off again;
- limits already on when the streams start (the user): left alone, never turned off;
- turned off by hand while GoonHub had them on: respected until the streams stop;
- qBittorrent's own scheduler on (`scheduler_enabled`, read every minute): GoonHub does
  nothing and forgets its change (the settings page says so);
- throttling turned off while engaged: turned off.

Nothing is requested from qBittorrent while idle. Status in `GET /admin/torrents/ops-settings`
(`throttle`: engaged, suppressed, alt_on, scheduler_enabled, active_streams); event
`torrent:throttle {engaged}`.

### Notifications

Live events (`torrents:view`, fields in `handler/sse_filter.go`): `torrent:completed`
(foundation), `torrent:error {id, torrent_id, name, state}` (a torrent entered `error` or
`missingFiles`, from `OnStateChanged`), `torrent:imported {id, torrent_id, name, count,
scene_id, title}` (scenes added by a scan whose path is a file of a torrent, gathered per
torrent over 3 s), `torrent:disk_guard`. The header starts the toasts
(`stores/torrentToasts.ts`, bottom left) for `torrents:view` holders while the integration is
on, following the `notify_*` settings (`GET /torrents/notifications`). Discord webhooks:
`torrents.completed`, `torrents.error` (digests) and `torrents.disk_guard`, in the "Torrents"
category of the catalog (`docs/WEBHOOKS.md`).

### API

| Route | Permission | |
|---|---|---|
| `GET /torrents/health` | health | `{running, checked_at, duration_ms, errors, counts: {kind: n}, missing_torrents, orphans: {scanned_at, duration_ms, entries, truncated, size?}, interval_minutes, stall_minutes, orphan_interval_hours, disk}` |
| `GET /torrents/health/items?kind=&q=&offset=&limit=` | health | `{items: [{key, kind, id, torrent_id, name, state, file_index?, file, detail, since?, scene_id? (an orphan that is a scene), size? (files:view_size), local_path? (files:view_paths)}], total}` (100 per page, 500 max); `orphans` needs `files:view_paths` |
| `POST /torrents/health/run` | health | `{orphans}` queues a check (`{queued}`) |
| `POST /torrents/health/repair` | health | `{action, kind, keys, all}` -> `{results: [{key, ok, error}], succeeded, failed}` |
| `POST /torrents/bulk` | manage or delete (then checked per action) | see above |
| `GET /torrents/disk` | add, health or policies | `{paths: [{storage_path_id, name, read_only, free, total, reserve, error, low_space, guard_stopped}], auto_pick, suggested_storage_path_id, refuse_add, reserve, guard_*}` |
| `POST /torrents/disk/release` | policies | `{storage_path_id?}` -> `{started}` |
| `GET /torrents/notifications` | view | `{completed, imported, error, disk_guard}` |
| `GET/PUT /admin/torrents/ops-settings` | policies | `{settings, defaults, throttle, warning?}`; PUT takes the settings object (missing keys keep their current value); `warning` when the alternative limits could not be written to qBittorrent |

### Extension points added

- `TorrentHooks.AddPreAddCheck(fn(ctx, *TorrentAddPlan) error)`: refuse an add before
  anything is sent (after the start mode's `Apply`).
- `TorrentHooks.SetStoragePathPicker(fn(ctx) (uint, bool))`: storage path of an add without
  one (a single picker: the disk service).
- `TorrentHealthService.SetImporter(TorrentImporter)`: the "Import" repair.
- `streaming.StreamLimiter.StreamActivity()`: stream activity for other consumers.
## Seeding policies, trackers and RSS

Seed feature (migration 129): a seeding rotation driven by per-tracker policies, a tracker
dashboard with a daily history, a Seeding tab on every torrent, and the RSS feeds and
auto-download rules of qBittorrent with "follow a performer".

| Layer | Files |
|---|---|
| Storage | migration 129, `data/torrent_seed_models.go`, `data/torrent_seed_repository.go` (`TorrentSeedRepository`, `TorrentRSSFollowRepository`; `docs/DATABASE.md`) |
| Planner (pure) | `core/torrent_seed_planner.go` (`PlanSeeding`) |
| Services | `core/torrent_seed_service.go` (settings, policies, runs, per-torrent view, dashboard, background tasks), `core/torrent_tracker_stats.go` (aggregation, tracker messages, redaction), `core/torrent_rss_service.go`, `core/torrent_rss_match.go` (qBittorrent rule syntax, follow expressions) |
| API | `handler/torrent_seed.go`, `handler/torrent_rss.go` (route modules) |
| Frontend | `pages/torrents/trackers.vue`, `pages/torrents/rss.vue`, `components/torrents/trackers/*`, `components/torrents/rss/*`, `components/torrents/tabs/Seeding.vue` (+ `tabs/seeding/*`), `components/settings/torrents/Seeding.vue` (+ `seeding/*`), `utils/torrentSeeding.ts`, `types/torrentSeeding.ts`, `types/torrentRss.ts`, `useApiTorrentSeeding`, `useApiTorrentRss` |

### Seeding rotation

The client cannot seed every torrent at once (SOCKS5 proxy, no incoming port, qBittorrent
"max active uploads"), so the rotation keeps the torrents that need it most seeding within the
caps. **Off by default** (Settings > Torrents > Seeding). Every `interval_seconds` while it is
on (and on "Run now"), `PlanSeeding` computes the plan from the live snapshot, the per-torrent
states and the policies, then the service applies it.

**Safety.** The rotation only calls `torrents/start`, `torrents/stop`, `torrents/addTags` and
`torrents/removeTags` (removing the tag when a torrent is excluded). It never deletes, moves,
rechecks nor changes a file priority; it never touches a torrent whose progress is below 1;
it only stops torrents carrying its tag (`managed_tag`, `goonhub:seeding` by default), never a
torrent started by hand, an excluded one, one in error. A torrent it starts gets the tag (the
tag is the source of truth: tag a running torrent by hand to hand it over).

**Policies** (`torrent_seeding_policies`): one per tracker host plus the default one (host
`''`). The tracker host of a torrent is the main tracker of its archived `.torrent`, else its
current tracker, else the first tracker URL listed for it by `sync/maindata`. Fields: rotation
on/off for the tracker, minimum seeding time (hit-and-run rule), target ratio, maximum seeding
time (stop once the minimum and the ratio are met), per-tracker cap, keep seeding the torrents
that met their targets on free slots, idle rotation and cooldown, priority criteria, excluded
categories and tags.

**Planner rules** (table-driven tests in `torrent_seed_planner_test.go`):

1. Downloading torrents are ignored (not counted). Every running complete torrent counts
   against the global cap and its tracker's cap, managed or not.
2. Fixed (never changed): excluded by the user, in error (`error`, `missingFiles`), manual
   override, excluded category or tag, rotation off for the tracker, running without the tag
   (started by hand).
3. **Manual overrides**: a managed torrent stopped while the rotation's last action was a start
   (or running after a stop) gets `override = stopped` (`started`) once 2 minutes passed (the
   sync needs a moment). It is never started (stopped) again until the user clicks "Let the
   rotation manage it again" (Seeding tab), which clears it. qBittorrent stopping a torrent on
   its own share limit also counts as a manual stop.
4. Pinned torrents always seed (started above the caps, counted).
5. Managed running torrents with missing files or unregistered at the tracker, past the
   maximum seeding time, or that met their targets when the policy does not keep them, are
   stopped.
6. Candidates (complete, stopped or managed running) are grouped: **below the minimum seeding
   time** (hit-and-run protection), then **below the target ratio**, then **targets met**.
   Inside a group the running ones come first (a running torrent is only displaced by a
   torrent of a better group, never swapped for one of its own group), then the policy's
   criteria: `hnr` (furthest from the minimum first), `ratio` (lowest), `leechers` (most, from
   the scrape), `seeders` (fewest), `oldest`, `newest`, `recent_activity`, `smallest`,
   `largest`, then the hash (stable). Groups are filled round robin across trackers within
   the global and per-tracker caps.
7. A torrent the rotation started stays at least `min_active_minutes`. A managed running
   torrent past its minimum seeding time without upload for `idle_minutes` is rotated out and
   not started again for `cooldown_minutes` (so that the slots try other torrents).
8. At most `max_changes_per_run` stops (ineligible first, then the lowest priority) and starts
   (by priority) per run, and never above the caps.

Before starting a torrent, its wanted files are checked on disk through the path mappings
(cached 6 h); missing ones are excluded (`missing_files`) and the plan computed again. Tracker
messages of the running torrents are read every `tracker_check_minutes` (4 requests at a
time); an "unregistered" message (`unregistered`, `torrent not found`, `infohash not found`,
`trumped`...) excludes the torrent. Each action is written to `torrent_seeding_log`
(retention `log_retention_days`, 20000 rows at most).

### Tracker dashboard

`/torrents/trackers` (`torrents:view`): per tracker host, the torrents, complete, seeding now,
stopped, downloading and managed counts, the ratio (uploaded / downloaded) and the average
ratio, total size, uploaded and downloaded (`files:view_size`), seeding time average, median
and how many are past the minimum, the **hit-and-run risk** (complete, below the minimum of
their policy, not seeding; most time left first), the **issues** (unregistered, tracker
errors, errored torrents, missing files) with the tracker message (announce URLs and
passkey-like tokens removed), and the announce URLs (`torrents:trackers` only). The history
chart reads `torrent_tracker_snapshots` (one row per host and day, rewritten every hour,
retention `snapshot_retention_days`): ratio, uploaded, seeding, hit-and-run risk, torrents.

### Seeding tab

`?tab=seeding` of a torrent: the policy of its tracker, seeding time against the minimum (and
the maximum), ratio against the target, the rotation's decision for it now (reason, group,
rank on its tracker, next action), the tracker message, Pin / Exclude / re-enable
(`torrents:policies`), the per-torrent share limits (`torrents:manage`), its log.

### RSS

`/torrents/rss` (`torrents:rss`). Feed URLs (passkeys) are only returned by these routes; the
download URL of an article never leaves the server (articles are referred to by feed path and
id), article links are redacted (`redactURL`), and no URL is logged nor put in an error.

- **Feeds**: add (a name is required so that the URL never becomes the feed's name), remove,
  refresh, articles. "Add" on an article downloads its `.torrent` server side (16 MiB max,
  30 s) and opens the Add dialog with the inspected torrent (`AddModal` prop
  `initialItems`); a magnet is inspected as such. If GoonHub cannot download it (the tracker
  only answers through the client's proxy), "Send to qBittorrent" hands the URL to
  qBittorrent, which adds the torrent **stopped** with the default storage path's save path.
- **Rules**: must contain / must not contain / regex / episode filter / smart filter / feeds /
  ignore days / category / storage path / add stopped. Saved with `torrentParams` (`save_path`
  = the qBittorrent root of the chosen writable mapped storage path, `use_auto_tmm: false`,
  `content_layout: Original`, `stopped`) plus the legacy fields; unknown fields of an existing
  rule are kept. The editor previews the matching articles with GoonHub's evaluation of
  qBittorrent's syntax (wildcards: words all present, `|` alternatives, `*` `?` `[...]`;
  regex: one case-insensitive expression; RE2, so PCRE-only constructs cannot be previewed;
  the episode filter is not previewed); "Matches" shows qBittorrent's own
  `rss/matchingArticles` of a saved rule.
- **Follow a performer** (`torrent_rss_follows`, button "Follow on RSS" on the actor page, or
  the picker of the RSS page): a regex rule matching the actor's name and aliases (3 letters
  at least) as whole words, any separator between the words (`Jane Doe`, `Jane.Doe`,
  `JaneDoe`, `Jane_Doe`), every regex metacharacter escaped, built without lookarounds so the
  same expression runs in qBittorrent (PCRE) and in the preview (RE2)
  (`BuildFollowExpression`). Every 10 minutes (and when the RSS page opens) the follows whose
  actor's names changed get their "must contain" rebuilt (the other settings of the rule are
  kept, the rule name stays). A rule removed in qBittorrent is reported (`sync_error`), not
  recreated. Removing the rule removes the follow; unfollowing removes the rule unless
  `keep_rule=true`.

### Settings

Settings > Torrents > Seeding (`torrents:policies`): rotation switch, cap, interval, minimum
active time, changes per run, tag, tracker message interval, retentions; the policies; the dry
run ("What the rotation would do now": per-tracker counts, the starts, stops and overrides
with their reasons) and "Run now" (applies even while the switch is off, after a
confirmation); the activity log.

### API (seed feature)

| Route | Permission | |
|---|---|---|
| `GET /torrents/trackers?days=90` | view | `{trackers, history, tracker_checked_at, synced_at, snapshot_retention_days, rotation_enabled, can_see_tracker_urls}` |
| `GET /torrents/seeding/preview` | policies | `{summary, plan: {start, stop, overrides, trackers, cap, active_now, active_after}}` (dry run) |
| `POST /torrents/seeding/run` | policies | same, applied |
| `GET /torrents/seeding/log?limit&offset&torrent_id` | view | `{entries, total}` |
| `GET /torrents/:id/seeding` | view | policy, seeding time / minimum / maximum, ratio / target, `state`, `decision`, `tracker_message`, `share_limits`, `log` |
| `PUT /torrents/:id/seeding` | policies | `{pinned?, excluded?, re_enable?}` |
| `GET/PUT /admin/torrents/seeding` | policies | `{settings, policies, criteria, last_run, trackers}` |
| `POST /admin/torrents/seeding/policies`, `PUT/DELETE .../policies/:id` | policies | policy fields (the default one cannot be deleted) |
| `GET /torrents/rss` | rss | `{feeds, rules, follows, options}` |
| `GET /torrents/rss/articles?feed=&limit=` | rss | `{feeds: [{..., articles}]}` |
| `POST /torrents/rss/feeds`, `/feeds/remove`, `/feeds/refresh` | rss | `{url, path}`, `{path}`, `{path}` (`""` = every feed) |
| `POST /torrents/rss/articles/inspect` | rss + add | `{feed, article_id}` -> `{items}` (inspect items with tokens) |
| `POST /torrents/rss/articles/add` | rss + add | `{feed, article_id, storage_path_id, category}` (qBittorrent downloads it, added stopped) |
| `GET/PUT /torrents/rss/rules`, `POST /rules/remove`, `POST /rules/preview`, `GET /rules/matching?name=` | rss | rules |
| `GET /torrents/rss/follows[?actor_id=]`, `POST /follows`, `POST /follows/sync`, `DELETE /follows/:id[?keep_rule=true]` | rss | follows |

Background tasks (`AddBackgroundTask`, while the integration is enabled): `torrent_seeding`
(rotation loop), `torrent_tracker_stats` (tracker messages, hourly snapshot, daily purge),
`torrent_rss_follows` (follow sync).

## Previews

Many torrents carry images (`thumbs/`, `thumbnails/`, `screens`, contact sheets...) that tell
what the videos are. The preview feature (`torrents:preview`) downloads those first, shows them
in a gallery, lets the user tick the videos to download from there, and "peeks" at a video that
is not downloaded (its beginning, plus its end when needed, then a few frames). Settings in
**Settings > Torrents > Previews** (`torrents:integration`).

| Layer | Files |
|---|---|
| Storage | migration 127: `torrent_preview_settings`, `torrent_preview_states`, `torrent_peeks` (`docs/DATABASE.md`); `data/torrent_preview_models.go`, `torrent_preview_repository.go` |
| Service | `core/torrent_preview_service.go` (images first, gallery, image serving, settings), `torrent_peek_service.go` (peeks, worker), `torrent_preview_plan.go` (priority planning, piece ranges), `torrent_preview_classify.go` (images, videos, folder kinds, image to video matching), `torrent_preview_cache.go`, `torrent_preview_media.go` (ffmpeg) |
| API | `handler/torrent_preview.go` (a `TorrentRouteModule`) |
| Frontend | `components/torrents/tabs/Previews.vue`, `components/torrents/preview/*`, `pages/torrents/gallery/[id].vue`, `components/settings/torrents/Previews.vue`, `composables/api/useApiTorrentPreview.ts`, `useTorrentPreviewSummary.ts`, `useTorrentPeeks.ts`, `utils/torrentPreview.ts`, `types/torrentPreview.ts` |

### Images first

- **Add dialog**: the start mode "Preview first (images only)" (`images_first`, registered with
  `RegisterAddMode`, needs `torrents:preview`) adds the torrent with every image at priority 7
  and everything else at 0, started. The files ticked in the dialog are remembered
  (`wanted_indexes`). Refused for a torrent without image (and for magnets, like every custom
  mode).
- **Existing torrent**: "Fetch previews" (`POST /torrents/:id/preview/start`) raises the images
  not downloaded yet to 7 and leaves every other file alone; their previous priority is saved
  (`saved_priorities`), and a stopped torrent is started (`was_stopped`).
- **Done previewing** (`POST /torrents/:id/preview/done`): without a selection the saved
  priorities come back (add mode: the Add dialog selection is applied); with `selected` (the
  files ticked in the gallery) every selected file is wanted (its own priority, else normal)
  and the others skipped. A selection needs `torrents:manage`, or being the user who added the
  torrent in images first mode. The torrent keeps running when a wanted file is incomplete,
  else a torrent the preview started is stopped again. A peek running on a file changed by
  Done sets it to the new priority when it finishes.
- Everything is recorded **before** qBittorrent is changed, so a restart in between still
  restores. Skipping a file (priority 0) never deletes its data.

### Gallery

The Previews tab of a torrent (and the same view on its own page, `/torrents/gallery/:id`,
opened from the thumbnails icon of the list rows, which shows `downloaded/total` images) lists
the image folders, contact sheets first, then thumbnails / pictures folders, then the others
(name heuristics), images in natural order, the first 48 of a folder then "Show all". Only the
**complete** images are shown (placeholders with the progress for the others); a lightbox
browses them (arrow keys, buttons, swipe; Escape closes). An image (or a folder) named after a
video ("Scene 12.mp4" and `thumbs/Scene 12_contact.jpg`, `Scene 12/001.jpg`; every image when
the torrent has one video) offers "Select <video>", which ticks it; the ticked files are applied
by "Done previewing" (or as file priorities when no session runs, `torrents:manage`).

**Image endpoint** `GET /torrents/:id/preview/images/:index?size=thumb|large`: only a file of
that torrent, by index (never a path), only an image extension of the settings (never a video
extension), only once completely downloaded, resolved through the path mappings (the download
path first for an incomplete torrent using one); a name with `..`, absolute or with a drive
letter is refused, the resolved path (symlinks followed) must stay inside its storage path and
be a regular file. The image is resized with ffmpeg to WebP (360 px or 1600 px, never
upscaled, first frame of an animation) once, then served from the cache. Relative file names
are shown to `torrents:preview` holders like in the Files tab; sizes need `files:view_size`;
local paths are never returned.

**Cache**: `qbittorrent.preview_cache_dir` (`GOONHUB_QBITTORRENT_PREVIEW_CACHE_DIR`, default
`./data/torrent-previews`, GoonHub data only, never a media directory): `img/` the resized
images, keyed by torrent, file, size, modification time and variant, bounded by
`cache_max_mib` (least recently used first out, down to 90% of the bound, only `img/` entries);
`peek/<torrent>/<file>/` the frames of the peeks, removed with their peek. Concurrent requests
of one image share one ffmpeg run; 4 runs at most.

### Video peeks

qBittorrent has no piece selection API, so a peek (`POST /torrents/:id/preview/peeks/:index`,
videos only) works with what it has:

1. **queued**: at most `max_concurrent_peeks` peeks download or extract at once.
2. **downloading**: the file goes to priority 6 (High, not 7: libtorrent picks top priority
   pieces before the sequential order, so a file at 7 arrives almost whole before its
   beginning), first/last piece priority is turned on (and turned off and on again a second
   later: libtorrent applies a file priority change asynchronously, which resets the piece
   priorities qBittorrent sets), the torrent is started. For the MP4 family (mp4, m4v, mov,
   3gp, f4v: their index may be at the end) the end comes first with sequential download off
   (the first/last pieces are picked first), then the beginning with sequential download on;
   other containers only need their beginning. The worker reads `torrents/pieceStates` every
   2 s until the pieces covering the first `peek_head_mib` MiB and the last pieces
   (`peek_tail_mib`, capped to qBittorrent's 1% first/last pieces so the peek never waits for
   the whole file) are there, then sets the file back to its priority before the peek (0 when
   the user had not selected it). Offsets come from the archived `.torrent` (multi-file
   torrents, padding included), else from the live piece range.
3. **extracting**: ffmpeg reads the partial file (duration from the container) and extracts
   `peek_frames` frames spread over the downloaded beginning (assuming a constant bitrate).
4. **ready** (frames in the cache, shown as a strip in the Previews tab and as a badge with the
   first frame in the Files tab) or **failed** (timeout after `peek_timeout_minutes`, torrent
   removed, no readable frame: "the video may need more data").

When no peek runs on a torrent any more (and no images session), sequential download and
first/last piece priority get back the values they had before the peeks
(`sequential_before`, `first_last_before`) and a torrent a preview started is stopped again
unless the user wants an incomplete file. A peek can be cancelled (priority set back) or
cleared (`DELETE .../peeks/:index`, frames removed, data kept). Measured with a local seed
(`TestTorrentPreviewRealQBittorrentPeekWithSeed`): a 24 MiB MP4 peeked with 1 MiB + 1 MiB
stops at about 15% downloaded. In a busy swarm, or when other files of the torrent are
wanted and earlier in the sequential order, a peek downloads more before its pieces arrive.

**The partial file stays on disk.** qBittorrent does not delete the data of a skipped file;
the scanner guard keeps it out of the library (its progress is below 1). **Discard peek data**
(`POST .../peeks/:index/discard` with `confirm: true`, confirmation dialog naming the file) is
the only deletion of this feature, an explicit user action: refused unless the peek is
finished, the file incomplete, **not selected** (priority 0), **not linked to a scene**, and
under a mapped **writable** storage path (`409 TORRENT_UNSAFE` otherwise). GoonHub deletes that
one file, then asks qBittorrent to recheck the torrent (the pieces it had are gone; a recheck
of a large torrent reads all its data). Nothing else is ever deleted.

### Previews API

| Route | Permission | |
|---|---|---|
| `GET /torrents/preview-summary` | preview | `{torrents: {id: {images, complete}}}` (torrents with images, from `torrent_files`) |
| `GET /torrents/:id/preview` | preview | `{torrent_id, live, session: {active, mode, user_id, started_at, can_apply_selection}, images: {total, complete, wanted, size?, done?}, folders: [{path, kind, complete, video_index?, images: [{index, name, complete, progress, priority, video_index?, size?}]}], videos: [{index, path, progress, priority, scene_id?, image_count, peek?, discardable, size?}], selection, active}` |
| `POST /torrents/:id/preview/start` | preview | Fetch previews (the view) |
| `POST /torrents/:id/preview/done` | preview (+ manage for `selected`) | `{selected?}` (the view) |
| `GET /torrents/:id/preview/images/:index?size=thumb\|large` | preview | WebP |
| `GET /torrents/:id/preview/peeks` | preview | `{peeks: {index: {status, error, frames, head_bytes, tail_bytes, progress, started_at, finished_at, updated_at}}}` |
| `POST /torrents/:id/preview/peeks/:index` | preview | queue a peek (409 when one runs) |
| `DELETE /torrents/:id/preview/peeks/:index` | preview | cancel or clear (data kept) |
| `GET /torrents/:id/preview/peeks/:index/frames/:n` | preview | WebP frame of a ready peek |
| `POST /torrents/:id/preview/peeks/:index/discard` | preview | `{confirm: true}`: delete the partial file (see above) |
| `GET /admin/torrents/preview-settings` | integration or preview | settings + `cache_bytes` |
| `PUT /admin/torrents/preview-settings` | integration | `{peek_head_mib, peek_tail_mib, peek_frames, max_concurrent_peeks, peek_timeout_minutes, cache_max_mib, image_extensions}` |

The page refreshes itself every 3 s while something downloads for the preview (no live event).
Tests: `core/torrent_preview_*_test.go`, `torrent_peek_service_test.go` (fake qBittorrent),
`torrent_preview_qbittorrent_integration_test.go` (real qBittorrent: images first; the peek
with a second qBittorrent seeding, `GOONHUB_TEST_QBITTORRENT_SEED_URL` and
`GOONHUB_TEST_QBITTORRENT_SEED_DATA_DIR`: start a second container with
`scripts/qbittorrent-it.sh start gh-it-qbt-<wt>-seed <dir>` and mount its directory in the test
container), `data/torrent_preview_repository_integration_test.go`, migration test,
`web/tests/torrentPreview.test.ts`.

## Load on qBittorrent

qBittorrent serves its WebAPI on its **main thread**. With a few thousand torrents
(production: 1751 torrents, ~150k files, data on NFS), a `sync/maindata`, the files of a large
torrent or `rss/items` with the articles cost it seconds, and concurrent requests only queue up
there: every answer gets slower (even `app/version`), and a background job that keeps asking
can saturate it for good. GoonHub therefore stays gentle with it, keeps the pages fast when it
is slow, and still converges.

### Request limiter (`qbittorrent.Limiter`, `LimitedClient`)

- Every request of the integration goes through one limiter per client
  (`TorrentIntegration.Reload` wraps the client: `qbittorrent.NewLimitedClient`): at most
  **2 requests in flight** (`DefaultMaxInFlight`), of which the background uses **at most 1**:
  one slot always stays for the user. Waiting requests are served by priority (user first),
  FIFO within a priority.
- **Priority**: background by default (sync worker, backfill, feature workers); the torrent
  routes mark their requests as user facing (`handler.InteractiveQBittorrent` on
  `/torrents/*` and `/admin/torrents/*`, i.e. `qbittorrent.Interactive(ctx)`).
- A request whose caller gives up (timeout, closed page) is **not cancelled**: qBittorrent
  would do the work anyway, so it completes in the background and keeps its slot until then
  (bounded by the client's timeouts); the caller gets `qbittorrent.ErrBusy` at once
  (`503 QBITTORRENT_BUSY`, "qBittorrent is slow to answer"). GoonHub never has more requests
  queued in qBittorrent than the limiter allows.
- **Latency**: moving average of the time qBittorrent takes (not the queue), weight 0.25,
  forgotten after 2 minutes without a request. **Busy** when the average reaches 1 s
  (`DefaultBusyLatency`) or a request has been running for 3 s. `TorrentIntegration.Load()`,
  `Busy()`, `WaitResponsive(ctx, max)` give it to the workers.
- Timeouts of the large answers (`sync/maindata`, `torrents/files`, `torrents/export`,
  `rss/items`): 60 s (`SlowTimeout`; 15 s for the others): giving up on them only made
  qBittorrent start again.
- `GET /torrents/status` (and the `torrent:status` event) has `client_latency_ms` and `busy`
  (cleared once the average is back under 0.7 s), plus `poll_interval_ms` (current) and
  `files_pending` (torrents whose files were never read yet). The torrent pages show a discreet
  hint while it is busy ("qBittorrent is slow to answer, data may be a few seconds old",
  `components/torrents/SlowHint.vue`, in `PageNav` and the detail page).

### Adaptive polling

The wait between two `sync/maindata` is `max(poll interval, 5 x the last maindata latency)`,
capped at 60 s (or the configured interval when longer). Polls never overlap (one worker
goroutine); a wake-up after an action syncs sooner, but not before 2 x the last maindata
latency after the previous poll.

### Files: refreshes and backfill

The worker reads the files of a torrent (`torrents/files`) in two classes, one request at a
time:

- **Refreshes** (priority): torrents whose files are known and changed (progress, size, state,
  save path; at most every 10 s for one that keeps downloading, at once on completion or state
  change), explicit `RefreshFiles` requests, and active downloads never read. Up to 24 per
  poll, **2 while qBittorrent is busy** (the explicit requests left over are kept for the next
  poll).
- **Backfill**: the first read (and the archive export) of the torrents never read: stopped or
  complete torrents after the first start. Only while qBittorrent is responsive (average
  latency under **500 ms**, not busy, no user request waiting), at most **2 torrents per poll**
  and **4000 files** (the archived file count of a torrent counts before reading it; the first
  torrent of a poll always goes), incomplete then newest first. At 2 s per poll it covers about
  1 torrent per second while qBittorrent answers quickly and pauses as soon as it does not.
- A failed export is not retried for 10 minutes.
- Until the files of a torrent are known, the scanner guard skips its whole content when it is
  incomplete **or has unwanted files** (they can be partial), so a slow backfill never lets a
  partial file into the library.

### Restart

At start the worker loads, besides the known torrents, the stored files of the present torrents
whose structure is archived (`.torrent` archived and `torrent_files` rows:
`TorrentRepository.ListStructuredFiles`). At the first sight of such a torrent its snapshot
files are those rows (`LiveTorrent.FilesLive = false`), and they are **not read again** unless
the torrent changed: incomplete now or when last written, a different wanted size (file
selection changed meanwhile), a state or progress change later, or an explicit `RefreshFiles`.
The scanner guard works from those rows (progress below 1 = skipped). Hooks keep their
semantics: no `OnFileCompleted` for the files that completed while GoonHub was stopped (as
before: the first read after a start fires no file event), no added/completed hooks for known
torrents.

### Request paths (what a page waits for)

| Path | Behaviour |
|---|---|
| `GET /torrents/:id` | `torrents/properties` waited for at most **1.5 s**; then the last properties read in the last 5 minutes (a late answer is cached for the next request), else none (the Info tab shows what it has). File counts of this torrent only (no global aggregate), archive presence without reading it |
| `GET /torrents/:id/files` | the snapshot's files when no refresh is pending and the torrent is complete (a completion or a new selection is read again by the worker) or qBittorrent is busy (`source: "snapshot"`, `synced_at`); else (a download in progress) live within 1.5 s (`source: "live"`, `live: true`); on timeout the snapshot's older files, else the stored rows (`source: "stored"`) |
| `GET /torrents/:id/trackers`, `/pieces` | live, 5 s at most, then `503 QBITTORRENT_BUSY` |
| Previews (`/torrents/:id/previews`, gallery images) | the same files logic; each gallery image uses the snapshot's files whenever known (never one `torrents/files` per image) |
| RSS (`/torrents/rss*`) | the feed list is `rss/items` **without** the articles (`withData=false`, 5 s); the articles (`withData=true`, every article of every feed) are read once into a cache shared by the articles list, the rule preview and the article actions: fresh for 1 minute, refreshed in the background when the list is opened, a request waits at most 15 s for it (then the last copy). The counts and states of the feeds in the list come from that cache (first opening: waits at most 2 s for them). Adding, removing or refreshing a feed invalidates it |
| Throttle status | the alternative speed mode from the snapshot when synced after the last toggle |

### Feature workers (background priority)

- Tracker messages (seeding): one `torrents/trackers` at a time (was 4), each after
  `WaitResponsive` (30 s at most, else the round stops; the messages read are kept).
- Video peeks: no pass while qBittorrent is busy, and passes at least 10 x the average
  latency apart.
- Deletion sync (deselections): the queue waits while qBittorrent is busy.
- Stream throttling: no round while busy (the speed mode is still read live before a toggle).
- Health checks, linking and the disk guard work from the snapshot and the database; their
  actions (repair, stop, start) are not delayed.

## Testing

- Load: `qbittorrent/limiter_test.go` (priority, slot kept for the user, give-up while queued,
  max in flight under `-race`, latency and busy, `LimitedClient` against a slow fake),
  `core/torrent_load_test.go` (adaptive interval, backfill budget and busy skip, candidate
  split, restart seeding without re-reads nor spurious hooks with the guard on stored rows,
  `FilesOf` fallback, detail/files timeouts, RSS list without articles, status and busy event).

- Unit tests use the fake qBittorrent `qbittorrent/qbtfake` (`qbtfake.New(t)`: state,
  `sync/maindata` diffs per rid, `Restart`, `ExpireSessions`, `FailNext`, `Calls`, `Added`,
  `SetOnAdd`, `SetDelay` (a slow endpoint), `MaxInFlight`...). In `internal/core`, `torrent_testhelpers_test.go` gives in-memory
  repositories and `newTorrentTestEnv(t, configure)` (the integration running against a fake,
  mapping `/downloads` -> storage path 2 `/media/data`, `/ro` -> read-only storage path 3),
  `seedTorrent`, `waitFor`, `userAccess`; `torrent_sync_worker_test.go` has
  `buildTestTorrent`, `seedBuilt`, `liveFilesOf`; `torrent_add_service_test.go`
  `fakeAddsTorrents` (the fake creates what is uploaded).
- Real qBittorrent: `scripts/qbittorrent-it.sh start gh-it-qbt-<wt> <host-data-dir>` (5.2.3 with
  libtorrent 2, admin/adminadmin, network `gh-it`, data at `/qbt-data`), then run the tests with
  `--network gh-it -v <host-data-dir>:/qbt-data` and `GOONHUB_TEST_QBITTORRENT_URL`,
  `_USERNAME`, `_PASSWORD`, `_DATA_DIR` (the script prints them); `stop` removes it. Torrents
  are built with `torrentmeta.BuildFromPath` from files written under the data directory and
  added with that save path: they complete after the check, without any peer
  (`core/torrent_qbittorrent_integration_test.go`, `newRealTorrentEnv`).
- Seed feature: `TestPlanSeeding*` (planner), `TestAggregateTrackerStats`, `TestRSSMatcher*`,
  `TestBuildFollowExpression`, the services against the fake (`torrent_seed_service_test.go`,
  `torrent_rss_service_test.go`), `TestTorrentSeedRepositoryIntegration` (PostgreSQL), and on a
  real qBittorrent `TestTorrentSeedRealQBittorrentRotation` and `TestTorrentRSSRealQBittorrent`
  (the latter serves an RSS feed to qBittorrent when `GOONHUB_TEST_QBITTORRENT_FEED_HOST` names
  the test container on `gh-it`, i.e. run it with `--name <that name>`, and checks that
  qBittorrent matches the follow expression like the preview does).
- qBittorrent 5.2 facts: login answers 204 with `QBT_SID_<port>`, bad credentials 401;
  `torrents/add` answers JSON (`added_torrent_ids`) and 409 for a duplicate; file indexes skip
  padding files and names include the root folder (Original layout); a magnet without peers
  stays `metaDL`; use the `-lt2` image tags (the plain ones are libtorrent 1.2).
- Ops feature: `core/torrent_ops_testhelpers_test.go` has `newOpsTestEnv` (storage path 2 is a
  temp dir, `writeFile`, `opsConfig`, `liveFilesReady`) and an in-memory
  `data.TorrentOpsRepository`; the real qBittorrent test of the bulk actions and the
  alternative speed toggle is `core/torrent_ops_qbittorrent_integration_test.go`.
