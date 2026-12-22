# PMV generator

A PMV is a music video made of very short excerpts cut on the beat. The user gives a music and
says where the excerpts come from; GoonHub finds the rhythm and builds the edit, which plays in
the browser. **No video file is rendered**: the edit is a list of cuts, stored so that a renderer
could use it later (below).

## Pages

| Path | What |
|---|---|
| `/pmv` | The hub: My PMVs, Shared with me (`pmv:view_shared`), My music (upload, listen, rename, delete) |
| `/pmv/new` | Creation in three steps: music, excerpts, style. The result is saved and opens in the editor, ready to play. `?source=` (JSON) gives a first source |
| `/pmv/edit/<uuid>` | The editor (the owner only; others go to the player) |
| `/pmv/<uuid>` | The full-screen player |

The **PMV** nav entry (`pmv:use`) and the command palette open the hub. **Make a PMV** is on the
playlists, the marker pages (with their filters) and the actor pages. Everything is hidden when
the generator is off. The mini-player never opens on these pages.

## Music

- `POST /pmv/tracks` takes one file (multipart `file`). ffprobe decides what it is, never the
  extension: only real audio formats are opened (`-format_whitelist`, so that a playlist format
  cannot make ffmpeg read another file or a URL), a cover picture is ignored.
- The file is **always repackaged** by ffmpeg to an M4A without metadata: AAC is copied, the rest
  is converted. The file sent is deleted, and never served.
- The copy goes to `pmv.music_dir` (`./data/pmv-music` by default), with GoonHub's own data. It
  must not be a media directory. Names are random; a daily sweep removes the files no row uses
  (only names GoonHub makes, older than an hour).
- `GET /pmv/tracks/:uuid/audio` (the owner) and `GET /pmv/projects/:uuid/audio` (whoever sees the
  PMV) serve it with range requests.

## Rhythm

`pkg/beat` finds, from mono PCM: the tempo and the beats (tempo changes included), the bars, a
loudness curve, a waveform, and the sections (calm, build-up, drop). Spectral flux onsets, local
tempo by autocorrelation along a Viterbi path, beats by dynamic programming, then an exact grid on
each stretch of steady tempo. No dependency, deterministic. It is an estimate: `confidence` and
`downbeat_reliable` are kept, the editor says when it is unsure.

It runs **on the server, once per music**, not in the browser: ffmpeg is needed there anyway to
check and convert the file, the result is the same for every device (a phone does not decode ten
minutes of music), and pure Go functions are tested against synthetic click tracks
(`pkg/beat/beat_test.go`: several tempos, an offset, a tempo change, noise). One analysis runs at
a time.

A track keeps the `analysis` (what was found) and the `rhythm` in use. The user corrects the
rhythm in the editor (`utils/pmvRhythm.ts`): tempo, half, double, tap (T), move all the beats,
first beat of the bars, kind and limits of the sections. The corrections belong to the music:
every PMV made with it uses them. "Back to what was detected" drops them. The cuts do not follow a
correction by themselves: the editor offers to make the edit again.

## Sources

Up to 20 sources are mixed: `markers` (labels, marker tags, scene tags, actors, studio, with an
end only), `playlist` (scenes, markers or smart, as the user sees it), `actor`, `tag` (their
scenes) and `picked` (scenes and markers chosen by hand).

Everything is resolved **as the user**: only live scenes, only the markers they see, only the
playlists they see. At most 3000 markers and 500 scenes are looked at, a reproducible sample of
larger sources. A marker with an end is used on its range, one without on the seconds after it. A
scene without markers gives up to 5 passages: around the user's jizz moments, the parts of their
own replay heatmap (`user_scene_heatmaps`) played clearly more than the rest, then spread evenly
(`internal/pmv/windows.go`). The same data rates the strength of the markers.

## Generation

`internal/pmv` (`Generate`) is a pure function: same sources, settings and seed, same edit.

