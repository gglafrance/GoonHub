# Profile pages

Letterboxd-like profile pages: `/u/<username>` shows a header (avatar, display name, bio,
banner, join date, relation counts and actions) and the **blocks** its owner composed (favorite
videos, favorite markers, recent activity, stats...). It builds on the social graph and the
privacy framework (`docs/SOCIAL.md`): read "Privacy framework" there first.

## Model

- **Profile** (`user_profiles`, migration 100, one row per user who edited theirs; no row = the
  defaults): display name, bio, avatar version, banner (none, a scene thumbnail, or an uploaded
  image), block layout.
- **Showcases**: the favorite videos (`user_profile_favorite_scenes`) and the favorite markers
  (`user_profile_favorite_markers`), ordered, at most `profiles.max_showcase_items` (default 4)
  each. The owner picks scenes still in the library and markers they see (their own, or those of
  users who share theirs, `users.share_markers`).
- **Tabs** (`user_profiles.tabs`, migration 103): the ordered tabs, each made of **sections**
  (rows with a column template) holding **blocks** (`{id, type, visible, locked_placeholder,
  config}`), see "Tabs and sections". NULL = derived from the older **layout** column (one list
  of blocks, migration 100), itself NULL for the default layout.
- **Custom lists** (`user_profile_lists`, migration 103): search criteria run with the owner's
  interactions, see "Custom lists".

Display names and avatars are identity, like usernames: every signed-in user sees them (lists,
directory, header), whatever the privacy settings. The bio and the banner are part of the
profile page and follow the `profile` item.

## What a viewer sees

`ProfileService.Get` (`internal/core/profile_service.go`), for every viewer (superusers
included, no administrator bypass):

1. The social summary (identity, relationship, counts, `visibility`) as `GET
   /social/users/:username` gives it.
2. If the viewer may not see the `profile` item: nothing else (no bio, banner nor block).
3. Else the bio, the banner (a scene banner only for viewers with `scenes:view` and a scene still
   in the library), the tabs the viewer may open, and the visible blocks of the asked tab
   (`?tab=`), section by section, column by column:
   - a block whose `ViewerPermission` the viewer lacks is omitted (e.g. no scene block without
     `scenes:view`);
   - a block whose privacy item the viewer may not see is omitted, or, when the owner turned on
     `locked_placeholder`, sent as `{locked: true}` without any data (the UI shows "Private");
   - otherwise the block is fetched. A block that fails is sent as `{failed: true}` (logged), the
     page still loads.

The privacy items of all the blocks are read in one `PrivacyService.Visibility` call (two
queries at most). The server never fetches, let alone sends, the data of a hidden block. The
owner always sees all their visible blocks; the UI hides empty blocks from other viewers.

Choice made: hidden blocks are omitted by default (the existence of a block says something), the
placeholder is opt-in per block.

### Redaction

Scenes in blocks are `SceneListItem` converted with the viewer's file visibility
(`response.ToSceneListItem`, `docs/RBAC.md`): no size without `files:view_size`, no path
without `files:view_paths`. Every scene query skips trashed and deleted scenes, so a viewer only
gets scenes they could browse anyway (and the scene blocks need `scenes:view`). The stats block
never carries file information. Playlist covers need `scenes:view`.

### Markers

A profile exposes the owner's markers in the blocks the owner made visible: that is their point.
`recent_markers` lists the owner's own markers; `favorite_markers` the markers the owner picked
among those they see (theirs or shared with them; a marker whose owner stops sharing disappears
from the showcase). The audience of these blocks sees those markers even if the owner does not
share their markers (`users.share_markers`). Marker thumbnails use the versioned URLs
(`/marker-thumbnails/:id?v=`); a click plays the marker range on the watch page (`?t=&end=`).

## Blocks

| Type | Privacy item | Viewer permission | Options | Default layout |
|---|---|---|---|---|
| `favorite_scenes` | `favorites` | `scenes:view` | | shown |
| `favorite_markers` | `favorite_markers` | `scenes:view` | | shown |
| `recent_watches` | `activity` | `scenes:view` | `count` 2-24 (8) | shown |
| `most_watched` | `activity` | `scenes:view` | `count` (8), `period` week/month/year/all (month) | hidden |
| `recent_markers` | `recent_markers` | `scenes:view` | `count` (8) | hidden |
| `liked_scenes` | `liked` | `scenes:view` | `count` (8) | hidden |
| `stats` | `stats` | `scenes:view` | `period` (all) | shown |
| `ratings` | `ratings` | `scenes:view` | | shown |
| `jizz` | `jizz` | `scenes:view` | `count` (6) | shown |
| `activity_calendar` | `activity` | | `weeks` 4-104 (26), `metric` views/jizz/both (views) | shown |
| `playlists` | `playlists` | `playlists:view_public` | `count` (6) | shown; the owner's playlists the viewer sees, each by its own audience (`docs/PLAYLISTS.md`); "See all" opens `/playlists?owner=user&user_id=` |
| `exploration` | `exploration` | `scenes:view` | | hidden; share of the library explored, tags and actors entered (`docs/LIBRARY_MAP.md`) |
| `tier_lists` | `tier_lists` | `tier_lists:view` | `count` (4) | shown; the owner's tier lists the viewer sees, each by its own audience (`docs/TIER_LISTS.md`), empty while the tier lists are turned off; "See all" opens `/tier-lists?scope=others&user_id=` |
| `friends` | `friends_list` | | `count` (8) | shown |
| `custom_list` | the list's (below) | `scenes:view` | `list_id`, `count` 2-24 (6), `display` grid/row (grid), `figures` list/auto/jizz/rating/liked/views/none (list) | never (placed by the owner, several times) |

