# Roles and permissions (RBAC)

This document is the reference for GoonHub access control: the model, how permissions are
resolved, the permission catalog, the API and what each permission shows or hides.

## Model

- **Permission**: a named capability (`scenes:view`, `files:view_paths`...). The catalog is
  defined in code (`internal/core/rbac_catalog.go`) and synced to the `permissions` table at
  startup. Each entry has a group (for the UI), a description and the default grants applied
  the first time the permission is inserted (see "Catalog sync").
- **Role**: a named set of permission settings. A role can have **several parent roles** and
  inherits their permissions. Cycles are refused.
  - `is_superuser`: the role has every permission, nothing can be denied to it (`admin`).
  - `is_system`: the role cannot be deleted nor renamed (`admin`, and `user`, the default
    role of new accounts: `users.role` defaults to `'user'`). The superuser role cannot lose
    its superuser flag (no API changes the flags).
- **Setting** (per role and permission, and per user and permission): `allow` or `deny`. No
  row means "inherit".
- **User**: has exactly one role (`users.role`, the role name, foreign key to `roles.name`
  with `ON UPDATE CASCADE`, so renaming a role follows) and optional **per-user overrides**
  (`allow` / `deny` per permission).

## Resolution

For a user and a permission, the first rule that applies wins:

1. The user's role is a superuser role: **granted**.
2. The user has an override for the permission: `allow` grants, `deny` refuses.
3. The role's effective value (below).

Effective value of a role for a permission:

1. The role has its own setting: `allow` grants, `deny` refuses.
2. Otherwise, from its parents' effective values: **deny wins** (one parent denies: refused),
   else one parent allows: granted.
3. Otherwise: not granted.

A superuser parent counts as allowing every permission (the child's own deny still wins).

"Deny wins among parents" lets small restrictive roles be used as mixins (for example a
`no-file-info` role that denies the `files:*` permissions, added as a parent). A role's own
setting always overrides its parents, and a user override always overrides the role.

The effective permissions are computed live: a change of role, of role settings, of parents or
of overrides applies to the next request of every affected user, without logging in again (the
role stored in the session token is not used for authorization). The auth middleware resolves
the user's current role and permissions on every request (`RBACService.ResolveUser`). The role
graph (roles, parents, settings) and each user's access are cached and dropped on every change
made through the API; both are also reloaded once older than one minute, so a change made
outside the API (SQL on `users`, `roles`, `role_parents`, `role_permissions`,
`user_permission_overrides`) applies within a minute. The token of a deleted user is refused
(`401`, also by `/events`, which closes an open stream, and by the share links that require
an account).

To keep at least one account able to manage everything, the last user holding a superuser role
cannot be moved to another role nor deleted (`400`). The check is atomic: the repository locks
the rows of the superuser accounts (`SELECT ... FOR UPDATE`) in the same transaction as the
change, so two concurrent demotions cannot remove the last two.

## Delegation

An actor who is not a superuser can only hand out what they hold. These rules are enforced by
the services (`AdminService`, `RBACService`, actor passed in), answer `403`, and a superuser
actor bypasses them all:

- **Assigning a role** (user creation, role change): not a superuser role, and the role's
  effective permissions must be a subset of the actor's.
- **Acting on a user** (role change, password reset, deletion, overrides): not an account
  holding a superuser role. Changing one's own role or overrides is refused (one's own password
  is changed in the account settings).
- **Overrides**: `allow` only for permissions the actor holds (or already allowed by an
  override of that user); `deny` is always possible.
- **Roles**: the actor cannot change the settings, parents or name of their own role nor of
  any role it inherits from, nor delete them; nor change a superuser role. A setting can only
  `allow` a permission the actor holds (or one the role already allows). A parent can only be
  added (role creation or update) if its effective permissions are a subset of the actor's
  (parents already present are kept).

## Catalog

Default grants are those applied when a permission is first inserted. `from X` means "every
role that has X allowed by its own setting at that time" (inherited values are not looked at:
the children inherit the grant from their parent anyway). `admin` is a superuser and needs no
grant (superuser roles never get a grant row).