- **Where to cut**: every N beats, N by kind of section (`pace`), counted from the bars; a section
  always starts on a cut. `variation` changes some lengths, `min_shot` and `max_shot` bound them.
  When a music needs more cuts than the instance allows, the pace is slowed down.
- **What to show**: the strongest passages on the drops. Never the same scene twice in a row when
  there is another one, and the scenes and passages already used wait their turn. `order`:
  `intensity`, `theme` (labels from soft to intense) or `random`.
- **Shape**: `orientation` filters the videos (ignored, with a warning, when none has it), `fit`
  is a blurred background, a crop or black bars, for the PMV and for each cut.
- `prefer_direct` puts the videos the server must convert last.
- **Locked cuts** are kept, the rest is made around them.

The edit of a project (`pmv_projects.cuts`) covers the music without a hole:

```json
{ "id": "c12", "scene_id": 42, "marker_id": 7, "label": "Riding",
  "src_in": 312.4, "src_out": 314.2, "start": 61.05, "end": 62.85, "locked": true, "fit": "crop" }
```

`src_in`/`src_out` are seconds of the scene, `start`/`end` seconds of the music. With the settings
(mix, effects, framing) and the track, this is all a renderer needs (`NormalizeCuts` checks it at
every save). An MP4 export with the workers is not built.

## Editor

`composables/usePmvEditor.ts` keeps a draft with undo and redo and saves it by itself 1.2 seconds
after a change, with the version it read: a PMV changed elsewhere answers
`409 PMV_VERSION_CONFLICT` and the editor offers to load the other version.

- **Timeline** (`components/pmv/Timeline.vue`, drawing in `utils/pmvTimelineView.ts`): sections,
  waveform with beats and bars, cuts. Drag an edge to move it (on the beats, Shift frees it), drag
  a cut to exchange its place, Ctrl+wheel to zoom. Green on a cut: locked; red under it: it came
  late at the last playback; "!": its scene is gone.
- **Cut**: suggestions of the generator, choice by hand, start of the excerpt, start of the cut by
  a beat, lock, order, split, delete, framing.
- **Edit**: sources and style, "Another version" (new seed) and "Apply the settings" (same seed).
- **Rhythm**, **Sound** (volumes, effects), **Share**.

Keys: space, arrows (5 seconds), M, S split, L lock, Delete, T tap, Ctrl+Z, Ctrl+Shift+Z; F in the
player.

**Missing scenes**: a cut whose scene was trashed or deleted is marked and "Replace them" finds
other excerpts. Until then, and for viewers, another excerpt of the same PMV plays in its place:
the rhythm never has a hole.

## Playback

`utils/pmvEngine.ts` (no Vue, tested with simulated elements in `tests/pmvEngine.test.ts`),
`utils/pmvSchedule.ts` (what to load where), `utils/pmvSources.ts` (how a video element gets its
picture), `composables/usePmvPlayer.ts` (frames, effects, blurred background).

- **The music is the clock.** The position of the audio element is smoothed between its updates.
- A **pool of video elements** (5 on a computer, 3 on a phone, always under
  `streaming.max_streams_per_ip`) loads and seeks the next cuts ahead. Each starts silently a
  quarter of a second before its cut; at the beat, the visible element changes. Small drifts are
  corrected by the playback rate, never by a visible seek.
- **A late excerpt**: the previous picture stays, never a black frame. The delay is counted, and a
  cut that never came is counted as missed. The editor shows both numbers, and the cuts on the
  timeline.
- **Sources**: the original file when the browser plays it, else a conversion of the server
  (`utils/playbackPlan.ts`, Media Source Extensions when there are). At most two conversions at a
  time for a PMV (`transcode.max_concurrent` is shared by everyone), stopped as soon as the
  excerpt is loaded; a refused one is asked again. The interface says how many cuts need one.
