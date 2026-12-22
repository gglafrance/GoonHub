# Library map

A map of the library covered by a fog: the parts a user never watched stay in the dark, and light
up as they watch. Each zone is a tag, an actor, a folder, a studio, a source site, a year or a
length; the more scenes it holds, the larger it is.

## Using it

| Path | What |
|---|---|
| `/map` | The map (nav entry **Map**, `library_map` in the header layout, and the command palette). Its whole state is in the URL |
| `/map/expedition` | What the last expedition of this browser uncovered |

- **Group by**: tags (default), actors, folders (needs `files:view_paths` and
  `explorer:access`: folder names are paths), studios, sites, years, length, or the scenes.
- **Size**: number of scenes, or total duration.
- **Fog**: a zone never entered is dark and named "???"; a zone partly explored shows sharp
  thumbnails of watched scenes under a fog that leaves its explored share open; a zone fully
  explored has no fog and a check mark. The first time a zone is seen after it lit up, the fog
  recedes from where it was (last shares kept in `localStorage`, none with reduced motion).
- **Names** (eye button, or Settings > Browsing > Layout): show the names of what was never watched.
  Per account (`user_settings.library_map_show_names`), off by default. This is a game, not an
  access rule: the API always sends the names.
- **Opening a zone**: a tag opens into its actors, an actor into its tags, a studio into its
  actors, a folder into its subfolders, the others into their tags; the next one gives the
  scenes. A zone of 24 scenes or fewer opens straight as scenes. The breadcrumb and the browser's
  back button come back.
- **Zoom**: wheel, pinch, the buttons, or `+` `-` `0`; drag to move. The arrow keys go from zone
  to zone and Enter opens one. **List** shows the same zones as a sortable table.
- **"No tag", "No actor"...**: the scenes without a value are a zone of their own; its button
  takes it off the map.
- **More**: a map shows about 90 zones on a large screen, 45 on a tablet, 20 on a phone (never
  more than `max_zones`). The smaller ones are one tile, which opens the next ones.

Zones of tags and of actors **overlap**: a scene with three tags is in three zones. The page says
so, and the overall figures always count each scene once.

Some tiles are not to scale, and the page or the tooltip says so: "No ..." takes 35% of the map
at most, the grouped smaller zones 15%. Zones under 0.13% of the map are raised to it so that
they can be opened.

## When a scene is explored

The seconds a user watched of a scene, all sessions together, reach the lower of
`watched_min_seconds` (30) and `watched_min_percent` (50) of its duration. Opening a scene for two
seconds, or skipping to its end, explores nothing. When the duration is unknown, the seconds
apply.

Views without any watched time only come from an import (Stash...); they count when
`count_imported_views` is on (default).

The player reports a watch after 5 seconds. A clip shorter than that counts as viewed when it
plays to its end (`useWatchTracking`), otherwise it could never be explored; its view is then
in the history and in the view count like any other.

Trashed and deleted scenes count in nothing, neither in the zones nor in the explored share.

## Expeditions

The **Expedition** button draws scenes the user never watched (`expedition_default`, 5;
`expedition_max` at most), in the place shown, in one of its dark zones picked at random (among
the least explored tenth of those that can fill the expedition), or anywhere. Corrupted scenes and
scenes without a thumbnail are never drawn.

They play on the watch page (`?queue=expedition&pos=N`, `usePlaylistPlayer.loadQueue`, like
Watch later), with the user's auto-advance setting. After the last one, `/map/expedition` shows
the scenes uncovered and the zones they lit. Nothing is stored on the server: the expedition is
kept in `localStorage`, one at a time.

## Friends

Someone's exploration follows the privacy item `exploration` (Settings > Privacy, **private by
default**, `docs/SOCIAL.md`). When a friend or a followed user shares it, they appear in **Compare
with**, and each zone tells who knows it better.

What is sent about them is a **level** per zone (`little`, `some`, `part`, `much`, `most`), never a
number nor a scene:

- a zone with fewer than `compare_min_scenes` scenes (20, never under 10) has no level;
- a level above `little` needs at least 5 scenes watched, so "nothing" and "one or two" look the
  same. Then: under 2% `little`, under 10% `some`, under 30% `part`, under 60% `much`.

**Explore together** opens a private Goon2gether room with scenes neither has watched, then
invites the friend with a message. A scene never drawn could tell that the friend watched it, so
the place must hold at least `compare_min_scenes` scenes the user has not watched (whatever the
friend watched), and a user can open 12 of these rooms per hour (4 in a row).

