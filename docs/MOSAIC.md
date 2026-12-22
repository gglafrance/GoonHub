# Mosaic player

A mosaic plays up to 9 scenes, markers and ranges of scenes at once in a grid. Each tile has its
own sound: any number of tiles can be heard together, each at its own volume. A user keeps
several **saved mosaics** on their account and can open them in parallel, each in its own tab.

## Pages

| Path | What |
|---|---|
| `/mosaic` | The hub: the user's saved mosaics (cards with a small grid of their tiles, name, tile count, last change; open, rename, duplicate, delete with a confirmation), **New mosaic** and **Quick mosaic** (an unsaved one). Old links `/mosaic?t=...` are redirected to `/mosaic/new` with the same query |
| `/mosaic/new` | An unsaved mosaic (a draft): its whole state is in the URL (below), so it can be bookmarked and shared. **Save as mosaic** keeps it on the account (it then opens at its own address) |
| `/mosaic/<uuid>` | A saved mosaic: every change is saved on the account (below) |

The **Mosaic** nav entry (permission `mosaic:use`, default place: the nav row after Together;
it can be moved or hidden in Settings > Navigation) and the command palette open the hub.
Without `mosaic:save`, the hub only offers an unsaved mosaic.

## Saved mosaics

- Each account keeps up to `app_settings.mosaic_max_per_user` mosaics (Settings > App >
  Advanced, applied at once), or `mosaic.max_per_user` when it is empty (20 by default; 0 = no
  limit; the hub
  shows the count and disables New mosaic at the limit, the API answers `400 MOSAIC_LIMIT`). A
  new mosaic without a name is called "Mosaic N".
- A saved mosaic stores its tiles in order (scene, marker or range, with the volume and mute of
  each), the master volume, the big tile and the layout, in one row (`user_mosaics`, migrations 136 and 137,
  `docs/DATABASE.md`).
- **Autosave**: the page saves the whole state 600 ms after the last change (tiles added,
  removed, replaced or shuffled, volumes, mute, solo, master volume, big tile, layout, name: click the
  name in the toolbar to rename). The toolbar shows Saving, Saved, or the error with Try again.
  A pending change is saved when the page is left.
- **Versions**: every change of a mosaic bumps its version. The page saves with the version it
  last read (`expected_version`); when the mosaic changed meanwhile (another tab, another
  device), the server answers `409 MOSAIC_VERSION_CONFLICT`, the page reads the mosaic again,
  merges its own unsaved changes into it and saves the result (up to three tries). Adds and
  removals from the "Add to mosaic" menus apply to the current version (no conflict).
- **Live**: every change is published to the user's tabs and devices (`mosaic:changed`, below).
  An open mosaic changed elsewhere (a tile added with "Add to mosaic" in another tab...) reads
  it again and merges it with its unsaved changes; tiles whose source did not change keep
  playing (no reload), the toolbar shows "Updated" for a moment. A mosaic deleted elsewhere
  shows "This mosaic is gone" with **Keep as a new mosaic**.
- **Merge** (`rebaseMosaicState`, `utils/mosaicCollections.ts`): tiles removed on either side
  are gone, tiles added on either side are kept; the order is the page's when it reordered its
  tiles, else the saved one; the sound of a tile, the master volume, the big tile and the name
  are the page's when it changed them, else the saved ones; over 9 tiles, the tiles added
  elsewhere give way first.
- A tile whose scene was trashed or whose marker is no longer shared stays in the mosaic (an
  error tile on the page, a crossed eye on the hub card) until removed; the mosaic can still be
  saved with it. Only tiles new to the mosaic are checked.

## Add to mosaic

One menu (`components/mosaic/AddMenu.vue`) everywhere: the user's mosaics, most recently used
first (a change or an opening counts as a use), with their tile count; a mosaic that already
has the item shows "Already in", one where it does not fit shows "Full" (9 tiles), both
disabled. **New mosaic** creates one with the item, **Open without saving** plays it in an
unsaved mosaic. After an add, a toast says "Added to X" with **Open**. On a phone the menu is a
bottom sheet. Without `mosaic:save` the menu only has Open without saving.

