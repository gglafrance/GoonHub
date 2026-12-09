# Collaborative playlists

Several users edit the same playlist: its owner invites other users, who accept and then add,
remove and reorder its items (scenes or markers), each with their own role. Schema: migration
134, `docs/DATABASE.md` "Collaborative Playlists". Who sees a playlist otherwise:
`docs/PLAYLISTS.md`.

## Roles

| Role | Can |
|---|---|
| owner (`playlists.user_id`) | everything: items, name, description, tags, visibility and shares by name, smart rules, invite editors and managers, change roles, remove anyone, delete the playlist |
| `manager` | the items, the name, description and tags; see the pending invitations; invite editors and remove editors (accepted or pending) |
| `editor` | the items: add (from the scene page, bulk add, pickers, marker pages), remove, reorder |

Only the owner deletes the playlist, changes its visibility or its shares by name, its smart
rules, the roles, and removes managers (`403 PLAYLIST_OWNER_ONLY`). A manager may send back the
current visibility (the edit dialog sends every field), not change it. Ownership cannot be
transferred.

**Smart playlists cannot be collaborative**: their rules are their owner's
(`400 PLAYLIST_SMART_NOT_COLLABORATIVE` on an invitation, and the dialog says so).

Every check is done twice: the route needs a permission (below) and the service checks the
ownership or the role (`PlaylistService.playlistForEdit`, `itemsEditablePlaylist`,
`managerAccess` in `internal/core/playlist_collab_service.go`). The owner edits with
`playlists:edit`, a collaborator with `playlists:collaborate`: a collaborator whose role lost
`playlists:collaborate` keeps seeing the playlist but cannot change it.

## Invitations

- The owner (or a manager, for editors) invites from the Collaborators dialog of the playlist
  page: a user picker listing their friends, and, with `playlists:collaborate_any_user`, any user
  found by a search of 2 characters or more. Each row says why a user cannot be invited:
  collaborator already, invited, owner, "Does not accept invitations", "Cannot collaborate", or
  "Friends only".
- An invitation is refused when the invitee:
  - is not a friend of the **inviter** and the inviter lacks `playlists:collaborate_any_user`
    (`403 PLAYLIST_INVITE_FRIENDS_ONLY`);
  - does not let the inviter invite them: privacy item `playlist_invites` ("Playlist
    collaboration", group Invitations, Settings > Privacy; default friends, "Only me" turns
    invitations off; `PrivacyService.VisibleTo`, no administrator bypass)
    (`403 PLAYLIST_INVITE_NOT_ALLOWED`);
  - lacks `playlists:collaborate` (`400 PLAYLIST_INVITE_CANNOT_COLLABORATE`);
  - already collaborates or is invited (`409 PLAYLIST_COLLABORATOR_EXISTS`), is the owner or the
    inviter (`400`);
  - or the playlist has `playlists.max_collaborators` rows already, pending invitations included
    (`400 PLAYLIST_COLLABORATORS_FULL`).
- The invitee gets it live (`playlist:invited`, a toast with Accept), sees it in the
  Invitations section of `/playlists` (tabs "My playlists" and "Collaborating", the count on the
  Collaborating tab) and on the playlist page itself: a **pending invitee sees the playlist**
  (to decide), with an Accept / Decline banner, but cannot change it yet.
- Accepting needs `playlists:collaborate`; declining needs nothing. The owner and the managers
  revoke a pending invitation from the dialog.

## Who sees a collaborative playlist

Collaborators see the playlist whatever its audience: in the Collaborating tab (`owner=collab`),
in "All", on the owner's profile block, in share cards of messages, and the playlist page. The
SQL condition is `data.PlaylistCollaboratorSQL` inside `data.PlaylistVisibleSQL` (accepted
collaborators only; the single-playlist check `PlaylistService.canView` also lets a pending
invitee in). A private collaborative playlist is not listed in the "Shared with me" tab (that
tab is about audiences).

Everyone who sees a playlist sees its accepted collaborators (names and avatars on the hero and
the cards, the Members dialog); the pending invitations are only shown to the owner and the
managers.

