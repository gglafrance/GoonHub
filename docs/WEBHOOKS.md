# Discord webhooks

GoonHub posts chosen events to Discord channels through
[Discord webhooks](https://support.discord.com/hc/en-us/articles/228383668): new scenes,
scans, failed jobs, automatic deletions, sign-in failures, remote workers, low disk space,
audit log actions... Several webhooks can exist (e.g. an admin channel and a "new content"
channel), each with its own events, filters, mention and look.

Code: `internal/core/webhook_service.go` (service, dispatcher, digests, queues, management),
`internal/core/webhook_catalog.go` (event types and source mappings),
`internal/core/webhook_sources.go` (audit, event bus, hooks, monitors),
`internal/core/webhook_discord.go` (formatting, URL and mention checks, sender),
`internal/api/v1/handler/webhook.go`, `internal/data/webhook_repository.go`, tables
`webhooks` and `webhook_deliveries` (migration 123, `docs/DATABASE.md`). UI: Settings >
Webhooks (`web/app/components/settings/Webhooks.vue`, `settings/webhooks/`).

## Event catalog

| Type | Category | Source | Filters | Notes |
|---|---|---|---|---|
| `scenes.added` | Library | `scan:scene_added`, audit `scene.upload`, `import.scene` | `min_count` | digest: "12 new scenes" with 5 titles (links, first thumbnail) |
| `scan.started` | Library | `scan:started` | | |
| `scan.finished` | Library | `scan:completed/failed/cancelled` | `only_failures` | added, removed, moved, copies, errors, duration |
| `duplicates.found` | Library | matching service hook (a scene put in a duplicate group) | `min_count` | digest |
| `trash.purged` | Library | audit `trash.auto_purge`, `duplicates.scheduled_delete` | `min_count` (deleted scenes) | count, freed size, retention, 5 titles |
| `library.health_problems` | Library | library health hook (a check found missing or unreadable files) | `min_count` (problems) | |
| `storage.low_space` | System | monitor (free space of each storage path) | | once under `webhooks.low_disk_percent`, again after it recovered by one point |
| `jobs.failed` | Processing | `scene:failed` | `min_count` | digest by phase |
| `jobs.dead_lettered` | Processing | `scene:dlq_added` | `min_count` (DLQ growth threshold over the window) | digest by phase |
| `worker.connected`, `worker.disconnected` | Processing | monitor (remote worker status changes) | | needs `workers.enabled` |
| `system.started` | System | webhook service start | | with the version |
| `security.login_failed` | Security | audit `auth.login_failed`, `auth.login_blocked` | `min_count` | digest: "username from IP" |
| `security.lockout` | Security | audit `auth.lockout` | | |
| `users.created` | Community | audit `user.create` | | |
| `together.public_lobby` | Community | audit `together.lobby_create` with `visibility: public` | | |
| `torrents.completed` | Torrents | `torrent:completed` | `min_count` | digest: torrent names linked to their page (`docs/TORRENTS.md`) |
| `torrents.error` | Torrents | `torrent:error` (a torrent entered `error` or `missingFiles`) | `min_count` | digest |
| `trackers.wishlist_added` | Torrents | `TrackerIndexService.AddToWishlist` | `min_count` | digest: title (tracker, size); `docs/TRACKER_INDEX.md`, "Wishlist" |
| `trackers.wishlist_removed` | Torrents | `RemoveFromWishlist`, the wishlist checker (deleted on the tracker) | `min_count` | digest: title (removed from the wishlist / deleted on the tracker) |
| `torrents.disk_guard` | Torrents | `torrent:disk_guard` | | the disk guard stopped or started downloads: storage path, free space, count, up to 5 names |
| `audit.action` | Advanced | every audit entry (`docs/AUDIT_LOG.md`) | `actions`, `categories`, `min_severity`, `only_failures` | needs actions, categories or a minimum severity |
| `bus.event` | Advanced | every broadcast live event (`EventBus`) | `types` (exact or `prefix*`) | type and up to 10 small fields; they may hold titles and paths |

Personal live events (targeted at one user: social, presence, messages) are never forwarded.
Events from features added later reach the webhooks through `audit.action` (their API calls
are in the audit log) or `bus.event` without any change.

**Adding a type is one entry** in `webhookEventList` (key, category, label, description,
severity, digest, filters, sample) plus one line in a source mapping: `webhookAuditSources`
(audit action -> type) or `webhookBusSources` (live event -> type), with its formatting in
`webhookEventsFromAudit` / `webhookEventsFromBus`, or a call to `WebhookService.Emit(event)`
from anywhere (non-blocking, nil-safe).

## Pipeline

1. Sources hand `WebhookEvent`s to `Emit` (a buffered intake, never blocking the caller): the
   audit subscriber (called by the audit writer once an entry is stored), the event bus
   listener (`SubscribeBuffered(1024)`), the matching and library health hooks, and the
   monitor (every `webhooks.monitor_interval`: remote worker status changes, free disk space;
   it also reloads the webhooks, so changes made in SQL apply).
2. The dispatcher matches each event against the enabled webhooks (cached, reloaded after
   every change): subscribed type and filters. Digest types are gathered per webhook and type
   (count, up to 10 distinct items with their own count, "title ×3") and sent when the
   webhook's window (`digest_minutes`) ends; a digest under its `min_count` is dropped.
3. Each webhook has its own queue (`webhooks.queue_size`, a full queue drops the message) and
   goroutine, so a rate-limited webhook does not delay the others. Before sending, the
   current webhook is read again (edited, disabled or deleted meanwhile: dropped).
4. Delivery: `POST` of the JSON payload. `2xx` is a success. `429`: wait `retry_after` (body,
   else `Retry-After` / `X-RateLimit-Reset-After`, capped by `webhooks.max_backoff`) and try
   again (rate limit waits do not count as tries, at most 5). An empty bucket
   (`X-RateLimit-Remaining: 0`) delays the next message until `X-RateLimit-Reset-After`.
   `5xx` and network errors: retried with exponential backoff (`webhooks.initial_backoff`,
   doubled, capped) up to `webhooks.max_attempts` tries. `404`/`401`: the webhook was deleted
   or its token changed, no retry. Other `4xx`: no retry, Discord's message is kept.
5. Each delivery is logged (`webhook_deliveries`, the last `webhooks.delivery_log_size` per
   webhook) and updates the webhook's health (`last_success_at`, `last_failure_at`,
   `consecutive_failures`). After `webhooks.disable_after` consecutive failures ending with a
   `404`/`401`, the webhook is turned off with a visible reason (`disabled_reason`, shown in
   red in Settings > Community > Webhooks) and an audit entry `webhook.auto_disabled`. Enabling it again
   (after pasting a new URL) clears the warning.