Periods: `week` = last 7 days, `month` = last 30 days, `year` = last 365 days, `all`.

- `stats`: watch time (sum of the watch durations), views, distinct videos watched, O (dated O
  of the period; all time also counts the undated totals), and as totals liked videos, markers,
  ratings and the average rating; the top 5 tags, actors and studios by views of the period.
- `ratings`: the Letterboxd-like chart of the owner's ratings: one bar per half star from 0.5
  to 5 (empty bars included), the number of ratings (`total`) and their average. A bar opens
  the ratings list filtered on that value. Payload: `{buckets: [{rating, count}], total,
  average}`.
- `jizz`: the O total and the number of videos (`{total, scenes}`, block `total` = videos), and
  the videos jizzed to last with their O count (`jizz_count`) and the date of the last O (`at`).
- `liked_scenes`, `ratings` and `jizz` have a "See all" link to their full list (below).
- `activity_calendar` reuses the `activity_calendar` homepage widget for the owner (daily
  counts and streaks only) and its frontend component.

A stored layout is normalized when read: unknown types and invalid options are dropped, block
types added later are appended hidden (they do not appear on customized profiles by
themselves). Saving a layout refuses unknown types, duplicates, unknown options and out of range
values (`400`), and appends the missing types hidden.

### Adding a block

1. Backend: create `internal/core/profile_block_<type>.go` with an `init()` calling
   `registerProfileBlock(ProfileBlockSpec{...})`: type, label, description, privacy item (an
   existing one or a new one, see `docs/SOCIAL.md`, "Adding a privacy item"), the viewer
   permission if the block shows library content, options (`ProfileOptionInt` with min, max,
   default, or `ProfileOptionChoice` with choices; validated generically), default visibility,
   order, and `Fetch(ctx, deps, req)`. Fetch only reads data of `req.OwnerID` (the service already
   checked the viewer), returns `ProfileBlockData` (scenes as `data.Scene`, redacted by the API
   layer; markers as `data.WidgetMarker`; any JSON payload in `Widget`; `Total`; `Empty`).
   Repository queries go in `data.ProfileRepository` (regenerate the mock). Add a test.
2. Frontend: create `web/app/components/profile/blocks/<PascalType>.vue` with the props
   `{ block: ProfileBlock, owner: boolean }` (`ProfileBlockRenderer` finds it by name and frames
   it: title, locked, failed and empty states), the payload type in `types/profile.ts` and the
   icon in `PROFILE_BLOCK_ICONS` (`utils/profile.ts`).
3. Document it in the table above. The editor's palette lists it from `block_types`; give it a
   schematic in `ProfileEditorPaletteThumb` (`SHAPES`, video cards by default).

## Lists

Next to the blocks, a profile has full lists, opened from tabs under the header (Profile, Likes,
Ratings, Jizz) and from the "See all" links of their blocks:

| List | Page | Privacy item | Sorts (default first) | Figures on each item |
|---|---|---|---|---|
| Liked videos | `/u/<name>/likes` | `liked` | `liked_desc`, `liked_asc` | `at` (like date) |
| Rated videos | `/u/<name>/ratings?rating=` | `ratings` | `rating_desc` (then most recently rated), `rating_asc`, `rated_desc`, `rated_asc` | `rating`, `at` (rating date) |
| Jizz | `/u/<name>/jizz` | `jizz` | `recent` (last O), `count_desc` (most O, then most recent) | `jizz_count`, `at` (last O) |

Rules (`internal/core/profile_lists.go`, for every viewer, superusers included):

- The viewer needs `scenes:view`, and the owner's `profile` item and the list's item must let
  them see it (`CanViewAll`), else `403 PRIVACY_RESTRICTED`. Nothing is read before. The ratings
  chart follows the `ratings` item too: its counts are never sent to someone who may not see it.
- `GET /profiles/users/:username` tells which lists the viewer may open (`lists: {liked,
  ratings, jizz}`, the tabs), in the same privacy call as the blocks.
- Scenes are the live ones only (trashed and deleted ones skipped, in the counts too), redacted
  with the viewer's file visibility. With `?card_fields=` (the user's card template, as on `GET
  /scenes`) the items get the template fields and the response the **viewer's** sidecar maps
  (`ratings`, `likes`, `jizz_counts`, `watched`), so the card badges mean "me" as everywhere
  else; the owner's figures are on the items (`rating`, `jizz_count`, `at`).