Collaborators leave from the dialog ("Leave"); the playlist disappears for them unless its
audience still includes them. Removing a collaborator, a deleted account, or leaving keeps the
items they added (`added_by` of a deleted account becomes NULL and the item shows as the
owner's).

## Editing and concurrency

- Every item route (`/playlists/:uuid/scenes...`, `/markers...`) accepts the owner and the
  editors and managers. Each item records who added it (`added_by`); the playlist detail gives
  `added_by: {id, username, display_name, avatar_version}` per scene or marker (items added before
  migration 134 are the owner's). The List view and the marker rows show a small avatar on
  collaborative playlists.
- `playlists.items_version` is bumped by every add, removal and reorder (in the same transaction,
  which locks the playlist row). The playlist detail and the cards carry `items_version`.
  `PUT .../scenes/reorder`, `POST .../scenes/remove`, `PUT .../markers/reorder` and
  `POST .../markers/remove` take an optional `expected_version`: when the items changed since,
  nothing is changed and the answer is `409 PLAYLIST_VERSION_CONFLICT`. The page sends the
  version it shows; on a 409 it reloads the playlist and says "Someone else changed this
  playlist meanwhile: it was reloaded, try again." Adds need no version (they append, a scene or
  marker already in it is skipped). Without `expected_version` there is no check (older clients).
- Saving the playlist itself (name, visibility) never writes the version back (read-only GORM
  field), so it cannot undo a concurrent bump.

## Live updates

Personal SSE events (`EventBus.PublishToUser`, prefix `playlist:` in `sseTargetedPrefixes`,
listed in `public/workers/sse-worker.js`):

| Event | To | Data |
|---|---|---|
| `playlist:changed` | the owner and the accepted collaborators (the actor too: their other tabs), and a removed or leaving user | `{uuid, by, what}`: `items`, `details` (name, description, tags, visibility), `collaborators`, `deleted` |
| `playlist:invited` | the invitee | the invitation: `{uuid, name, kind, role, owner, inviter, created_at}` |
| `playlist:invitations_changed` | a user whose pending invitations changed | `{count}` |

The playlist page reloads in place on `playlist:changed` for it (debounced 600 ms,
`composables/usePlaylistLiveChanges.ts`) and says who changed it when it was someone else. Users
who see a playlist through its audience only (not members) are not notified; they get the
changes on their next load.

## Progress

The resume point is per user (`playlist_progress` keyed by user and playlist): each
collaborator plays and resumes the playlist on their own, as any viewer.

## API

All under `/api/v1/playlists`, authenticated.

| Route | Permission (route) | Service check | Answer |
|---|---|---|---|
| `GET /invitations` | `playlists:collaborate` | the viewer's own | `{data: [invitation]}` |
| `GET /:uuid/collaborators` | - | sees the playlist | `{data: [collaborator], access}` (pending ones for owner and managers) |
| `GET /:uuid/collaborators/candidates?q=` | `playlists:invite_collaborators` | owner or manager, not smart | `{data: [{id, username, display_name, avatar_version, friend, can_invite, reason}]}` |
| `POST /:uuid/collaborators` `{user_id, role?}` | `playlists:invite_collaborators` | see "Invitations" | `201` collaborator (pending) |
| `PATCH /:uuid/collaborators/:userId` `{role}` | `playlists:invite_collaborators` | owner | collaborator |
| `DELETE /:uuid/collaborators/:userId` | `playlists:edit` or `playlists:collaborate` | owner: anyone; manager: editors (also needs `playlists:invite_collaborators`); oneself: leave | `204` |
| `POST /:uuid/invitation/accept` | `playlists:collaborate` | pending invitation | collaborator |
| `POST /:uuid/invitation/decline` | - | pending invitation | `204` |
| `POST /:uuid/leave` | - | accepted collaborator | `204` |

Changed routes: `PUT /:uuid`, `PUT /:uuid/tags` and every item route need `playlists:edit` or
`playlists:collaborate` (was `playlists:edit`). `GET /playlists?owner=collab|editable` (scopes,
`docs/PLAYLISTS.md`). Cards and details add `collaborators` (accepted), `my_role` and
`items_version`; the detail adds `access: {my_role, can_edit_items, can_manage, can_invite}`,
`all_collaborators` (owner and managers, with the pending ones) and `invitation` (the viewer's
own pending invitation).

The mutating routes are in the audit catalog (`playlist.collaborator_invite`,
`playlist.collaborator_role_change`, `playlist.collaborator_remove`,
`playlist.invitation_accept`, `playlist.invitation_decline`, `playlist.leave`).

## Permissions

| Permission | Gives | Default grant |
|---|---|---|
| `playlists:collaborate` | accept invitations, edit as an editor or manager | `user`, `moderator`, and every role with `playlists:edit` |
| `playlists:invite_collaborators` | invite collaborators to one's playlists, change roles, remove; as a manager invite and remove editors | `user`, `moderator`, and every role with `playlists:edit` |
| `playlists:collaborate_any_user` | invite users who are not one's friends (their privacy setting still applies) | `moderator` |

## Config

| Key | Default | Meaning |
|---|---|---|
| `playlists.max_collaborators` | `50` | Most collaborators of a playlist, pending invitations included (`0` = no limit) |

## UI

- `/playlists`: "Collaborating" tab (with the pending count), the Invitations section
  (`components/playlist/collab/Invitations.vue`), a collaborative badge with the avatars on the
  cards (and the viewer's role).
- Playlist page: avatars and a "Collaborative" badge next to the owner (they open the dialog),
  "Collaborators" (or "Members") in the actions, `components/playlist/collab/Dialog.vue` (roles,
  removal, pending invitations, `InvitePicker.vue`, Leave), the invitation banner, Edit for the
  owner and the managers (the visibility and the shares are hidden for managers), the live change
  notice.
- "Add to playlist" (`PlaylistCreateModal`, every place that adds scenes or markers): the
  `editable` scope, my playlists then "Shared with me to edit" with the owner and my role.
- Invitation toasts: `components/playlist/collab/Toasts.vue`, store `stores/playlistInvites.ts`
  (started by `HeaderLiveSources` with `playlists:collaborate`).
- Helpers and their tests: `utils/playlistCollab.ts`, `web/tests/playlistCollab.test.ts`.

Code: `internal/core/playlist_collab_service.go`, `internal/data/playlist_collab_*.go`,
`internal/api/v1/handler/playlist_collab_handler.go`.
