# Watch later

A personal, ordered queue of scenes (and markers) to watch later, lighter than a playlist: one
click adds or removes an item from anywhere, the queue plays like a playlist, and what was
watched to the end leaves it on its own. It is separate from the playlists (own table, own
service, no playlist code involved).

## Model

- One queue per user, never shared (no audience, no admin access). Table `watch_later_items`
  (migration 116, `docs/DATABASE.md`): each row is a **scene** or a **marker** (exactly one of
  them), with its position, when it was added and, when the user keeps watched items, when it
  was watched.
- A scene or a marker is in a queue at most once. Adding something already queued skips it (an
  item marked watched becomes unwatched again, without moving).
- A deleted scene or marker leaves every queue (`ON DELETE CASCADE`), so does a deleted account.
- A marker row does not copy its scene: markers can move to another scene (duplicate merges),
  the queue follows.
- Size limit per queue: `watch_later.max_items` (config, default 1000, `0` = no limit). An add
  that would exceed it is refused as a whole (`400`, `WATCH_LATER_FULL`).

### What is shown

An item is listed (page, IDs, badge, homepage widget, play mode) only while it is playable for
its owner:

- its scene (the marker's scene for a marker) is neither trashed nor deleted;
- a marker is still one the user sees: their own, or one of a user who shares their markers
  (`VisibleMarkersSQL`);
- marker items need `watch_later:markers` (below): without it they are neither listed nor
  added.

Hidden items are kept, not deleted: they come back when the scene is restored, the marker
shared again or the permission granted again. Scenes are redacted like every scene payload
(`FileVisibility`: no size, path or technical field without the `files:*` permissions).

### Watched items

- A scene is watched when the player reports a completed watch (`POST /scenes/:id/watch` with
  `completed: true`: the video ended, or the page was left within the last seconds), from any
  page, not only from the queue. Goon2gether lobbies (`keep_resume`) do not count.
- A marker is watched when the queue play mode reaches the end of its range (or the end of its
  scene, for a marker without an end): the watch page calls
  `POST /watch-later/markers/:markerId/watched`.
- Then, with the setting **Remove once watched** on (default), the item leaves the queue; off,
  it stays, marked watched (dimmed on the page, `watched_at`), until "Clear watched".

## Permissions

| Permission | Group | Gives | Default grant |
|---|---|---|---|
| `watch_later:use` | Watch later | Keep a personal queue: add, remove, reorder, clear and play scenes; the page, the nav entry, the card and watch page buttons, the bulk action, the homepage widget | `user`, from `scenes:view` |
| `watch_later:markers` | Watch later | Queue markers too (marker cards, Markers tab of the watch page, picker Markers tab); without it marker items are hidden | `user`, from `scenes:view` |

Every `/watch-later` route needs `watch_later:use`; reading and adding need `scenes:view` as
well (`403` otherwise), marking a marker watched needs `watch_later:markers`. The superuser role
has both, like every permission. The frontend gates every entry point with
`watch_later:use` and `scenes:view` (`stores/watchLater.ts`, `canUse`).

## API

All routes are under `/api/v1/watch-later`, for the signed-in user's own queue.

- `GET /watch-later` (`scenes:view`): `{items: [{id, kind: "scene"|"marker", position,
  added_at, watched_at, scene: SceneListItem, marker: {id, user_id, timestamp, end_timestamp,
  label, color, has_thumbnail, thumbnail_version} | null}], count, max_items}` in queue order.
- `GET /watch-later/ids` (`scenes:view`): `{scene_ids, marker_ids, count}`, in queue order (the
  "in watch later" state of the cards and the nav badge).
- `POST /watch-later` (`scenes:view`): `{scene_ids, marker_ids, position}` where `position` is
  `top`, `bottom` or absent (the user's setting). At most 1000 IDs per request. Every scene must
  exist and be live, every marker visible to the user, else nothing is added (`404`
  `WATCH_LATER_SCENE_NOT_FOUND` / `WATCH_LATER_MARKER_NOT_FOUND`, the same answer for a marker
  that does not exist and one the user may not see). `marker_ids` without
  `watch_later:markers`: `403`. Answers `{changed: added, skipped: already queued}`. Items added
  at the top keep the order given (the first one ends up first).
- `POST /watch-later/remove`: `{scene_ids, marker_ids, item_ids}` (any of them):
  `{changed: removed, skipped}`.
- `PUT /watch-later/order`: `{item_ids}`, the items in their new order (`204`). Items of the
  user that are not listed (e.g. hidden ones) keep their relative order after them; IDs of other
  users are ignored.
- `DELETE /watch-later` (`?watched_only=true`: only the items marked watched): `{removed}`.
- `POST /watch-later/markers/:markerId/watched` (`watch_later:markers`): the end of a queued
  marker was played (`204`, also when the marker is not queued).

Every change publishes the personal SSE event `watch_later:changed` (no data,
`EventBus.PublishToUser`, targeted prefix `watch_later:` in `sse_filter.go`): the other tabs and
devices of the user reload `GET /watch-later/ids` (cards, badge), the queue page and the widget
reload too.

## Settings

Settings > Player > Watch Later (`user_settings`, saved with the other settings through
`PATCH /settings`):

| Setting | Values | Default |
|---|---|---|
| `watch_later_auto_remove` | Remove an item once watched to the end; off, it is marked watched | `true` |
| `watch_later_add_position` | Where new items go: `top` or `bottom` | `bottom` |

## Frontend

- `stores/watchLater.ts`: the queued scene and marker IDs and the count, started by
  `header/LiveSources.vue` for users with the permissions, reloaded on `watch_later:changed` and
  on SSE reconnection; buttons change it optimistically (the server answer or the event
  confirms). `version` increases on every change.
- `components/watch-later/Toggle.vue` (`<WatchLaterToggle>`), one click add/remove:
  - `card`: on scene cards (`SceneCard.vue`), top right, shown on hover like the selection
    checkbox on the left, and always (lava) while the scene is queued; the top right badge zone
    of the card template moves down under it, like the top left one under the checkbox. Not
    shown in the card template editor preview;
  - `bar`: the watch page bar, next to Share. Shortcut **W** on the watch page (keyboard
    shortcuts modal, and "Add to / Remove from Watch later" in the command palette while a scene
    is watched);
  - `icon`: marker cards of the markers pages; `row`: rows of the Markers tab of the watch page.
- Bulk selection bar (`bulk/Toolbar.vue`): "Watch later" adds the selected scenes in one request
  and shows the result on the button.
- Page `/watch-later` (`pages/watch-later.vue`, `watch-later/List.vue`, `watch-later/Actions.vue`):
  Play all, Shuffle, Add (search picker: Videos, and Markers with `watch_later:markers`), Clear
  watched, Clear all (confirmation), drag and drop reordering (and move buttons for keyboards and
  touch screens), remove. Works on phones (move to top/bottom and remove stay visible).
- Nav entry `watch_later` (`utils/navRegistry.ts` and `internal/core/nav_layout_catalog.go`,
  permission `watch_later:use`, default place: nav row after Playlists) with the queue count as
  live badge (`useHeaderItems`); on phones it is a page of the Menu sheet (or a tab, if the user
  moves it first). Command palette page "Watch later".
- Play mode: the watch page with `?queue=watch-later&pos=N[&shuffle=seed][&t=start]`
  (`utils/watchLater.ts`, `watchLaterItemQuery`). It reuses the playlist player
  (`usePlaylistPlayer.loadQueue`): same sidebar, mobile bar, shuffle and auto-advance setting.
  The queue is read once when the mode opens: items watched meanwhile stay in the play order
  until the page is left. A marker plays from its start; with an end, its range plays then the
  next item comes at once (like a marker playlist), without an end it plays to the end of its
  scene and the next item follows the auto-advance setting. No resume point is saved (each
  scene keeps its own resume position).
- Homepage widget `watch_later` (`internal/core/homepage_widget_watch_later.go`,
  `homepage/widgets/WatchLater.vue`, config `widget-config/WatchLater.vue`): the next scenes of
  the queue (a marker shows its scene, each scene once), "N in your queue", Play all. Config
  `hide_watched` (default on). Without `watch_later:use` it gives `{"forbidden": true}`.
  Reloaded when the queue changes.

## Tests

- Go: `core/watch_later_service_test.go` (service, settings options, widget), 
  `api/v1/handler/watch_later_handler_test.go` (routes, marker permission, redaction, completed
  watch hook, SSE targeting), `data/watch_later_repository_integration_test.go` (positions,
  visibility, reorder with hidden items, watched, limit, concurrent adds, cascades),
  `migrator/watch_later_migration_integration_test.go`.
- Web: `web/tests/watchLater.test.ts` (play queue, query, list moves); the nav registry tests
  check the new item on both sides.