| Where | Adds |
|---|---|
| Watch page bar, **Mosaic** button (Shift+O) | the A-B loop of the player when both points are set (a range tile, the button shows "A-B"), else the whole video; the menu lets the user pick either |
| Scene cards (hover, top right, beside Watch later) | the scene |
| Markers page and marker label pages (hover actions of the cards) | the marker |
| Watch page Markers tab (row actions) | the marker |
| Playlist page, List view (row actions) | the scene or the marker |
| Selection bar of the scene lists, **Add to mosaic** (beside Mosaic) | the first 9 scenes of the selection |

The **Mosaic** buttons (selection bar, playlist hero, marker label page) still open an unsaved
mosaic with the first 9 items (`/mosaic/new?t=...`), saved with **Save as mosaic**.

## URL state (unsaved mosaic)

The whole state of `/mosaic/new` is in the URL (history replace, written 300 ms after the last
change, `composables/useMosaicUrlState.ts`), so a mosaic can be bookmarked or shared (each
viewer gets only what the API lets them see):

| Param | Meaning |
|---|---|
| `t` | tiles in order: `s12` scene, `m56` marker, `r34@30-60` range of a scene (seconds) |
| `a` | sound per tile: volume in percent, `x` prefix when muted (`100,x80,x100`); absent = defaults |
| `mv` | master volume in percent (absent = 100) |
| `f` | focused (big) tile, 1-based |
| `l` | `grid` for the grid layout; absent = smart |

Invalid entries and duplicates are dropped, at most 9 tiles. Back and forward re-read the URL;
tiles whose source did not change keep playing. Parsing and serialization: `utils/mosaic.ts`
(tests in `web/tests/mosaic.test.ts`).

## Tiles

- A **scene** tile loops the whole scene. A **marker** tile loops its range: start to end, or
  30 seconds without an end (`MARKER_DEFAULT_PLAY_SECONDS`, the server default of
  `playlists.marker_default_duration`), cut at the end of the scene. A **range** tile loops its
  range. The seek bar of a marker or range tile spans the range only.
- Controls (shown on hover or tap, hidden after 2.5 s without activity, always shown while
  paused): play/pause, back and forward 10 s, random moment, seek bar with the sprite frame
  under the cursor (cues loaded on the first hover), time, volume, mute (Alt+click: solo),
  solo, make bigger, open in the watch page at the current time, replace, remove.
- Click selects a tile, double-click makes it bigger (focus, see "Layout"; **Exit focus** in
  the toolbar or Z again), Alt+click plays it solo.
- Scenes or markers the user can't see (or that are gone) show an error tile with Try again and
  Remove.

## Layout

The toolbar switch **Smart** / **Grid** (L) chooses how the tiles are placed. Smart is the
default of new mosaics and unsaved ones; the choice is saved with the mosaic (`layout`) or in
the URL of an unsaved one (`l=grid`, absent for smart).

- **Grid**: cells of the same size (the best number of columns for the box), each video
  letterboxed in its cell.
- **Smart**: every video as big as possible from its own aspect ratio (the size of its scene,
  also for markers and ranges; 16:9 while unknown). The layout maximizes the **smallest**
  displayed video, then the total displayed area, then keeps the user's order. It tries, for a
  few orders of the tiles (the user's, by aspect ratio both ways, portrait first, landscape
  first), every cut of the tiles into **justified rows** (each row as wide as the box, the whole
  scaled down to fit its height) and into **justified columns** (the same turned by 90 degrees,
  good for portrait videos), and the grid itself, so smart is never worse than grid. A
  reordered layout must be at least 2 % better than the best one in the user's order; on a tie
  the tight boxes (no letterbox) win. With n tiles that is 2^(n-1) cuts per order and
  direction: about 0.5 ms for 9 tiles (measured in `web/tests/mosaicLayout.test.ts`).
