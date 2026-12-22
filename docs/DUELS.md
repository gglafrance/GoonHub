# Duels

Two items side by side, keep the better one: the answers build a personal ranking of scenes,
actors, studios or markers, without giving a single score. The ranking belongs to one account and
one type, nobody else sees it (only what the user puts in a shared tier list, `docs/TIER_LISTS.md`).

## Pages

| Path | What |
|---|---|
| `/duels` | Tab **Duels**: choose a type, where the items come from (below), the mode, and start; the last sessions to resume or delete. Tab **Ranking** (`?tab=ranking&type=`): the ranked items, the reliable ones first, the items hidden from the duels, **Turn into ratings** and **Make a tier list** |
| `/duels/<uuid>` | A session: the two items, the choices, the progress; the bracket and the winner of a tournament |

The **Duels** nav entry (permission `duels:use`, by default in the nav row) and the command palette
open the hub. The mini-player is closed on a session page (`docs/MINI_PLAYER.md`).

## Answering

| Choice | Keys | Effect |
|---|---|---|
| Left, right | Left or 1, Right or 2 | The chosen item wins |
| Tie | Up or 3 | Equally good: both ratings get closer |
| Skip | Down or 4 | Not comparable: nothing is counted, and the pair never comes back |
| Never show again | button of a side | The item is left out of every pair until shown again (Ranking > Hidden) |
| Undo | Backspace or U | Takes back the last answer of the session, whatever it was |

On a phone the items are stacked and a tap on the button of an item chooses it. A tournament only
has left and right.

Both items play muted: the animated preview for a scene, the marker clip for a marker, the picture
for an actor or a studio. Hovering an item (mouse, after 180 ms), its speaker button, or Q / A
(left) and E / D (right) lets one be heard, one at a time. When the preview of a scene has no
sound, and always for a marker, the original video plays instead, through the same playback as the
mosaic (conversion slots and stream limits included).

The page keeps up to three pairs ready and loads their previews in advance; the answers are sent
in the background, one after the other. A refused answer reads the session again.

## Rating method

The ratings follow **Glicko** (Glickman, 1999; `pkg/glicko`): a rating (1500 = average) and a
**deviation**, its uncertainty. Reasons for it rather than Elo or a simple count of wins:

- it needs few comparisons: a new item moves fast, a well known one slowly;
- it says how much a rating is worth, which is what the confidence shown is made of;
- the deviation tells which pair teaches the most, so the pairs can be chosen;
- it is a closed formula: the same answers in the same order always give the same ratings, which
  makes the exact undo and the recomputation possible (Glicko-2 and TrueSkill iterate, for
  notions, volatility and teams, that mean little for the tastes of one person).

Each answer is its own rating period and nothing drifts with time.

| | Rating | Deviation |
|---|---|---|
| Unknown item | 1500 | 350 |
| Item its user already rated (0.5 to 5 stars) | 1050 to 1950 | 200 |
| Lowest deviation | | 40 (tastes change: an item always stays movable) |

A star rating is only a starting point: `1500 + (stars x 2 - 5.5) x 100`, so 1050 for half a star
and 1950 for five, with a deviation the duels can overturn. It is read when the item has its first
counted duel; changing the stars later does not change the ranking.

### Confidence

A rank is **reliable** once the item has at least `reliable_min_duels` duels (5) and a deviation of
at most `reliable_max_deviation` (150). Until then the item is listed after the reliable ones, as
without a rank, with what is missing, and nothing uses its place: no badge on its page, no automatic
tier, no conversion into stars.

The progress of a session ("62 % settled") is the mean, over the items of its pool, of how far
each is from both conditions; the number of duels left is an estimate.

## Pools

A session takes its items from one source, at most `max_pool_items` of them (1000), in the order
asked: `recent`, `top` (best rated) or `random`.

| Type | Sources |
|---|---|
| Scenes | `watched`, `liked`, `rated`, `ranked`, `playlist`, `saved_search`, `actor`, `studio`, `tag`, `tier_list` |
| Actors | `watched`, `liked`, `rated`, `all`, `playlist` (actors of its scenes), `studio`, `ranked`, `tier_list` |
| Studios | `watched`, `liked`, `rated`, `all`, `ranked`, `tier_list` |
| Markers | `mine`, `all` (the markers the user sees), `liked`, `playlist`, `actor`, `label`, `ranked`, `tier_list` |

As JSON: `{source, id, uuid, scope, order, limit}`; `id` for an actor, a studio, a tag or a label,
`uuid` for a playlist, a saved search or a tier list, `scope: "tray"` for the unplaced items of a
tier list only.

The pool is **frozen** when the session starts: finding a pair then only reads these items, and the
progress means something. Items that cannot be shown anymore (scene in the trash, marker not shared
anymore, hidden item) are skipped at reading time and come back when they can. The last 30 sessions
of an account are kept. Deleting a session keeps its answers in the ranking.

## Pairing

`core/duel_pairing.go`. The items with the highest deviation come first, each against the opponent
whose duel teaches the most (close ratings, high deviations), with a little jitter. Never offered:

- a pair already compared, or skipped;
- two copies of one video: members of a duplicate group with the relation `identical`;
- an item seen in the last 6 duels, while others wait.

When every pair was compared the page says so, and **Go on** offers the oldest pairs again
(`allow_repeats`), never the skipped ones.

## Tournament

