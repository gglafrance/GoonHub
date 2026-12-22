# TV channels

Linear channels on air 24/7: everyone tuned to a channel sees the same video at the same moment.
A channel is a **schedule** kept by the server (which scene plays from when to when), never a
running stream: a client that tunes in plays the normal stream of the scene at the live position,
and nothing is read nor encoded while nobody watches.

Off by default (Settings > Play > TV): no page content, no nav entry, no widget, no generation.

## Pages

- `/tv` (`tv:watch`): the screen, the channels with what is on now and next, the actions on the
  video shown (like, O, Watch later, its page), and the guide. `?ch=<number>` opens a channel;
  without it the last one watched by this browser, else the first.
- `/tv/channels` (`tv:personal`, while the instance allows personal channels): the user's own.
- Settings > Play > TV: General (`tv:manage_settings`) and Channels (`tv:manage_channels`).
- Homepage widget `on_tv_now`, nav item `tv`, command palette entry: hidden while the TV is off.

Keyboard on `/tv` (listed with `?`): up and down change channel, digits go to a number, Backspace
goes back to the channel watched before, Space pauses, left and right seek, L goes back to live, R
starts from the beginning, M and +/- for the sound, W for Watch later, I shows what is on, C
shows or hides the chat, F for fullscreen. On a touch screen, swipe up or down on the video to zap, tap for the controls. The
sound is one volume for every channel, remembered by the browser. The mini-player stays away from
`/tv` (`docs/MINI_PLAYER.md`).

## Playing at the live position

- **Clock**: every answer with a schedule has `server_time`. The client takes it as the middle of
  the request, keeps the most precise sample (`betterClock`, `utils/tv.ts`) and corrects its own
  clock with it.
- **Offset**: `now - starts_at` of the programme on air. The player (`composables/useTvPlayer.ts`)
  reuses the source choice and the fallbacks of the mosaic (`useMosaicPlayback`): direct, remux or
  transcode. A conversion is asked to start at the live offset.
- **Staying live**: once per second the position is compared with the live one. A small drift is
  caught up by playing slightly faster or slower, a larger one (3 s, more on conversions) by a
  jump, with a growing pause between jumps (4 s to 60 s) so that a slow connection still plays
  something. A tab coming back to the foreground is put back at once.
- **Leaving live**: pausing or going back leaves the live position until "Back to live", or the end
  of the video. With `allow_restart` off, one can only go back to where the programme was joined.
- The next scene is read ahead, so that it starts at once.
- A change of the schedules or the settings is announced by the SSE event `tv:changed` (no data,
  only to users with `tv:watch`): clients read again, spread over a second or so.

## Chat, reactions and viewers

`core/tv_live.go`; client `composables/useTvLive.ts`, `utils/tvLive.ts`, `components/tv/ChatPanel.vue`,
and the shared `components/chat/` (`ReactionBar`, `FloatingReactions`, `Reactions`) and
`components/together/chat/` (`Message`, `Input`).

- **Chat** of the channel watched, zapping switches it: beside the screen on large windows (toggle
  with C, remembered by the browser; under 1536 px it takes the place of the channel list), a tab on
  small ones, inside the screen in fullscreen. Emotes, reactions on the messages (same caps as the
  messages between users: 20 kinds, 10 per user), deletion of one's own messages (`tv:moderate_chat`:
  anyone's, recorded in the audit log without the text).
- **Live reactions**: the quick bar (`reaction_emojis`) and the picker (emoji and server emotes, which
  need `goon2gether:use` to be listed). They are gathered for 200 ms and sent as numbers without
  names; a client floats at most 12 per event and 30 at once, and only fades them with
  `prefers-reduced-motion`.
- **Viewers**: `tv:viewers` tells everybody on the TV the counts that changed, within 200 ms of a tab
  coming, zapping or leaving; a tab that vanishes without a word is dropped after 75 s. A number,
  never names. A user in the invisible mode is not counted, and nothing is sent when they come or
  go; their name does show on what they write and on their reactions to messages (said next to the
  input).
