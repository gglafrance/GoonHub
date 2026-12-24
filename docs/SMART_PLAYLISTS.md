# Smart playlists

A smart playlist (`playlists.kind = 'smart'`) holds **rules** instead of a list of items: the
filters and the sort of the search page. Its scenes are found by the scene search every time
the playlist is read, so it keeps itself up to date (a new video that matches joins it, a video
that stops matching leaves it). Everything else is shared with the other playlists: name,
description, tags, visibility and sharing, likes, duplicates, resume progress, the playlist page
and the playlist mode of the watch page (`docs/PLAYLISTS.md`). Schema: migration 115,
`docs/DATABASE.md`.

## Rules

The rules are a saved search's criteria: `smart_filters` holds the same JSON as
`saved_searches.filters` (`data.Filters`), its `sort` included, so there is no new language and
every search page filter is available: text query and match type, tags (all of them must match),
actors, studio, resolution, duration, file size (with `files:view_size`), library status
(watched, rated, has markers, actors, tags, studio, source), source sites, release dates, liked,
rating range, O count range, marker labels, and every search sort (random, newest, longest,
most O, my rating...). Excluding a tag is not offered: the search page has no such filter.

- `smart_limit`: the most scenes it lists (`null`: the server cap, see "Cap" below; a limit
  above the cap is refused, and a cap lowered after the limit was saved wins).
- `smart_seed`: the seed of the random sort, drawn at creation, so a random smart playlist keeps
  the same order (as the search page's random sort: a scene's rank is a hash of the seed and its
  id, so a scene that joins or leaves only moves the ones after it). "Reshuffle" draws a new one.

Validation is the one of the profile custom lists (`core.validateSceneFilters`): bounded query
and lists, known match type, resolution, dates and sort; size criteria need `files:view_size`
for the user saving them (`403`). Both features map the criteria to the search with
`core.sceneSearchParamsFromFilters`. A rule naming a tag that does not exist (renamed or deleted
since) matches nothing rather than being dropped (dropping it would widen the playlist).

## Resolution: for the viewer

The rules run for **whoever reads the playlist**, not for its owner:

- The user-specific criteria (watched, rated, liked, rating and O ranges, has markers, marker
  labels) and sorts (my rating, recently liked, my views, last watched, O sorts) use the
  **viewer's** data. A shared "Unwatched, tagged X" playlist lists, for each viewer, what they have
  not watched. The playlist page and the rule builder say so ("Personal rules").
- The file criteria follow the viewer's permissions: rules on file sizes (size bounds or a size
  sort) resolve to nothing for a viewer without `files:view_size` (`smart.unavailable = "size"`,
  and the size criteria are left out of the rules they are shown); the text query is not matched
  on paths and file names without `files:view_paths` (as the search page).
- Trashed and deleted scenes are never listed (the search and `SceneRepository.GetByIDs` leave
  them out), and the scenes are redacted with the viewer's file visibility like in any playlist.
  A viewer without `scenes:view` gets nothing (`unavailable = "permission"`).
- Without the search (Meilisearch down or not configured) a smart playlist lists nothing
  (`unavailable = "search"`) or fails with `500` on a search error.