Messages still queued or digests still open at shutdown are dropped.

## Discord formatting

One embed per message: title, description, color per severity (info grey `#6B7280`, success
emerald `#10B981`, notice sky `#38BDF8`, warning amber `#F59E0B`, critical lava `#FF4D4D`),
inline fields, timestamp, footer "GoonHub · <event label>". With `webhooks.public_base_url`
set, the title links to the GoonHub page (scene, settings tab, duplicates...) and digest lines
link to their scene; without it, no link. Names are escaped (markdown, `@` pings). Discord's
limits are enforced (title 256, description 4096, 25 fields of 1024, 6000 in total, the
image embeds included).

### Images

Each webhook has an image mode (`image_mode`, migration 141), `off` by default:

- `thumbnail`: one small image on the right of the embed;
- `large`: a large image under the embed and, for a digest, the images of the next items in
  their own small embeds titled with the item (4 images at most per message).

The images are **attached to the message** (`multipart/form-data`: `payload_json` and
`files[n]`, the embeds point to `attachment://<file>`): Discord never fetches anything from
GoonHub, so they show even when GoonHub sits behind a login or is not reachable from the
internet. They are read when the message is sent, from GoonHub's own directories only
(`internal/core/webhook_images.go`, `FileWebhookImageSource`), never from the media files:

| Event | Image |
|-------|-------|
| New scenes (digest) | The scene thumbnails (`<id>_thumb_lg.webp` in large mode, `_sm` for a thumbnail, the other size as a fallback) |
| Duplicates found (digest) | The scene thumbnail |
| Audit log actions | The resource of the entry: scene thumbnail, actor picture, studio logo (not for bulk entries) |
| Live events | The thumbnail of the event's scene (`scene_id`) |
| Test message | The newest scene's thumbnail |

