# Playlists: sharing, likes and duplicates

A playlist holds scenes, markers (`docs/MARKER_PLAYLISTS.md`) or rules resolved to scenes for
each viewer (smart playlists, `docs/SMART_PLAYLISTS.md`), its `playlists.kind`. This document
covers who sees a playlist, how it is shared, liked and duplicated, and the permissions of each
action. Schema: `docs/DATABASE.md`, "Playlists" (migration 114).

## Visibility: audiences

`playlists.visibility` is the audience of the playlist, with the same values and meaning as the
privacy items of `docs/SOCIAL.md` (`core.Audience`, `Relationship.Passes`):

| Value | Who sees it besides the owner | Needed to choose it |
|---|---|---|
| `private` | nobody (but the friends it is shared with by name) | nothing |
| `friends` | the owner's friends | `playlists:share` |
| `mutuals` | users the owner follows who follow them back, and friends | `playlists:share` |
| `followers` | users who follow the owner, mutuals and friends | `playlists:share` |
| `public` | every signed-in user of the instance; listed in the Public tab | `playlists:publish` |

Before migration 114 the values were `private` and `public`; they keep their meaning (a `public`
playlist stays public to everyone). The API field is still `visibility`, its values are
extended; a new playlist is `private` by default (it was `public` in the create dialog).

The permission is checked when the visibility **changes** (create, `PUT /playlists/:uuid`):
keeping the current value, or making a playlist private, is always allowed. A playlist made
public before `playlists:publish` existed stays public until its owner changes it (and the
owner cannot make it public again without the permission).

### Shares by name

On top of its audience, the owner can share a playlist with some of their **friends**
(`playlist_user_shares`, at most 200): they see it whatever the visibility (typically a private
playlist shared with two friends). A share only counts while both are friends: unfriending
hides the playlist again (the row stays, the owner sees the former friend flagged in the edit
dialog and must remove them before saving other shares). Sharing with someone needs
`playlists:share`; clearing the list does not. Only friends can be added (`400
PLAYLIST_SHARE_NOT_FRIEND`).

### Who sees a playlist

A viewer sees a playlist when:

1. they own it; or
2. they have `playlists:view_public` **and** (it is `public`, or they are in its audience, or it
   is shared with them by name while they are friends).

There is no administrator bypass (as for the privacy settings): a superuser sees other users'
non-public playlists only when in their audience. The check is one SQL condition,
`data.PlaylistVisibleSQL` / `PlaylistOthersVisibleSQL` (friendships, follows and shares read in
`EXISTS` subqueries), used by every read path:

- `GET /playlists` (all scopes), `GET /playlists/:uuid`, its tags, like status, progress (read
  and write) and the watch page playlist mode (it reads the same endpoints);
- liking (`POST /playlists/:uuid/like`) and duplicating;
- the profile `playlists` block (`ProfileRepository.VisiblePlaylists`);
- share cards in messages (`MessageRepository.PlaylistCards` computes `visible_to_viewer` for
  the reader): someone else's playlist is "private" for a reader outside its audience and "no
  permission" without `playlists:view_public`; sending one needs to see it;
- the homepage playlist sections and the command palette (they use `GET /playlists`).

A playlist the viewer cannot see answers `403 PLAYLIST_FORBIDDEN` (as before). Goon2gether
queues take scenes, not playlists.

Open Graph previews (`/playlists/:uuid` fetched by a link preview bot, no session) only name
`public` playlists.

## Lists

`GET /playlists?owner=<scope>` (plus `kind`, `visibility`, `tag_ids`, `search`, `sort`, `page`,
`limit`). Every scope only holds playlists the viewer can see; without `playlists:view_public`
every scope only holds the viewer's own playlists.

| Scope | Content | Page tab |
|---|---|---|
| `me` | the viewer's playlists | My playlists |
| `liked` | the playlists the viewer liked (their own included) that they still see | Liked |
| `shared` | other users' playlists shared with an audience the viewer is in or with them by name, plus the public ones of the users they follow or are friends with | Shared with me |
| `public` | the instance-public playlists (everyone's, the viewer's included) | Public |
| `all` (default) | everything the viewer sees | |
| `user` | the playlists of `user_id` that the viewer sees (the profile block's "See all") | |

`visibility` filters on one value (`400 PLAYLIST_INVALID_VISIBILITY` for an unknown one), an
unknown scope is `400`. Sorts: `created_at_desc` (default), `created_at_asc`, `name_asc`,
`name_desc`, `updated_at_desc`, `scene_count_desc`, `like_count_desc` (most liked first).

Every card carries `like_count` and `is_liked`. The playlist detail adds `shared_with:
[{id, username}]` for its owner only.

## Likes

`POST /playlists/:uuid/like` toggles the viewer's like (`playlists:like`, and the viewer must
see the playlist): a liked playlist is listed in the Liked tab. `GET /playlists/:uuid/like`
(`{liked, like_count}`) also needs to see it (it answered for any playlist before).

