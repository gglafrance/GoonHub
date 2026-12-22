# Active sessions

Every login creates a **session**: one row of `user_sessions` per issued token. Users see the
devices signed in to their account and sign them out; administrators see and revoke the
sessions of every user. Tokens live long (`auth.token_duration`, one year in production), so a
lost or shared device must be killable without changing anything else.

Code: `internal/core/session_service.go` (validation, cache, revocation, listing, cleanup),
`internal/core/session_device.go` (user agent label), `internal/data/session_repository.go`,
`internal/api/v1/handler/sessions.go`. Frontend: `components/settings/account/Sessions.vue`,
`components/settings/users/SessionsPanel.vue`, `components/settings/users/UserSessionsModal.vue`,
`components/settings/sessions/SessionRow.vue`, `composables/api/useApiSessions.ts`.

## Model

- The PASETO token payload carries the session's public ID in its `sid` claim
  (`UserPayload.SessionID`). The session row stores the user, `created_at`, `last_seen_at`,
  `expires_at` (the token's expiry), the client of the last saved request (`ip_address`,
  `user_agent`, `country`) and the revocation (`revoked_at`, `revoked_reason`, `revoked_by`).
  Schema: `docs/DATABASE.md`, "Sessions".
- The device label ("Firefox on Windows", "Safari on iPhone") and the kind of device
  (desktop, mobile, tablet, unknown) are read from the user agent when listing
  (`ParseUserAgent`, a few substring rules, no user agent database).
- **Location**: no external lookup. `country` is only filled when `auth.sessions.country_header`
  names a header set by a trusted proxy (for example `CF-IPCountry` behind Cloudflare); it is
  empty otherwise and the UI shows nothing. Do not set it when the server is reachable without
  that proxy: a client could then send any value.

## Validation

`AuthService.ValidateRequest` (auth middleware, `/events`, the share links) decrypts the token
and checks its expiry first (no database work for a garbled or expired token), then
`SessionService.Authenticate`:

- **Token with a `sid`**: the session's state comes from an in-memory cache (filled at login,
  read from the database on a miss). Unknown session (no row) or revoked: `401`. The cached
  state is read again after `auth.sessions.cache_ttl` (default 1 min), so a change made with
  SQL applies within that delay; a revocation through the API applies at once. If the database
  fails, a stale cached state is used rather than refusing every request.
- **Legacy token** (issued before migration 121, no `sid`): it is **adopted** on its first
  request. If its hash is in `revoked_tokens` (logged out before), it is refused; otherwise
  the session found by its SHA-256 hash (`token_hash`) is used, or created with `legacy =
  true`, `created_at` = the token's issue time, the request's client, and the token's expiry
  (`INSERT ... ON CONFLICT (token_hash) DO NOTHING`, so concurrent first requests agree).
  Nobody is logged out at deploy: every device already signed in appears in the list at its
  next request, marked "Before tracking", and can be revoked like the others.
- The payload's `SessionID` is set (also for an adopted token), so the handlers know the
  session of the request (`This device`, kept sessions).

The old per-request `revoked_tokens` query is gone: a token is checked against memory. Only a
legacy token's first request (or one per cache TTL) reads the database.

### Last activity (throttled)

A request updates the session's last activity in memory only. The activity is queued for the
database at most once per `auth.sessions.touch_interval` (default 5 min) per session, and the
queue is written in one statement every `auth.sessions.flush_interval` (default 30 s) and at
shutdown (`last_seen_at` never moves back; the IP and user agent of the last saved request
replace the stored ones). The lists overlay the activity known in memory, so "Active now" is
accurate even between two saves.

## Revocation

A revocation sets `revoked_at`, `revoked_reason` and `revoked_by`, marks the cached state
revoked (the next request is refused, with no database query), closes the session's live
connections, and publishes `session:revoked`.

- **Live connections**: the SSE stream (`/events`) and the Goon2gether WebSockets of the
  session watch it (`SessionService.Watch`) and close when it is revoked. They cannot come
  back: the reconnection is refused (`401` on `/events` and on the WebSocket handshake, which
  goes through the auth middleware). Other open requests (a video stream already started)
  end on their own; the next API call of the browser gets `401` and the app goes to the login
  page.
- **Reasons** (`revoked_reason`): `logout`, `revoked` (by its owner), `signed_out_others`,
  `revoked_by_admin`, `password_changed`, `password_reset`, `sign_out_everyone`.
- **Logout** revokes the token's session. A legacy token also keeps its `revoked_tokens` row
  (as before).
- **Password change** (Settings > Account): the user's other sessions are revoked, the
  current one is kept (standard behaviour, no option). If the revocation fails the request
  answers an error saying the password was changed but the sessions were not signed out.
- **Admin password reset** (`PUT /admin/users/:id/password`): every session of the user is
  revoked (an administrator resetting their own password keeps their current session).