An actor picture or a studio logo stored as an external `https` URL is given to Discord as
is (Discord fetches it). A missing image (no thumbnail yet, deleted scene) is skipped. The
attached files of one message stay under `webhooks.max_image_bytes`; a message Discord refuses
as too large (`413`) is sent again without them. `webhooks.include_images: false` turns the
images off for every webhook. The editor's preview shows placeholders where the images go.

The optional mention goes in the message content and is the only ping allowed
(`allowed_mentions`): `<@&role id>` or `role:<id>`, `<@user id>` or `user:<id>`, `@here`,
`@everyone`. Username (not containing "discord", Discord refuses it) and avatar URL (https)
override the webhook's own.

## Secrets

The webhook URL holds its token: it is stored as is (there is no encryption helper in the
app), never returned by the API (`url_masked`: `https://discord.com/api/webhooks/<id>/••••<last
4>`), never logged (transport errors are stripped of the URL) and never recorded in the audit
log (the route catalog does not copy it and `url` keys are redacted). On update an empty
`url` keeps the stored one. Only `https` URLs on `webhooks.allowed_hosts` (Discord's hosts)
with the `/api/webhooks/<id>/<token>` path are accepted, and redirects are not followed.

## Permissions

| Permission | Gives | Default |
|---|---|---|
| `webhooks:view` | Settings > Community > Webhooks: the webhooks (URLs masked), the event catalog, delivery logs, message preview | none |
| `webhooks:manage` | create, edit, enable, delete, send a test message | none |

Both are administrator permissions (a superuser has them).

## API

All under `/api/v1/admin/webhooks`, `webhooks:view` or `webhooks:manage`:

- `GET /`: `{webhooks: [webhook], catalog: {events, categories, audit_actions,
  audit_categories}, enabled, links_enabled, images_enabled, can_manage, max_webhooks}`. A
  webhook: `id, name, kind, enabled, events, filters, mention, username, avatar_url,
  digest_minutes, image_mode, created_by,
  created_at, updated_at, disabled_reason, disabled_at, consecutive_failures,
  last_success_at, last_failure_at, url_masked, queue_length`.
- `POST /` (manage): `{name, url, enabled, events, filters, mention, username, avatar_url,
  digest_minutes, image_mode}` -> `201` webhook (`image_mode`: `off` when empty, `thumbnail`,
  `large`, else `400`). At most `webhooks.max_webhooks` (`400` beyond). Filters
  of unselected types and fields a type does not support are dropped.
- `PUT /:id` (manage): same body, `url` optional (empty keeps it).
- `DELETE /:id` (manage): also deletes the delivery log.
- `POST /:id/test` (manage): sends "Test message from GoonHub" now (one try, a rate limit is
  waited), logged as a test delivery: `{ok, http_status, error, duration_ms}`.
- `GET /:id/deliveries`: `{deliveries: [{id, event_type, title, status, http_status,
  attempts, error, duration_ms, test, created_at}]}` newest first.
- `POST /preview`: `{event_type, mention, username, avatar_url, image_mode}` -> the Discord
  payload of a sample event of the type, as it would be sent (the editor's live preview; the
  sample's images are `attachment://` names, not loaded).

Changes are recorded in the audit log (`webhook.create`, `webhook.update`, `webhook.delete`,
`webhook.test`).

## Configuration

```yaml
webhooks:
  enabled: true                 # false: nothing is sent (webhooks stay editable)
  public_base_url: ""           # e.g. "https://goonhub.example.com": links to GoonHub
  allowed_hosts: [discord.com, discordapp.com, canary.discord.com, ptb.discord.com]
  max_webhooks: 20
  queue_size: 200               # messages waiting per webhook
  max_attempts: 5               # tries on server or network errors
  initial_backoff: 2s           # doubled at each retry
  max_backoff: 5m               # longest wait (retries and rate limits)
  request_timeout: 10s
  disable_after: 3              # consecutive failures ending with 404/401 before turning off
  delivery_log_size: 50         # deliveries kept per webhook
  default_digest_minutes: 10    # digest window of a new webhook
  monitor_interval: 1m          # remote workers, free disk space, reload
  low_disk_percent: 5           # free space under this (percent) is reported
  include_images: true          # false: no image in any message (whatever the image modes)
  max_image_bytes: 8388608      # images attached to one message (Discord refuses over 10 MiB)
```
