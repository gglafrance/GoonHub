# Goon2gether: synchronized watch lobbies

Goon2gether lets several users watch the same scenes at the same time, in a **lobby**: a shared
playing queue, playback kept in sync by the server, a chat with emoji and custom emotes and
reactions on its messages, and floating reactions over the video. It is like Watch2Gether or
Teleparty, inside GoonHub.

- Backend: `internal/together` (hub, lobbies, playback, emotes), `internal/data/together_*.go`
  (models and repositories), `internal/api/v1/handler/together*.go` (REST and WebSocket).
- Roulette: `internal/together/roulette*.go`, `internal/data/roulette_repository.go`, see
  "Roulette" below.
- Frontend: `web/app/pages/together/` (lobby browser, room, join by code),
  `web/app/components/together/`, `web/app/composables/useTogether*.ts`; the chat message
  reactions use `web/app/components/chat/Reactions.vue` (shared with the messages,
  `docs/MESSAGES.md`) and `web/app/utils/reactions.ts`.
- Schema: migration 099 (`lobbies`, `lobby_members`, `lobby_queue_items`, `emotes`), 101
  (auto-next mode, anonymous members) and 107 (`lobby_history`, the play of the current item),
  see `docs/DATABASE.md`.

Swipe Match (`docs/SWIPE_MATCH.md`) helps choose what to watch and opens a lobby with the result.

## Concepts

- **Lobby**: named room, `public` (listed on `/together`) or `private` (not listed, joined with
  its invite code or link `/together/join/<code>`). Identified by a UUID in the API.
- **Host**: one member (the creator at first). The host controls playback and the queue,
  changes the settings, gives or revokes control, transfers the host role and kicks or bans.
- **Controllers**: members the host gave control to. With `control_open`, every member controls.
  Controlling = play, pause, seek, rate, skip, jump to an item, report the end of an item, and
  manage the queue (add, remove, reorder, accept or reject suggestions).
- **Queue**: ordered scene items (a scene, optionally a `start`/`end` range and a label, e.g. a
  marker). The first item of the queue is the item playing. What happens when it ends is the
  lobby's **auto-next mode** (below). Members without control **suggest** items instead (the
  host or a controller accepts or rejects them), unless the lobby has `queue_open` (everyone
  adds).
- **Auto-next mode** (`auto_next`, changed by anyone with control, saved with the lobby):
  `next` (default: the item leaves the queue and the next one starts), `stop` (playback pauses
  at the end of the item; playing again starts it over), `repeat_one` (the item, or its range
  for a marker item, starts over), `repeat_queue` (the item goes to the end of the queue and
  the next one starts: after the last item, the first one comes back). The server decides
  (see "End of an item").
- **History**: the items the lobby played, newest first, bounded (`goon2gether.history_max`),
  kept with the lobby and deleted with it; members add them to the queue again from the
  queue panel's History tab. See "History" below.
- **Members**: users who joined (a row in `lobby_members`). A banned user stays as a row with
  `banned_at` and cannot join again. "Online" members have at least one open WebSocket.
- **Anonymous members**: a signed-in user can join a **public** lobby anonymously (lobby
  browser, join screen of the room). The other members see "Anonymous #N" (N stable for the
  membership, never reused in the lobby: `lobbies.anon_seq`) with a generic avatar and no
  profile, in the member list, the chat, the system messages, the reactions and "suggested by" /
  "added by". See "Anonymous members" below for what the server sends.

## Permissions

Declared in `internal/core/rbac_catalog.go` (see `docs/RBAC.md`):

| Permission | Gives | Default grant |
|---|---|---|
| `goon2gether:use` | Join lobbies, chat, react, suggest; every `/together` route | from `scenes:view` |
| `goon2gether:host` | Create lobbies | from `scenes:view` |
| `goon2gether:moderate` | See and close any lobby (also private), kick and ban in any lobby, delete any chat message, see who is behind an anonymous member | moderator |
| `emotes:manage` | Upload, rename and delete the server custom emotes | moderator |
| `goon2gether:roulette_spin` | Spin the roulette of a lobby (with control of the lobby, see "Roulette") | `user`, `moderator`, from `goon2gether:use` |
| `goon2gether:roulette_veto` | Veto the scene the roulette drew | `user`, `moderator`, from `goon2gether:use` |

Adding to a queue also needs `scenes:view`. Queue items carry the scene title and duration
only: no size, path or technical field is ever sent (the room loads the scene with
`GET /api/v1/scenes/:id`, which applies the usual `files:view_*` redaction). Users without
`scenes:view` get no title in the lobby list.

## REST API

All routes are under `/api/v1`, need a session (cookie) and `goon2gether:use`. Lobby `:id` is
the lobby UUID. Errors use the usual `{error, code}` body.

### Lobby summary

```json
{
  "id": "6f1c...uuid",
  "name": "Friday night",
  "visibility": "public",
  "host": {"id": 3, "username": "alice"},
  "online_count": 2,
  "queue_length": 4,
  "now_playing": {"scene_id": 12, "title": "Scene title", "label": null},
  "control_open": false,
  "queue_open": false,
  "wait_for_all": false,
  "max_members": 0,
  "auto_next": "next",
  "is_member": true,
  "anonymous": false,
  "invite_code": "K7QW2MZP",
  "created_at": "2026-11-25T20:00:00Z"
}
```

`host` is null while nobody holds it (host account deleted, or only anonymous members left).
`now_playing` is null when the queue is empty; its `title` is omitted without `scenes:view`.
`invite_code` is only sent to members (and to `goon2gether:moderate`). `max_members` 0 means the
server default (`goon2gether.max_members`). `anonymous`: the user is an anonymous member. The
summary never lists the members.

### Routes

