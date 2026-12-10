# Friends activity feed

The feed shows what the people a user follows and their friends did lately: "Alex liked 5
videos", "Sam rated a video 4.5/5", "Alex created 3 markers on Z", "Sam shared the playlist Y",
"Alex is now friends with Sam", "Sam opened a public Goon2gether lobby". It builds on the social
graph and the privacy framework (`docs/SOCIAL.md`): **everything is filtered when the feed is
read**, for the viewer, so a privacy change, a removed like or a playlist made private applies at
once to what was already recorded.

## Activities

| Kind | Recorded when | Subject | Shown to a viewer who passes |
|---|---|---|---|
| `scene_liked` | a scene is liked | scene | `feed` + `liked`, has `scenes:view`, the like still exists |
| `scene_rated` | a scene is rated | scene (payload `rating`) | `feed` + `ratings`, `scenes:view`, the rating still exists |
| `scene_jizzed` | an O is counted | scene (payload `count`) | `feed` + `jizz`, `scenes:view` |
| `marker_created` | a marker is created | marker | `feed` + `recent_markers`, `scenes:view`, the marker still exists |
| `playlist_published` | a playlist is created with, or changed from private to, another audience | playlist (payload `title`, `uuid`) | `feed`, and the playlist's own audience (`data.PlaylistVisibleSQL`, `playlists:view_public` for others' playlists) |
| `playlist_updated` | scenes or markers are added to a playlist that is not private | playlist (payload `added`) | same as above |
| `list_created` | a profile custom list (`docs/PROFILES.md`) is created with an audience other than private | list (payload `title`) | `feed` + `profile`, the list's audience, every item its criteria depend on, `files:view_size` for size criteria, `scenes:view` |
| `friendship` | two users become friends (request accepted, crossed requests, invite) | the other user | `feed` + `friends_list`, the friendship still exists |
| `follow` | a user follows another | the followed user | `feed` + `followers_list`, the follow still exists |
| `lobby_opened` | a public Goon2gether lobby is created | lobby (payload `title`, `uuid`) | `feed`, `goon2gether:use`, the lobby is still open and public |

The scene of an activity must be live (neither trashed nor deleted). Watches are not recorded
(the `activity` item and the profile cover them); a profile update is not an activity.

