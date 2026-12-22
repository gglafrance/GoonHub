# Tracklists

The Tracklist tab of the watch page tells what a compilation is made of ("at 12:40, excerpt of
<scene>"), like a music tracklist, and on an original, the compilations it appears in. It is
computed from the fingerprints already stored: **no video file is opened**. The duplicate groups
are neither read nor changed: they keep one match per scene, a tracklist needs all of them.

## What the tab shows

| Section | When |
|---------|------|
| Tracklist: parts with their source, unidentified passages, "8 of 14 parts identified" | the scene looks like an assembly of others |
| Appears in | other scenes look like assemblies using this one |
| Shares passages with | scenes match, but nothing tells which one uses the other |

- The part being played is highlighted. The time plays the part here, the title and the picture
  open the original at the matching time.
- **Create markers** adds a marker of the user on every identified part (label from the settings,
  without label when it does not exist and the user may not create it). A part within 2 seconds of
  one of their markers is skipped, and the limit of 50 markers per scene applies.
- **Create playlist** makes a private playlist of the original scenes, in order.
- An unidentified passage of 10 seconds or more counts as one part. It may hold several: the number
  of parts is a lower bound.
- With `tracklist:edit`, a wrong match is hidden for everyone, for good: a new analysis finding
  nearly the same passage of the same two scenes does not add it again. Another match of the same
  part then takes its place. Settings > Library > Tracklists lists the hidden matches and restores them.
- With `tracklist:edit`, "This video is" (Automatic, Compilation, Not a compilation) settles what
  the matches can't.

The tab is not shown when there is nothing in it, except:

- on declared compilations, to tell why;
- with `analysis:manage`, on a video never analyzed that may be a compilation: 20 minutes or more, or
  named as one (compilation, best of, PMV...). **Analyze this video** queues it, and the result
  shows up by itself.

A 14 h 45 compilation has about 450 parts from 177 videos. Consecutive excerpts of the same video
are one line that opens, the lines come 50 at a time, and a search finds a video among them.

## How passages are found

One analysis per scene, for all the other scenes at once (`core/segment_service.go`,
`core/matching/segments.go`):

1. **Lookup** in the ClickHouse index of the audio hashes (about 8 per second) and of the frames
   (1 every 2 seconds). Hashes repeated in the scene (silence), present in more than
   `max_hash_scenes` scenes (music used everywhere) and flat pictures (black, plain colour) are left
   out.
2. **Vote**: the hits of each other scene are grouped by time offset. Every offset with enough hits
   is a candidate, so a compilation using a scene three times gives three candidates.
3. **Verification** against the stored fingerprint of the other scene, bit by bit along the offset:
   gives the limits of the passage and rejects chance hits and out of date index rows. For the
   pictures, the match must also be clearly better than at neighbouring offsets (a still camera
   looks like itself everywhere).
4. Audio and visual passages at the same place are merged (`both`). Audio gives the limits: about
   half a second, against 2 seconds for the pictures.

Pairs marked "not duplicates" (`duplicate_exclusions`) are skipped, and hidden at once when the
pair is marked later. Passages are stored once per pair in `scene_segments`; trashed scenes keep
theirs, which are left out when reading and come back with the scene.

### Limits

- Excerpts under 6 seconds (audio) or 10 seconds (pictures) are not found, nor are excerpts that are
  sped up, or mirrored or cropped with their sound replaced.
- One scene is compared to 300 others at most, the ones with the most common hashes first.
- A piece of music shared by a few scenes is a match by sound: the tooltip of the percentage tells
  "Same sound", and it can be hidden.

## Who uses whom

The passages say that two scenes share something, not which one is the original
(`core/tracklist.go`):

- **Copies**: both scenes are covered at `copy_coverage` (85 %) or more. A copy is never listed as an
  excerpt. Copies of a source are one entry (best resolution first, the others behind "1 copy"),
  copies of a compilation one line.
- An **editor's choice**, else the scene type (`compilation`, `pmv`), settles the direction when only
  one of the two is a compilation.
- Otherwise a scene is an assembly when most of it is found elsewhere (half of it, and twice as much
  as the other one), or when several different scenes are found at different places while the other
  scene matches at one place only.
- One scene entirely inside another is a full clip in a compilation, or a teaser cut from the full
  video: it is only settled when the longer one is made of several scenes over half of its length.
- Everything else is listed under "Shares passages with", with what is known ("This whole video is
  found in that one"). Passages in the first (or last) 15 seconds of both scenes are left out: a
  common intro.

Two sources for the same part: the longest and most certain one is shown, the others are under
"1 other match". What the other one covers beyond it (10 seconds or more) is a part of its own.
Passages of a source that follow each other with less than 30 seconds between them, while the source
runs on at the same pace, are one part.

## Analysis

- A scene is queued when its fingerprint completes (local job or remote worker), if `analyze_new` is
  on. The queue is in `fingerprint_analysis_states`, so it survives a restart.
- The rest of the library is analyzed by a **run started by an administrator** in Settings >
  Tracklists: the missing scenes (never analyzed, failed, or fingerprinted again since) or all of
  them. When most of the library was never analyzed, the page says so with the number of videos left
  and the expected duration. **The server never starts one**, and a run interrupted by a restart comes back paused.
- A run works in batches: up to `batch_hashes` fingerprint items per ClickHouse query, then a pause
  (`pause_ms`). Pause and cancel apply after the batch in flight. What was found stays.
- After 3 failed batches in a row (ClickHouse unreachable) the run is paused, with the reason. A
  queued scene is given up after 10 failures.
- Without ClickHouse, or with `duplication.enabled` off, what was computed is still shown and the
  settings page says that nothing can be analyzed.

### Cost

The index is read almost whole by each query, whatever the number of hashes: the size of the batch
decides the duration of a run. Measured on synthetic data of the size of a library of 95 000 scenes
(300 million audio hashes, 18.5 million frames), with 2 ClickHouse threads: about 4 s per batch for
the audio and 1 s for the frames, 665 batches. With the comparison (about 13 minutes in total) and
one second of pause per batch, a run takes **about an hour and a half**, using at most 2 cores of
ClickHouse and one of GoonHub. `TestSegmentAnalysisAtScale` (`GOONHUB_SCALE_SCENES=95000`) measures
the part outside ClickHouse.

One new scene alone costs 2 to 4 seconds of ClickHouse; scenes queued together share a batch.

## Settings

Settings > Library > Tracklists (`analysis:manage`), table `segment_settings`, applied from the next batch:

| Setting | Default | |
|---------|---------|---|
| `enabled` | on | Show and compute tracklists |
| `analyze_new` | on | Analyze a scene when its fingerprint completes |
| `audio_enabled`, `visual_enabled` | on | What is compared |
| `min_audio_seconds`, `min_visual_seconds` | 6, 10 | Shortest passage |
| `audio_max_bit_error` | 8 | Mean different bits out of 32 |
| `visual_max_distance` | 8 | Mean different bits out of 64 |
| `max_hash_scenes` | 30 | Audio hashes in more scenes are ignored |
| `copy_coverage` | 0.85 | Same video |
| `marker_label` | Excerpt | Label of the created markers |
| `batch_hashes`, `clickhouse_threads`, `pause_ms` | 600000, 2, 1000 | Load of a run |

After a change of the detection settings, only an "Analyze everything again" run applies it to the
scenes already analyzed.

## API

| Route | Permission |
|-------|------------|
| `GET /scenes/:id/tracklist` | `scenes:view`, `tracklist:view` |
| `POST /scenes/:id/tracklist/markers` | + `markers:create` |
| `POST /scenes/:id/tracklist/playlist` `{"name"}` | + `playlists:create` |
| `PUT /scenes/:id/tracklist/compilation` `{"is_compilation": true, false or null}` | + `tracklist:edit` |
| `GET /admin/tracklists/hidden`, `POST /admin/tracklists/hidden`, `POST /admin/tracklists/hidden/restore` `{"segment_ids"}` | `tracklist:edit` |
| `GET`, `PUT /admin/tracklists/settings`, `GET /admin/tracklists/status` | `analysis:manage` |
| `POST /admin/tracklists/run` `{"scope": "missing" or "all"}`, `/run/pause`, `/run/resume`, `/run/cancel` | `analysis:manage` |
| `POST /admin/tracklists/scenes/:id/analyze` | `analysis:manage` |