8, 16 or 32 entrants taken from the pool, one per video: drawn, or **seeded** (the best rated ones,
placed so that the best two can only meet in the final). The matches are played round after round,
up to a winner. They count in the ranking like any duel. Undo goes back one match. An entrant that
cannot be shown anymore (trashed, hidden) loses by walkover.

## Undo and recomputation

Every answer is stored in order in `duels`, with the rating and deviation of both items before it.
All the changes of the duels of an account and type run under one advisory lock, so two tabs
answering at once are counted one after the other. An answer carries a `client_id`: sent twice, it
counts once.

- **Undo** restores the stored values of both items: exactly the previous state. When one of the two items was compared again since (another tab went on), the answer is removed and the ratings are replayed from
  the seeds and the remaining answers, which gives what they would be without it.
- **Merges**: when an actor or a studio is merged into another, when the metadata of a duplicate
  scene is merged into the kept one, or when two markers are folded together, the duels, the "never
  show again" and the tier list entries go to the kept item, in the same transaction, and the
  ratings are replayed. The duels between the two disappear. The kept item keeps its own starting
  point. Open sessions and brackets follow.
- **Trash**: a scene in the trash leaves the pairs, the ranking and the tier lists, and comes back
  with its rating when restored. Deleted for good, its rating, hidden mark and tier list entries go
  (database triggers); its duels stay, since they made the rating of its opponents.

## From a ranking to ratings

The duels never touch the star ratings. **Turn into ratings** (Ranking tab; scenes, actors and
studios, markers have no stars) does it on request:

1. choose the stars of the last and of the first item, and whether the items already rated change
   too (off by default);
2. the preview lists each change (current stars, new stars). The reliable items are spread evenly
   over the half stars of the range: each value gets about the same number of items;
3. nothing is written before **Apply**. An item whose stars changed since the preview is left
   alone. 500 changes at most at a time; ask again for the rest.

## On the other pages

The scene, actor and studio pages show the rank of the item ("#12 of 80") when it is reliable. It
is one small request, not part of the page data nor of the search index: there is no "top ranked"
sort in the search. The `ranked` pool with the `top` order gives the same list to a tier list.

## API

Base `/api/v1`. All need `scenes:view` and `duels:use`, except the first and the last two.

| Route | What |
|---|---|
| `GET /duels/config` | `{duels_enabled, tier_lists_enabled, max_pool_items, reliable_min_duels, max_items_per_list, bracket_sizes, default_tiers, max_tiers}` (signed in) |
| `POST /duels/pool-preview` | `{item_type, pool}`: `{label, items, total}` |
| `GET /duels/sessions` | The sessions, last used first |
| `POST /duels/sessions` | `{item_type, mode: endless\|bracket, pool, size, seeded}`: 201 |
| `GET`, `DELETE /duels/sessions/:uuid` | |
| `POST /duels/sessions/:uuid/next` | `{count (1-5), exclude: [[id, id]], allow_repeats}`: `{pairs, exhausted, ...}` |
| `POST /duels/sessions/:uuid/results` | `{client_id, left_id, right_id, result: left\|right\|tie\|skip\|hide_left\|hide_right}` |
| `POST /duels/sessions/:uuid/undo` | `{duel_id}`, 0 for the last one |
| `GET /duels/ranking/:type` | `?page&limit&reliable=true` |
| `GET /duels/rank/:type/:id` | The place of one item |
| `GET /duels/hidden/:type`, `DELETE /duels/hidden/:type/:id` | The items never shown again |
| `GET /duels/ranking/:type/ratings` | `?min&max&overwrite`: the preview of the conversion |
| `POST /duels/ranking/:type/ratings` | `{changes: [{id, current, rating}]}`: `{applied}` |
| `GET`, `PUT /admin/duel-settings` | `{settings, defaults, bounds}` (`settings:manage`) |

Errors: `DUELS_DISABLED`, `DUEL_POOL_TOO_SMALL`, `DUEL_ITEM_GONE`, `DUEL_MATCH_DECIDED`,
`DUEL_NOT_LAST`, `DUEL_NOTHING_TO_UNDO`, `DUEL_SESSION_NOT_FOUND`, `POOL_SOURCE_NOT_FOUND`,
`RANKED_ITEM_NOT_FOUND`.

The cards carry a title, a picture and a duration: no size, path nor technical field, whatever the
permissions.

## Settings

Settings > Instance > Community > **Duels & tier lists** (`duel_settings`, applied at once).

| Setting | Default | Range |
|---|---|---|
| `duels_enabled` | on | off: no page, no nav entry, no rank; the tier lists still read the existing ranking |
| `tier_lists_enabled` | on | off: no page, no nav entry, no profile block; nothing is deleted |
| `max_pool_items` | 1000 | 10 to 5000 |
| `reliable_min_duels` | 5 | 1 to 50 |
| `reliable_max_deviation` | 150 | 50 to 340 |
| `max_lists_per_user` | 50 | 0 (no limit) to 1000 |
| `max_items_per_list` | 500 | 10 to 2000 |

## Code

`pkg/glicko`; `internal/data/duel_*.go` (`duel_replay.go`: replay and merges); `internal/core/duel_*.go`,
`ranked_pools.go`; `handler/duel.go`; `web/app/pages/duels/`, `components/duels/`,
`composables/useDuelSession.ts`, `stores/duels.ts`. Tables: `docs/DATABASE.md`, "Duels and tier lists".