- **Transport**: requests one way, SSE the other, always targeted (`PublishToUser`): `tv:chat`
  `{channel_id, message}` (new, or its reactions changed), `tv:chat_deleted` `{channel_id, id, rev}`,
  `tv:reactions` `{channel_id, reactions: {key: count}}`, `tv:viewers` `{viewers: {channel: number}}`.
  The recipients are the users whose tab sent a heartbeat for the channel; their current access is
  checked again for **every** event, so a lost role or a personal channel leaks nothing.
- Ids and revisions (`rev`) only grow. The heartbeat gives the revision of the chat: a client that
  missed an event reads the chat again, as after a cut of the stream.
- **In memory, in one process**, bounded: `chat_history` messages per channel, gone when the server
  restarts or the channel is off or deleted; at most 30 kinds per reactions event; rate limits per
  user, over 10 s. Nothing is stored in the database.

## Schedule

Computed by `internal/tv` (pure, tested without a database), run by `core/tv_scheduler.go`:

- A rolling window (`horizon_hours`) is generated ahead and **stored** (`tv_programmes`): it does
  not move when the library changes. A worker extends it when what is left gets short, every 30 s
  at most, for enabled channels only, and only while the TV is on.
- Deterministic: the same rules, library and seed give the same schedule.
- Two servers, or a worker and an administrator, never write the same schedule twice: the row of
  the channel is locked, and a schedule computed for an older `version` is dropped.
- **Repeats**: a scene does not air again within `repeat_hours` on a channel, unless there are too
  few videos; then the one aired the longest ago comes first. One single video loops.
- **Short videos** (up to `short_max_seconds`): `block` groups them into programmes of
  `short_block_minutes` (one line in the guide), `mix` treats them like the others, `skip` leaves
  them out.
- **Gap** between programmes (`gap_seconds`), showing what comes next (`bumper`) or black.
- **Time slots**: other rules for some hours of some days, in `time_zone`. A slot whose end is not
  after its start ends the next day. The first slot covering an instant wins. Daylight-saving
  changes follow the wall clock. A programme may run into the next slot by `overrun_minutes`.
- **Removed scenes**: a scene trashed, deleted or whose file is gone is replaced in its place. The
  rest moves (earlier) only when more than 2 minutes would stay empty. The files of the programmes
  about to air are checked on the disk; a file is only taken as gone when its folder is there and
  not empty (an unmounted disk empties no channel).
- **Nothing matches**: the channel is off air, says why in its editor (`schedule_error`), and is
  tried again every 5 minutes.
- Past programmes are kept as long as the repeat delay needs them, then pruned.

After a change of its rules, a channel gets a new schedule after the programme on air. After a
change of the settings, the schedules already made stay until "Make them again"
(`POST /admin/tv/regenerate`), or until they run out.

## Rules of a channel

`rules` = `{filters, min_year, max_year, orientation, order}`:

- `filters`: the shape of the saved searches (`docs/SMART_PLAYLISTS.md`), resolved by the scene
  search **with nobody's eyes** (user 0, no permission to see paths or sizes): a channel is the
  same for everyone. The criteria about the viewer's own activity are refused (watched, rated,
  liked, ratings, O, markers and their labels), and so are the file sizes. `min_date`/`max_date`
  are dates of addition, as in the search.
- `min_year`/`max_year`: release year. Scenes without a release date do not match.
- `orientation`: `portrait`, `landscape` or `square` (within 5 %).
- `order`: `random`, `newest`, `oldest`, `release_newest`, `release_oldest`, `most_viewed`,
  `least_viewed`, `longest`, `shortest`, `title`.

`slots` (at most 24 per channel): `[{name, days (0 = Sunday), start, end, rules}]`.
`options` replaces the settings of the instance for one channel: `min_duration`, `max_duration`,
`short_mode`, `repeat_hours`, `gap_seconds`.

The **preview** computes the schedule without saving anything and returns its `seed`; saving with
that seed gives the same programmes after the one on air.

Templates (`core/tv_templates.go`): Vertical, 2000s, Night, Fresh, Short clips, Feature length, 4K,
Most viewed. None is added by itself.

## Settings

One JSON object in `tv_settings`, a missing key has its default (`core/tv_settings.go`):