## Duplicate

`POST /playlists/:uuid/duplicate` (`playlists:duplicate` and `playlists:create`) copies a
playlist the viewer sees (their own too) into a new **private** playlist of theirs, in one
transaction: name `<name> (copy)` (shortened to fit 255 characters), description, kind and tags,
and its items in order:

- scenes: those neither trashed nor deleted, renumbered from 0;
- markers: those the duplicator sees themselves (`data.VisibleMarkersSQL`, as when adding
  markers), at most `playlists.max_markers`;
- smart playlists: the rules, limit and random seed (the duplicator also needs
  `playlists:smart_create`, else `403 PLAYLIST_SMART_FORBIDDEN`).

Answer `201 {uuid, name, kind, skipped}` (`skipped`: markers left out). Likes, progress and
shares are not copied. The playlist page opens the copy.

## Moderation

`POST /playlists/:uuid/unpublish` (`playlists:moderate`) takes an instance-public playlist off
the instance: it becomes `private` (its owner can share it again within what they may). A
playlist that is not public is left as is. Answer `{uuid, visibility}`. The playlist page shows
"Unpublish" on other users' public playlists to moderators.

## Permissions

| Permission | Gives | Default grant |
|---|---|---|
| `playlists:create` | create playlists | existing |
| `playlists:edit` | change one's own playlists (items, name, visibility, tags, shares by name) | existing |
| `playlists:delete` | delete one's own playlists | existing |
| `playlists:view_public` | see and play other users' playlists one is in the audience of (all audiences now, not only public ones); without it, only one's own playlists | existing |
| `playlists:like` | like playlists (Liked tab) | from `playlists:view_public` |
| `playlists:share` | give one's playlists the friends, mutuals or followers audience, share them with friends by name | from `playlists:create` |
| `playlists:publish` | make one's playlists public to every user (Public tab) | `moderator` |
| `playlists:duplicate` | duplicate a playlist one sees (also needs `playlists:create`) | from `playlists:create` |
| `playlists:moderate` | unpublish other users' public playlists | `moderator` |
| `playlists:smart_create` | create smart playlists and edit their rules (`docs/SMART_PLAYLISTS.md`) | from `playlists:create` |

`playlists:view_public` keeps its name so that existing grants keep working; its meaning widened
from "public playlists" to "playlists one is in the audience of". Liking used to be part of it
and moved to `playlists:like`, granted at startup to every role holding `playlists:view_public`.

**Behavior change:** a regular user (role `user`) cannot make a playlist public to the whole
instance anymore (`403 PLAYLIST_PUBLISH_FORBIDDEN`); they share with friends, mutuals or
followers. Give `playlists:publish` to the `user` role (Settings > Users > roles) to keep the
old behavior.

## Profile

The profile `playlists` block (privacy item `playlists`, "Playlists") lists the owner's
playlists that the viewer sees, each by its own visibility, and links to the full list
(`/playlists?owner=user&user_id=`). The privacy item only governs the profile listing: hiding it
does not hide the playlists themselves (they stay in the Shared and Public tabs of the viewers
in their audience).

## UI

- `pages/playlists/index.vue`: tabs (`utils/playlistVisibility.ts`, `PLAYLIST_SCOPE_TABS`), the
  scope, visibility, kind, sort, tags, search and page in the URL.
- `components/playlist/VisibilityPicker.vue`: the audiences the user may choose (and the
  current one); `SharePicker.vue`: the friends to share with by name (edit dialog).
- `components/playlist/Header.vue`: audience badge, like (disabled without `playlists:like`),
  Duplicate, Unpublish; the owner sees who it is shared with by name.
- "Send to friends" (Share dialog) is offered for other users' playlists and for one's own once
  it is not private or shared by name.