| Method and path | Permission | Body | Answer |
|---|---|---|---|
| `GET /together/lobbies` | use | query `all=true` (moderate only: every lobby) | `{lobbies: [summary]}`: public lobbies and the lobbies the user is a member of, most recently active first |
| `GET /together/public-count` | use | | `{count}`: number of public lobbies (the badge of the Together nav link; banned users count them too). Kept live by the `together:public_count` SSE event, see below |
| `POST /together/lobbies` | host | `{name, visibility, control_open, queue_open, wait_for_all, max_members, auto_next, items: [item]}` (all optional) | `201` summary |
| `GET /together/lobbies/:id` | use | | summary; `404` for a private lobby the user is not a member of |
| `POST /together/lobbies/:id/join` | use | `{anonymous}` (optional) | summary; joins a public lobby (`404` private non-member, `403` `LOBBY_BANNED`). `anonymous: true`: public lobbies only (`400` for a private lobby or for its creator), `409` when the user is already a member under their name (leave first); an anonymous member joining again stays anonymous |
| `POST /together/join` | use | `{code}` | summary; joins the lobby of the invite code (`404` unknown code, `403` `LOBBY_BANNED`) |
| `POST /together/lobbies/:id/leave` | use | | `204`; a leaving host hands the role to the next member, or the lobby closes if nobody is left |
| `DELETE /together/lobbies/:id` | host of the lobby, or moderate | | `204`; open connections get `bye` (`closed`) |
| `POST /together/lobbies/:id/invite-code` | host of the lobby | | `{invite_code}`: a new code, the old one stops working |
| `POST /together/lobbies/:id/queue` | use + `scenes:view`, member | `{items: [item]}` | `{queued, suggested}`: added to the queue if the user may, else as suggestions |
| `GET /together/emotes` | use | | `{emotes: [emote]}` sorted by name |
| `POST /together/emotes` | `emotes:manage` | multipart `name`, `file` | `201` emote |
| `PUT /together/emotes/:id` | `emotes:manage` | `{name}` | emote |
| `DELETE /together/emotes/:id` | `emotes:manage` | | `204` (the image file is removed) |
| `GET /api/v1/together/lobbies/:id/ws` | use, member (a public lobby is joined on connect; `anonymous=1`: anonymously) | | WebSocket, see below |