- **Big tile** (focus): in grid mode, the big cell beside a strip (wide box) or above it (tall
  box). In smart mode, the big video gets a region along the left or the top (half to 80 % of
  the box), never smaller than its grid focus size, the others are laid out as big as possible
  in the rest (the same search), and the arrangement giving the biggest smallest other video
  wins (the grid focus layout included).
- The layout follows the size of the grid box (ResizeObserver, debounced 60 ms; normal and
  fullscreen, phone held upright or not), added and removed tiles, the big tile and the video
  sizes arriving. The tiles are absolute boxes in a stable DOM order: a tile moving to another
  place glides there (0.22 s, none while resizing or with reduced motion) and keeps playing,
  its video is never reloaded.
- Pure function `computeMosaicLayout` (`utils/mosaicLayout.ts`, tests: no overlap, inside the
  box, gaps, smart never smaller than grid on hundreds of random mixes, portrait and landscape
  mixes, 1 to 9 tiles, extreme box ratios, big tile), placed by
  `composables/useMosaicTileLayout.ts`.

## Sound

- New tiles start muted, except the first tile of an empty mosaic (no audio wall); the user can
  then turn on as many as they want.
- Each tile: volume slider (also the mouse wheel over it) and mute toggle. The element volume is
  the tile volume times the master volume.
- **Mute all** (M) mutes every tile and remembers the mix; the same button then reads
  **Restore mix** (M) and brings that mix back (without a remembered mix, every tile is turned
  on).
- **Unmute all** (Shift+M, the speaker button beside it; icon only on a phone) turns the sound
  of every tile on at once, at its volume (full volume for a tile at 0), and the master volume
  back to 100 % when it was at 0. It forgets the remembered mix. Disabled while every tile is
  already heard.
- **Solo** (S, the S button or Alt+click on the speaker): only that tile is heard; solo again
  restores the previous mix.
- If the browser refuses to start a tile with sound (autoplay policy, e.g. after a reload), the
  tile plays muted with "Click to turn the sound on" until the next click or key press.
- On iOS the volume of a video element can't be set by a page: only mute works there.

## O

- **O all** (toolbar, the O icon of the watch page; key **O**) records **one O on each distinct
  scene** of the mosaic: scene tiles, and the scene of marker and range tiles; a scene shown by
  several tiles gets one O. Tiles in error (scene gone, trashed, not visible) or still loading
  are left out. No confirmation: a toast says "O added to N videos" (and how many were skipped)
  with **Undo** (8 s), which removes exactly those O.
- Each tile has the O button of the watch page in its top bar (one O on its scene); the count
  shows on it once known (after an O from the tile or O all).
- Server: `POST /api/v1/scenes/jizzed/bulk {scene_ids}` (at most 9, deduplicated) adds one O to
  each live scene in **one transaction** (scenes locked against trash and deletion meanwhile),
  every dated O (`user_scene_jizz_events`) at the same time; answers `{jizzed_at, counts:
  [{scene_id, count}], applied, skipped}` (skipped: scenes gone or trashed). `POST
  /api/v1/scenes/jizzed/bulk/undo {scene_ids, jizzed_at}` removes the O of exactly that time on
  those scenes (one from each count, the row going at 0), within 10 minutes. Both need
  `scenes:view` (the single O needs a signed-in user only) and are left out of the audit log
  like the single O (`core/interaction_service.go`, `data/interaction_repository.go`,
  `handler/interaction_jizz_bulk.go`).
- Friends feed: one `scene_jizzed` activity per scene (coalesced like a single O), grouped into
  one entry by the feed, one push for the followers; the undo takes the O back from them
  (`docs/ACTIVITY_FEED.md`).
- There is no live event for an O (none existed for the single O): other open pages show the
  new counts when they load them again.