| Permission | Group | Gives | Default grant |
|---|---|---|---|
| `scenes:view` | Scenes | Browse and watch scenes | existing |
| `scenes:upload` | Scenes | Upload scenes (upload block, upload indicator) | existing (revoked from `user` by migration 094) |
| `scenes:edit` | Scenes | Edit scene details, tags, actors, studio, thumbnail | moderator |
| `scenes:trash` | Scenes | Move scenes to the trash | existing |
| `scenes:delete` | Scenes | Delete scenes and their files (explorer bulk delete, permanent deletion on the watch page; the latter also with `trash:manage`) | existing |
| `scenes:reprocess` | Scenes | Reprocess a scene | existing |
| `scenes:share` | Scenes | Create and delete share links (also starting at a time, or playing a marker range: `docs/MESSAGES.md`, "Share links") | from `scenes:view` |
| `markers:create` | Markers | Create, edit and delete one's own markers and marker tags | from `scenes:view` |
| `marker_labels:manage` | Markers | Create, rename, recolor, merge and delete the server-wide marker labels and set their default tags (`/marker-labels`, `PUT /markers/label-tags`); a marker with an unknown label creates it (without the permission: `400`). See `docs/MARKER_LABELS.md` | moderator |
| `tags:manage` | Library | Create, rename, recolor, merge and delete tags | moderator |
| `actors:manage` | Library | Create, edit and delete actors and their images | none |
| `actors:merge` | Library | Merge actors | existing |
| `studios:manage` | Library | Create, edit and delete studios and their logos | none |
| `studios:merge` | Library | Merge studios | existing |
| `playlists:create`, `playlists:edit`, `playlists:delete` | Playlists | create, change (items, name, visibility, tags, shares by name) and delete one's own playlists, of both kinds (`docs/MARKER_PLAYLISTS.md`) | existing |
| `playlists:view_public` | Playlists | see and play other users' playlists one is in the audience of: public, or shared with friends, mutuals, followers or by name (`docs/PLAYLISTS.md`); without it every list only holds one's own playlists. Its name is kept for the existing grants; it used to cover public playlists and likes only | existing |
| `playlists:like` | Playlists | like playlists one sees (Liked tab) | from `playlists:view_public` |
| `playlists:share` | Playlists | give one's own playlists the friends, mutuals or followers audience, and share them with friends by name | from `playlists:create` |
| `playlists:publish` | Playlists | make one's own playlists public to every user of the instance (Public tab). Without it a playlist cannot be made public (a playlist already public stays so until changed) | moderator |
| `playlists:duplicate` | Playlists | duplicate a playlist one sees into a private playlist of one's own (also needs `playlists:create`) | from `playlists:create` |
| `playlists:moderate` | Playlists | unpublish other users' public playlists (they become private) | moderator |
| `playlists:smart_create` | Playlists | create smart playlists (scenes picked by search rules, `docs/SMART_PLAYLISTS.md`), edit their rules, preview rules, duplicate a smart playlist | from `playlists:create` |
| `playlists:collaborate` | Playlists | accept invitations to collaborate on other users' playlists and edit them as an editor (items) or a manager (also name, description, tags, editors) (`docs/COLLABORATIVE_PLAYLISTS.md`); without it, a collaborator keeps seeing the playlist but cannot change it | `user`, `moderator`, and from `playlists:edit` |
| `playlists:invite_collaborators` | Playlists | invite collaborators to one's playlists (editors and managers), change their roles, remove them; as a manager, invite and remove editors (also needs `playlists:collaborate`). Removing collaborators from one's own playlist only needs `playlists:edit` | `user`, `moderator`, and from `playlists:edit` |
| `playlists:collaborate_any_user` | Playlists | invite users who are not one's friends (the invitee's "Playlist collaboration" privacy setting still applies) | `moderator` |
| `social:use` | Social | Follow users, send and accept friend requests (`docs/SOCIAL.md`). Reading the directory, lists and profiles, unfollowing, declining, cancelling and removing a friend only need a signed-in user | `user`, from `scenes:view` |
| `messages:use` | Social | Send messages and share videos, markers, playlists and lobby invites with other users (`docs/MESSAGES.md`). Reading one's conversations, marking read, muting and deleting one's own messages only need a signed-in user | `user`, from `scenes:view` |
| `feed:view` | Social | The friends activity feed: the `/feed` page and nav entry, its unread badge and live events, the Friends Activity homepage widget (`GET /social/feed`, `/people`, `/unread`, `POST /seen`; `docs/ACTIVITY_FEED.md`). What each activity shows still follows its author's privacy and the viewer's permissions (`scenes:view` for videos, markers and lists, `playlists:view_public` for others' playlists, `goon2gether:use` for lobbies) | `user`, from `scenes:view` |
| `profiles:edit` | Profile | Edit one's own profile: display name and bio, a favorite video as the banner, the favorite videos and markers showcases (the last two also need `scenes:view`). See `docs/PROFILES.md`, "Permissions" | `user`, from `scenes:view` |
| `profiles:customize_layout` | Profile | Arrange one's own profile: show, hide and reorder the tabs, add, move, configure and remove sections and blocks (`PUT /profiles/me/tabs`, `/layout`, the tabs of the editor save, the block previews) | `user`, from `scenes:view` |
| `profiles:custom_tabs` | Profile | Add custom tabs to one's own profile (with `profiles:customize_layout`; existing custom tabs may be edited, hidden or deleted without it) | `user`, from `scenes:view` |
| `profiles:upload_images` | Profile | Upload an avatar and a banner image (`POST /profiles/me/avatar`, `/banner`). Removing them needs no permission | `user`, from `scenes:view` |
| `goon2gether:use` | Goon2gether | Join watch lobbies, chat, react, suggest (every `/together` route; see `docs/GOON2GETHER.md`) | from `scenes:view` |
| `goon2gether:host` | Goon2gether | Create watch lobbies | from `scenes:view` |
| `goon2gether:moderate` | Goon2gether | See and close any lobby (private ones too), kick and ban in any lobby, delete any chat message, see who is behind an anonymous member (Anonymous #N) | moderator |
| `emotes:manage` | Goon2gether | Upload, rename and delete the custom emotes (Settings > Community > Emotes) | moderator |
| `announcements:publish` | What's new | Publish announcements shown to every user in the What's new window, edit and delete one's own (Settings > Community > Announcements, `docs/WHATS_NEW.md`) | none |
| `announcements:manage` | What's new | Edit and delete the announcements of every user | none |
| `watch_later:use` | Watch later | Keep a personal Watch later queue: add, remove, reorder, clear and play scenes; the `/watch-later` page and nav entry, the card and watch page buttons, the bulk action, the homepage widget (`docs/WATCH_LATER.md`). Reading and adding also need `scenes:view` | `user`, from `scenes:view` |
| `watch_later:markers` | Watch later | Queue markers in Watch later (each plays from its start); without it, marker items are neither added nor listed | `user`, from `scenes:view` |
| `mosaic:use` | Mosaic | The mosaic pages (`/mosaic`, `/mosaic/new`) and the nav entry, the "Mosaic" buttons (selection bar, playlist, marker label page) and "Open without saving" in the "Add to mosaic" menus: several scenes and markers playing at once, each with its own sound (`docs/MOSAIC.md`). The tiles use the scene, marker and streaming routes, with their own permissions and hiding | `user`, from `scenes:view` |
| `mosaic:save` | Mosaic | Saved mosaics: several mosaics per account kept on the server (`/mosaics` routes, with `mosaic:use`; `scenes:view` too except the deletion), the hub list, Save as mosaic, the saved mosaic pages and the "Add to mosaic" menus on videos, A-B loops, markers and selections. A user only ever reads and changes their own mosaics | `user`, from `mosaic:use` |
| `swipe:use` | Swipe Match | The `/match` pages and nav entry: join the sessions one is invited to, vote, see the matches (`/swipe` routes, with `scenes:view`; `docs/SWIPE_MATCH.md`). A user only reaches the sessions they are in; a vote is never told to anybody else | `user`, `moderator`, from `scenes:view` |
| `swipe:create` | Swipe Match | Create sessions with one's friends and add cards to them | `user`, `moderator`, from `scenes:view` |
| `swipe:invite` | Swipe Match | Invite more people to one's running sessions | `user`, `moderator`, from `scenes:view` |
| `swipe:invite_any_user` | Swipe Match | Invite people who are not friends (their privacy item `swipe_invites` still applies) | moderator |
| `swipe:configure` | Swipe Match | Settings > Play > Swipe Match: on or off, limits, lifetime (`/admin/swipe-settings`) | from `settings:manage` |
| `pmv:use` | PMV | The PMV pages and nav entry, the "Make a PMV" buttons, one's own projects and the generator (`/pmv` routes, with `scenes:view`; `docs/PMV.md`). Off for everyone when the generator is turned off in Settings > Play > PMV | `user`, from `scenes:view` |
| `pmv:upload_music` | PMV | Upload music for one's PMVs, within the size, duration and storage limits of the instance | `user`, from `pmv:use` |
| `pmv:view_shared` | PMV | Watch the PMVs other users share (with their music), under their audience | `user`, from `pmv:use` |
| `pmv:share` | PMV | Share one's PMVs, music included, with friends, mutuals or followers | `user`, from `pmv:use` |
| `pmv:publish` | PMV | Publish one's PMVs, music included, to every user | `moderator` |
| `pmv:moderate` | PMV | Take another user's public PMV back to private | `moderator` |
| `pmv:manage` | PMV | Settings > Play > PMV: on or off, limits of the music, storage, projects and cuts | from `settings:manage` |
| `library_map:use` | Library map | The library map (`/map`, its nav entry, the exploration homepage widget; `docs/LIBRARY_MAP.md`): the library as zones that light up as one watches them. Reading also needs `scenes:view`; the folder zones also need `files:view_paths` and `explorer:access` | `user`, from `scenes:view` |
| `library_map:expedition` | Library map | Expeditions: draw scenes never watched from the map and play them in a row (with `library_map:use`) | `user`, from `library_map:use` |
| `library_map:compare` | Library map | Compare one's map with the people who share their exploration (rough levels per zone), and explore together (which also needs `goon2gether:host`) | `user`, from `library_map:use` |
| `library_map:manage` | Library map | Instance settings of the library map (Settings > Play > Library map): on or off, when a scene counts as watched, limits | none, from `settings:manage` |
| `duels:use` | Duels & tier lists | Duels (`docs/DUELS.md`): the `/duels` pages and nav entry, one's own ranking, the rank on the scene, actor and studio pages, turning a ranking into ratings (with `scenes:view`). Everything is personal | `user`, from `scenes:view` |
| `tier_lists:view` | Duels & tier lists | The tier lists pages (`docs/TIER_LISTS.md`); see, compare and duplicate the lists of others one is in the audience of (with `scenes:view`) | `user`, from `scenes:view` |
| `tier_lists:create` | Duels & tier lists | Create, fill, edit, duplicate and delete one's own lists (with `tier_lists:view`); a playlist from tiers needs `playlists:create` | `user`, from `scenes:view` |
| `tier_lists:share` | Duels & tier lists | Open one's own lists to friends, mutuals or followers | `user`, from `scenes:view` |
| `tier_lists:publish` | Duels & tier lists | Make one's own lists public | moderator |
| `tier_lists:moderate` | Duels & tier lists | Make other users' **public** lists private; gives no access to the others | moderator |
| `tv:watch` | TV | Watch the TV channels: the `/tv` page and its guide, the nav entry and the homepage widget (`/tv` routes, with `scenes:view`), while the TV is turned on (`docs/TV_CHANNELS.md`). A channel can be kept to some roles | `user`, from `scenes:view` |
| `tv:personal` | TV | Make personal TV channels, seen by their owner only (`/tv/channels`, `/tv/personal/channels` routes, with `tv:watch`), while the instance allows them | `user`, from `tv:watch` |
| `tv:chat` | TV | Write in the live chat of the channels one may watch, while it is on (reading it comes with `tv:watch`) | `user`, from `tv:watch` |
| `tv:react` | TV | Send live reactions over a channel, and react to the messages of its chat | `user`, from `tv:watch` |
| `tv:moderate_chat` | TV | Delete anyone's messages in the chat of the channels one may watch (never a personal channel of somebody else) | `moderator`, from `tv:manage_channels` |
| `tv:manage_channels` | TV | Create, edit, order, duplicate and delete the channels of the instance, choose who sees them, preview and rebuild their schedules (Settings > Play > TV > Channels, with `scenes:view`) | from `settings:manage` |
| `tv:manage_settings` | TV | Turn the TV on or off, change its settings and make every schedule again (Settings > Play > TV > General) | from `settings:manage` |
| `goon2gether:roulette_spin` | Goon2gether | Spin the roulette of a lobby: a random scene from the shared tastes of the members present (also needs control of the lobby; `docs/GOON2GETHER.md`, "Roulette") | `user`, `moderator`, from `goon2gether:use` |
| `goon2gether:roulette_veto` | Goon2gether | Veto the scene the roulette drew (it is drawn again) | `user`, `moderator`, from `goon2gether:use` |
| `appearance:customize` | Appearance | Choose one's own theme and a preset accent color, reset them to the instance default (`PUT`/`PATCH /settings` fields `theme`, `accent_color`). Without it the user gets the instance default whatever is stored; see `docs/THEMES.md` | `user`, from `scenes:view` |
| `appearance:custom_accent` | Appearance | Any accent color (color picker, hex code), not only the presets; needs `appearance:customize` too. A stored custom color without it falls back to the default accent | `user`, from `scenes:view` |
| `appearance:manage_default` | Appearance | Set the instance default theme and accent (`PUT /admin/appearance`): accounts without their own choice, login page | from `settings:manage` |
| `sessions:view_own` | Sessions | Settings > Account > Sessions: one's own signed-in devices (`docs/SESSIONS.md`) | `user`, `moderator`, from `scenes:view` |
| `sessions:revoke_own` | Sessions | Sign out one of one's devices, "Sign out all other sessions" | `user`, `moderator`, from `scenes:view` |
| `sessions:view_all` | Sessions | Every user's sessions, with their IP addresses (Settings > People) | none |
| `sessions:revoke_all` | Sessions | Sign out a session of any user, or all of a user's sessions (not a superuser account's, unless superuser) | none |
| `sessions:revoke_everyone` | Sessions | "Sign out everyone" (confirmed; keeps one's own session and, for a non-superuser, the superuser accounts) | none |
| `invites:create` | Invites | Create invitation links and see, revoke and delete one's own (Settings > People > Invitations, `docs/INVITES.md`). The invite gives the default role (`invites.default_role`) unless `invites:grant_roles`; the delegation rules apply to what it gives | moderator |
| `invites:manage_all` | Invites | See, revoke and delete every user's invites and the accounts created through them; receive the `invite:redeemed` live event | none |
| `invites:grant_roles` | Invites | Choose the role an invite gives, among the roles one may assign (delegation) | none |
| `invites:grant_permissions` | Invites | Add permission overrides to an invite: `allow` only for permissions one holds, `deny` any | none |
| `invites:bypass_limits` | Invites | Create invites beyond `invites.max_uses`, `invites.max_expiry` (unlimited uses, no expiry) and `invites.max_active_per_user` | none |
| `tracklist:view` | Scenes | The Tracklist tab of the watch page (`GET /scenes/:id/tracklist`, with `scenes:view`): the scenes a compilation is made of and the compilations a scene appears in. Creating markers or a playlist from it also needs `markers:create` or `playlists:create` | `user`, from `scenes:view` |
| `tracklist:edit` | Scenes | Correct the tracklists for everyone: hide and restore matches (`/admin/tracklists/hidden`), tell whether a scene is a compilation | moderator |
| `files:view_size` | File info | File sizes, size filters and sorts, selection and library totals, biggest file | moderator |
| `files:view_paths` | File info | Stored paths, original file names, storage paths, copies of a scene | moderator |
| `files:view_technical` | File info | Codecs, bit rate, frame rate, file hash, fingerprint, processing errors | moderator |
| `explorer:access` | File info | Folder explorer (pages and API); bulk tags/actors/studio also need `scenes:edit`, bulk delete `scenes:delete` | moderator |
| `jobs:view_status` | Processing | Job status in the header and its live events | moderator |
| `analysis:manage` | Processing | Fingerprint analyses, tracklists (`docs/TRACKLISTS.md`): settings and state (`/admin/tracklists/settings`, `/status`), start, pause, resume and cancel a library run, analyze one scene. Only stored fingerprints are read | from `settings:manage` |
| `integrity:view` | Processing | Integrity check results (`docs/INTEGRITY_CHECK.md`): the Corrupt files section of Settings > Library > Health, `GET /admin/integrity`, `/admin/integrity/scenes`, the integrity line of the watch page (`GET /scenes/:id/integrity`, also needs `scenes:view`), the `scene:integrity_complete` event. The summary, error lines, durations and suspect errors also need `files:view_technical`, the file size `files:view_size` | moderator |
| `integrity:run` | Processing | Launch integrity checks, read only (`POST /admin/integrity/check` on the library or a selection, scope missing/all/non_ok/suspect, quick or full; `POST /admin/integrity/scenes/:id/check`). The integrity phase in Settings > Jobs (workers, triggers, manual runs, history, cancel) stays under `jobs:manage` | none |
| `jobs:manage` | Admin | Jobs, pools, processing, triggers, retry, DLQ, workers, transcode cache, scene phases | none |
| `users:manage` | Admin | Users, their role, overrides, password, marker sharing | existing |
| `roles:manage` | Admin | Roles, parents and role permissions | existing |
| `settings:manage` | Admin | App settings, search config and reindex | existing |
| `storage:manage` | Admin | Storage paths and library scans | none |
| `duplicates:manage` | Admin | Duplicates, copies, marker deduplication | none |
| `trash:manage` | Admin | Trash page: restore and permanent deletion | none |
| `library:health` | Admin | Library health | none |
| `library:insights` | Admin | Curation and processing homepage widgets, trashed scenes in Similar | none |
| `porndb:use` | Admin | PornDB search and applying scene metadata | none |
| `import:use` | Admin | Import API | none |
| `stats:view_streams` | Admin | Stream statistics | none |
| `torrents:view` | Torrents | Torrents pages (list, details, files, trackers as hosts, pieces, status), the scene Source tab, the `torrent:*` live events; the header entry. See `docs/TORRENTS.md` | moderator |
| `torrents:add` | Torrents | Add dialog: add options, inspect, add `.torrent` files and magnet links | none |
| `torrents:manage` | Torrents | Start/stop, recheck, reannounce, toggles, file priorities, category, tags, share limits, bulk actions, categories and tags management | none |
| `torrents:delete` | Torrents | Remove torrents from qBittorrent, files kept | none |
| `torrents:delete_files` | Torrents | Remove torrents WITH their files (needs `confirm: true` too, refused outside mapped writable storage paths) | none |
| `torrents:link` | Torrents | Link and unlink scenes (Library tab), find matches, verify pieces, the backfill, adopt existing files ("Seed what I already have": the start mode of the Add dialog and the action on torrents with missing data), the link settings (auto link, auto import, metadata inheritance, deletion sync) | none |
| `torrents:preview` | Torrents | Images-first mode, image gallery, video peek, discard peek data (confirmed; choosing the files to download from the gallery also needs `torrents:manage`, unless the user added the torrent in images first mode) | none |
| `torrents:trackers` | Torrents | Full tracker URLs and magnet links, download of the archived `.torrent` (passkeys) | none |
| `torrents:client_settings` | Torrents | Read and change the qBittorrent preferences (secrets write-only, WebUI connection keys locked) | none |
| `torrents:integration` | Torrents | Settings > Torrents: toggle, connection, password (write-only), path mappings, defaults | none |
| `torrents:policies` | Torrents | Seeding policies and rotation (Settings > Torrents > Seeding, dry run, run now, pin / exclude / re-enable a torrent in its Seeding tab); Settings > Torrents > Operations (health intervals, disk reserve and refusal, auto-pick, disk guard, stream-aware throttling, torrent toasts); starting the torrents the disk guard stopped. The tracker dashboard and the Seeding tab themselves need `torrents:view` | none |
| `torrents:rss` | Torrents | RSS feeds, auto-download rules and performer follows (`/torrents/rss`, "Follow on RSS" on the actor page; feed URLs carry passkeys). Adding an article also needs `torrents:add` | none |
| `torrents:health` | Torrents | Torrents > Health: checks, drill-down lists (the orphan files list also needs `files:view_paths`), repairs (deselect missing files, stop, recheck, reannounce, import), never a deletion | none |
| `torrents:indexer` | Torrents | Torrents > Search: search the tracker index or the trackers live, details, pictures (proxied), files; Add also needs `torrents:add` (docs/TRACKER_INDEX.md) | none |
| `torrents:indexer_manage` | Torrents | Settings > Torrents > Trackers: tracker accounts (cookies and passwords, write-only), proxies, exclusion rules, crawl control and purge of the index | none |
| `audit:view` | Audit | Audit log: every user's actions, sign-ins and system entries (`docs/AUDIT_LOG.md`) | none |
| `audit:view_own` | Audit | Audit log: one's own actions and sign-ins only | `user`, `moderator` |
| `audit:export` | Audit | CSV export of the audit entries one can see | none |
| `webhooks:view` | Webhooks | Settings > Community > Webhooks: the Discord webhooks (URLs masked), delivery logs, message preview (`docs/WEBHOOKS.md`) | none |
| `webhooks:manage` | Webhooks | Create, edit, enable, delete and test the Discord webhooks | none |
| `users:create`, `users:delete` | (deprecated) | folded into `users:manage`, kept in the table, not shown | |

Since the playlist sharing (migration 114, `docs/PLAYLISTS.md`), the `user` role cannot make a
playlist public to the whole instance anymore (no `playlists:publish`); it shares with friends,
mutuals and followers. Grant `playlists:publish` to `user` to restore the old behavior.

Migration 094 also sets the `user` role to the "regular viewer" profile: `scenes:upload` is
revoked from `user` (it keeps `scenes:view` and playlists; it gets `scenes:share` and
`markers:create` from the sync). `moderator` keeps what it has.

## Information shown per permission

Without the permission, the API **omits** the fields (absent from the JSON, not zeroed) and
refuses the matching parameters (`403`); the UI hides the matching blocks.

- `files:view_size`: `size` in every scene payload (detail, list items, similar, history,
  playlists, actor/studio scenes, homepage, explorer and its folders' `total_size`, explorer
  match-info), `min_size`/`max_size` filters and `size_asc`/`size_desc` sorts of
  `GET /scenes` and of the explorer search (refused), `total_size` of the stats widget,
  `biggest_file` record. Saving size filters or sorts is refused (`403`): saved searches
  (`min_size`, `max_size`, size `sort`) and settings (`default_sort_order`, homepage section
  sorts, `sort_preferences.actor_scenes`/`studio_scenes`). Those stored before migration 094
  are ignored, not failed: the saved search and settings responses hide them (default sort,
  no bound) and the homepage sections run without them.
- `files:view_paths`: `stored_path`, `original_filename`, `storage_path_id` in scene payloads
  (and `original_filename` of the explorer match-info); `GET /scenes/:id/copies` and
  `GET /scenes/:id/alternative-titles` (refused; the watch page hides both). The
  explorer itself (folder names, storage paths) is governed by `explorer:access`. Path oracles
  are closed too: without it, the text search (`GET /scenes` `q`, saved search sections, smart
  playlists, custom lists) is matched on title, description, actors, tags and studio only, in
  every mode (Meilisearch `attributesToSearchOn`, not on `path`/`original_filename`/
  `alternative_titles`; the Exact text SQL leaves out the file columns), the "File name & path"
  field of "Search in" and the `file:` prefix are ignored (`docs/SEARCH.md`), the `folder_latest` homepage widget gives nothing
  (`{"forbidden": true}`) and the `storage_path_id`/`folder` filters of the other scene
  widgets are ignored.
- `files:view_technical`: `video_codec`, `audio_codec`, `bit_rate`, `frame_rate`, `file_hash`,
  `fingerprint_type`, `fingerprint_at`, `processing_error` in scene payloads (and the
  `frame_rate` card field). The `playback` object (needed by the player) stays.
- `explorer:access`: every `/explorer` route.
- `jobs:view_status`: job events on `/events` (`jobs:*`, `scene:retry_scheduled`,
  `scene:dlq_*`) and the header job indicator.
- `storage:manage`: scan events on `/events` (`scan:*`, they carry absolute paths).
- Goon2gether (`docs/GOON2GETHER.md`): queue items and lobby summaries carry the scene ID,
  title and duration only (no `files:*` field); the title is omitted without `scenes:view`, and
  adding to a queue needs `scenes:view`. The roulette only spins when every member present has
  `scenes:view` (the scene drawn must be visible to all) and its draws carry the scene title and
  duration only; it never tells who liked, rated or watched a scene.
- `library:insights`: the trashed scenes in `GET /scenes/:id/similar` and the details of the
  curation and processing homepage widgets.
- Integrity checks (`docs/INTEGRITY_CHECK.md`): `integrity:view` gives the status, mode, error
  count and check date; the summary, the error lines (path already replaced by `<file>`), the
  decoded and declared durations, the modification time and the suspect processing error need
  `files:view_technical`, the file size `files:view_size`. The stored path is never sent.
- Torrents (`docs/TORRENTS.md`): the torrent payloads follow the same rules: sizes (torrent
  and file sizes, downloaded/uploaded/left, transfer totals, the `sizes` of `torrent:updated`)
  need `files:view_size`; paths (`save_path`, `storage_path_id`, local paths, storage path
  paths of the add options, the paths of the qBittorrent properties) need `files:view_paths`.
  Tracker URLs, magnet links and archived `.torrent` files need `torrents:trackers` (others
  see the tracker host only). Secret qBittorrent preferences are never returned.
- Smart playlists (`docs/SMART_PLAYLISTS.md`) are resolved for the viewer: rules on file sizes
  give nothing without `files:view_size` (and are not shown), the text query skips paths without
  `files:view_paths`, trashed scenes never appear, the scenes are redacted as in any playlist.
- Watch later (`docs/WATCH_LATER.md`): a queue is only ever read by its owner; its scenes are
  redacted like every scene payload, trashed scenes and markers the owner no longer sees are left
  out (kept in the table), and the homepage widget gives `{"forbidden": true}` without
  `watch_later:use`. Its live event `watch_later:changed` is personal (`PublishToUser`).
- Mosaic (`docs/MOSAIC.md`): each tile loads its scene with `GET /scenes/:id` and its markers
  with `GET /markers/all?ids=` (only the markers the user sees, on live scenes), so a tile the
  user can't see is an error tile, and the streams are the usual ones (limits per IP and
  conversion slots included). Saved mosaics (`/mosaics`, `mosaic:save`) are only ever read by
  their owner; a new tile must be playable for them (live scene, a marker they see, a range
  inside its scene), the payloads carry ids, ranges and volumes only (no file information), and
  their live event `mosaic:changed` is personal (`PublishToUser`).
- PMV (`docs/PMV.md`): a project and its music are read by their owner and by the audience the
  owner chose (with `pmv:view_shared`, blocks applied); anyone else gets a 404, administrators
  included. The payload is resolved for the viewer: scenes they cannot play have no id, markers
  they do not see have no id, the labels and the sources are only sent to the owner, and there is no
  file information. The generator only draws from what the user sees.
- Library map (`docs/LIBRARY_MAP.md`): trashed scenes count in no zone, total nor share; the scenes
  are redacted like every scene payload. Folder names are paths: grouping by folder, or any
  request zoomed into one, is refused without `files:view_paths` and `explorer:access`. A user
  only reads their own exploration; someone else's needs their `exploration` privacy item and is
  only ever a rough level per zone, none for a small zone.
- Duels and tier lists (`docs/DUELS.md`, `docs/TIER_LISTS.md`): the sessions, duels and ranking are
  only ever read by their owner. The items are those the reader sees (live scenes, markers visible
  to them), as cards without file information. A tier list of somebody else shows its placed items
  only, and answers `404` out of its audience; the live event `tier_list:changed` is personal.
- TV channels (`docs/TV_CHANNELS.md`): the rules of a channel are resolved without a viewer and
  can't use anyone's own activity; a scene is then played through the usual scene and streaming
  routes. The programmes carry no file information, a scene that is gone is sent with its times
  only, a channel kept to some roles is not found (404) for the others (a superuser sees them
  all), and a personal channel is never seen by anyone but its owner. `tv:changed` has no data
  and goes to the holders of `tv:watch`. The other `tv:` events (chat, reactions, viewers) are
  targeted, and the access of each recipient is checked again for each event.
- Marker playlists carry no file information (no size, path nor technical field): a viewer
  of a public marker playlist gets its markers (also those of users who do not share theirs)
  with only what playing needs. Only markers the owner sees can be added
  (`docs/MARKER_PLAYLISTS.md`).

The redaction is done in one place, `internal/api/v1/response/file_visibility.go`:
`FileVisibility` is built from the request's permissions and passed to every scene DTO
converter (`ToSceneListItem*`, `NewSceneDetail`, homepage, explorer, playlist, history
responses). Admin-only payloads (duplicates, trash, library health, jobs) are not redacted.

Resolution (width/height) and duration stay visible to everyone who can view scenes.

Messages (`docs/MESSAGES.md`): the share cards are resolved with the **reader's** permissions:
scenes and markers need `scenes:view`, someone else's playlist `playlists:view_public` and being
in its audience (`docs/PLAYLISTS.md`),
lobby invites `goon2gether:use` (the playing title `scenes:view`); without them the card is
"not available". A card never carries file information. A shared marker is shown to the
recipient even if its owner does not share their markers.

Presence (`docs/PRESENCE.md`): reporting a `watching_scene` activity needs `scenes:view`, and the
scene of an activity (title, thumbnail, position) is only shown to viewers with `scenes:view`
(the others see "watching something"); a presence never carries file information.

Audit log (`docs/AUDIT_LOG.md`): `audit:view` reads every entry, `audit:view_own` only the
entries the user is the actor of (the server forces the actor filter, another user's entry
answers `404`, no user list in the facets). The entries are not redacted with the `files:*`
rules (titles, sizes and storage paths may appear in their details): `audit:view` is an
administrator permission. Social relations, presence and messages are never recorded.

### Live events (`/events`)

Every event type has an allowlist (`internal/api/v1/handler/sse_filter.go`): who receives
it and which `data` fields each permission shows. Fields that are not listed are never sent, so
a field added later stays private until it is listed. An unknown event type is sent without its
data. Superusers get every event as is. Notable rules: `scan:*` need `storage:manage`; job
events need `jobs:view_status`; `fingerprint_type` of `scene:fingerprint_complete` needs
`files:view_technical`; the `error` of `scene:failed` needs `files:view_technical` and
`files:view_paths`; `scene:integrity_complete` (status, mode, error count of a check) needs
`integrity:view`; `together:public_count` (number of public lobbies) needs `goon2gether:use`; `invite:redeemed`
(account created through an invite) needs `invites:manage_all` (the inviter gets their own copy,
targeted at them).

### Social privacy

What a user shows to other users (profile, friends and followers lists, presence, activity...)
is not governed by permissions but by that user's privacy settings (`docs/SOCIAL.md`). Privacy
has **no administrator bypass**: a superuser is a viewer like any other and does not see what a
user keeps private. Social live events (`social:*`, `presence:*`, `chat:*`, `playlist:*`) are personal: they only reach the user they
are for, superusers included (`EventBus.PublishToUser`).

The friends activity feed (`docs/ACTIVITY_FEED.md`) follows the same rules: every activity is
filtered when it is read by its author's privacy (the `feed` item and the item of its kind, no
administrator bypass) and by the viewer's permissions and the visibility of its content (trashed
scenes, playlist audiences, closed lobbies). A feed item never carries file information, and its
live event `feed:new` is personal and carries no data.

