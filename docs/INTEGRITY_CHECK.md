# Integrity check (corrupt file detection)

GoonHub can check in the background that the video file of each scene is readable and
decodable, and lists the broken ones (truncated downloads, missing MP4 index, decode errors).

**The check only reads the files.** It runs `ffprobe` and `ffmpeg` decoding to the null muxer
(`-f null -`, nothing is written); it never modifies, moves, renames, re-encodes or deletes a
media file, and never trashes a scene. A corrupt file is a result shown to the admin: any
follow-up (trash, reprocess, replace) stays a manual action through the existing features.
It does not change `scenes.is_corrupted` either (the flag the metadata job sets, which hides a
scene from some homepage sections): the two are independent.

## How it runs

The check is a job phase, `integrity`, of the DB-backed job system, with its own worker pool
(1 worker by default) like the other phases:

- Settings > Processing > Worker pools: pool size (`pool_config.integrity_workers`, 1-10);
- Settings > Processing > Triggers: **`manual` by default**. It is never queued at startup nor on
  deploy. An admin may set `after_job` (e.g. after metadata, so new imports are checked) or
  `scheduled` (cron, then a "missing" run: unchecked or changed files only);
- Settings > Jobs > Schedule: priority 5 (lowest: checks only take the slots the other phases
  leave), optional time window and quiet hours size;
- retries (`retry_config`: 1 retry), dead letter queue, history, cancel (one job, bulk cancel of
  the phase), header job indicator and its popup: as for every phase.

The phase is **local only**: it is not a remote worker phase (`workerproto.RemotePhases`), so
the router always answers `local` for it and no remote worker can claim it.

A corrupt or unreadable file **completes** the job (the result is stored). The job fails only
when the check itself cannot run: timeout, ffmpeg or ffprobe missing, database error.

## Modes

- **quick** (default): `ffprobe` of the container, then decoding of short windows: the first
  5 s, 3 sample points (at 1/4, 1/2 and 3/4 of the duration, 5 s each) and the **last 30 s**
  (truncation). A short file (under about 75 s) is decoded whole. The windows are placed on
  the video stream duration when the container gives it (the audio may run longer).
- **full**: `ffprobe`, then the whole file decoded (`ffmpeg -v error -threads 2 -i file -map 0:v:0
  -map 0:a? -f null -`), and the decode must reach the declared end.

Decoding uses `integrity.threads` threads (default 2) so it does not saturate the CPU while
the server runs heavier jobs. Quick checks get `integrity.timeout` (10 min); full checks get at
least the video duration times `integrity.full_timeout_per_video_second` (1.5 s).

## Classification

| Status | When |
|---|---|
| `unreadable` | The file cannot be opened: missing, permission denied, I/O error, a directory |
| `corrupt` | A fatal finding: ffprobe cannot read the container (`moov atom not found`, `Invalid data found when processing input`, EBML header), no video stream, the file holds less than 85 % of the bytes its streams declare (MP4 index: truncated), `partial file` / `Truncating packet`, no frame decoded in a window, the last window or the full decode stopping well before the declared end; or at least `integrity.corrupt_error_threshold` (50) decode errors |
| `warning` | Some decode errors under the threshold (damaged frames the player conceals), or an oddity: no declared duration, an implausibly low bitrate (under 32 kbit/s over a minute), a video stream ending well before the file (< 80 % and more than 10 s) |
| `ok` | Nothing found |

Error lines are classified in `pkg/integrity/classify.go`: noise lines (null muxer timestamps,
deprecated pixel formats...) are ignored, per-packet decode errors (`error while decoding MB`,
`concealing ... errors`, `Error while decoding stream`, `Invalid NAL unit size`, AAC errors...)
are counted, `Last message repeated N times` adds N. The result keeps a one-line summary and
the first 20 error lines, the file path replaced by `<file>`.

A result is stored per scene (`scene_integrity_checks`, `docs/DATABASE.md`) with the file
size and modification time at check time. It is **stale** when the file changed: a different
size than the library (`scenes.size`, used by the counts and the "missing" runs), or a
different size or modification time on disk (one stat, when a list page or a scene is shown,
flagged "file changed"). A stale scene counts as unchecked.

## Where to see and launch it

- **Settings > Library > Health > Corrupt files** (`integrity:view`): counts per status (ok, warning,
  corrupt, unreadable, unchecked, changed, suspect), the list (title, status, mode, short
  error, checked date, filter by status or title, paginated), per row: open the scene,
  re-check quick or full (`integrity:run`); select rows and re-check them together. Launch a
  run (`integrity:run`): mode quick or full, scope `missing` (never checked or changed),
  `non_ok` (last check not ok), `suspect` (see below) or `all`.
- **Suspects**: scenes not checked yet whose processing failed with a corruption-type error
  (`scene_phase_failures.last_error` containing "corrupt", "Invalid data found", "moov atom",
  "partial file", "End of file", "Error while decoding", "could not find codec parameters",
  "failed to parse duration") or flagged `is_corrupted` by the metadata job. Clearly labelled
  "not checked yet"; `scope: suspect` checks them first.
- **Watch page** (`integrity:view` + `scenes:view`): an Integrity card in the sidebar, between
  the technical and the file information (status, mode, date, "file changed since"; the summary
  with `files:view_technical`; Quick check / Full check buttons with `integrity:run`), refreshed
  by the `scene:integrity_complete` event.
- **Settings > Jobs > Manual** (`jobs:manage`): the `integrity` phase with mode quick/full and
  "missing"/"all", like the other phases; the watch page Jobs tab can run it for one scene.

## API

