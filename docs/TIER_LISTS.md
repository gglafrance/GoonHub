# Tier lists

Scenes, actors, studios or markers sorted into tiers (S, A, B, C, D by default), by hand or from
the duel ranking (`docs/DUELS.md`). An account keeps up to `max_lists_per_user` lists (50) of up
to `max_items_per_list` items (500), one type each.

## Pages

| Path | What |
|---|---|
| `/tier-lists` | **Mine**, **Friends and follows**, **Everyone** (the lists of others one may see), filter by type; New tier list |
| `/tier-lists/<uuid>` | The list: the editor for its owner, a read-only board for the others |

The **Tier lists** nav entry (permission `tier_lists:view`, by default in the nav row) and the
command palette open the first one. Its cards show the covers of the best placed items, the best
tier filled and how the items spread over the tiers.

## Tiers

1 to 20 tiers; each has a name, a color, a **share** and a **lowest
rating**. Settings of a list > Tiers: rename, recolor, add, remove, move up or down. The items of a
removed tier go back to the tray. The colors are data of the list, not of the theme.

The items that are not placed stay in the **tray** under the tiers, shown to the owner only.
**Duel them** starts duels limited to them.

## Automatic filling

A list can have a **pool** (the sources of `docs/DUELS.md`, "Pools"). **Refresh from my ranking** computes the
places from the ranking and shows what would change (items added, moved, removed) before anything
is written:

1. the items of the pool come in; those a refresh took from it and that left it go away. Items
   added by hand never leave. Items hidden from the duels are not added;
2. an item with a **reliable** rank goes to its tier:
   - **by share**: the ranked items of the list are cut from the best to the last by the shares
     (10, 20, 40, 20 and 10 % by default; they are relative, their sum does not have to be 100);
   - **by rating**: the first tier whose lowest rating it reaches (1800, 1650, 1500, 1350, none);
     an item below all of them stays in the tray;
3. an item without a reliable rank waits in the tray.

**An item moved by hand stays where it was put** (a pin on it), at its place in the tier, and
still counts in the shares. **Unpin** (selection bar) gives it back to the next refresh.

The preview has a hash of its result. Applying sends it back: when the ranking, the pool or the
list changed meanwhile, the answer is `409 TIER_LIST_PLAN_CHANGED` and the new preview is shown.
A list never refreshes by itself.

## Cards

Three sizes (**Small**, **Medium**, **Large**), remembered in the browser with the settings of the
viewer (`goonhub:tier-lists`). Every item of a row has the same height; its width follows the
format of the video (a portrait one is not cropped). Under it: title, duration, actors, studio,
the stars and the like of the reader, the views; for an actor or a studio the number of videos.
Small cards keep the title and the stars.

Hovering one with a mouse plays its preview: the animated thumbnail of a marker, the preview or the
frames of a scene, with the sound when the preview sound is on. Only the card under the pointer
has a video.

## Viewer

A click on a card (Enter, or its play button) opens it over the list, for the owner as for the readers:

- a **scene** plays from its start, a **marker** plays its exact range (without an end: the
  default duration of a marker), an **actor** or a **studio** shows its page summary and plays its best videos
  (up to 12: those the reader rated, then the most viewed);
- one `<video>` for the whole list, with the source choice and the fallbacks of the mosaic (direct, remux,
  transcode; `useMosaicPlayback`);
- its tier, its place in it and in the list; the owner moves it to another tier there; stars, like,
  Watch later, mosaic, link to its page;
- **previous and next** in the order of the tiers, as they were when it opened: moving an item does
  not change what comes next. **Auto-next** goes on by itself; without it a marker loops.

**Play** plays the whole list, the play button of a tier that tier, the one of the selection bar
the selection, one after the other. **Mosaic** plays the first 9 at once (`docs/MOSAIC.md`).

The URL holds it (`?item=<id>`, `&play=all` or `tier-<key>`): the Back button closes it.

It counts in the history and the views as on the watch page (after 5 seconds really played, a
shorter video when played whole), **without moving the resume position**. The friends do not see it
as "watching". The mini-player does not open on this page.

| Keys | |
|---|---|
| ↑ ↓, Page up, Page down | Previous, next |
| ← → | 10 seconds back, forward |
| Space, K | Pause, play |
| M, + and - | Sound |
| F | Fullscreen |
| L | Like |
| S A B C D..., 1 to 9, 0 | Move to that tier (its first letter, or its number), 0 for the tray; owner only. A tier wins over the shortcut with the same letter |
| Escape | Close |

## Editor

Pointer drag and drop (mouse, touch, pen: `usePointerDrag`, shared with the profile editor), of
one item or of the selection. A click opens the viewer; to select: the checkbox of a card,
Ctrl + click, Shift + click (up to there), a long press on touch, or the **Select** button. While
something is selected a click selects too. The bar at the bottom moves, plays or removes the
selection.

| Keys | |
|---|---|
| Arrows | Move the focus between the items and tiers |
| Shift + arrows | Move the item in its tier, or to the tier above or below |
| S A B C D..., 1 to 9, 0 | Put the item (or the selection) in that tier, 0 for the tray |
| Enter | Open in the viewer |
| Space | Select |
| Delete | Remove from the list |
| Escape | Clear the selection |