Messages (`docs/MESSAGES.md`) are private too: only the participants of a conversation read it.
No permission (not even a superuser role) reads other users' messages, and there is no admin
endpoint for them.

Profile pages (`docs/PROFILES.md`): reading them needs no permission; editing one's own profile
needs the `profiles:*` permissions above (one per kind of change: text and showcases, layout,
custom tabs, image uploads; the editor save checks each change it carries), privacy choices and
removing one's avatar or banner need none. Previewing one's profile as an audience (`view_as`)
is for the owner only. Their blocks combine both: the
owner's privacy decides whether a block is sent, the viewer's permissions whether it can be
(`scenes:view` for the blocks showing scenes or markers, `playlists:view_public` for the
playlists, each playlist also by its own audience), and the scenes are redacted with the
viewer's file visibility.

Playlists (`docs/PLAYLISTS.md`) use the same audiences as the privacy items, per playlist
(`playlists.visibility`), with no administrator bypass either: a superuser sees another user's
non-public playlist only when in its audience. The collaborators of a playlist (and its pending
invitees) see it whatever its audience (`docs/COLLABORATIVE_PLAYLISTS.md`); who may invite a
user to collaborate is that user's privacy item `playlist_invites` (default: friends), on top of
the `playlists:collaborate_any_user` permission needed to invite someone who is not a friend.
The `playlist:*` live events (a playlist changed, an invitation, the invitation count) are
personal, sent to the members of the playlist only.