- Ratings are half stars from 0.5 to 5 (`InteractionService.SetRating`). The chart rounds a
  rating to its nearest half star (`ROUND(rating * 2) / 2`, for imported ratings with one
  decimal) and the `rating` filter selects the same bucket, so a bar and its list always match.
  `rating` must be a half step in 0.5..5 and is only accepted by the ratings list (`400`).
- Jizz: the videos with a count above 0 (`user_scene_jizzed`); the last O is the last dated
  event (`user_scene_jizz_events`), else the last change of the count.
- Pagination: `page`, `limit` (default 24, max `pagination.max_items_per_page`); the UI uses the
  user's page size and infinite scroll setting.

Choice made: `ratings` and `jizz` default to `friends`, like the other activity items. Jizz is
the most sensitive one: users who want it for themselves set it to "Only me" in Settings >
Privacy (or the block's audience in Edit profile > Blocks).

## Tabs and sections

A profile has tabs, in the owner's order:

- built-in: `profile` (the main tab, always shown, made of sections), `likes`, `ratings`, `jizz`
  (the full lists above; each can be hidden). Each built-in tab appears once, its id is its kind,
  its title and icon are fixed;
- custom tabs (`kind: custom`): a title (1-40 characters), an optional Nuxt icon name
  (`set:name`), a slug (from the title when empty; unique, `[a-z0-9-]`), shown or hidden, made of
  sections like the profile tab.

A section is `{id, template, columns}`: the template is one of `1` (one column), `1-1` (two
equal), `1-1-1` (three equal), `2-1` (2/3 + 1/3), `1-2` (1/3 + 2/3) (`core.ProfileSectionTemplates`,
widths in twelfths); `columns` holds the blocks of each column. Columns stack on small screens.
A block id is unique in the profile (`[a-z0-9][a-z0-9_-]{0,31}`, like tab and section ids); the
same block type may appear several times (one stats block per period, a custom list block per
list).

Saving (`PUT /profiles/me/tabs`) refuses (`400`) unknown kinds, templates, block types or
options, invalid or duplicate ids or slugs, a built-in tab twice or with another id, a custom tab
without title, sections on a list tab, a column count that does not match the template, a
custom list block without one of the owner's lists, more than `profiles.max_tabs` tabs (8, the
built-in ones included), `profiles.max_sections` sections per tab (12) or
`profiles.max_blocks_per_tab` blocks per tab (24); missing built-in tabs are appended. Reading
never fails: unknown kinds, blocks and options are dropped, extra columns join the last one.

Migration of older profiles (in code, `NormalizeProfileTabs`): a profile without tabs is read as
the profile tab holding one full-width section with the blocks of its layout in order (the
older normalization: missing types appended hidden, block ids = their type), followed by the
list tabs: it renders exactly as before. `PUT /profiles/me/layout` (the older API) still works:
it replaces the profile tab with one such section.

Who sees a tab (choice made: tabs have no audience of their own, they follow their blocks):

- the profile tab: every viewer of the profile;
- a list tab: shown by its owner and visible to the viewer (its privacy item and
  `scenes:view`);
- a custom tab: shown by its owner and holding at least one block the viewer gets (visible, or
  sent as a locked placeholder). Its owner always sees it. A hidden or unknown tab asked with
  `?tab=` answers the profile with `tab_missing: true` and no sections.

One `Visibility` call reads every privacy item of all the tabs (blocks, custom list
dependencies, list tabs); only the blocks of the served tab are fetched.

## Custom lists

A custom list is a title, search criteria and an audience. The criteria are the saved search
filters (`data.Filters`: text, tags, actors, studio, resolution, duration, size, dates, status,
liked, rating, O and marker filters) and a sort among the search sorts, which include sorts on
the user's own interactions (`core/search_user_sorts.go`): `my_rating_desc`, `my_rating_asc`,
`liked_at_desc`, `my_views_desc`, `last_watched_desc` besides the O sorts (`jizz_count_*`,
`last_jizz_*`). A list may also follow one of the owner's saved searches (`saved_search_uuid`):
while it exists its current filters are used (a copy is kept in `filters`). The criteria are
stored typed and validated (lengths, known sorts, resolutions, match types, dates, ranges; no
query text reaches SQL). At most `profiles.max_lists` lists per user (20).

The list runs with the **owner's** interactions (their likes, ratings, O, views, markers) through
the search (`SearchService`), so a criterion on them reveals owner data. Each one depends on a
privacy item:

| Criterion | Privacy item |
|---|---|
| liked, `liked_at_desc` | `liked` |
| rating range, rated / unrated, `my_rating_*` | `ratings` |
| O range, `jizz_count_*`, `last_jizz_*` | `jizz` |
| watched / unwatched, `my_views_desc`, `last_watched_desc` | `activity` |
| with / without markers, marker labels | `recent_markers` |

A viewer gets a list (its block, or `GET .../lists/:id`) only when they have `scenes:view`, pass
the `profile` item, the list's own audience (default `public`) and every item its criteria
depend on (no administrator bypass), and have `files:view_size` when the criteria use sizes
(size bounds or sorts). Otherwise the block is omitted or locked and the page answers `403
PRIVACY_RESTRICTED`. The search runs with the viewer's file permissions: without
`files:view_paths` the text is not matched on paths. Trashed scenes are skipped and the scenes
redacted for the viewer. A viewer never gets the criteria, only the title. Tags that do not
exist make the list empty (never wider). The editor shows the dependencies of a list and their
current audiences (`dependencies` of `GET /profiles/me/lists`).