A friendship is recorded once per side (each shown under its own author's `friends_list`); the
feed shows a pair once.

### Privacy

The privacy item `feed` ("Activity in feeds", group "Activity feed", default **friends**) is the
master switch of a user's activities in other people's feeds; each kind also needs its own item
(table above), so hiding likes on one's profile hides them from the feed too. Audiences are
evaluated for the viewer with the usual tiers (`core.Relationship.Passes`), without
administrator bypass. The author always sees their own activities (filter "Include my own
activity").

There is no block feature in GoonHub (`docs/SOCIAL.md`, "Known limitations"): when one is added,
`ActivityService.audience` is the place to drop the blocked actors (both ways).

### Coalescing

Recording is cheap (one or two queries), runs where the action happens and never fails it (an
error is logged). Within `social.activity_coalesce_minutes` (10):

- rating a scene again updates the same activity (last value, moved to now);
- another O on the same scene adds to the `count` of one activity; the "O all" of a mosaic
  (`ActivityService.ScenesJizzed`, one O on up to 9 scenes) records one activity per scene the
  same way, the reading groups them into one entry ("O on 9 videos"), and the followers get a
  single push; its Undo takes one O back from each (`JizzUndone`: the count goes down, the
  activity goes at the last one);
- items added to the same playlist add up (`added`); publishing again or following again is not
  recorded twice; liking again moves the activity up;
- an unlike or a removed rating deletes the activity of the window. Later, the activity stays
  but is hidden when read (the like or rating no longer exists).

Unfollowing or ending a friendship deletes the activities of the pair, whatever their age.

## Reading

`ActivityService.Feed` (`internal/core/activity_feed.go`):

1. The people of the feed: the users the viewer follows and their friends (one query), plus the
   viewer with `include_own`, or one of them with `user_id`.
2. `PrivacyService.VisibilityMatrix`: for every person and every item the catalog uses, whether
   the viewer passes (one query per item, one for the relations). A kind is kept for a person
   when the viewer passes `feed` and the kind's items, and has the kind's permission.
3. One SQL query (`data.ActivityRepository.ListFeed`) with the allowed (person, kind) pairs and
   the content conditions (live scene, existing marker on a live scene, the like/rating/relation
   still holds, playlist audience for the viewer, public lobby still open), newest first, keyset
   on `(created_at, id)`. Profile lists are checked after the query (audience and criteria).
4. Grouping (server side, stable): a row joins the latest group of the same person and kind (and
   scene, for markers) when within `social.activity_group_window_minutes` (360) of its newest
   row; a subject appears once per group. A page holds `limit` groups (default 20, max 50, read
   from at most 250 rows); the cursor is the last row consumed, so a page always ends at the same
   place. A group carries at most 12 items and its full `count`.
5. Hydration: the actors and the subjects (scene id, title, duration; marker label, color, time,
   scene title; playlist name, kind, item count, cover scene; lobby name; list title and owner).
   No file information is ever sent.

## API

Every route needs `feed:view` (`docs/RBAC.md`).

| Route | Answer |
|---|---|
| `GET /api/v1/social/feed?kinds=a,b&user_id=&include_own=true&cursor=&limit=` | `{items: [group], next_cursor, has_people}`; `next_cursor` is null at the end; `has_people` is false when the viewer follows nobody and has no friend (empty state). Unknown kinds: `400` |
| `GET /api/v1/social/feed/people` | `{users: [user card]}`: the followed users and friends (filter by person) |
| `GET /api/v1/social/feed/unread` | `{count, cap}`: activities of others since the feed was last opened (at most 7 days back, capped at 100) |
| `POST /api/v1/social/feed/seen` | `{count: 0}`: the feed was opened (not audited, like the other social routes) |

A group: `{id, kind, actor: user card, count, created_at, oldest_at, items: [{activity_id,
created_at, rating?, count?, added?, scene?, marker?, playlist?, user?, lobby?, list?}]}`.

## Live events

- `feed:new` (no data), personal (`EventBus.PublishToUsers`): when an activity is inserted (not
  when one is coalesced), to the followers and friends of the author who are in the audience of
  their `feed` item and of the kind's items (`PrivacyService.AudienceMembers`). Computed by one
  goroutine of the service (bounded queue, dropped when full), so the action never waits. The
  client counts again (`/unread`), which applies every read-time check.
- `feed:seen` (no data), to the user who opened their feed: the other tabs and devices clear
  the badge.

Both are in `sseTargetedPrefixes` (`feed:`), `LISTENER_EVENT_TYPES` and `sse-worker.js`.

## Frontend

- `/feed` (`pages/feed.vue`): filters by kind (chips, `?kinds=`), by person (`?user=`),
  "Include my own activity" (remembered on the device), infinite scroll, a "N new activities"
  pill when `feed:new` arrives, an empty state leading to Find people. Opening it marks the feed
  seen.
- Components `components/feed/` (`Entry`, `Thumb`, `Filters`, `Empty`), helpers `utils/feed.ts`
  (texts, links, filters; tests `web/tests/feed.test.ts`), `useApiFeed()`, `stores/feed.ts`
  (unread count, `fresh` events; started by `HeaderLiveSources`).
- Nav entry `feed` (nav row, after Together, `feed:view`) in both registries, with the unread
  badge (`useHeaderItems`).
- Homepage widget `friends_activity` ("Friends Activity"): the latest entries, read from the
  feed API by the component; the section only answers `{forbidden: true}` without `feed:view`.

## Configuration

```yaml
social:
  activity_retention_days: 90        # activities older are deleted (0 = kept forever)
  activity_coalesce_minutes: 10      # repeated actions update one activity, an undo removes it
  activity_group_window_minutes: 360 # activities of one person and kind shown as one entry
  activity_cleanup_minutes: 60       # interval of the retention cleanup
```

## Backfill

Migration 133 inserts, once, the activities of the last 30 days that have a reliable date: likes
(`user_scene_likes.created_at`), ratings (`updated_at`), O (`user_scene_jizz_events`, grouped per
scene and hour), markers, playlists and profile lists that are not private (their creation
date), friendships and follows. At most the 50 newest rows per user and kind, so a bulk import
made recently does not flood the feeds. Watches and lobbies are not backfilled.

## Storage

Tables `user_activities` and `user_feed_state` (`docs/DATABASE.md`, "Activity Feed").

## Tests

- `internal/core/activity_feed_test.go`: grouping (window, per-scene markers, subject once,
  friendship pair once, stop at the limit), cursor, per-kind privacy, profile list rules.
- `internal/core/activity_record_test.go`: coalescing, undo, retraction, playlists only when
  shared, error swallowing, retention batches.
- `internal/core/activity_feed_integration_test.go` (PostgreSQL): privacy matrix (audiences x
  friend, mutual, follower, stranger, default), per-kind items, trashed scene, permissions,
  playlist audience, relations that ended, person filter, cursor pagination, unread count,
  retention.
- `internal/infrastructure/persistence/migrator/activity_feed_migration_integration_test.go`:
  up with backfill, checks, cascades, down, up.

## Limits

- No block feature exists yet (see Privacy).
- The unread count counts activities (not entries) and does not apply the profile list checks;
  the feed itself does.
- `feed:new` is pushed to the audience of the author's privacy items; the content checks
  (permissions, playlist audience) are made when the client counts again.
- A list that follows a saved search is checked against its stored criteria.