Themes (`docs/THEMES.md`): the instance default is public (`GET /appearance`, the login page
needs it) and carries only a theme id and a color; a user's appearance is only served to them
(`GET /settings`, `GET /settings/appearance`). A `theme` or `accent_color` equal to the stored
value is not a change: a client sending back the settings it read is not refused. The
`appearance:default` live event (theme and accent of the new default) goes to every user;
`settings:appearance` is targeted.

What's new (`docs/WHATS_NEW.md`): reading the window and the page only needs a signed-in user.
Each changelog entry can name permissions: it is only sent to users holding one of them (the
names are never sent). Announcements carry no file information.

The per-account header layout (`docs/NAVIGATION.md`) adds no permission either, and follows the
existing ones: an item gated by a permission (`jobs:view_status` for the job status,
`goon2gether:use` for Together, `watch_later:use` for Watch later, `mosaic:use` for Mosaic, `swipe:use` for Swipe Match, `duels:use` for Duels, `pmv:use` for PMV, `library_map:use` for Map (also hidden while the map is turned off), `tier_lists:view` for Tier lists, `tv:watch` for TV, `explorer:access` for Explorer, `duplicates:manage` for
Duplicates, `torrents:view` for Torrents, also hidden while the integration is disabled, also hidden while the integration is disabled, as TV while it is off) is left
out of `GET /settings/navigation`, stripped from a saved layout, never offered
in the editor and never shown, wherever the user put it.