`item` = `{scene_id, start, end, label}`: `start`/`end` in seconds (optional, `end > start`),
`label` optional (max 100 characters, e.g. the marker label). The scene must exist and not be in
the trash. An `end` past the scene duration (when known) is cut to it (no end at all when the
start is already past it): a marker without an end is queued with a default length (30 s, like
the marker playlists' `playlists.marker_default_duration`) that may pass the end of the scene.

`emote` = `{id, name, url, width, height, animated, size}` (`size` in bytes); `url` is `/emotes/<file>` (static,
cached, served from `goon2gether.emote_dir`, outside every media directory). Names match
`^[A-Za-z0-9_]{2,32}$` and are unique without regard to case. Accepted files: PNG, GIF, WebP
(animated GIF and WebP allowed), at most `goon2gether.emote_max_bytes` and
`goon2gether.emote_max_dimension` pixels on each side.

### Public lobby count (SSE)

`together:public_count` is a broadcast event of `GET /api/v1/events` with `data: {count}`, the
number of public lobbies. It carries no personal data; the SSE filter sends it to users with
`goon2gether:use` only. The hub marks the count as possibly changed when a public lobby is
created or closed (host, last member leaving, inactivity, empty close), when a lobby changes
visibility, and when the idle cleanup deletes lobbies; the next tick (`tick_interval`) counts
the public lobbies again (one `COUNT` query) and publishes the event only when the count
changed. Clients load the initial value with `GET /together/public-count` and again after an
SSE reconnect (`stores/togetherLobbies.ts`); the lobby browser reloads its list when the count
changes.

### Service hooks for later features

- `together.Hub.ActiveLobbiesForUser(userID)` lists the lobbies where the user is online (for
  "watching in lobby X" in the friends presence). Anonymous memberships are never listed.
- `together.Hub.InviteUser(lobbyUUID, inviterID, userID)` adds a user as a member of a lobby
  (pre-authorized, like opening the invite link).
- Lobby invites sent as messages (`docs/MESSAGES.md`): the hub implements `core.LobbyInvites`
  (`internal/together/invites.go`): `CanInvite` (members only), `InviteCard` (the card shown to
  the invited user: joinable when the lobby is public or the inviter is still a member, not when
  banned) and `AcceptInvite` (joins when the invite is still valid). The room's "Invite friends"
  button sends them.

## WebSocket protocol (version 5)

Endpoint: `GET /api/v1/together/lobbies/:id/ws?v=5[&anonymous=1]`, same origin, authenticated
by the session cookie on the upgrade (the same auth middleware as every route). The `Origin`
header must match the host or one of `server.allowed_origins`. Frames are JSON text messages
with a type field `t`. The server accepts versions 2 to 5 (`MinProtocolVersion` to
`ProtocolVersion`: each version only adds fields and message types, which older clients
ignore; `welcome.v` is always the server's version); other versions are refused (`400`
`BAD_VERSION`).

Version 5 (2026-12-01) adds the roulette: `welcome.roulette`, `roulette` in `welcome.config`,
the `roulette` message and the `roulette_spin`, `roulette_veto`, `roulette_cancel` and
`roulette_settings` commands. See "Roulette" below.

Version 4 (2026-11-27) adds the history of the played items: `welcome.history`,
`history_max` in `welcome.config` and the `history_add` message. Requeueing uses the existing
`queue_add`. See "History" below.

Version 3 (2026-11-27) adds reactions on chat messages: `ChatMessage.reactions`, the
`chat_react` and `chat_unreact` commands, the `chat_reactions` message, the error code
`reaction_limit`, and `chat_max_reaction_kinds` / `chat_max_reactions_per_user` in
`welcome.config`. See "Chat message reactions" below.

Version 2 (2026-11-26) changes from version 1: `user_id` (members, chat, reactions) and
`added_by.id` may be null (anonymous members), new fields `anonymous`/`anon_number`, `auto_next`
in `LobbyInfo`, `closing_at` and `you.anonymous`/`you.anon_number` in `welcome`, the `closing`
message, the `auto_next` and `keep_open` commands, `anon` to name a member in commands, the bye
reason `inactive`.
A client message may carry a `ref` (string, up to 64 characters) echoed back in an `error`.
Messages larger than `goon2gether.max_message_bytes` close the connection.

The server pings at the WebSocket level every `goon2gether.ping_interval` (works through Traefik
and auth proxies that drop idle connections); the client's own `ping` messages (clock sync) also
keep it busy. A client that cannot keep up (its send buffer of `goon2gether.send_buffer`
messages is full) is disconnected (close code 4008) and resyncs on reconnect.

### Close codes

| Code | Meaning | Client reconnects |
|---|---|---|
| 1000 / 1001 | normal close, server shutdown | yes (1001) |
| 4001 | kicked | no |
| 4003 | banned, no longer allowed (permission removed), or an anonymous join that is not possible | no |
| 4004 | lobby closed (also for inactivity, or not found) | no |
| 4005 | the user left the lobby (from another tab) | no |
| 4008 | too slow (send buffer full) or protocol violation | yes |
| 4009 | lobby full, or too many connections of the user | no |

The client reconnects with an exponential backoff (1 s, doubling, max 30 s, with jitter) and
gets a full `welcome` snapshot each time (state resync).

### Shapes

```text
LobbyInfo     {id, name, visibility, host_id, control_open, queue_open, wait_for_all,
               max_members, auto_next, invite_code}
Member        {user_id, username, anonymous, anon_number, host, control, online, connections,
               buffering, joined_at}
QueueItem     {id, scene_id, title, duration, start, end, label,
               added_by: {id, username, anonymous?, anon_number?} | null}
State         {item_id, playing, hold, position, server_time, rate, seq}
ChatMessage   {id, user_id, username, anonymous?, anon_number?, text, at, system,
               reactions?: [ChatReaction]}
ChatReaction  {emote, count, users: [{id, username, anonymous?, anon_number?}]}
HistoryEntry  {id, scene_id, title, duration, start, end, label,
               added_by: {id, username, anonymous?, anon_number?} | null,
               started_at, ended_at, outcome, available}
```

- An anonymous member (see "Anonymous members"): `user_id` / `id` null, `username`
  "Anonymous #N", `anonymous` true, `anon_number` N; moderators get the real `user_id` and
  `username` with `anonymous` and `anon_number`.

- `Member.control`: the member may control (host, given control, or `control_open`).
  `buffering`: one of its connections reported buffering.
- `QueueItem.duration` is the scene duration in seconds (0 if unknown); `start`, `end`, `label`
  are null when not set.
- `State`: `item_id` is the item playing (`null`: empty queue). `position` (seconds) is the
  position at `server_time` (Unix milliseconds of the server clock). `playing` is the wanted
  state, `hold` is true while the lobby waits for buffering members (`wait_for_all`): the
  position does not move during a hold. `rate` is the playback rate. `seq` increases on every
  change.
- `HistoryEntry`: the queue item fields as they were (`added_by` is who added the item,
  redacted like the queue), `started_at` / `ended_at` Unix milliseconds of the play, `outcome`
  `completed` (it reached its end at least once) or `skipped`, `available` false when the scene
  went to the trash or was deleted since (it cannot be queued).
- `ChatMessage.at` is Unix milliseconds; `system` messages (joined, left, now playing, host
  changed...) have a null `user_id`. `reactions` is omitted when the message has none; the keys
  come in the order of their first reaction, the users in reaction order (an anonymous reactor
  like an anonymous member: null `id`, "Anonymous #N", except for moderators).

### Server to client

| `t` | Fields | When |
|---|---|---|
| `welcome` | `v`, `server_time`, `you: {user_id, username, moderate, anonymous, anon_number}`, `config: {drift_threshold, drift_nudge, hold_timeout_ms, chat_max_length, end_grace, chat_max_reaction_kinds, chat_max_reactions_per_user, history_max, roulette}` (`roulette`: `{max_vetoes, veto_min_seconds, veto_max_seconds, reveal_ms}` or null when the roulette is off, v5), `lobby`, `members`, `queue`, `suggestions`, `state`, `chat` (with their reactions), `closing_at` (ms or null), `history` (newest first, v4), `roulette` (`RouletteState` or null when off, v5) | first message of each connection (full snapshot) |
| `state` | `state` | playback changed (play, pause, seek, rate, item change, hold) |
| `queue` | `queue`, `suggestions` | queue or suggestions changed. `queue[0]` is the item playing when `state.item_id` is set |
| `members` | `members` | join, leave, connection change, buffering, control, host |
| `lobby` | `lobby` | settings or host changed |
| `chat` | `message` | new chat or system message |
| `chat_deleted` | `id` | a message was deleted (its reactions with it) |
| `chat_reactions` | `id`, `reactions: [ChatReaction]` | the reactions of a chat message changed: the whole list (empty: none left) |
| `roulette` | `roulette: RouletteState` | the roulette changed (spin started, draw, veto, end, settings, v5): the whole state |
| `history_add` | `entry: HistoryEntry` | an item finished playing (v4): the newest entry, to put first (clients keep at most `history_max`) |
| `reaction` | `user_id`, `username`, `anonymous?`, `anon_number?`, `emote` | floating reaction over the video (not a chat message reaction) |
| `closing` | `at` (Unix ms, or null), `reason` (`inactive`) | the lobby closes at `at` for inactivity unless something happens; `at` null: called off |
| `emotes` | | the server emotes changed: reload `GET /together/emotes` |
| `pong` | `id`, `c`, `s` | answer to `ping`: `c` echoed, `s` server time (ms) |
| `error` | `code`, `message`, `ref` | a message was refused |
| `bye` | `reason` (`kicked`, `banned`, `closed`, `forbidden`, `left`, `inactive`) | just before the server closes |

Error codes: `not_allowed` (no control, not host, no permission), `invalid` (bad payload),
`not_found` (unknown item, member, chat message or emote), `rate_limited`, `too_long`,
`queue_full`, `reaction_limit` (caps of the chat message reactions), `unknown_type`,
`internal`.

### Client to server

| `t` | Fields | Who |
|---|---|---|
| `ping` | `id` (number), `c` (client time, ms) | anyone (clock sync) |
| `play` | `position` (optional) | control |
| `pause` | `position` (optional: where the controller paused) | control |
| `seek` | `position` | control |
| `rate` | `rate` (0.25 to 4) | control |
| `skip` | | control: ends the current item, the next one starts |
| `play_item` | `item_id` | control: plays that queue item now (the current one is dropped) |
| `ended` | `item_id` | anyone: the player reached the end of the item |
| `status` | `buffering` (bool), `seq` (last state applied), `item_id` | anyone: buffering or ready |
| `queue_add` | `items: [{scene_id, start, end, label}]`, `play_now` (bool, optional) | `scenes:view`; without queue rights they become suggestions. `play_now` needs control: the items go to the front of the queue and the first one plays at once (the item playing is dropped, like `play_item`) |
| `queue_remove` | `item_id` | control (also: one's own suggestion) |
| `queue_move` | `item_id`, `index` (position among the upcoming items, 0 = next) | control |
| `suggestion_accept` | `item_id` | control |
| `suggestion_reject` | `item_id` | control (also: one's own suggestion) |
| `chat` | `text` | anyone (rate limited, max `chat_max_length` characters) |
| `chat_delete` | `id` | host, `goon2gether:moderate`, or the author |
| `chat_react` | `id` (chat message), `emote`: an emoji, or `:name:` of a server emote | anyone: adds my reaction to the message (rate limited, capped) |
| `chat_unreact` | `id`, `emote` | anyone: removes my reaction (rate limited) |
| `reaction` | `emote`: an emoji, or `:name:` of a server emote | anyone (rate limited): a floating reaction over the video |
| `auto_next` | `mode` (`stop`, `next`, `repeat_one`, `repeat_queue`) | control |
| `keep_open` | | anyone: activity only (calls an announced inactivity close off) |
| `settings` | `name`, `visibility`, `control_open`, `queue_open`, `wait_for_all`, `max_members` (each optional) | host |
| `grant_control` / `revoke_control` | `user_id` or `anon` | host |
| `transfer_host` | `user_id` or `anon` (an online, named member) | host |
| `kick` | `user_id` or `anon`, `ban` (bool) | host, `goon2gether:moderate` (never the host); banning a user who is not a member: moderators only |
| `roulette_spin` | `filters` (optional: `{include_tags, exclude_tags, min_duration, max_duration, min_rating, watched}`, the last ones when absent) | control + `goon2gether:roulette_spin` (v5) |
| `roulette_veto` | `draw` (the id of the draw) | `goon2gether:roulette_veto`, a veto left, before `veto_until` (v5) |
| `roulette_cancel` | | control (v5) |
| `roulette_settings` | `vetoes`, `veto_scope` (`round`, `session`), `veto_seconds`, `then` (`next`, `now`), each optional | host (v5) |

`anon` names an anonymous member by number. Only moderators may name an anonymous member by
`user_id`: for anyone else it answers `not_found`, like a user who is not in the lobby, so that
trying user IDs never tells who is behind an anonymous member.

A command from a member without the right is refused with `error` `not_allowed` and changes
nothing: the server state stays the reference, clients that applied a local action revert to it.

## Chat message reactions

Members react to the chat messages like in Discord (hover a message, or a long press on touch
screens, then "Add reaction": the emoji and emote picker of the chat; pills under the message
with the count, highlighted when I reacted; a click toggles my reaction; hovering tells who).
They are distinct from the floating reactions over the video (`reaction`, unchanged).

- In memory with the message (`ChatMessage.reactions` in the hub), so bounded by
  `chat_history` and lost with the chat (unload, restart); deleting a message deletes them.
  Late joiners and reconnects get them in the `welcome` chat snapshot.
- Only members react (every connection is one; kicked and banned users are disconnected), on
  messages still in the history (`not_found` otherwise), not on system messages
  (`not_allowed`). The key is an emoji or `:name:` of an existing server emote (`invalid`,
  `not_found`), the same check as the messages (`core.CheckReactionKey`).
- Caps: `chat_max_reaction_kinds` distinct keys per message (default 20) and
  `chat_max_reactions_per_user` reactions of one member on one message (default 10):
  `reaction_limit`. Rate limit: `chat_reaction_rate_limit` adds and removals per
  `rate_window` (default 10 per 10 s), separate from the chat and floating reaction limits:
  `rate_limited`. Adding a reaction that is there, or removing one that is not, changes
  nothing and sends nothing. A reaction counts as activity (inactivity close).
- Every change broadcasts `chat_reactions` with the whole list of the message.
- **Anonymous reactors** are redacted like the rest of the protocol: members get a null `id`,
  "Anonymous #N" and `anon_number` (the anonymous user recognizes their own reactions by
  number), moderators get the real `id` and `username` with `anonymous: true` (shown as
  "Anonymous #N (alice)"). A lobby with anonymous reactions sends two variants of the payloads
  (see "Anonymous members"). The reactor keeps the number of the membership they reacted
  under.

## History

The previously played items of a lobby, to requeue them (protocol v4, migration 107).

- **One entry per play.** A play starts when an item becomes the current one and ends when
  another item (or none) takes its place: next item at the end, `skip`, `play_item` of another
  item, `queue_add` with `play_now`, removing the item playing, the queue finishing. The entry
  is recorded then, once: a `repeat_one` loop, a `stop` at the end then a play again, or
  `play_item` on the item playing are the same play, so a looping item counts once until the
  item changes. With `repeat_queue`, every time an item comes back and plays is a new entry.
- **Outcome.** `completed` when the item reached its end at least once during the play (the
  server's end of an item, whatever the auto-next mode), else `skipped`.
- **Not recorded:** an item that never played (current but paused, then skipped, replaced or
  removed), and a skipped item that played less than `goon2gether.history_min_play` (3 s: a
  controller skipping through the queue). A completed play is always recorded.
- **What is kept:** the scene, range and label of the queue item, who added it (with their
  anonymous number: an anonymous adder stays "Anonymous #N" for everyone but the moderators,
  also after a reload), when the play started and ended, the outcome. The scene title and
  duration are read from the scene (no file information, like the queue).
- **Bounded:** the newest `goon2gether.history_max` entries per lobby (100), in memory and in
  `lobby_history` (each insert trims the older rows). 0 turns the history off (no entry, no
  tab).
- **Persistence:** `lobby_history` is loaded with the lobby and deleted with it (close,
  auto-close, idle cleanup: CASCADE). The play of the current item (when it first played,
  whether it completed) is saved with the playback (`lobbies.play_started_at`,
  `play_completed`), so a play that goes on across an unload or a restart is recorded once,
  with its real start.
- **Availability:** each `welcome` checks the history scenes again (one query): a scene in the
  trash or deleted shows as unavailable, without actions; requeueing it would be refused
  (`not_found`, like any `queue_add`).
- **Protocol:** `welcome.history` (newest first) for late joiners and reconnects, then one
  `history_add` per new entry (the client puts it first and keeps `history_max`). Payloads
  with an anonymous adder are marshaled twice (moderators, others), like the queue.
- **Requeue** reuses `queue_add` with the entry's `scene_id`, `start`, `end` and `label`: "Add
  to the queue" (end of the queue; a suggestion without queue rights, `scenes:view` needed),
  "Play now" (control, `play_now`), "Requeue all" (asks once more): the available entries in
  the order they played, each item once (`requeueAllItems` in `utils/togetherHistory.ts`), at
  most 100 items (one `queue_add`). The item is added by the member who requeues it.
- **UI:** the queue panel (`components/together/queue/Panel.vue`) has two tabs, Queue and
  History (with counts), so the left column keeps its height. `queue/History.vue` lists the
  entries newest first with `queue/HistoryItem.vue` (thumbnail, title, label, range, "by",
  played or skipped, relative time, the actions on hover).

## Roulette

A member with control **spins the roulette**: the server draws a scene from the shared tastes of
the members present, everyone sees a reel of candidate thumbnails slow down on it, each member
may **veto** it during a short window (a veto draws another scene), then the scene is queued to
play next or played at once, as the host chose (protocol v5, 2026-12-01). Code:
`internal/together/roulette.go` (round, vetoes, accept), `roulette_score.go` (pure scoring),
`internal/data/roulette_repository.go` (tastes and candidates, read only); frontend
`components/together/roulette/` and `utils/togetherRoulette.ts`.

### Who

- **Spin** (`roulette_spin`): a member with control of the lobby (host, given control,
  `control_open`, or every member of a lobby without host) **and** `goon2gether:roulette_spin`.
- **Veto** (`roulette_veto`): any member with `goon2gether:roulette_veto` and a veto left.
- **Stop** (`roulette_cancel`): a member with control.
- **Settings** (`roulette_settings`): the host.
- Every member present must be able to see the scene drawn: with a member online without
  `scenes:view`, the spin is refused (`not_allowed`, the message does not say who). The scene is
  live (not deleted, not in the trash), not corrupted and has a thumbnail; there is no other
  per-scene hiding in GoonHub, so the intersection of what the members see is exactly that.

### A round

1. **Spin.** The server checks the spin under the lobby lock (one spin at a time per lobby,
   none while a round waits for vetoes: `invalid`; `spin_cooldown` between two spins:
   `rate_limited`; a full queue: `queue_full`, unless the scene plays at once), marks the lobby
   `spinning` (sent in the state), then reads the tastes and candidates **without the lock**
   (the lobby, its chat and the tick go on meanwhile) and ranks them once. No candidate at all:
   `not_found` ("try other filters"), no round.
2. **Draw.** A scene is picked among the `candidate_pool` best ranked ones, each with a chance
   proportional to its score, and leaves the pool. The draw carries a reel of up to `reel_size`
   scenes of the pool (the winner among them, in the second half), `at` (now),
   `reveal_until` (`at` + `reveal_duration`, the reel animation) and `veto_until`
   (`reveal_until` + the lobby's veto window; the same as `reveal_until` when nobody online can
   veto: no veto left, vetoes off, or no permission). Vetoes are accepted from the draw until
   `veto_until`.
3. **Veto.** `roulette_veto {draw}` names the draw (a veto of an older draw, or after
   `veto_until`, is refused `invalid`, so a late click never vetoes the next scene). The veto is
   recorded (who, which scene), counted against the member's budget, a system message says
   "bob vetoed Title", and the next scene is drawn at once from the rest of the pool (a full
   reveal and window again). One veto is enough: it draws again.
4. **End.** On the tick after `veto_until` the scene is accepted: added by the spinner (an
   anonymous spinner stays "Anonymous #N", like any queue item) right after the item playing
   (`then: next`; into an empty queue it starts playing) or played at once (`then: now`, like
   `queue_add` with `play_now`: the item playing is dropped). A scene that went to the trash
   during the window is drawn again instead. Other ends: `cancelled` (stopped by a member with
   control), `exhausted` (no candidate left, or `max_draws` reached), `failed` (queue full, or a
   storage error). The round stays in the state with its phase and `ended_at`: clients show the
   outcome for a few seconds, not the old rounds of a welcome snapshot.

System messages (every client, also older ones): "alice spins the roulette", "bob vetoed
Title", "The roulette picked Title: it plays next" (or "...: now playing" into an empty queue,
or "The roulette picked Title" then "Now playing: Title"), "alice stopped the roulette", "The
roulette has no scene left: spin again, maybe with other filters", "The queue is full: the
roulette could not add Title". Anonymous members are named "Anonymous #N" (moderators get the
real name in the system message, like the other system messages).

### Vetoes

The host sets, within the server limits: `vetoes` per member (0 to `max_vetoes`; 0 turns vetoes
off), their scope `round` (per spin) or `session` (for as long as the lobby is loaded), the veto
window `veto_seconds` (`veto_window_min` to `veto_window_max`) and `then` (`next` or `now`).
A member's budget follows their account (an anonymous member who leaves and joins again keeps
their used vetoes). `vetoes_used` lists, for the current scope, how many vetoes each member used
(clients compute their own vetoes left from it and `settings.vetoes`).

### Tastes and scoring

The taste of a member (`TasteProfiles`, bounded by `taste_scenes`, `taste_tags`,
`taste_actors`):

- **Positive scenes**: liked, or rated at least `liked_rating` (4), live, the most recent first.
- **Tags**: the tags of those scenes, weighted by how many have them times their rarity in the
  library (IDF: `ln(1 + live scenes / scenes with the tag)`), so that a tag on every scene says
  little; the best `taste_tags`, scaled to a maximum of 1.
- **Actors**: the actors of those scenes (1 per scene), plus 3 for a liked actor and
  `(rating - 3) * 2` for an actor rated at least `liked_rating`; the best `taste_actors`, scaled
  to a maximum of 1.

The **shared taste** of the members present (online; anonymous members count with their real
account, server side only): members without any like or high rating do not narrow it. The
tags and actors every member with a taste has (weight: the lowest of their weights) are used
when there are at least `shared_min` of them (`taste: shared`); otherwise the union of the tastes
(weight: the mean over those members, a missing one counting 0; `taste: union`). Nobody with a
taste: random scenes (`taste: none`). The positive scenes of every member are seeds (weight:
the share of the members who like them).

**Candidates** (`Candidates`, one query): the scenes having the shared tags, actors or seeds,
pre-ranked by the sum of the weights they match; the best `candidate_limit * 4` are kept, then
filtered (visible, not excluded, the filters) and the best `candidate_limit` returned with their
tags, actors and how the members present liked, rated and watched them (one query each, bounded
by the candidates). Tags on more than a quarter of the library still score but are not used to
find candidates (their rows would be most of `scene_tags`). With fewer than `candidate_pool`
candidates, random scenes matching the filters fill the pool (`RandomCandidates`: 4 windows of
2500 scene IDs at random places of the ID range, so restrictive filters never make it read the
whole library).

**Score** (pure, `scoreWith`, ties broken by scene ID so the same input always ranks the same):

```text
score = 0.1
      + min(sum of the shared weights of its tags, 3)
      + min(1.5 * sum of the shared weights of its actors, 3)
      + 2 * (members present who like it) / (members present)
      + 1.5 * (mean rating of the members who rated it - 3) / 2   (when rated)
      - 0.5 * (members present who watched it) / (members present)
score = max(score, 0.05)
```

Unit tests: `internal/together/roulette_score_test.go`. The draw (the only random part) gets a
uniform value from the hub (`Hub.rnd`, fixed in the tests).

**Not drawn:** the scenes queued or suggested, and those of the newest `exclude_recent` history
entries.

**Cost.** One spin is a few bounded queries (tastes: 3 per member present; candidates: 1 plus 3
for their features; the random fill: at most 5, plus the features), about 0.1 to 0.2 s on a 40 000-scene test
library with 340 000 tag rows, run without the lobby lock. Redraws use the pool already ranked
(no query); accepting reads the scene once.

### Filters

Set by the member who spins, kept with the lobby (sent to everyone, prefilled for the next
spin): `include_tags` (the scene has every one of them, at most 10), `exclude_tags` (none of
them, at most 20; a tag cannot be in both), `min_duration` / `max_duration` (seconds),
`min_rating` (0.5 to 5: the mean rating of the members present who rated the scene; unrated
scenes are left out), `watched`: `not_all` (default: skip the scenes every member present
watched), `none` (only the scenes no member present watched) or `any`. Bad values: `invalid`.

### Privacy

The draw uses the members' likes, ratings and watches, never shown: the room only gets the
scene, and as reasons the names of the shared tags and actors it has (at most 3 and 2), never
who likes, rated or watched what. Anonymous members stay "Anonymous #N" in `spun_by`, the vetoes
and `vetoes_used` (moderators get the real identity, like the rest of the protocol).

### State and protocol

In memory with the lobby (like the chat): settings, filters, the round and the session vetoes
are lost when the lobby unloads (nobody connected for `unload_after`) or the server restarts; a
new lobby starts with the server defaults (`default_vetoes`, `veto_window`, per round, plays
next). No migration.

```text
RouletteState    {settings: {vetoes, veto_scope, veto_seconds, then}, filters: RouletteFilters,
                  round: RouletteRound | null, vetoes_used: [{by: MemberRef, count}],
                  spinning}
RouletteFilters  {include_tags: [{id, name}], exclude_tags: [{id, name}], min_duration,
                  max_duration, min_rating, watched}
RouletteRound    {id, phase (veto, accepted, cancelled, exhausted, failed), spun_by: MemberRef,
                  then, taste (shared, union, none), draw: RouletteDraw | null, draws,
                  max_draws, vetoes: [{by: MemberRef, scene_id, title, at}], ended_at}
RouletteDraw     {id, scene_id, title, duration, tags: [names], actors: [names],
                  reel: [{scene_id, title}], winner (index in reel), at, reveal_until,
                  veto_until}
```

Times are Unix milliseconds of the server clock. Scenes carry their title and duration only
(no file information, like the queue); the thumbnails come from `/thumbnails/<scene_id>`.

**Older clients** (v2 to v4) ignore the `roulette` message and the new welcome fields: they see
the system messages and the scene arriving in the queue, and simply cannot spin nor veto.

### UI

The Roulette button sits next to the auto-next mode under the player (spin dialog with the
filters; disabled with a reason for members who may not spin). The round shows in a panel over
the room for every member: who spun, the taste mode, the reel (animated only during the reveal,
an animation frame loop that stops when the reel settles; with `prefers-reduced-motion` the
reel shows the winner at once), the scene and its reasons, the veto window as a shrinking bar
with a countdown, the Veto button with the vetoes left, Stop for members with control, and the
vetoes of the round. The host's roulette settings are in the lobby settings dialog.

## Sync algorithm

The server is authoritative: it holds, per lobby, the current item, `playing`, `hold`, the
position at a server timestamp and the rate. Clients never trust each other's clocks.

**Clock offset.** The client sends `ping {id, c}` (5 times, 400 ms apart, on connect, then every
15 s); the server answers `pong {id, c, s}`. With `r` the reception time, `rtt = r - c` and the
offset sample is `s - (c + rtt / 2)`. The client keeps the offset of the sample with the lowest
RTT among the last 8 (the least delayed one is the most precise).

**Expected position.** `server_now = Date.now() + offset`;
`expected = state.position + (state.playing && !state.hold ? (server_now - state.server_time) / 1000 * state.rate : 0)`,
clamped to `[0, end]` (`end` = item end, else the scene duration when known).

**Drift correction** (every 500 ms and on each `state`): `drift = player_time - expected`.

- `|drift| > drift_threshold` (default 0.75 s; at least 2.5 s while the scene is converted on
  the fly, where a seek restarts the conversion): seek to `expected`.
- else, with `drift_nudge`, `|drift| > 0.1 s`: play at `rate * (1 - clamp(drift * 0.1, -0.05, 0.05))`
  until the drift is under 0.05 s, then back to `rate`. Tiny rate changes are inaudible and
  avoid seeking for small drifts.
- the paused state and the rate follow the state (`playing && !hold` plays, else pauses).

**Local actions.** The room plays with the usual player (`ScenePlayer`: video.js, stream and
on-the-fly conversion, quality and keyboard shortcuts of the watch page). Player events coming
from the user (play, pause, seeking, rate) are told apart from the ones caused by applying the
state (those are expected), then:

- with control: turned into commands (`play`/`pause` with the local position, `seek`, `rate`);
  the player stays where the user put it, and the server answers with the new state;
- without control: reverted to the expected state at once.

**Buffering and "wait for everyone".** Clients send `status {buffering: true}` on `waiting` and
`status {buffering: false, seq}` once they can play after applying a state. With `wait_for_all`,
an item change or a seek is a *sync point*: every online connection must report ready for that
sync point, and any buffering report while playing puts the lobby on `hold` (the position stops,
everyone pauses) until all are ready. A hold lasts at most `goon2gether.hold_timeout`
(default 10 s): then playback resumes without the late members, whose reports are ignored until
the next sync point (no hold flapping on a slow connection). Without `wait_for_all`, buffering
is only shown in the member list.

**Late joiners and reconnects.** The `welcome` snapshot carries the state: the client loads the
item, seeks to the expected position and plays or pauses as the state says.

**End of an item.** The server advances on its own: on each tick (`goon2gether.tick_interval`,
500 ms) it checks whether the expected position reached the item's `end` (a range item), or the
scene duration plus `end_grace` (1.5 s, the duration is rounded). Client `ended` reports also
advance, so that items whose duration is unknown or shorter than recorded move on: a report for
another item than the current one is ignored; when the end is known, a report earlier than 5 s
before it is ignored (a broken stream must not skip for everyone); when the end is unknown, a
report from a member with control advances, other reports advance once half of the online
members sent one. One item is advanced once (the item id is checked), so clients that disagree
cannot skip twice. The next item starts playing at its `start`; an empty queue stops playback.

What "advance" does is the auto-next mode: `next` deletes the item and starts the next one;
`stop` pauses at the end (a later `play` at the end starts the item over); `repeat_one` starts
the item over at its `start` (a range item loops its range; `ended` reports of the previous loop
are ignored for 3 s); `repeat_queue` moves the item to the end of the queue and starts the next
one (a single item loops). `skip` always moves on (in `repeat_queue` the skipped item goes to
the end of the queue), `play_item` in `repeat_queue` turns the queue until the item is first
(nothing is dropped), and removing the item playing always drops it.

**Host away.** When the host has no open connection for `goon2gether.host_grace` (60 s), the role
goes to the next online member (members with control first, then by join date), with a system
message. A host who leaves the lobby hands it over at once. Anonymous members are never host
(skipped, and `transfer_host` to one is refused), but they can be given control. When only
anonymous members are left, the lobby has no host and every member controls it, until a named
member connects (they get the role at the next tick).

## Anonymous members

- Joining: `POST /together/lobbies/:id/join {anonymous: true}` or the WebSocket with
  `anonymous=1`, public lobbies only, never by the lobby creator. The flag and the number are on
  the membership (`lobby_members.anonymous`, `anon_number`); leaving ends it (joining again gives
  a new number). A member under their name cannot turn anonymous (`409`), and an anonymous
  member joining again stays anonymous.
- What the server sends: to every member but the moderators, an anonymous member has a null
  `user_id` (members, chat, reactions) or `id` (queue and suggestions `added_by`, chat message
  reactions `users`), "Anonymous #N" as
  name, and system messages say "Anonymous #N joined" (moderators: "Anonymous #N (alice)
  joined"). Queue items keep the adder's number (`lobby_queue_items.added_by_anon`), so the
  adder stays hidden after leaving or a restart. The anonymous user gets their own identity in
  `welcome.you` and recognizes their own entries by `anon_number`.
- `goon2gether:moderate` gets the real `user_id` and `username` with `anonymous: true` (the
  room shows them with an "Anonymous #N" badge). The payloads are marshaled twice (moderators,
  others) only while the lobby has anonymous content.
- Lobby summaries never list members; presence (`ActiveLobbiesForUser`) never lists an
  anonymous membership; commands cannot be used to probe identities (see the commands table).

**Upgrade through gin.** gin refuses to hijack a response whose header was written, while the
WebSocket library writes the `101` before hijacking: the handler passes it a small writer
(`upgradeWriter`) that sends the `101` to the `net/http` writer and hijacks through gin. The
WebSocket path is excluded from the gzip middleware.

## Adding to the queue (frontend)

The queue panel's "Add to queue" button (or "Suggest" without queue rights) opens the search
picker (`components/picker/PickerModal.vue`): the search page interface with a Videos tab and a
Markers tab, multi-select. Picked videos are queued whole; picked markers as range items (marker
start, its end or 30 s, its label; `pickedToQueueItems` in `utils/picker.ts`). Videos already
queued whole are marked "In queue" (they can be queued again). Members with control also get
"Play now" (`queue_add` with `play_now`). Members without queue rights get the same picker and
their picks become suggestions.

## Watch progress

Watching in a lobby counts like watching alone for views and the watch history (the view is
recorded after 5 s, the history entry gets the watched duration), and the replay heatmap follows
the user's setting. It does **not** change the resume position: the player sends `keep_resume:
true` with `POST /scenes/:id/watch`, and the server keeps the position and completed flag of the
user's previous watch (`WatchHistoryService.RecordWatch`), so opening the scene alone later
still offers to resume where the user was, not where the lobby was.

## Persistence and lifetime

- Lobbies, settings, members (control, ban), the queue, suggestions and the history are in
  PostgreSQL. The
  current item, the position and the rate are saved on every item change, pause, seek and rate
  change, and when a lobby is unloaded: after a restart a lobby comes back paused where it was.
- The live state (connections, buffering, holds, chat) is in memory, in one process. The chat
  keeps the last `goon2gether.chat_history` messages per lobby (sent to late joiners); it is
  lost when the lobby is unloaded or the server restarts.
- A lobby without connections is unloaded from memory after `goon2gether.unload_after` (1 min).
- **Auto-close.** Closing deletes the lobby rows (lobby, members, queue: lobby state, never a
  media file), so it leaves the lobby list and its invite link stops working; connected members
  get `bye` `inactive` (close 4004) and the room shows "closed for inactivity" with a way back to
  the lobby browser.
  - **Nobody connected** for `goon2gether.empty_close_after` (15 min): closed. `last_active_at`
    is the last time someone was connected (touched on connect, on the last disconnect, every
    `cleanup_interval` while connected, and at shutdown for the lobbies with connections);
    unloaded lobbies are deleted by the cleanup from it, loaded ones by their tick. It is in
    the database, so it holds across restarts: a lobby restored after a restart with nobody
    connected closes on time.
  - **Members connected but nothing happening** for `goon2gether.inactive_close_after` (60 min):
    closed, announced `goon2gether.close_warning` (5 min) before with a `closing` message and a
    system message. Activity is a playback running (playing, also during a hold), and every
    command of a member but `ping`, `status` and `ended` (chat, reactions, queue changes,
    control actions, settings, `keep_open`), and a REST queue add; a member connecting to an
    empty lobby starts the count over. Any activity calls the announce off (`closing` with
    `at: null`). This timer is in memory: a restart starts it over.
  - The old `goon2gether.idle_timeout` (24 h) stays as a safety net when `empty_close_after` is
    0 (the cleanup uses the shorter of the two).
- One goroutine (lifecycle manager) runs the ticks and the cleanup for every lobby; each
  connection has its reader (the HTTP handler) and one writer goroutine with a bounded send
  buffer. No goroutine or channel is created per message.

## Configuration (`goon2gether.*`)

| Key | Default | Meaning |
|---|---|---|
| `enabled` | `true` | Registers the routes (off: no Goon2gether API) |
| `emote_dir` | `./data/emotes` | Emote images directory (GoonHub data, never a media directory) |
| `emote_max_bytes` | `524288` | Largest emote file (bytes) |
| `emote_max_dimension` | `256` | Largest emote width and height (pixels) |
| `emote_max_count` | `500` | Most emotes on the server |
| `max_members` | `20` | Most online members per lobby (also the cap of a lobby's own `max_members`) |
| `max_lobbies_per_user` | `5` | Most lobbies a user hosts |
| `max_queue_items` | `200` | Most queue items per lobby |
| `max_suggestions` | `50` | Most pending suggestions per lobby |
| `max_connections_per_user` | `4` | Most connections of one user to one lobby (tabs) |
| `chat_history` | `100` | Chat messages kept per lobby |
| `chat_max_length` | `500` | Longest chat message (characters) |
| `chat_rate_limit` | `5` | Chat messages per user per `rate_window` |
| `reaction_rate_limit` | `10` | Reactions per user per `rate_window` |
| `rate_window` | `10s` | Window of the two rate limits |
| `drift_threshold` | `0.75` | Drift (seconds) over which clients seek |
| `drift_nudge` | `true` | Correct small drifts with tiny playback rate changes |
| `hold_timeout` | `10s` | Longest "wait for everyone" hold |
| `end_grace` | `1.5s` | Time after the scene duration before the server advances |
| `host_grace` | `60s` | Host absence before the role is handed over |
| `tick_interval` | `500ms` | Server tick (auto-advance, holds, host grace) |
| `unload_after` | `1m` | A lobby without connections leaves memory after this |
| `idle_timeout` | `24h` | Safety net: a lobby nobody connected to for this long is deleted (used when `empty_close_after` is 0) |
| `empty_close_after` | `15m` | A lobby with nobody connected closes after this (0: off) |
| `inactive_close_after` | `60m` | A lobby with members connected but no activity closes after this (0: off) |
| `close_warning` | `5m` | Warning (`closing` message) before an inactivity close (0: none) |

| `cleanup_interval` | `1m` | Idle lobby cleanup period |
| `send_buffer` | `64` | Messages queued per connection before it is dropped |
| `ping_interval` | `25s` | WebSocket ping period |
| `write_timeout` | `10s` | Longest write of one message |
| `max_message_bytes` | `16384` | Largest client message |
| `chat_reaction_rate_limit` | `10` | Chat message reactions added or removed per member per `rate_window` |
| `chat_max_reaction_kinds` | `20` | Distinct reactions per chat message |
| `chat_max_reactions_per_user` | `10` | Reactions of one member on one chat message |
| `history_max` | `100` | History entries kept per lobby (0: no history) |
| `history_min_play` | `3s` | A skipped item that played less than this is not recorded in the history |
| `roulette.enabled` | `true` | The roulette (off: no roulette state is sent, its commands answer `not_allowed`) |
| `roulette.reveal_duration` | `4s` | Reel animation, before the veto window |
| `roulette.veto_window` | `10s` | Veto window of a new lobby |
| `roulette.veto_window_min` / `veto_window_max` | `3s` / `30s` | Window the host may set |
| `roulette.max_vetoes` | `3` | Most vetoes per member the host may set (0: no vetoes) |
| `roulette.default_vetoes` | `1` | Vetoes per member of a new lobby |
| `roulette.candidate_pool` | `40` | Best ranked candidates a draw picks from (and the random fill target) |
| `roulette.candidate_limit` | `300` | Candidates read and scored per spin |
| `roulette.taste_scenes` | `200` | Liked or highly rated scenes read per member |
| `roulette.taste_tags` / `taste_actors` | `30` / `30` | Tags and actors kept per taste |
| `roulette.shared_min` | `3` | Shared tags and actors under which the union of the tastes is used |
| `roulette.liked_rating` | `4.0` | A scene or actor rating at least this counts as liked |
| `roulette.exclude_recent` | `50` | Newest history entries whose scenes are not drawn |
| `roulette.max_draws` | `20` | Most draws (first and redraws) per round |
| `roulette.spin_cooldown` | `3s` | Shortest time between two spins of a lobby |
| `roulette.reel_size` | `12` | Scenes of the reveal reel |

## Limits

- One process: the hub is in memory, several GoonHub instances behind a load balancer would each
  have their own lobbies.
- The chat history is not persisted (nor its reactions).
- Sync precision depends on the browsers: usually under 0.2 s with direct streams; with
  on-the-fly conversion, seeks are slower (the conversion restarts).
- The scene stream endpoints are not authenticated (unchanged, see `docs/RBAC.md`): being in a
  lobby gives nothing more than the scene IDs.
