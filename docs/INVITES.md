# Invitation links

A user with the permission creates an **invite**: a link that lets someone create an account
without an administrator. The link opens the public page `/invite/<code>`, which shows who
invites and asks for a username and a password; the new account is then signed in.

## Model

- **Code**: 32 random bytes in base64url (43 characters, 256 bits). The server stores only its
  SHA-256 (`invites.code_hash`) and its first 6 characters (`code_prefix`, shown in the lists).
  The full link is answered once, by the creation, like the worker tokens: it cannot be shown
  again (create another invite if it was lost).
- **Uses**: `max_uses` accounts (NULL = unlimited); `uses` counts the accounts created.
- **Expiry**: `expires_at` (NULL = never).
- **What it gives**: one role (users have exactly one role, `docs/RBAC.md`) and optional
  permission overrides (`allow` / `deny` per permission, applied as the new user's overrides).
- **Preset username** (optional, single-use invites only): the account gets this username; the
  page shows it fixed. The user can change it later in Settings > Account.
- **Note**: private to whoever manages the invite (never shown on the public page).
- **Become friends** (`auto_friend`, on by default): the inviter and each new account become
  friends (`SocialService.BefriendOnInvite`: no request, no policy check). Only offered to
  inviters with `social:use` (forced off otherwise).
- **Status** (computed): `revoked`, `used_up`, `expired`, `invalid` (its role was deleted) or
  `active`, in that order.
- **Redemption**: `invite_redemptions` records, for each account created through an invite,
  the invite and the inviter. Deleting the invite keeps the inviter; the admin user list
  (`GET /admin/users`, `users:manage`) shows "invited by" for these accounts.

Tables: `docs/DATABASE.md`, "Invites" (migration 118).

## Permissions

| Permission | Gives | Default |
|---|---|---|
| `invites:create` | Create invites, see, revoke and delete one's own | moderator |
| `invites:manage_all` | See, revoke and delete every user's invites, with the accounts created | none (admins) |
| `invites:grant_roles` | Choose the role an invite gives (otherwise `invites.default_role`) | none (admins) |
| `invites:grant_permissions` | Add permission overrides to an invite | none (admins) |
| `invites:bypass_limits` | Ignore `invites.max_uses`, `invites.max_expiry`, `invites.max_active_per_user` | none (admins) |

Admins (superuser role) have all of them. Moderators can invite people with the default role
(`user`), within the limits. Regular users cannot invite: to let a user invite friends, allow
`invites:create` on their account (Settings > People > Permissions) or on a role.

**Delegation** (`docs/RBAC.md`): an inviter only gives what they could assign themselves. The
role must be within the inviter's permissions (`RBACService.CheckAssignableRole`, the superuser
role only by a superuser), and an `allow` override only for a permission the inviter holds
(`deny` is always possible). For example a moderator cannot invite with the default role `user`
if `user` grants a permission the moderator lacks. These rules are checked at creation **and
again at sign-up** with the inviter's current access: an invite stops working (`INVITE_INVALID`,
`410`) when its creator lost `invites:create`, lost a permission the role or an override
gives, or was deleted (their invites are deleted with them).

## Configuration (`invites.*`)

| Key | Default | Meaning |
|---|---|---|
| `enabled` | `true` | `false`: no invite can be created nor used (`INVITES_DISABLED`); the panel says so |
| `default_role` | `user` | Role of an invite that does not choose one |
| `default_expiry` | `168h` | Expiry proposed by the create form (`0` = never) |
| `max_expiry` | `720h` | Longest expiry without `invites:bypass_limits` (`0` = no limit, "never" allowed) |
| `max_uses` | `25` | Most uses of one invite without `invites:bypass_limits` (`0` = no limit, "unlimited" allowed) |
| `max_active_per_user` | `20` | Usable invites a user can have at once without `invites:bypass_limits` (`0` = no limit) |
| `rate_per_minute` | `10` | Requests per minute and IP on the public invite routes |
| `rate_burst` | `5` | Requests at once before the rate applies |

Every key can be set with `GOONHUB_INVITES_<KEY>` (e.g. `GOONHUB_INVITES_ENABLED=false`).

Hard limits, whatever the permissions: 1 to 1,000,000 uses, an expiry between one minute and
ten years, a note of 200 characters.

## API

Management (signed in; `invites:create` or `invites:manage_all`):

- `GET /api/v1/invites/options`: what the user may do: `{enabled, can_create, can_manage_all,
  can_grant_roles, can_grant_permissions, bypass_limits, can_auto_friend, default_role, roles:
  [{name, description}], permissions: [{name, group, description, can_allow}],
  default_expiry_seconds, max_expiry_seconds, max_uses, max_active_per_user, active_count}`.
  `roles` are those the user may give (only the default role without `invites:grant_roles`);
  `permissions` is empty without `invites:grant_permissions`.