### Known limitations

- `GET /api/v1/scenes/:id/stream` and `/transcode` are not authenticated (unchanged by this
  rework): anyone who knows a scene ID can stream it.

## API

- `GET /api/v1/auth/me`: `{id, username, role}`, role read live.
- `GET /api/v1/auth/permissions`: `{role, superuser, permissions: [names]}`, effective, live
  (sorted; a superuser gets every catalog permission).
- `GET /api/v1/admin/permissions` (`roles:manage` or `users:manage`):
  `{permissions: [{id, name, group, description}]}` (deprecated ones excluded), catalog order.
- `GET /api/v1/admin/roles` (`roles:manage` or `users:manage`): `{roles: [{id, name,
  description, is_system, is_superuser, parent_ids: [], settings: [{permission_id, effect}],
  user_count}]}` (id order; `settings` are the role's own ones, catalog order).
- `POST /api/v1/admin/roles` (`roles:manage`): `{name, description, parent_ids}`; name
  `^[a-z0-9][a-z0-9_-]{1,49}$` (`400`), unique (`409`), parents must exist (`400`). Answers
  `201` with the role (same shape as a `GET /admin/roles` item).
- `PUT /api/v1/admin/roles/:id` (`roles:manage`): `{name, description, parent_ids}`; cycle or
  self parent (`400`), system role rename (`400`), name taken (`409`), unknown role (`404`).
  Answers the role.
- `DELETE /api/v1/admin/roles/:id` (`roles:manage`): system role (`400`), role still held by
  users (`409`: `{error, code: "ROLE_IN_USE", user_count}`), else `{message}`. Its child roles
  lose it as a parent.
- `PUT /api/v1/admin/roles/:id/permissions` (`roles:manage`): `{settings: [{permission_id,
  effect}]}` replaces the role's own settings (absent = inherit; `settings` is required, `[]`
  clears them). Effect `allow` or `deny`, each permission once, deprecated or unknown ones
  refused (`400`). Refused on a superuser role (`400`). Answers the role.