| Key | Default | Range |
|-----|---------|-------|
| `enabled` | `false` | |
| `time_zone` | `""` (the server's) | IANA name |
| `horizon_hours` | 36 | 6 to 168 |
| `repeat_hours` | 24 | 1 to 720 |
| `min_duration`, `max_duration` | 0 (no limit), seconds | 0 to 86400 |
| `short_mode`, `short_max_seconds`, `short_block_minutes` | `block`, 60, 10 | , 5 to 600, 1 to 60 |
| `gap_seconds`, `bumper` | 3, `true` | 0 to 60 |
| `overrun_minutes` | 15 | 0 to 240 |
| `count_views`, `count_after_seconds` | `true`, 10 | , 1 to 600 |
| `share_activity`, `show_viewers`, `allow_restart` | `true` | |
| `guide_enabled`, `guide_hours` | `true`, 12 | , 2 to 48 |
| `chat_enabled`, `reactions_enabled` | `true` | the instance switches, on top of those of each channel |
| `chat_history`, `chat_max_length` | 100, 500 | 10 to 500, 20 to 2000 |
| `chat_rate_limit`, `reaction_rate_limit` | 5, 20 (per user, per 10 s) | 1 to 100, 1 to 200 |
| `reaction_emojis` | 8 emoji | up to 24 emoji or `:emote:` |
| `max_channels` | 20 | 1 to 100 |
| `personal_enabled`, `max_personal_per_user` | `false`, 2 | , 1 to 20 |

## What watching records

- `count_views`: after `count_after_seconds` really played, the scene goes into the history and the
  view counts (`POST /tv/channels/:id/watch`, refused when the scene was not on that channel
  lately). The resume position does not move.
- `share_activity`: the scene shown is the current activity of the user, under their privacy
  (`docs/PRESENCE.md`).
- `show_viewers`: number of people on a channel, without names. In memory (a heartbeat every 30 s,
  dropped after 75 s); users who appear offline are not counted. Behind several servers, each
  counts its own.

## Access

- An instance channel is for `everyone` or for some roles (`tv_channel_roles`); a superuser sees
  every one. A personal channel is only ever seen by its owner, administrators included.
- Watching needs `scenes:view`; the scenes are then the usual ones, with their usual routes,
  redaction and limits. The programmes carry no file information (no path, name of file or size).
- A scene that is gone is sent as `unavailable`, with its times only.

## API

Under `/api/v1/tv` (`tv:watch` and `scenes:view`):

| Route | |
|-------|---|
| `GET /status` | Whether there is a TV, and what the client needs of the settings (answers while off) |
| `GET /channels` | Channels with now, next and viewers |
| `GET /channels/:id` | The programme on air and the following ones, one by one |
| `GET /guide?from=&hours=` | The guide |
| `POST /channels/:id/heartbeat`, `POST /leave` | `{tab_id}`; `{viewers, chat_rev}` |
| `GET /channels/:id/chat` | `{messages, rev}`, oldest first |
| `POST /channels/:id/chat` | `{text}` (`tv:chat`); 429 `MESSAGE_RATE_LIMITED` |
| `DELETE /channels/:id/chat/:message` | One's own message |
| `POST\|DELETE /channels/:id/chat/:message/reactions` | `{emoji}` (adding: `tv:react`) |
| `POST /channels/:id/reactions` | `{emoji}` (`tv:react`), floats over the video |
| `POST /channels/:id/watch` | `{scene_id, duration}` |
| `GET /channels/:id/logo` | JPEG, 256 px |

Editors, the same routes under `/api/v1/admin/tv/channels` (`tv:manage_channels`) and
`/api/v1/tv/personal/channels` (`tv:personal`): `GET`, `POST`, `POST /from-template`,
`POST /preview`, `PUT /order` (`{ids, renumber}`), `GET|PUT|DELETE /:id`, `POST /:id/duplicate`,
`/:id/preview`, `/:id/regenerate`, `GET /:id/schedule?hours=`, `POST|DELETE /:id/logo`.

`DELETE /api/v1/admin/tv/channels/:id/chat/:message` (`tv:moderate_chat`, on a channel one may watch):
anyone's message.

`GET|PUT /api/v1/admin/tv/settings` and `POST /api/v1/admin/tv/regenerate` (`tv:manage_settings`).

While the TV is off the viewer routes answer 404 `TV_DISABLED`. The editor routes of the instance
still work: channels can be prepared before turning it on.