| Route | Permission | |
|---|---|---|
| `GET /api/v1/admin/integrity` | `integrity:view` | Summary: `total_scenes`, `counts{ok,warning,corrupt,unreadable}`, `unchecked`, `changed`, `suspect`, `last_checked_at` |
| `GET /api/v1/admin/integrity/scenes?status=&q=&page=&limit=` | `integrity:view` | Paginated list. `status`: a status, `non_ok`, `unchecked`, `changed`, `suspect`, or empty (every checked scene) |
| `GET /api/v1/scenes/:id/integrity` | `scenes:view` + `integrity:view` | One scene (check fields `null` when never checked) |
| `POST /api/v1/admin/integrity/check` | `integrity:run` | `{mode: quick\|full, scope: missing\|all\|non_ok\|suspect, scene_ids?}` (at most 5000 IDs; with IDs the default scope is `all`) |
| `POST /api/v1/admin/integrity/scenes/:id/check` | `integrity:run` | `{mode}`: one scene, before the bulk runs (priority 1) |

The generic job routes also accept the phase: `POST /admin/scenes/:id/process/integrity?force_target=full`
and `POST /admin/jobs/bulk {phase: "integrity", mode: "missing"|"all", force_target: "quick"|"full"}`
(`jobs:manage`); the mode travels in the job's `force_target`.

Item fields: `scene_id`, `title`, `duration`, `status`, `mode`, `error_count`, `checked_at`,
`check_duration_ms`, `file_changed`, `suspect`; with `files:view_technical`: `summary`,
`error_excerpt`, `decoded_seconds`, `expected_seconds`, `file_mod_time`, `suspect_error`; with
`files:view_size`: `file_size`. The stored path is never sent.

Live event: `scene:integrity_complete` `{status, mode, error_count}` (`integrity:view`). Job
progress goes through the usual job events (`jobs:*`, `jobs:view_status`).

## Configuration (`integrity:` in config.yaml, `GOONHUB_INTEGRITY_*`)

| Key | Default | |
|---|---|---|
| `workers` | 1 | Pool size until it is saved in Settings > Processing > Worker pools |
| `timeout` | 10m | Quick check; least time given to a full check |
| `full_timeout_per_video_second` | 1.5s | Full check: time allowed per second of video |
| `threads` | 2 | Decoding threads of one check (0 = all cores) |
| `quick_samples` | 3 | Windows between the start and the end |
| `quick_window_seconds` | 5 | Length of the start and sample windows |
| `quick_tail_seconds` | 30 | Length of the last window |
| `corrupt_error_threshold` | 50 | Decode errors from which a file is corrupt |
| `excerpt_lines` | 20 | Error lines kept |

## Cost estimate (about 41,000 scenes)

Measured on the dev machine: decoding a 1080p30 H.264 file (8 Mbit/s) runs at about 15x real
time with 2 threads (60 s of video in 4.0 s), HEVC at about 12x (5.0 s); real content and a
slower server CPU give roughly 6-10x. Assumptions: mostly 1080p H.264, average scene about
25 minutes, about 1.5 GB per file, NFS on 1 Gbit/s (about 110 MB/s).

- **quick**: about 50 s of media decoded per file (plus the seek back to the previous keyframe
  for each window) and 6 short process starts: about **5-10 s per file**, about 65 MB read.
  41,000 files: **about 60-110 hours with 1 worker (2 threads), 1-2 days with 2-3 workers**.
  About 2.7 TB read in total: I/O is not the limit.
- **full**: the whole file decoded: about 25 min / 8 = **about 3 min of CPU per file** (2
  threads), and every byte read. 41,000 files: about 2,000 worker-hours: **2-3 months with 1
  worker, 3-4 weeks with 4 workers (8 cores)**, and reading the whole library (about 60 TB)
  takes about a week at 110 MB/s by itself.

Recommended: a **quick** run on the whole library (scope `missing`), then **full** on the
`non_ok` and `suspect` scopes only (a few hundred files: a few hours).

## Code

- `pkg/integrity`: the check (`Checker.Check`), the windows, the classification
  (`classify.go`), the ffprobe/ffmpeg runner (`runner.go`, `-progress` parsing). Tests with
  a fake runner and with the real ffmpeg on clips broken on purpose (skipped without ffmpeg;
  the `gh-go-ffmpeg` images have it).
- `internal/jobs/integrity_job.go`: the job (stores the result, `TimeoutScaler` for full mode).
- `internal/data/integrity_repository.go`: results, counts, list, run targets; the "missing"
  query of the job system (`scenesNeedingPhaseQuery`).
- `internal/core/integrity_service.go`, `internal/api/v1/handler/integrity.go`,
  `internal/api/v1/response/integrity.go` (redaction).
- Frontend: `components/settings/health/Integrity.vue` and `integrity/`,
  `components/watch/IntegrityPanel.vue` (in `SceneMetadata.vue`),
  `composables/api/useApiIntegrity.ts`, `utils/integrity.ts`.

## Limits

- A file rewritten with exactly the same size is only seen as changed where it is stat'ed
  (list pages, the watch page), not by the counts nor the "missing" runs.
- No search filter on the integrity status (it would need the Meilisearch index); use the
  list of Settings > Library > Health.
- Some damage the decoder conceals silently is not reported (ffmpeg prints nothing).
- An automatic retry of a failed integrity job (timeout, system error) is queued without the
  mode, so it runs in quick mode (the retry scheduler does not carry `force_target`; same for
  the animated thumbnails target). Re-check in full mode from the list if needed.
- `on_import` stays reserved to the metadata phase: to check new imports, set the integrity
  trigger to `after_job` after `metadata` (quick mode).