- `GET /api/v1/admin/roles/:id/effective` (`roles:manage`): `{permissions: [{name, granted,
  source}]}` (catalog order) where `source` is `superuser`, `role` (own setting),
  `parent:<role name>` (the ancestor whose own setting decided, possibly a grandparent) or
  `none`.
- `GET /api/v1/admin/users/:id/permissions` (`users:manage`): `{role, overrides:
  [{permission_id, effect}], effective: [{name, granted, source}]}` (`source` adds `override`).
  Unknown user: `404`.
- `PUT /api/v1/admin/users/:id/permissions` (`users:manage`): `{overrides: [{permission_id,
  effect}]}` replaces the user's overrides (required, `[]` clears them; same validation as the
  role settings). Answers the updated `GET` view.
- Existing user routes (`/admin/users...`) need `users:manage`.
- `/torrents...` and `/admin/torrents...` (qBittorrent integration): the `torrents:*`
  permission of each route, listed in `docs/TORRENTS.md` ("API").

The rest of `/admin` needs the permission of its area (see the catalog). There is no
role-name check anymore: `RequireRole("admin")` is gone, a superuser passes every check.

The `/audit` routes need `audit:view` or `audit:view_own`, the export `audit:export` too.
`/admin/webhooks` needs `webhooks:view` or `webhooks:manage`; creating, editing, deleting and
testing need `webhooks:manage`. A webhook URL is never returned (masked).
The `/invites` routes need `invites:create` or `invites:manage_all` (creating one needs
`invites:create`; revoking and deleting someone else's invite needs `invites:manage_all`, else
`404`). The public `/invite-links/:code` routes need no session (`docs/INVITES.md`). An invite
stops working when its creator loses `invites:create` or what it gives (checked at sign-up).