- `GET /api/v1/invites?scope=mine|all&page&limit`: `{invites, total, page, limit}`, most recent
  first. `all` needs `invites:manage_all` (`403`). An invite: `{id, code_prefix, created_by:
  {id, username}, role, permissions: [{permission, effect}], max_uses, uses, expires_at, note,
  username, auto_friend, revoked_at, revoked_by: {id, username} | null, created_at, status,
  accounts: [{user_id, username, created_at}]}`. Never the code nor its hash.
- `POST /api/v1/invites` (`invites:create`): `{role, permissions, max_uses, expires_in, note,
  username, auto_friend}`. `role` `""` = default role; `max_uses` `null` = unlimited;
  `expires_in` in seconds, `null` = never; `auto_friend` `null` = true. Answers `201 {invite,
  code}` (the only time the code is given). Refusals: `INVITES_DISABLED` (`403`), delegation
  or missing permission (`403`), limits and validation (`400`), preset username taken
  (`USERNAME_TAKEN`, `409`), too many usable invites (`TOO_MANY_INVITES`, `409`).
- `POST /api/v1/invites/:id/revoke`: revokes (idempotent); the accounts created stay.
- `DELETE /api/v1/invites/:id`: deletes; the accounts keep who invited them.

  Both act on one's own invites (with `invites:create`) or on any (`invites:manage_all`);
  someone else's invite answers `404`.

Public (no session, rate limited per IP with `IPRateLimiter`, `429` beyond, `Cache-Control:
no-store`):

- `GET /api/v1/invite-links/:code`: `{inviter: {username, display_name}, username,
  expires_at, auto_friend, password_policy: {min_length, max_length, requires_upper,
  requires_lower, requires_digit}, username_min_length, username_max_length}`.
- `POST /api/v1/invite-links/:code/accept`: `{username, password}` (the username is ignored
  when the invite presets one). Creates the account, sets the session cookie like a login and
  answers `201 {user: {id, username, role}}`.

Errors of both (field `code`): `INVITE_INVALID` (`404` unknown or malformed code, `410` role
deleted or creator no longer allowed), `INVITE_EXPIRED`, `INVITE_USED_UP`, `INVITE_REVOKED`
(`410`), `INVITES_DISABLED` (`403`); for the sign-up also `USERNAME_TAKEN` (`409`) and
`VALIDATION_ERROR` (`400`: username of 3 to 64 letters, digits, `.`, `-`, `_`; the password
policy of `core.ValidatePassword`: 12 to 128 characters with an uppercase letter, a lowercase
letter and a digit).

### Enumeration and abuse

- Codes have 256 bits of entropy and are checked for shape before any database lookup; the
  rate limit applies to every public request.
- The public routes never tell whether an account exists, except the one thing a sign-up
  must: the chosen username is taken (`USERNAME_TAKEN`), which needs a usable invite and is
  rate limited.
- The preview gives only the inviter's username and display name (no avatar, no role, no note).
- An inviter setting a preset username learns whether it is taken (`409`); inviters are signed-in
  users who can already list the users (`/social/users`).

### Concurrency

The redemption locks the invite row in the transaction that creates the account
(`InviteRepository.Redeem`): two sign-ups on the last use are serialized and the second gets
`INVITE_USED_UP`. A refused sign-up (taken username...) consumes no use. The table also refuses
`uses > max_uses` (CHECK).

## Live event

`invite:redeemed` (`core.EventInviteRedeemed`), published when an account is created through an
invite, data `{invite_id, user_id, username, role, inviter_id, inviter_username}`:

- broadcast on the `EventBus`: SSE sends it to users with `invites:manage_all` (allowlist in
  `sse_filter.go`), and bus consumers (for example webhooks) receive it;
- sent to the inviter (`PublishToUser`) when they lack `invites:manage_all`.

The Invites panel reloads its list on it.

## UI

- Public page `web/app/pages/invite/[code].vue` (no auth middleware, like `/login`), form in
  `components/invite/SignupForm.vue` (live password checklist, preset username fixed). A signed-in
  visitor is warned that the new account replaces their session. Error states: expired, used
  up, revoked, invalid, disabled, too many attempts.
- Settings > People > **Invites** (`components/settings/users/InvitesPanel.vue`): shown with
  `invites:create` or `invites:manage_all` (the Users tab opens for them; the users and roles
  panels keep their own permissions). Mine / Everyone switch for managers, status, uses,
  expiry, role, overrides, note, creator, the accounts created, revoke and delete. The create
  form (`InviteCreateModal.vue`) only offers what `GET /invites/options` allows; the link is
  shown once with a Copy button (`useClipboard`, manual fallback on plain http)
  (`InviteLinkModal.vue`).
- The admin user list shows "invited by" under the username.
- Helpers and their tests: `web/app/utils/invites.ts`, `web/tests/invites.test.ts`.

The invite link uses the address of the page where it was created (`window.location.origin`):
create invites from the address the invitees will use. The separate share server
(`sharing.port`) does not serve the invite routes.