A move shows at once and is saved in the background, one request at a time. Every change locks the
list and bumps its `version`; the other tabs of the owner follow with the personal event
`tier_list:changed` (`{uuid, version, what}`). The settings are saved with `expected_version`
(`409 TIER_LIST_VERSION_CONFLICT`).

## Who sees a list

Each list has its audience, private by default: `private`, `friends`, `mutuals`, `followers`,
`public` (`docs/SOCIAL.md`). The privacy item `tier_lists` only decides whether the profile lists
them. Sharing with friends, mutuals or followers needs `tier_lists:share`, `public` needs `tier_lists:publish`; the
reader needs `tier_lists:view`. No administrator bypass: a moderator (`tier_lists:moderate`) can only
make a **public** list private.

A viewer sees the placed items **they may see themselves**: no trashed scene, no marker that is not
shared with them, and the tray is never sent. The number of items is the one they see.

- **Duplicate** (**Make my version** on the list of somebody else): a private copy with the same tiers and the items the viewer sees. In the copy of
  somebody else's list the placed items count as placed by hand, so that a refresh does not
  replace that person's choices until asked to.
- **Compare**: two lists of the same type, the biggest disagreements first. The heights are
  compared, not the names: the lists may have different tiers. Also the agreement in percent and
  how many items only one of them places.
- **Share** (the usual dialog, `docs/MESSAGES.md`): the card is resolved for its reader; a list they
  are not in the audience of is "private". Sharing does not open the list.
- **Profile**: the block `tier_lists` (`docs/PROFILES.md`).

## Playlist from tiers

Scene and marker lists: choose the tiers, get a playlist (video or marker) in the order of the
list. Needs `playlists:create`; works on the list of somebody else too, with the items the viewer sees.

## Export as an image

Built in the browser (`utils/tierListImage.ts`, a canvas): name, tiers with their colors, pictures
of the placed items, with or without their names; PNG, 1280 px wide, a
large list being scaled down to 16 megapixels (the most Safari draws). Nothing is stored on the server. The pictures are those of the library: the image is no more
private than the place it is posted to.

## API

Base `/api/v1`, `scenes:view` and `tier_lists:view`; the changes also need `tier_lists:create`.

| Route | What |
|---|---|
| `GET /tier-lists` | `?scope=mine\|others&type&user_id&related=true&page&limit` (`related`: friends and follows) |
| `POST /tier-lists` | `{item_type, name, description, visibility, tiers, auto_by: share\|rating, pool, item_ids, fill}`; `fill` places the pool from the ranking at once; without it the pool is only remembered |
| `GET`, `PUT`, `DELETE /tier-lists/:uuid` | |
| `POST /tier-lists/:uuid/items` | `{item_ids}` or `{pool}`: into the tray |
| `POST /tier-lists/:uuid/items/move` | `{item_ids, tier, before_id}`; `tier` `""` = tray, `before_id` 0 = at the end |
| `POST /tier-lists/:uuid/items/remove`, `/items/unpin` | `{item_ids}`; unpin: none = all |
| `GET /tier-lists/:uuid/refresh` | The preview and its hash |
| `POST /tier-lists/:uuid/refresh` | `{hash}`: applies it |
| `POST /tier-lists/:uuid/duplicate` | `{name}` |
| `GET /tier-lists/:uuid/compare/:other` | |
| `POST /tier-lists/:uuid/playlist` | `{name, tiers}` (`playlists:create`) |
| `POST /tier-lists/:uuid/unpublish` | `tier_lists:moderate` |

The items carry what the cards show, read in one query for the whole list and for its reader:
`stars`, `liked`, `views`, `studio`, `actors` (6 at most), `scene_count` (actors and studios). The
lists of `GET /tier-lists` have `tier_counts`, the number of items by tier key.

Errors: `TIER_LISTS_DISABLED`, `TIER_LIST_NOT_FOUND` (also for a list one may not see),
`TIER_LIST_VERSION_CONFLICT`, `TIER_LIST_PLAN_CHANGED`, `TIER_LIST_LIMIT`, `TIER_LIST_FULL`,
`TIER_LIST_EMPTY_TIERS`, `TIER_LIST_SHARE_FORBIDDEN`, `TIER_LIST_PUBLISH_FORBIDDEN`.

Settings: `docs/DUELS.md`, "Settings".

## Code

`internal/core/tier_list_plan.go` (moves and refresh, pure), `tier_list_service.go`,
`tier_list_items.go`; `internal/data/tier_list_*.go` (`tier_list_details.go`: the figures of the
cards); `handler/tier_list.go`;
`web/app/pages/tier-lists/`, `components/tier-lists/`, `composables/useTierListEditor.ts`.
Viewer: `components/tier-lists/Viewer.vue` and `viewer/`, `composables/useTierViewer.ts` (order, URL),
`useTierViewerPlayer.ts` (video, history), `utils/tierViewer.ts` (pure, tests in `web/tests/tierViewer.test.ts`).