## Playback

Each tile is a plain `<video>` element (no video.js, no animation frame loop: the time follows
`timeupdate`), driven by `composables/useMosaicPlayback.ts`. The source is chosen like the main
player: the decision functions are shared in `utils/playbackPlan.ts` (used by
`useTranscodePlayback` too): direct play of the original, or the on-the-fly conversion (remux
or transcode, HEVC kept when the browser decodes it, `X-Transcode-Start` preflight), with the
same fallbacks (decode error of the original: re-encode; failed remux: re-encode; HEVC without
a decoder: the non-HEVC plan; busy or disabled conversion: the usual notice with Try again). A
seek on a converted tile reloads its stream (debounced like the main player). Leaving the page
or removing a tile stops its stream (and its conversion on the server).

Limits: every tile is a stream. The server allows `streaming.max_streams_per_ip` (10 by
default) streams per IP (two tiles of the same scene share one) and
`streaming.transcode.max_concurrent` (4 by default) conversions: tiles beyond that show "The
conversion is busy" until a slot frees up.

## Watch tracking

Mosaic tiles record **nothing**: no view, no history entry, no resume point, no "now watching"
presence. Many tiles play at once, often muted, so counting them would fill the history with
scenes the user did not really watch, and a mosaic must never move the resume position of the
watch page. Opening a tile in the watch page (its button) is a normal watch.

## Keyboard

Shown first in the shortcuts modal (`?`) while on the page (`utils/mosaicShortcuts.ts`).
"Selected" is the tile chosen with 1-9 or a click; without one, seeking keys apply to every
tile.

| Keys | Action |
|---|---|
| Space | play / pause every tile |
| K | play / pause the selected tile |
| 1-9 | select a tile (again: unselect) |
| M | mute all / restore the mix |
| Shift+M | unmute all (every tile heard) |
| U | mute / unmute the selected tile |
| S | solo the selected tile / previous mix |
| Up, Down | volume of the selected tile (master without one) |
| Left, Right | seek 10 s |
| R, Shift+R | random moment (selected or every tile), every tile |
| Z | selected tile bigger / exit focus |
| Shift+S | shuffle the places of the tiles |
| A | add |
| X, Del | remove the selected tile |
| F | fullscreen (the whole mosaic) |
| L | layout: smart / grid |
| O | O all: one O on every video |
| Esc | unselect, then exit focus |