`GET /playlists/:uuid` of a smart playlist returns its resolved `scenes` (positions `0..n-1`,
`added_at` = the playlist's last update), `scene_count` and `total_duration` of those scenes, and
`smart: {filters, limit, max_items, total_matches, unavailable?}`. Cards in lists resolve only
the first 4 scenes (one search per smart playlist on the page): `scene_count` is
`min(total matches, limit)` and `total_duration` is `0` (the card hides it). The profile
playlists block and the message share cards show "Smart" instead of a count (they do not run the
rules).

Playing works like any scene playlist: the watch page reads the playlist detail (resolved at
that moment), auto-advance, shuffle (client side, seeded), loop and resume (`PUT
/playlists/:uuid/progress` with the `scene_id`) are unchanged. Items cannot be added, removed or
reordered (`400 PLAYLIST_KIND_MISMATCH`); the rules decide.

## Cap

Every smart playlist lists at most the server cap (`core.PlaylistService.SmartLimits`):

1. the admin setting `app_settings.smart_playlist_max_items` (Settings > General > Playback & limits, "Smart
   Playlists"; migration 124), when set;
2. else the config value `playlists.smart_max_items` (default 1000, was 500);
3. bounded to 1..100000, and cut to the most hits the search returns (Meilisearch
   `maxTotalHits`, `search_config.max_total_hits`, Settings > General > Search): the search never
   returns hits past it, whatever the paging, so a larger cap would only promise videos that
   cannot be listed.

The setting is read on each use through the cached app settings repository, so a change
applies to the next read, without a restart. `GET /admin/app-settings` (permission
`settings:manage`) returns `smart_playlist_max_items` (null: unset) and `smart_playlist_limits:
{max_items, setting, default, search_max_hits, min, max}`; `PUT /admin/app-settings` takes
`smart_playlist_max_items` (1 to 100000, `null` back to the config value, left out: unchanged;
`400` out of the bounds). The audit log records the field (`settings.update`). The rule editor
shows the cap (`max_items` of the preview and of the playlist detail) as the bound of the limit
field.

Resolution scales with the cap: one search returns the ordered IDs of the matching scenes
(`SearchService.SearchIDs`: one Meilisearch request, or one fetch of every matching ID for the
sorts done in Go; never offset pages, which Meilisearch ranks from the start each time), then
the scenes are read from PostgreSQL in batches of 1000 IDs (`smartSceneBatch`): no query per
scene and no IN list over the PostgreSQL parameter limit. What grows with the cap is the
playlist page (every listed scene is in `GET /playlists/:uuid`; the page renders them by steps)
and the search itself: 1000 stays fast, tens of thousands make the playlist page slow to open.
The default moved from 500 to 1000 for that reason.

## API

- `POST /playlists` with `kind: "smart"` and `smart: {filters, limit?}` (`playlists:create` and
  `playlists:smart_create`, else `403 PLAYLIST_SMART_FORBIDDEN`). `scene_ids`/`marker_ids` are
  refused, as `smart` on another kind (`400 PLAYLIST_KIND_MISMATCH`). The visibility rules of
  `docs/PLAYLISTS.md` apply: making it public to everyone needs `playlists:publish`.
- `PUT /playlists/:uuid/smart` `{filters, limit?, reshuffle?}` (owner, `playlists:edit` and
  `playlists:smart_create`) replaces the rules; `reshuffle: true` draws a new seed. Answers
  `{uuid, kind}`.
- `POST /playlists/smart/preview` `{filters, limit?, seed?, count?}` (`scenes:view` and
  `playlists:smart_create`): the rules being edited resolved for the requester: `{count,
  total_matches, max_items, unavailable?, scenes}` (`count` = matches within the limit, `scenes`
  the first `count` (default 24, at most the limit), redacted).
- `GET /playlists?kind=smart` lists the smart playlists (any scope).
- `POST /playlists/:uuid/duplicate` copies the rules, limit and seed into a private smart
  playlist of the duplicator, who needs `playlists:smart_create` too.

## Permission

| Permission | Gives | Default grant |
|---|---|---|
| `playlists:smart_create` | create smart playlists, edit their rules, preview rules, duplicate a smart playlist | from `playlists:create` |

Viewing, liking, sharing and duplicating use the permissions of `docs/PLAYLISTS.md`. Making a
smart playlist public to every user needs `playlists:publish` (administrators and moderators by
default): an administrator can publish "the newest 4K videos" for everyone, each viewer gets it
resolved with their own data and permissions.

## Config

| Key | Default | Meaning |
|---|---|---|
| `playlists.smart_max_items` | `1000` | Default cap of the smart playlists (their own limit can only be lower); the admin setting of Settings > General > Playback & limits overrides it |

## UI

- `pages/playlists/smart/new.vue` and `pages/playlists/smart/[uuid].vue` (rules of an existing
  one, owner only): `components/playlist/smart/Editor.vue`, the search page components
  (`SearchBar` with the sorts, `SearchFilters`, `SearchActiveFilters`) on their own search store
  (`useSmartPlaylistSearchStore`, never in the URL), the name, description, visibility and limit
  (`Settings.vue`, which shows the server cap), and a live preview from `POST /playlists/smart/preview` (`Preview.vue`,
  debounced, the count and the first 12 videos).
- Search page: "Smart playlist" (with active filters) opens the editor with the current filters.
- Playlists page: "Smart playlist" button, a "Smart" kind filter, a "Smart" badge on the cards.
- Playlist page: `RulesSummary.vue` lists the rules (`utils/smartPlaylist.ts`), the number of
  matches, "Personal rules" when they depend on the viewer, why nothing is listed, and for the
  owner "Edit rules" and "Reshuffle" (random sort).
