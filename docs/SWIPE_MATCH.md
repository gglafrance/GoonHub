# Swipe Match

Friends who do not know what to watch each swipe through the same deck of scenes on their own
device, at the same time or whenever they want. Only the scenes they agree on come out: the
**matches**. They fill the queue of a Goon2gether room, a playlist or Watch later.

- Backend: `internal/swipe` (service, deck, order, invitations, room, events),
  `internal/data/swipe_*.go`, `internal/api/v1/handler/swipe.go`, `internal/apperrors/swipe.go`.
- Frontend: `web/app/pages/match/`, `web/app/components/match/`, `web/app/stores/swipe.ts`,
  `web/app/composables/useSwipe{Session,Deck,Gesture}.ts`, `web/app/utils/swipe.ts`,
  `web/app/utils/swipeOutbox.ts`, `web/app/components/settings/SwipeMatch.vue`.
- Schema: migration 149, see `docs/DATABASE.md`.

## Sessions

- A user creates a session with one or more people, a source of videos and a match rule, and is
  in it at once. The others are invited: they join, or decline.
- **Rule**: `all` (everybody likes the scene) or `majority` (more than half of the people, from
  three people). People invited who have not answered yet count: a match never happens behind the
  back of somebody expected.
- A session **ends** when its creator ends it, after its lifetime (`expired`), or when fewer than
  two people are left (`alone`). Its matches can still be read and watched; it is deleted with its
  votes after the retention time.
- The creator can end or delete it, add people and cards, and remove someone. The creator cannot
  leave (end it or delete it); the others can.
- **Leaving or being removed**: the votes already given still count, so a scene refused by
  someone who left never turns into a match (that would tell who refused it). Someone invited
  again finds their votes and their order.
- Users cannot block each other in GoonHub. When a friendship or the privacy settings change so
  that the creator could no longer invite a participant, the participant is removed.

## Deck

Fixed at creation (`swipe_cards`), the same for everybody, each in their own order. "More cards"
draws a new batch from the same source, played after the first one.

| Source | Cards |
|---|---|
| `mix` (default) | About 60 % from what the people like (actors, tags and studios of their likes and ratings), the rest at random among the scenes nobody has watched. Only the likes and ratings the creator may see count (privacy items) |
| `unwatched` | Random scenes nobody in the session has watched |
| `library` | Random scenes |
| `search` | A saved search of the creator, or search filters |
| `playlist` | A playlist the creator can see |

- Minimum and maximum duration can be chosen. Without a choice, `mix`, `unwatched` and `library`
  use the default minimum of the instance (60 s: half of a large library can be very short clips);
  a search or a playlist has none.
- At most one scene of each group of identical copies (duplicate groups, `identical` relation).
- Random picks do not read the whole library: see `SwipeRepository.RandomScenes`.
- A scene moved to the trash leaves the deck, the counts and the matches; restored, it is back.

## Votes

`no`, `yes`, `super` (a yes that ranks the match higher).

- One vote per card and person. The same vote again changes nothing and announces nothing, so a
  client can safely send it again after a network error. A different one is refused
  (`SWIPE_ALREADY_VOTED`): undo first.
- **Undo** takes back the last vote only. A match is final: the vote that made it cannot be
  undone (`SWIPE_MATCH_FINAL`).
- Votes on a card are serialized in the database: the vote that completes the agreement creates
  the match row, once, and is the only one to announce it.

## Privacy

Nobody is ever told who refused what, by the interface, the API or the live events:

- the API gives, for the other people, a number of cards voted and nothing else. The answers and
  events are the same whether somebody else refused or has not voted yet;
- a match says that one of the people super liked it, not who;
- the name of the source (a saved search, a playlist) and the durations are only told to the
  creator;
- somebody invited who has not joined sees neither cards nor matches;
- the refusals do not feed anything else (tastes, history, activity feed, audit log).

What cannot be hidden: with two people, once both went through the whole deck, a scene one of
them liked that is not a match was refused by the other. The same holds for a match rule `all`
with everybody done, without telling who.

A participant needs `scenes:view`, like everywhere else; a permission taken back applies at once
to the cards, the matches and the events.

## Watching the matches

**Watch or save** in the results takes the chosen matches, or all of them, best first:

- a new Goon2gether room (`goon2gether:host`) or one the user is already in. The session then
  shows the room and the others join it from there, or from the lobby invitation sent to them as
  a message. At most 100 scenes, less when the lobby queue limit is lower;
- a private playlist (`playlists:create`), or the user's Watch later queue.

## Invitations and notifications

- Who can be invited: friends whose privacy item `swipe_invites` ("Swipe Match invitations",
  friends by default) allows it, with `swipe:use` and `scenes:view`. `swipe:invite_any_user` lifts
  the friends condition, never the privacy item.
- An invitation shows as a count on the nav entry, a toast, and a session card in the
  conversation (`docs/MESSAGES.md`) when the creator can write to the person.
- A match shows a full screen moment on the session, and a toast elsewhere in the app.

SSE events, each sent to the people concerned only (`EventBus.PublishToUser`):

| Event | Data |
|---|---|
| `swipe:invited` | `session_id`, `name`, `creator`, `message_sent` (the message has its own toast) |
| `swipe:invitations_changed` | `count` |
| `swipe:match` | `session_id`, `name`, `scene`, `matches`; to the people who joined |
| `swipe:progress` | `session_id`, `user_id`, `voted`, `total` |
| `swipe:session` | `session_id`, `what`: `participants`, `extended`, `ended`, `deleted`, `room` |
| `swipe:removed` | `session_id`, `name` |

## Interface

- `/match`: invitations, running sessions, past ones, **New session** (people, videos, options).
  `/match?with=<user id>` opens the creation with this person (button **Swipe** of a friend's
  profile). Also reached from the nav entry, the command palette and the Together page.
- `/match/<id>`: the cards. Right is yes, left is no, up is super like. The preview plays without
  sound; tap the middle for the sound, the sides to seek. The next cards are loaded ahead.
  Keyboard: arrows, `Z` undo, `M` sound, `,` `.` seek.
- Votes are sent in the background, one at a time and in order (`createSwipeOutbox`), again after
  a network error. Undo waits for them.
- With reduced motion, the cards fade instead of flying and the previews wait for a tap.
- Scenes without a generated preview show their thumbnail.

## API

Under `/api/v1/swipe`, all with `swipe:use` and `scenes:view`.

| Route | Also needs | What |
|---|---|---|
| `GET /config`, `GET /summary` | | limits of the instance; on or off and pending invitations |
| `GET /candidates?q=&session=` | | people to invite, with `can_invite` and `reason` |
| `GET /sessions`, `GET /sessions/:id` | | the user's sessions |
| `POST /sessions` | `swipe:create` | `{name, rule, participant_ids, source, deck_size, send_message}` |
| `POST /sessions/:id/join`, `/leave` | | answer an invitation, leave |
| `POST /sessions/:id/participants` | `swipe:invite`, creator | `{user_ids, send_message}` |
| `DELETE /sessions/:id/participants/:userId` | creator | remove someone |
| `POST /sessions/:id/extend` | `swipe:create`, creator | `{count}` more cards |
| `POST /sessions/:id/end`, `DELETE /sessions/:id` | creator | end, delete |
| `GET /sessions/:id/deck?limit=` | joined | next cards, progress, last vote |
| `PUT /sessions/:id/votes/:sceneId` | joined | `{vote: no, yes or super}` |
| `POST /sessions/:id/undo` | joined | `{scene_id}` |
| `GET /sessions/:id/matches` | joined | ranked matches |
| `POST /sessions/:id/room`, `/room/join` | joined, `goon2gether:use` | `{scene_ids, lobby_id}`; join the room |

`GET` and `PUT /api/v1/admin/swipe-settings` (`swipe:configure`) read and write the settings.
Somebody who is not in a session gets the same `404` as for a session that does not exist.

## Settings

**Settings > Play > Swipe Match** (`swipe:configure`), applied at once:

| Setting | Default |
|---|---|
| On or off (off: the entry disappears, the sessions are kept) | on |
| People per session, its creator included | 8 |
| Largest deck, additions included | 200 |
| Default deck, also the size of "more cards" | 30 |
| Default minimum duration | 60 s |
| Session lifetime | 168 h |
| Running sessions per creator | 5 |
| Days a session that is over is kept (0: forever) | 30 |

Permissions: `swipe:use`, `swipe:create`, `swipe:invite`, `swipe:invite_any_user`,
`swipe:configure`, see `docs/RBAC.md`.
