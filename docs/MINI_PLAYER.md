# Mini-player

When a video plays on the watch page (`/watch/:id`) and the user opens another page of the app
(search, home, an actor...), the video goes on in a small floating player in a corner, like
YouTube's miniplayer. It is on by default and can be turned off per account in
**Settings > Player > Mini-player** (`user_settings.mini_player`, migration 131,
`docs/DATABASE.md` "Mini-player"). Off, leaving the watch page stops the video as before.

## When it opens, hides and closes

- **Opens** when the watch page is left while its video plays (paused or ended: no). The
  **Mini-player** button of the watch page bar opens it explicitly (even paused): it goes back to
  the previous page with the video in the mini-player.
- **Never opens, and is hidden and paused**, on the pages that play their own video or where
  nobody is signed in: `/watch/*`, `/together/*` (Goon2gether lobbies), `/mosaic`, `/tv`, `/pmv`, `/match/<id>`,
  `/duels/<uuid>`, `/tier-lists/<uuid>` (its viewer), `/share/*`, `/login`, `/invite/*` (`isMiniPlayerBlockedPath`,
  `utils/miniPlayer.ts`). Hidden, it does not
  report the presence; it comes back (paused) when such a page is left.
- **The watch page of the same scene takes it back**: expand (button, or the title), or any
  navigation to that scene. The watch page player starts at the exact time of the mini-player, in
  the same play state, volume and mute, and continues the same watch (no second view, the watched
  time keeps growing in the same history entry). A `?t=` asked by the link (a marker) wins over
  the mini-player time. **Another scene's watch page closes it.**
- **Closes** with its x, when thrown off the screen sideways, on logout or account change.
  Closing saves the position and disposes the player, which empties the video element (no more
  bandwidth, an on-the-fly conversion stops).
- Another full player starting on the page (the playlist page player, a duplicate comparison)
  pauses it.

## The player: the same one, moved (no reload)

`ScenePlayer` creates the parts that follow the playback (the on-the-fly conversion
`useTranscodePlayback`, `useWatchTracking`, `usePresenceActivity`, `useReplayHeatmap`) in a
detached effect scope. On the watch page (`mini-player` prop) its `onBeforeUnmount` asks
`stores/miniPlayer.ts` whether to hand over (`shouldOpen`: setting, playing or minimize asked,
destination page allowed, not in picture-in-picture, which keeps its own behaviour). If so, the
controls and overlays of the component are cleaned up, but the video.js player and that scope are
not: `createMiniPlayerSession` (`composables/useMiniPlayerSession.ts`) wraps them and the player
element moves (`moveElementInto`, `Element.moveBefore` where supported) into the frame of
`components/mini-player/MiniPlayer.vue`, rendered once in `app.vue`. The same video element keeps
playing with its buffer and its stream, so leaving the page does not rebuffer, and converted
streams (remux, transcode, HEVC with its fallbacks) keep their state: seeks from the mini-player go
through the same conversion logic.

Coming back is a **handoff**, not a move: the watch page creates its own player (with its
controls, markers, A/B loop, scrubber...) and the mini-player session is stopped (`takeOver`).
Adopting the live player back into a new `ScenePlayer` would mean rebinding all its control bar
components, overlays and the conversion controller to the new component; the handoff costs one
seek (a range request on a direct file, a new conversion from that time on a converted one) and
keeps the watch page code unchanged. This is the same trade-off as the picture-in-picture return.

## Tracking

The session keeps the watch page's tracking running: the view (recorded once after 5 s of
playback), the watched time, the resume position. The watch page only saves the position when it
is left; in the mini-player it is also saved every 10 s and on pause, and the card progress bars
of the scene (`stores/cardProgress.ts`) follow it live. The presence ("now watching") and the
replay heatmap recording go on too.

## Queues

Played from a playlist or the Watch later queue, the mini-player shows the queue name and a
**Next** button (prominent once the video ended) that opens the next item on the watch page. A
marker range of a marker playlist stops at its end. There is no automatic advance inside the
mini-player: the next item opens on the watch page only on a click (advancing on its own would
mean loading another scene in the mini-player, with its own playback plan and tracking).

## UI

- Video with an overlay (on hover, while paused, after a tap on touch screens): expand, close,
  play/pause (replay at the end), a thin progress bar (click or drag to seek), a buffering
  spinner, and the conversion notices (no free slot, failure) with Retry.
- Under the video: the title (link back), time, queue name, mute and volume (desktop), Next.
- 352 px wide on desktop, 240 px on phones, above the mobile tab bar (`--app-bottom-clear`) and
  under the header (`--app-header-h`). Portrait videos are letterboxed in a square.
- Drag it anywhere: released, it snaps to the corner of the quarter its centre is in, remembered
  in localStorage (`goonhub:mini-player-corner`). Thrown more than halfway off the screen sideways,
  it closes (the swipe to close on phones).
- Keyboard: Space or K toggles playback when the focus is not in a field or on a button or link,
  no dialog is open and the page has no player of its own.
- Theme tokens only (`bg-panel`, `border-border`, `text-lava`...).

## Files

- `utils/miniPlayer.ts`: rules and layout helpers (tests: `web/tests/miniPlayer.test.ts`)
- `stores/miniPlayer.ts`: the session, hide/show, hand over and take over
- `composables/useMiniPlayerSession.ts`: the session around the handed over player
- `composables/useMiniPlayerPlayback.ts`: play state and controls of the mini-player UI
- `components/mini-player/MiniPlayer.vue` (frame, position, drag, keys), `Controls.vue`, `Bar.vue`
- `components/ScenePlayer.vue` (`mini-player`, `mini-player-queue` props), `pages/watch/[id].vue`
- Backend: the `mini_player` field of the user settings (`data.UserSettings.MiniPlayer`,
  `core.WithMiniPlayer`, PUT and PATCH `/api/v1/settings`). No permission: it is a player
  preference of the account.