The `custom_list` block shows the first `count` videos (grid or compact row) with a "Browse"
link to `/u/<name>/lists/<id>` (the whole list, paginated, the user's card template). A deleted
list leaves its blocks empty: they are shown to nobody.

### Figures

Under each card, a list may show the owner's figures behind it, like the built-in lists
(`core/profile_list_figures.go`, `user_profile_lists.figures`, migration 105):

| Figure | Shows | Privacy item |
|---|---|---|
| `jizz` | "12 O · last 2 days ago" (O count, last dated O) | `jizz` |
| `rating` | the owner's rating as stars | `ratings` |
| `liked` | "Liked 2 days ago" | `liked` |
| `views` | "34 views · last 3 days ago" (views, last watch) | `activity` |

The list setting `figures` is `auto` (default), `none` or one figure. `auto` takes the main
figure from the sort (`jizz_count_*`, `last_jizz_*` -> `jizz`; `my_rating_*` -> `rating`;
`liked_at_desc` -> `liked`; `my_views_desc`, `last_watched_desc` -> `views`) and adds one from
the filters on the owner's interactions (O range -> `jizz`, rating range or rated -> `rating`,
liked -> `liked`, watched -> `views`; unrated and unwatched have nothing to show), two figures
at most. So the presets (Top O, Top rated, Recently liked, Most watched) show theirs and a list
on library data only (Newest) shows none. A `custom_list` block may override the setting
(`figures` option; `list` = the list's). The editor (Edit profile > Custom lists) has a toggle
and the choice (auto names what it picks); `auto_figures` of `GET /profiles/me/lists` is what
auto shows for the current criteria.

Privacy, for every viewer (no administrator bypass): a figure is sent only when the viewer
passes its privacy item, checked on its own even if the list does not depend on it (a rating
shown on a Top O list needs `ratings` as well as `jizz`); otherwise it is dropped and the list
stays visible. The items are read in the same `Visibility` call as the rest of the page, and a
dropped figure is never read. Figures are read for the scenes shown only (one or two batched
queries per figure).

A custom list uses its own compact card (`ProfileListCard`: thumbnail, duration, title), in the
block (grid and compact row) and on the Browse page. The figures are badges on the thumbnail: an
icon and a short value without unit ("12" next to the O icon, "4.5" next to the star, "3d" next to
the heart, "34" next to the eye), the details in the tooltip ("12 O, last 3 days ago").

## Images

Avatars and uploaded banners are GoonHub data, stored in `profiles.image_dir` (default
`./data/metadata/profiles`, in Docker `/app/data/metadata/profiles`, the data volume; never a
media directory): `avatars/<user_id>_<sm|md|lg>.jpg` (64, 160, 400 px squares) and
`banners/<user_id>_<md|lg>.jpg` (750x250, 1500x500).

Processing (`internal/core/profile_image.go`, standard library only):

1. The upload is read up to `profiles.max_upload_bytes` (default 8 MB; the request body is
   capped too).
2. The header is decoded first (`image.DecodeConfig`): only JPEG, PNG and GIF (first frame);
   at least 16x16, at most 20000 px a side and `profiles.max_image_pixels` (default 25 M)
   pixels, so a decompression bomb is refused before any decoding. Anything else is `400`.
3. The optional crop rectangle (`crop_x`, `crop_y`, `crop_w`, `crop_h`, source pixels, from the
   browser cropper) is clamped to the image, then reduced to the target aspect around its
   center (no crop = center crop).
4. Transparent pixels go on the app background, the image is resized with an area-averaging
   filter and re-encoded as JPEG (quality 88): metadata and extra frames are dropped.
5. Each size is written atomically (temporary file + rename); the version (Unix ms) is stored
   and appended to the URLs (`?v=`), so the files are cached for a year and a new upload is
   fetched at once. Removing an avatar or a banner deletes its files.

Uploads need `profiles:upload_images` and are limited per user
(`profiles.image_uploads_per_hour`, default 20, in memory, burst of half; `429
SOCIAL_RATE_LIMITED`). Removing an image needs no permission. EXIF orientation is not applied (a
phone photo may need rotating first).

The images are served to signed-in users only (cookie auth also works for `<img>`):
`/api/v1/profiles/avatar/:userId/:size` (no privacy item) and
`/api/v1/profiles/banner/:userId/:size` (needs the `profile` item), `Cache-Control: private,
max-age=31536000, immutable`. A scene banner is the scene thumbnail (`/thumbnails/:id?size=lg`).

## API

Every route needs a signed-in user. Editing one's own profile needs the `profiles:*`
permissions ("Permissions" below); the routes that pick scenes or markers need `scenes:view`.

| Route | Permission | Answer |
|---|---|---|
| `GET /api/v1/profiles/users/:username` | (`view_as`: the owner only, else `403`) | the social summary (`user`, `relationship`, `visibility`, `counts`, as `GET /social/users/:username`) + `bio`, `banner: {type, url, url_md, scene_id?} \| null`, `blocks: [...]` (the blocks of the served tab), `lists: {liked, ratings, jizz}`, `tabs: [{id, kind, title, icon?, slug?}]` (those the viewer may open), `tab`, `tab_missing?`, `sections: [{id, template, columns: [[block]]}]`, `view_as?`; `?tab=` a tab id or custom tab slug (default the profile tab); `?view_as=` `self`, `public`, `followers`, `mutuals` or `friends`: the page as that audience sees it ("Editor"; `400` for another value) |
| `GET /api/v1/profiles/users/:username/ratings/histogram` | `scenes:view` | `{buckets: [{rating, count}] (10, ascending), total, average}`; `403 PRIVACY_RESTRICTED` unless `profile` and `ratings` |
| `GET /api/v1/profiles/users/:username/ratings?rating=&sort=&page=&limit=&card_fields=` | `scenes:view` | list (below); needs `profile` and `ratings`; `400` for an unknown sort or a rating off the scale |
| `GET /api/v1/profiles/users/:username/likes?sort=&page=&limit=&card_fields=` | `scenes:view` | list; needs `profile` and `liked` |
| `GET /api/v1/profiles/users/:username/jizz?sort=&page=&limit=&card_fields=` | `scenes:view` | list; needs `profile` and `jizz` |
| `GET /api/v1/profiles/users/:username/lists/:id?page=&limit=&card_fields=` | `scenes:view` | `{list: {id, title}, data: [{scene, figures?}], figures: [kind], pagination, ratings?, likes?, jizz_counts?, watched?}` (`figures`: see "Figures"); `403 PRIVACY_RESTRICTED` unless visible (above); `404` unknown list |
| `PUT /api/v1/profiles/me/tabs` `{tabs}` or `{reset: true}` | `profiles:customize_layout` (a new custom tab: `profiles:custom_tabs`, else `403`) | `{tabs}` normalized; `400` (see "Tabs and sections") |
| `GET /api/v1/profiles/me/lists` | `scenes:view` | `{lists: [list]}` |
| `POST /api/v1/profiles/me/lists` `{title, filters, saved_search_uuid?, audience?, figures?}` | `scenes:view` | `201` list; `400` invalid criteria, title, audience, figures, unknown saved search or over the cap; `403` size criteria without `files:view_size` |
| `PUT /api/v1/profiles/me/lists/:id` (same body) | `scenes:view` | the list |
| `DELETE /api/v1/profiles/me/lists/:id` | | `204`; `404` |
| `GET /api/v1/profiles/me` | | edit state: `{user, display_name, bio, avatar_version, banner: {type, scene_id?, version, url?}, layout: [...] (the blocks of the profile tab), tabs: [...], lists: [list], section_templates: [{id, label, widths}], favorite_scenes: [SceneListItem], favorite_markers: [marker], block_types: [...], privacy: <GET /social/privacy>, limits: {max_showcase_items, bio_max_length, display_name_max_length, max_upload_bytes}}` |
| `PATCH /api/v1/profiles/me` `{display_name?, bio?}` | `profiles:edit` | the edit state; `400` over the limits |
| `PUT /api/v1/profiles/me/editor` `{display_name?, bio?, tabs?, reset_tabs?, privacy?, favorite_scene_ids?, favorite_marker_ids?, banner?, remove_avatar?}` | per change ("Editor") | the edit state; everything validated first, then saved in one transaction; `400` (any invalid part, nothing saved), `403` (a change without its permission, nothing saved) |
| `POST /api/v1/profiles/me/preview` `{tab, view_as, tabs?, privacy?}` | | the owner's page (as `GET /profiles/users/:username`) as `view_as` sees it (default `self`), with the draft tabs and privacy choices; `400` invalid draft |
| `POST /api/v1/profiles/me/blocks/preview` `{blocks: [{id?, type, config}]}` | `profiles:customize_layout` | `{blocks: [block]}` in the same order, as the owner sees them, hidden ones included; `400` unknown type or option, more than `max_blocks_per_tab` |
| `PUT /api/v1/profiles/me/layout` `{blocks: [...]}` or `{reset: true}` | `profiles:customize_layout` | `{blocks}` normalized |
| `PUT /api/v1/profiles/me/showcases/scenes` `{scene_ids}` | `scenes:view`, `profiles:edit` | `{scenes: [SceneListItem]}`; `400` too many, duplicate, unknown or trashed scene |
| `PUT /api/v1/profiles/me/showcases/markers` `{marker_ids}` | `scenes:view`, `profiles:edit` | `{markers}`; `400` for a marker the user does not see |
| `GET /api/v1/profiles/me/marker-candidates?q=&page=&limit=` | `scenes:view` | paginated markers the user sees, label or scene title containing `q`, newest first |
| `POST /api/v1/profiles/me/avatar` multipart `image` + `crop_*` | `profiles:upload_images` | `{version}` |
| `DELETE /api/v1/profiles/me/avatar` | | `204` |
| `POST /api/v1/profiles/me/banner` multipart `image` + `crop_*` | `profiles:upload_images` | `{version}` |
| `PUT /api/v1/profiles/me/banner` `{type: "scene", scene_id}` or `{type: "none"}` | (`scenes:view` and `profiles:edit` for a scene) | `204` |
| `DELETE /api/v1/profiles/me/banner` | | `204` |
| `GET /api/v1/profiles/avatar/:userId/:size` | | JPEG (`sm`, `md`, `lg`) or `404` |
| `GET /api/v1/profiles/banner/:userId/:size` | | JPEG (`md`, `lg`); `403 PRIVACY_RESTRICTED` unless the profile is visible |

A custom list (owner): `{id, title, filters, saved_search_uuid, follows_saved_search, audience,
dependencies: [{key, label, audience}], needs_size, figures, auto_figures, updated_at}`. The
figures of a custom list scene: `figures: {jizz_count?, last_jizz_at?, rating?, liked_at?,
views?, last_watched_at?}` (only the kinds sent); the `custom_list` block widget carries
`figures: [kind]` too. The limits also carry
`max_tabs`, `max_sections`, `max_blocks_per_tab`, `max_lists`; a block type `multi: true`
(custom_list).

A list: `{data: [{scene, at?, rating?, jizz_count?}], pagination: {page, limit, total_items,
total_pages}, sort, ratings?, likes?, jizz_counts?, watched?}` (the sidecar maps: the viewer's
own interactions, with `card_fields`).

A block: `{type, label, privacy_item, config, locked, failed?, unavailable?, empty, scenes?:
[{scene, at?, views?, rating?, jizz_count?}], markers?, widget?, total?}` (`config` with the
defaults filled in; `unavailable`: a block preview the owner lacks the permission for). A block type:
`{type, label, description, privacy_item, viewer_permission?, options: [{key, label, kind:
"int"|"choice", min?, max?, default, choices?}]}`.

The whole page is one request: the blocks are a handful of indexed queries each and the page
is shown at once (no block by block loading).

The social user cards (`/social/...` lists, directory, `GET /social/me` `user`) carry
`display_name` and `avatar_version` (0 = no avatar, initials).

## Frontend

- `pages/u/[username].vue` (orchestrator, parent route): loads the profile with the tab of the
  route (`tabKeyOfPath`), `ProfileHeader` (banner, avatar, names, `ProfileBio`, counts, badges
  and actions, `Edit profile` for the owner, a `presence` slot next to the name for an online /
  now watching badge), `ProfileTabs` (the tabs of `profile.tabs`, `tabPath`), the child page
  (`<NuxtPage>`, props `profile` and `owner`) and the relation lists (`SocialProfileLists`,
  opened from the counts).
- Child pages in `pages/u/[username]/`: `index.vue` and `t/[tab].vue` (a custom tab,
  `/u/<name>/t/<slug>`) render `ProfileSections` (the sections as 12-column grids from `md`,
  stacked below; the blocks: `ProfileBlockRenderer` + `components/profile/blocks/<Type>.vue`,
  sharing `ProfileScenesGrid`, `ProfileSceneFigure` and `ProfileMarkersGrid`; the frame shows
  "See all" for the blocks of `PROFILE_BLOCK_LISTS` and "Browse" for a custom list),
  `lists/[id].vue` (a custom list browsed in full; the cards of a custom list, there and in its
  block, are `ProfileListCard` with the figures as badges, helpers in `utils/listFigures.ts`, tests in
  `web/tests/listFigures.test.ts`),
  `likes.vue`, `ratings.vue` (the chart, a click on a bar toggles the `?rating=` filter, shown
  as a removable chip) and `jizz.vue`. The lists are `ProfileSceneList` (the user's card
  template and grid density, pagination or infinite scroll per the user setting, page and sort
  in the URL, the owner's figure under each card: `ProfileSceneFigure`); `ProfileListLocked`
  when the list is not visible.
- The ratings chart is `ProfileRatingHistogram` (muted bars, lava on hover and selection, a star
  at each end, tooltip "12 ratings of 3.5 stars (8%)", the average under it); its math is in
  `utils/ratingHistogram.ts` (tests in `web/tests/ratingHistogram.test.ts`).
- Edit mode (`?edit=1`, owner only): the profile editor (`components/profile/editor/`,
  "Editor" below) replaces the header, the tabs and the child page. The custom lists are edited in
  its "Custom lists" dialog (`ProfileEditLists`: presets Top O, Top rated, Recently liked, Most
  watched, Newest; `ProfileEditListForm`: title, audience, criteria or a saved search, the
  dependencies and their audiences, the figures (`ProfileEditListFigures`);
  `ProfileEditListCriteria`: the search interface on its own store, `useProfileListSearchStore`,
  with a preview of the first results), the showcases in the settings of their block
  (`ProfileEditShowcase`: reorder, remove, replace, and "Add" with the search picker
  `PickerModal`, Videos or Markers tab, multi-select up to the free slots, single select to
  replace a slot). The picker's Markers tab lists `GET /markers/all?live_only=true`: the markers
  the user sees on scenes still in the library, the same rule as `marker-candidates` (still used
  by nothing else in the UI).
- Avatars everywhere a user is shown: `SocialUserAvatar` (`userId`, `avatarVersion`,
  `displayName`, initials fallback), used by the user rows, the friends block and the header,
  where the avatar and name link to "My profile" (`useSocialStore().me`, from `/social/me`).
- Helpers: `useApiProfiles()`, `useDragReorder()` (the showcase thumbnails), `utils/profile.ts` (`avatarUrl`,
  `bioSegments` (links as text nodes, http(s) only), `cropFromView`, `moveItem`...), tests in
  `web/tests/profile.test.ts`; `utils/profileLayout.ts` (templates and column classes, ids,
  `moveBlock`, `neighbourPosition`, `setSectionTemplate`, tab paths, `criteriaDependencies`
  mirroring the server, presets), tests in `web/tests/profileLayout.test.ts`.

## Editor

The owner edits their profile in place (`/u/<name>?edit=1`): the real page with edit
affordances, a toolbar and an inspector. Everything goes to a local **draft**, saved at once.

### Draft, undo and save

- The draft (`utils/profileEditor.ts`, `ProfileDraft`) holds everything the editor changes: the
  display name and bio, the tabs with their sections and blocks, the audience of every privacy
  item, the two showcases, the avatar and the banner (a picked image is kept as a pending upload:
  the file, its crop and its size). Every edit is a pure function returning a new draft (tests in
  `web/tests/profileEditor.test.ts`).
- Undo/redo (`utils/undoHistory.ts`, tests in `web/tests/undoHistory.test.ts`): the history keeps
  the drafts (references, no copies), 100 steps. Edits of one group close in time (typing in a
  field, a slider, a resize, the arrows of one keyboard move) make one step. Ctrl+Z (Cmd+Z),
  Ctrl+Shift+Z or Ctrl+Y, and the toolbar buttons; text fields keep their own undo while focused.
- Save (toolbar or Ctrl+S): `editorChanges` compares the draft with the saved state and sends only
  what changed in **one** request, `PUT /profiles/me/editor`. The server validates every part
  first (the same rules as the single routes: limits of the identity, tabs and blocks, lists of
  the owner, audiences, showcase items still in the library and visible, banner scene) and checks
  the permission of each one, then writes them in one transaction (`ProfileRepository.SaveEditor`:
  the profile row, the showcases, the privacy settings): all or nothing. After the commit it
  removes the files of a removed avatar or replaced banner and notifies the privacy listeners
  (presence...). The pending images are uploaded after the JSON save (their own multipart routes,
  `profiles:upload_images`); if an upload fails, the rest stays saved and the image stays pending
  in the draft. A privacy choice equal to the item's default is sent as `default` (reset).
- Discard goes back to the saved state. Leaving the edit mode or the page with unsaved changes
  asks Save and leave / Discard / Keep editing (route guards of the editor); closing the browser
  tab asks the browser's confirmation (`beforeunload`).
- Custom lists are records of their own (criteria, audience): they are saved from their dialog at
  once, not with the draft; their blocks then refresh.

### Layout editing

- The tab bar shows every tab of the draft (hidden ones dimmed): a click edits it, its handle
  reorders the tabs, "+ Tab" adds a custom tab (`profiles:custom_tabs`).
- Each section is framed with its handle (reorder), its column layout as miniatures (one click),
  duplicate and remove; on two column sections a bar between the columns is dragged to resize
  them and snaps to the templates 1/3, 1/2 or 2/3 (`templateForSplit`; arrow keys on the bar).
  Columns stack on phones, like on the page.
- Each block is rendered as on the profile, with the owner's real data and its draft options;
  hidden blocks are rendered too, dimmed with a "Hidden" badge. Its controls: move handle,
  show/hide, duplicate, settings, remove. A click selects it. The content is inert (its links do
  not navigate while editing).
- The palette lists the block types with a schematic of each (`ProfileEditorPaletteThumb`): drag
  one into a column, or click it to add it to the column whose "Add a block" opened the palette
  (else the end of the first column).
- The inspector (a side panel from `lg`, a bottom sheet above the tab bar on phones, opened by a
  selection or the floating "+" button) shows the settings of the selection: a block (shown,
  "Private" placeholder, its options as sliders and segmented choices, the showcase content, the
  custom list, who can see it), a section (layout, move, duplicate, remove), a tab (title, icon,
  shown, move, delete), or the name, bio (with its rendering: line breaks and links) and images.
- Live block preview: as the options of a block change, the block re-renders with its new data.
  Previews are cached by type and options (`blockPreviewKey`, defaults filled in), so moving or
  toggling a block never fetches again; a block whose options change is fetched once its options
  rest for 300 ms, in batches (`POST /profiles/me/blocks/preview`, as the owner sees the blocks,
  hidden ones included, nothing stored). The page data seeds the cache. The showcase blocks are
  rendered from the draft without any request.
- Images: a picked file is cropped in the browser (`ProfileEditImageCropper`, square for the
  avatar, 3:1 for the banner) and shown at once in the header with its crop
  (`cropPreviewStyle`); it is uploaded on save.

### Drag and drop

`composables/usePointerDrag.ts`, no dependency: the Pointer Events (mouse, touch and pen alike;
the HTML5 drag events of the header layout editor and the showcases do not fire on touch
screens). A drag starts from a handle (`touch-none`, so touch does not scroll) after 5 px, a
ghost follows the pointer, the page scrolls near the top and bottom edges, and the item drops on
the innermost zone under the pointer that accepts it (`data-drop-zone`; the index from the boxes
of its `data-drop-item` children, `utils/dropTarget.ts`, tests in `web/tests/dropTarget.test.ts`).
A line shows where it would land. Escape cancels. Zones: the tab bar (tabs), the canvas
(sections), each column (blocks from anywhere in the tab, palette items).

Keyboard (WAI-ARIA sortable pattern): focus a handle (tab, section, block), Space or Enter grabs
the item, the arrows move it (blocks: up and down through the columns and sections, left and
right between columns; sections up and down; tabs left and right), Space or Enter drops it,
Escape puts it back where it was (the moves of one grab are one undo step). Every move is
announced in a polite live region ("Stats: section 2 of 3, column 1 of 2, position 1 of 4."), as
are additions, removals, undo and saves.

### View as

The toolbar's "View as" (Everyone, Followers, Mutuals, Friends) shows the draft as that audience
sees it, computed by the server with the code of the real page (`ProfileService.GetWith`): `POST
/profiles/me/preview {tab, view_as, tabs?, privacy?}` with the unsaved tabs and privacy choices of
the draft (validated like a save, nothing stored). `GET /profiles/users/:username?view_as=` does
the same with the saved profile. Both are for the owner only (`403` otherwise). The audience is a
typical member: no relation (public), a follower, a mutual, a friend (`Relationship.Passes` on
the effective audiences, `PrivacyService.EffectiveAudiences`); the counts and lists follow their
privacy items. The library permissions stay the owner's (a viewer without `scenes:view` would see
fewer blocks). The preview is read-only and its tabs can be browsed.

### Permissions

| Permission | Allows | Default |
|---|---|---|
| `profiles:edit` | display name, bio, a favorite video as the banner, the showcases (with `scenes:view`) | `user`, from `scenes:view` |
| `profiles:customize_layout` | tabs (order, shown), sections and blocks, block previews | `user`, from `scenes:view` |
| `profiles:custom_tabs` | adding custom tabs (existing ones may be edited, hidden or deleted without it) | `user`, from `scenes:view` |
| `profiles:upload_images` | uploading an avatar or a banner | `user`, from `scenes:view` |

Privacy choices and removing one's avatar or banner need no permission. The editor hides or
disables what the user may not do; the server checks every change (the editor save refuses the
whole save with `403` if one change lacks its permission). Note: a role without `scenes:view`
when the permissions were added (first start of this version) does not get them; grant them in
Settings > People > roles if such users should edit their profile.

### Components

`components/profile/editor/`: `Root` (loads the edit state), `Workspace` (orchestrator: provides
`useProfileEditor`, shortcuts, route guards, ghost, live region), `Toolbar`, `Header` (also the
read-only header of View as), `Image`, `TabBar`, `Canvas`, `Section`, `Column`, `Block`,
`TemplatePicker` / `TemplateIcon`, `Inspector` / `InspectorBody`, `BlockSettings`,
`SectionSettings`, `TabSettings`, `IdentitySettings`, `Palette` / `PaletteThumb`, `ListsModal`,
`ViewAsPreview`. State: `composables/useProfileEditor.ts` (draft, history, selection, previews,
keyboard moves, save).

There is no profile color or theme setting in the editor: the per-account theme is an app
setting, not part of the profile.

## Configuration

```yaml
profiles:
  image_dir: ./data/metadata/profiles  # GoonHub data, never a media directory
  max_upload_bytes: 8388608
  max_image_pixels: 25000000
  image_uploads_per_hour: 20           # per user (0 = unlimited)
  max_showcase_items: 4                # 1-12
  bio_max_length: 1000                 # characters (5000 at most, the database check)
  display_name_max_length: 64          # characters (64 at most, the column)
  max_tabs: 8                          # tabs of a profile, built-in ones included (4-20)
  max_sections: 12                     # sections per tab (1-40)
  max_blocks_per_tab: 24               # blocks per tab (1-100)
  max_lists: 20                        # custom lists per user (1-200)
```

## Known limitations

- Customized layouts get the `ratings` and `jizz` blocks appended hidden (like every block type
  added later): their owners turn them on in Edit profile > Tabs & layout. The list tabs do not
  depend on the blocks.
- A custom list whose source saved search is deleted falls back to the copy of its filters taken
  when it was saved. A list with a random sort draws a new order on each load.
- Custom lists run a Meilisearch search per block on each profile view (a few per page).
- The stats block counts every rating (`rated`, `avg_rating`), trashed scenes included; the
  ratings chart and lists only count the scenes still in the library.

- EXIF orientation is ignored; WebP uploads are refused (no decoder in the standard library).
- The image files of a deleted user are left in `image_dir` (the rows cascade); they are never
  served by a URL anyone has.
- The upload rate limit is in memory: it resets when the server restarts.