The profile block `exploration` (hidden by default, same privacy item) shows overall figures: share
of the library, number of tags and actors entered. It names no zone.

## Settings

Settings > Play > Library map (`library_map:manage`), one JSON object in `library_map_settings`
(migration 152); a missing key keeps its default.

| Key | Default | Range | |
|---|---|---|---|
| `enabled` | true | | Off: the page, nav entry, expeditions, widget and block are gone, the API answers `403 LIBRARY_MAP_DISABLED` (`/library-map/status` still answers) |
| `watched_min_seconds` | 30 | 1-3600 | See above |
| `watched_min_percent` | 50 | 1-100 | See above |
| `count_imported_views` | true | | See above |
| `expedition_default` | 5 | 1-`expedition_max` | Scenes of an expedition |
| `expedition_max` | 20 | 1-100 | Largest expedition |
| `max_zones` | 120 | 10-500 | Zones of one answer |
| `compare_min_scenes` | 20 | 10-1000 | Smallest zone compared between friends |

Saving them recounts every map.

## API

Under `/api/v1`. All need `library_map:use` and `scenes:view`, plus the permission given. A
request that groups by folder, or is zoomed into one, also needs `files:view_paths` and
`explorer:access` (403).

| Route | Permission | |
|---|---|---|
| `GET /library-map/status` | (`library_map:use` only) | `{enabled, ...limits}` |
| `GET /library-map?by=&in=&size=&limit=&offset=` | | A level: `{path, total, watched, overlaps, zones_total, zones_started, zones_done, zones, none, others, neglected}`, zones largest first |
| `GET /library-map/scenes?in=&show=&page=&limit=` | | Scenes of a place, last added first; `show` = `dark` or `explored` |
| `GET /library-map/discoveries?limit=` | | Scenes explored last (by first view) |
| `GET /library-map/expedition?in=&pick=&count=` | `library_map:expedition` | Draws scenes; `pick` = a grouping: in one of its dark zones, returned as `zone` |
| `GET /library-map/expedition/summary?ids=1,2` | `library_map:expedition` | What these scenes uncovered |
| `GET /library-map/people` | `library_map:compare` | Friends and followed users who share their exploration |
| `GET /library-map/compare?user_id=&...` | `library_map:compare` | Levels per zone reference, same parameters as the map; `403 PRIVACY_RESTRICTED` |
| `POST /library-map/together {user_id, in, count}` | `library_map:compare`, `goon2gether:host` | `201 {lobby}`; `400 LIBRARY_MAP_ZONE_TOO_SMALL`, `429 LIBRARY_MAP_RATE_LIMITED`, `403 FRIEND_CANNOT_JOIN` |
| `GET`, `PUT /admin/library-map/settings` | `library_map:manage` | `{settings, defaults}` |

`in` is repeated, one zone of each kind: `tag:12`, `actor:3`, `studio:4`, `site:example.com`,
`year:2020`, `length:0` to `length:6`, `folder:<storage path>:<path>`, `files:<storage
path>:<path>` (the files directly in a folder), and `tag:none`, `actor:none`...

The SSE event `library_map:changed` (no data) goes to the tabs of a user after each recorded watch.

## How it works

- `data/library_map_repository.go`: one SQL aggregate per level, over the live scenes or over a
  set of scene ids (the ones the user watched). Paths are matched with an escaped `LIKE` and cut by
  characters, not bytes.
- `core/library_map_service.go`, `library_map_cache.go`: the library's zones are kept one minute
  for everyone; what a user explored, five minutes, and is forgotten on each watch they record
  (`OnWatched`). A result read while the user was watching something is never kept.
- `core/library_map_compare.go`: levels and shared draws. `core/library_map_path.go`: references.
- `web/app/utils/treemap.ts` (layout, zoom, neighbours), `utils/libraryMap.ts` (URL state, fog,
  names), `utils/libraryMapTiles.ts`: pure and tested.
- `web/app/components/library-map/`: zones are plain elements laid out again at each zoom step, so
  names and thumbnails stay sharp. The fog is a static gradient, the fogged thumbnails are drawn 14
  pixels wide and stretched: no blur filter, no animation loop while idle. Thumbnails load 6 at a
  time, 96 per map at most (32 on a phone).
