# Mosaic player

The `/mosaic` page plays up to 9 scenes and markers at once in a grid. Each tile has its own
sound: any number of tiles can be heard together, each at its own volume.

## Opening a mosaic

- The **Mosaic** nav entry (permission `mosaic:use`, default place: the nav row after
  Together; it can be moved or hidden in Settings > Navigation) and the command palette.
- **Add** on the page: the search picker (`docs/SEARCH_PICKER.md`), Videos and Markers tabs,
  several at once up to the free tiles. **Replace** on a tile picks one item.
- **Mosaic** buttons elsewhere, each taking the first 9 items:
  - the selection bar of the scene lists (search, explorer, actor and studio pages);
  - a playlist (hero actions): its scenes, or its markers as ranges of their scenes (so the
    markers of other users a playlist shows play too);
  - a marker label page: the markers of the current page.

## URL state

The whole state is in the URL (history replace, written 300 ms after the last change), so a
mosaic can be bookmarked or shared (each viewer gets only what the API lets them see):

| Param | Meaning |
|---|---|
| `t` | tiles in order: `s12` scene, `m56` marker, `r34@30-60` range of a scene (seconds) |
| `a` | sound per tile: volume in percent, `x` prefix when muted (`100,x80,x100`); absent = defaults |
| `mv` | master volume in percent (absent = 100) |
| `f` | focused (big) tile, 1-based |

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
- Click selects a tile, double-click makes it bigger (focus: the others in a strip beside it on
  a wide screen, below it on a portrait one), Alt+click plays it solo.
- Scenes or markers the user can't see (or that are gone) show an error tile with Try again and
  Remove.

## Sound

- New tiles start muted, except the first tile of an empty mosaic (no audio wall); the user can
  then turn on as many as they want.
- Each tile: volume slider (also the mouse wheel over it) and mute toggle. The element volume is
  the tile volume times the master volume.
- **Mute all** (M) remembers the mix; pressing it again brings the mix back (without a
  remembered mix, every tile is turned on).
- **Solo** (S, the S button or Alt+click on the speaker): only that tile is heard; solo again
  restores the previous mix.
- If the browser refuses to start a tile with sound (autoplay policy, e.g. after a reload), the
  tile plays muted with "Click to turn the sound on" until the next click or key press.
- On iOS the volume of a video element can't be set by a page: only mute works there.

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
| M | mute every tile / bring the mix back |
| U | mute / unmute the selected tile |
| S | solo the selected tile / previous mix |
| Up, Down | volume of the selected tile (master without one) |
| Left, Right | seek 10 s |
| R, Shift+R | random moment (selected or every tile), every tile |
| Z | selected tile bigger / back to the grid |
| Shift+S | shuffle the places of the tiles |
| A | add |
| X, Del | remove the selected tile |
| F | fullscreen (the whole mosaic) |
| Esc | unselect, then back to the grid |

## Permissions

`mosaic:use` (group Mosaic, granted to `user` and to every role with `scenes:view` when it is
first inserted) gates the page, the nav entry, the palette entry and the Mosaic buttons. The
page has no route of its own: tiles use `GET /scenes/:id`, `GET /markers/all?ids=` and the
streaming routes, with their permissions and server-side hiding. See `docs/RBAC.md`.

## Files

`pages/mosaic.vue` (orchestrator, keyboard, fullscreen, picker), `composables/useMosaic.ts`
(tiles, URL state, sources resolved for the viewer, mix), `composables/useMosaicPlayback.ts`,
`components/mosaic/` (`Tile`, `TileHeader`, `TileControls`, `TileSeekBar`, `AudioControl`,
`Toolbar`, `EmptyState`, `OpenButton`), `utils/mosaic.ts`, `utils/mosaicShortcuts.ts`,
`utils/playbackPlan.ts`.