On the watch page, **Shift+O** opens the "Add to mosaic" menu (the A-B loop when it is set;
it leaves the player's fullscreen first). It is listed in the shortcuts modal.

## Permissions

- `mosaic:use` (group Mosaic, granted to `user` and to every role with `scenes:view` when it is
  first inserted) gates the pages, the nav entry, the palette entry, the Mosaic buttons and the
  "Add to mosaic" menus (Open without saving).
- `mosaic:save` (group Mosaic, granted to `user` and to every role with `mosaic:use` when it is
  first inserted) gives the saved mosaics: the hub list, New mosaic, Save as mosaic, the saved
  mosaic pages and the mosaics of the "Add to mosaic" menus. Every `/mosaics` route needs
  `mosaic:use` and `mosaic:save`, and `scenes:view` except the deletion.
- A mosaic is only ever read and changed by its owner (no sharing, no administrator access).
  A new tile must be playable for its owner: its scene neither trashed nor deleted, its marker
  one the user sees (their own or a shared one, on a live scene), a range inside its scene (up
  to one second past the stored duration); otherwise `404 MOSAIC_SCENE_NOT_FOUND` /
  `MOSAIC_MARKER_NOT_FOUND` or `400`. The payloads carry ids, ranges, volumes and the preview
  scene of each tile, never file information.
- The tiles themselves use `GET /scenes/:id`, `GET /markers/all?ids=` and the streaming routes,
  with their permissions and server-side hiding. See `docs/RBAC.md`.

## API

All under `/api/v1/mosaics` (`core/mosaic_service.go`, `api/v1/handler/mosaic.go`). A mosaic:
`{uuid, name, tiles: [{kind, scene_id, marker_id, start, end, volume, muted, key,
preview_scene_id}], master_volume, focus_index, layout, version, created_at, updated_at,
last_used_at}`
(`key` is the URL key of the tile, `preview_scene_id` the scene whose thumbnail stands for it,
0 when it is not playable anymore; `volume` and `master_volume` in percent, `focus_index` -1
for the grid).

| Route | What |
|---|---|
| `GET /mosaics` | `{mosaics, max_per_user, max_tiles}`, most recently used first |
| `POST /mosaics` | `{name?, tiles?, master_volume?, focus_index?, layout?}` (`smart` by default, or `grid`): `201` with the mosaic. New tiles without `volume`/`muted` get 100, muted unless first. `400 MOSAIC_LIMIT`, `400 MOSAIC_FULL` (over 9 tiles; duplicates are dropped) |
| `GET /mosaics/:uuid` | the mosaic (`404 MOSAIC_NOT_FOUND`, also for another user's) |
| `PUT /mosaics/:uuid` | `{expected_version, name?, tiles?, master_volume?, focus_index?, layout?}`: the fields given replace the stored ones (`tiles` is the whole list); `409 MOSAIC_VERSION_CONFLICT` when the mosaic is not at `expected_version`. A change that changes nothing keeps the version |
| `POST /mosaics/:uuid/tiles` | `{tiles}`: appended, those already in skipped: `{mosaic, added, skipped}`; `400 MOSAIC_FULL` when they don't fit (nothing added) |
| `POST /mosaics/:uuid/tiles/remove` | `{keys: ["s12", "m56"]}`: the mosaic (unknown keys ignored, the big tile follows) |
| `POST /mosaics/:uuid/duplicate` | `{name?}` ("<name> (copy)"): `201` with the copy |
| `POST /mosaics/:uuid/opened` | the mosaic was opened (most recently used first): `204` |
| `DELETE /mosaics/:uuid` | `204` |

Live event `mosaic:changed` `{uuid, version, what: created|updated|deleted}`: personal
(`EventBus.PublishToUser`, targeted prefix `mosaic:` in the SSE filter), sent on every change
that makes a new version. The audit log records create, delete, tiles add and remove, and
duplicate; the autosave `PUT` and `opened` are excluded (noise).

## Files

Pages `pages/mosaic/index.vue` (hub), `new.vue` (unsaved), `[uuid].vue` (saved);
`components/mosaic/Player.vue` (the player: orchestrator, keyboard, fullscreen, picker),
`composables/useMosaic.ts` (tiles, sources resolved for the viewer, mix, `snapshot()` /
`applyState()`), `useMosaicUrlState.ts` (draft in the URL), `useMosaicServerSync.ts` (load,
autosave, conflicts, live changes), `useMosaicPlayback.ts`, `stores/mosaics.ts` (the list of the
menus and the hub, adds, toasts), `components/mosaic/` (`Tile`, `TileHeader`, `TileControls`,
`TileSeekBar`, `AudioControl`, `Toolbar`, `EmptyState`, `OpenButton`, `AddMenu`, `AddMenuBody`,
`Toasts`, `SavedTitle`, `hub/Card`), `utils/mosaic.ts`, `utils/mosaicCollections.ts` (tests in
`web/tests/mosaicCollections.test.ts`), `utils/mosaicLayout.ts` and
`composables/useMosaicTileLayout.ts` (layout), `utils/mosaicShortcuts.ts`,
`utils/playbackPlan.ts`, `composables/useMosaicJizz.ts` and `utils/mosaicJizz.ts` (O all).
Server: migrations 136 and 137, `data/mosaic_repository.go`, `core/mosaic_service.go`,
`api/v1/handler/mosaic.go`, config `mosaic.max_per_user`.