- **Sign out everyone** keeps the actor's current session. A non-superuser actor keeps the
  sessions of the superuser accounts (delegation rules, `docs/RBAC.md`).

## Cleanup

Every `auth.sessions.cleanup_interval` (default 1 h) the sessions expired more than
`auth.sessions.retention` ago (default `30d`) and the sessions revoked more than the retention
ago are deleted, as well as the expired `revoked_tokens`. A revoked **legacy** session is kept
until its token expires (plus the retention): deleting it earlier would let the token be
adopted again. A token whose session row was deleted is refused (unknown session).

## Configuration

| Key | Default | Meaning |
|---|---|---|
| `auth.sessions.touch_interval` | `5m` | A session's last activity is saved at most this often |
| `auth.sessions.cache_ttl` | `1m` | A cached session state is read again from the database after this long |
| `auth.sessions.retention` | `30d` | Revoked and expired sessions are kept this long (`d`, `y` accepted; `0` = deleted at the next cleanup) |
| `auth.sessions.cleanup_interval` | `1h` | Period of the cleanup |
| `auth.sessions.flush_interval` | `30s` | Period of the batched activity saves |
| `auth.sessions.country_header` | `""` | Request header with the client's country, set by a trusted proxy |

Env: `GOONHUB_AUTH_SESSIONS_<KEY>` (e.g. `GOONHUB_AUTH_SESSIONS_RETENTION=90d`).

## Permissions

| Permission | Gives | Default grant |
|---|---|---|
| `sessions:view_own` | Settings > Account > Sessions: one's own devices | `user`, `moderator`, from `scenes:view` |
| `sessions:revoke_own` | Sign out one of one's devices, "Sign out all other sessions" | `user`, `moderator`, from `scenes:view` |
| `sessions:view_all` | Every user's sessions (with their IP addresses): Settings > People > Active Sessions, and the Sessions button of a user | none (admin) |
| `sessions:revoke_all` | Sign out a session of any user, or all of a user's sessions | none (admin) |
| `sessions:revoke_everyone` | "Sign out everyone", confirmed | none (admin) |

Logout, and the revocations caused by a password change or reset, need no session permission.
The Users settings tab opens with `sessions:view_all` or `sessions:revoke_everyone` alone (only
the sessions panel then). The revocations of another user's sessions follow the delegation
rules: a non-superuser cannot revoke the sessions of a superuser account (`403`).

## API

Session object:

```json
{
  "id": "6f1c6d3e-...", "user_id": 3, "username": "alice",
  "current": true,
  "device": "Firefox on Windows", "browser": "Firefox", "os": "Windows", "device_type": "desktop",
  "user_agent": "Mozilla/5.0 ...", "ip": "10.0.0.1", "country": "FR",
  "created_at": "...", "last_seen_at": "...", "expires_at": "...",
  "legacy": false
}
```

`username` is only in the admin list, `country` only when known. `current` marks the session
of the request.

- `GET /api/v1/auth/sessions` (`sessions:view_own`): `{sessions, current_id}`, active sessions
  of the signed-in user, most recently active first.
- `DELETE /api/v1/auth/sessions/:id` (`sessions:revoke_own`): `{revoked: 1, current}`. Not one
  of the user's active sessions: `404`. Revoking the current session also clears the cookie.
- `POST /api/v1/auth/sessions/revoke-others` (`sessions:revoke_own`): `{revoked: n}`, every
  session of the user but the current one.
- `GET /api/v1/admin/sessions[?user_id=&limit=]` (`sessions:view_all`): `{sessions, total}`,
  active sessions of every user or of one, most recently active first, at most 1000.
- `DELETE /api/v1/admin/sessions/:id` (`sessions:revoke_all`): `{revoked: 1, current}`.
- `DELETE /api/v1/admin/users/:id/sessions` (`sessions:revoke_all`): `{revoked: n}`, every
  session of the user (the actor's current one is kept when the user is the actor).
- `POST /api/v1/admin/sessions/revoke-everyone` (`sessions:revoke_everyone`), body
  `{"confirm": true}` (else `400`): `{revoked: n}`.

## Events

Published on the `EventBus` as **broadcasts** for the server-side consumers (webhooks,
`EventBus.Subscribe`). They carry IP addresses, so the SSE filter drops the `session:` family:
they never reach a browser, superusers included (`sse_filter.go`, `sseTargetedPrefixes`).

- `session:created` (`core.EventSessionCreated`): a user signed in. Data: `session_id`,
  `user_id`, `username`, `device`, `browser`, `os`, `device_type`, `ip`, `country`,
  `created_at`, and `new_device`: true when none of the user's stored sessions (any state, still
  within the retention) has the same device label. A "new device sign-in" alert filters on it.
  An adopted legacy token is not a new session and publishes nothing.
- `session:revoked` (`core.EventSessionRevoked`): sessions of one user were revoked; one event
  per user and action. Data: `user_id`, `session_ids` (public IDs), `count`, `reason` (see
  above), `by_user_id` (0 when unknown).