- **Light mode** (an option of the device, on by default when the browser asks to save data): the
  animated previews of the markers, when they exist, instead of the videos.
- **Picture offset** (an option of the device): moves the pictures for a sound output that is
  late, such as wireless headphones.
- **Autoplay and iOS**: everything starts from the user's press; the videos are muted unless their
  sound is used; when the browser refuses, a message with a Play button appears. iOS ignores the
  volume of the elements: the sound of the videos is on or off there.
- **Nothing is recorded**: no view, no history, no progress, no heatmap for the scenes shown.

### Originals

The "i" button of the player (or the `i` key, also in full screen) opens the list of the
original videos (`components/pmv/OriginalsPanel.vue`): the excerpt on screen with a link to the
same moment of its video, then every video used, with its excerpts (a click moves the PMV
there). A link opens in a new tab and pauses the PMV.

### Sound and effects

The music and the original sound have a volume each, for the PMV, by kind of section or for one
section, with a short ramp between them (`utils/pmvMix.ts`). Effects: a zoom on the beat, a flash
on the cuts of the drops (never more than three per second, never fully white), a short fade in
the calm parts. All can be turned off, and none plays when the device asks for reduced motion.

## Sharing

A PMV is private, or shared with the audiences of `docs/SOCIAL.md` (friends, mutuals, followers,
everyone), like the playlists. Friends, mutuals and followers need `pmv:share`, everyone
`pmv:publish`; the viewer needs `pmv:view_shared`. Blocks apply. The music of a shared PMV is
heard by its audience.

A viewer gets the edit, the music and what the player needs of each scene, resolved for them:
a scene they cannot play has no id and its cut shows another excerpt; markers they do not see
have no id; the labels and the sources are never sent. A private PMV has no administrator bypass.
`pmv:moderate` takes a public PMV back to private.

## API

All under `/api/v1`, with `pmv:use` and `scenes:view`; `403 PMV_DISABLED` when off, except
`GET /pmv/config`.

| Route | What |
|---|---|
| `GET /pmv/config` | On or off, limits, usage of the account |
| `GET`, `POST /pmv/tracks` | Musics; upload (`pmv:upload_music`) |
| `GET`, `PUT`, `DELETE /pmv/tracks/:uuid` | With analysis and rhythm; name, `rhythm`, `reset_rhythm`; delete (`409 PMV_TRACK_IN_USE`) |
| `GET /pmv/tracks/:uuid/audio` | The music |
| `GET`, `POST /pmv/projects` | `scope=mine\|shared`, `page`, `limit`; create with a first edit |
| `GET`, `PUT`, `DELETE /pmv/projects/:uuid` | `PUT` with `expected_version` |
| `GET /pmv/projects/:uuid/audio` | The music, for its audience |
| `POST /pmv/projects/:uuid/duplicate` | A private copy (the owner) |
| `PUT /pmv/projects/:uuid/visibility`, `POST .../unpublish` | Sharing; moderation |
| `POST /pmv/generate`, `/alternatives`, `/resolve` | An edit around the locked cuts; other excerpts for a cut; the passages of chosen scenes and markers. Nothing is saved |
| `GET`, `PUT /admin/pmv/settings` | Instance settings (`pmv:manage`) |

## Configuration

Settings > Play > PMV (table `pmv_settings`, applied at once):

| Setting | Default | |
|---|---|---|
| On or off | on | Off hides everything, nothing is deleted |
| Largest music | 150 MB | 1 to 2000 |
| Longest music | 15 minutes | 1 to 60 |
| Music storage per account | 1000 MB | 0 for no limit |
| PMVs per account | 50 | 0 for no limit |
| Cuts per PMV | 1500 | 10 to 10000 |

`pmv.music_dir` is the only key of the config file. A reverse proxy in front of GoonHub must
accept uploads of the largest music. Tables: `docs/DATABASE.md`. Permissions: `docs/RBAC.md`.