The `/social` routes need a signed-in user; those creating a relation need `social:use`
(`docs/SOCIAL.md`).

Sessions (`docs/SESSIONS.md`): `/auth/sessions` needs `sessions:view_own` (list) and
`sessions:revoke_own` (revocations); `/admin/sessions` needs `sessions:view_all` (list),
`sessions:revoke_all` (one session, `DELETE /admin/users/:id/sessions`) and
`sessions:revoke_everyone` (`POST /admin/sessions/revoke-everyone`). Revoking another user's
sessions follows the "acting on a user" delegation rule. Logout and the revocations of a
password change or an admin password reset need no session permission. The Users settings tab
opens with `users:manage`, `roles:manage`, `sessions:view_all` or `sessions:revoke_everyone`.
A revoked session is refused at its next request (`401`, `/events` and the Goon2gether sockets
included, their open connections are closed).

Routes listing scenes need `scenes:view`: `/scenes...`, `/actors/:uuid/scenes`,
`/studios/:uuid/scenes`, `/history...`, `/homepage...`, `GET /playlists/:uuid`, `GET` and `POST
/watch-later` (and `/watch-later/ids`; every `/watch-later` route needs `watch_later:use`), the profile lists
(`/profiles/users/:username/likes`, `/ratings`, `/ratings/histogram`, `/jizz`, `/lists/:id`) and
the custom list editing routes (`GET`, `POST`, `PUT /profiles/me/lists...`). A custom list with
size criteria is only served to viewers with `files:view_size`.

The user and role changes answer `403` when they break the delegation rules above.

## Catalog sync

At startup, for each catalog entry: insert the permission if missing (then apply its default
grants as `allow` settings: named roles that exist, or roles having the `from` permission
allowed), else update its group and description. Permissions in the table but not in the
catalog are left alone (deprecated).
