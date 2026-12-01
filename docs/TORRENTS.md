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
   any data exists, never on existing media. The foundation never calls them.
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
    24 torrents per poll, 4 requests at a time, incomplete torrents first, then fills the
    files of the others (first start: about 70 s for 1700 torrents at 2 s);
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
| `torrent:status` | `enabled`, `connected`, `error` |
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
| `torrents:policies` | seeding policies, disk guard, throttling (ops / seed features) |
| `torrents:rss` | RSS feeds and rules (seed feature) |
| `torrents:health` | health dashboard and repairs (ops feature) |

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
| `GET /torrents/status` | view | `{enabled, configured, connected, error, version, webapi_version, last_sync_at, torrent_count}` |
| `GET /torrents?include_removed=true` | view | `{torrents, categories, tags, trackers (hosts), transfer, status}` (all torrents, newest first; filter, sort and page client side) |
| `GET /torrents/:id` | view | list item + `comment`, `created_by`, `creation_date`, `piece_length`, `has_metainfo`, `has_metadata`, limits, toggles, live `properties`, `local_content_path` (paths), `magnet_uri` (trackers) |
| `GET /torrents/:id/files` | view | `{files: [{index, path, progress, priority, availability, first_piece, last_piece, scene_id, link_method, size?, local_path?}], live}` |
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

## Testing

- Unit tests use the fake qBittorrent `qbittorrent/qbtfake` (`qbtfake.New(t)`: state,
  `sync/maindata` diffs per rid, `Restart`, `ExpireSessions`, `FailNext`, `Calls`, `Added`,
  `SetOnAdd`...). In `internal/core`, `torrent_testhelpers_test.go` gives in-memory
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
- qBittorrent 5.2 facts: login answers 204 with `QBT_SID_<port>`, bad credentials 401;
  `torrents/add` answers JSON (`added_torrent_ids`) and 409 for a duplicate; file indexes skip
  padding files and names include the root folder (Original layout); a magnet without peers
  stays `metaDL`; use the `-lt2` image tags (the plain ones are libtorrent 1.2).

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
