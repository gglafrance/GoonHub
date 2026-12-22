# What's new

After an update, GoonHub shows each user a **What's new** window with the changes they have
not seen yet, grouped by release, and the announcements published by the administrators. The
same content stays on the **What's new** page (`/whats-new`), reachable from the header item
(a dot while something is unread), the mobile Menu sheet and the command palette.

## Adding an entry (developers)

The changelog lives in the repository, next to the code it describes:
`internal/changelog/releases/*.yaml`, **one file per release**, embedded in the binary
(`go:embed`). To announce a feature, add an entry to the release that ships it, or create the
release file:

```yaml
# internal/changelog/releases/2026-12-15-better-search.yaml
id: 2026-12-better-search          # unique, lowercase letters, digits and dashes
date: 2026-12-15                   # YYYY-MM-DD, the day the release ships (see below)
title: Better search               # shown above the entries
entries:
  - id: search-synonyms            # unique across ALL releases, never renamed
    category: new                  # new (default), improved or fixed
    title: Search understands synonyms
    icon: heroicons:magnifying-glass  # optional: a Heroicons name, the category icon otherwise
    description: >-
      Searching for **car** also finds scenes tagged *vehicle*. Short text: bold, italic,
      `code`, [links](/search) and "- " lists are rendered, HTML is shown as text.
    link: /search                  # optional: an app path, opened by a button
    link_label: Open Search        # required with link
    permissions: [scenes:view]     # optional: shown only to users holding one of them
```

Rules (checked by `go test ./internal/changelog/` and at startup, which refuses an invalid
changelog):

- Ids: `^[a-z0-9][a-z0-9-]*$`, at most 64 characters. Entry ids are unique across every
  release: the read state of the users is stored by entry id, so **never rename nor reuse an
  id** (a renamed entry shows up as unread again).
- `title` at most 100 characters, `description` at most 600, `link_label` at most 40. No
  control characters (line breaks allowed in the description).
- `icon` (optional) is a Heroicons name (`heroicons:play-circle`, see https://heroicons.com),
  shown in the entry's tile; without it the entry gets the icon of its category. Pick one that
  says what the feature is about: every entry of a release with the same icon reads as a list.
- `link` is an app path (`/playlists`, `/settings?tab=app`): no external URL.
- `permissions`: catalog names (`internal/core/rbac_catalog.go`; a test checks that each one
  exists). Use them for the features a user cannot use (admin tools, features behind a
  permission). An entry without permissions is shown to everyone.
- Unknown keys are refused (a typo like `descrption` fails the test).
- Keep the text short and user facing: what the user can do now, not how it was built.

Releases are listed newest first (by `date`, then `id`). Several branches can add entries to
the same release file; when two branches create a release on the same day, give them different
ids.

### Which `date` to use

An entry is **unread** for a user when its release date is after the day the user's account
was created and the user has not read it yet. So:

- use the day the release ships (or will ship); a date later than the deploy also works;
- an entry added to an older release, or a release dated before an account was created, is
  never unread for that account: it is only listed on the page.

### History releases

A release with `history: true` was written after the fact: its entries are listed on the page
but **never** count as unread and never open the window, whatever the account age. The first
release of the feature (`2026-11-30-late-november.yaml`) is one: it describes the features
shipped before What's new existed (performance pass, mobile navigation, header layout,
alternative titles, copies fast sort, trash auto-purge, ambient glow toggle, fullscreen seek bar,
stable random sort, short image track fix), so that existing users only get the entries of the
batch that introduced What's new (`2026-12-01-playlists-and-personalization.yaml`) in the window
on the first deploy. Nothing to run: no migration inserts any read state.

## Read state and the window

- Read state: table `whats_new_reads` (`user_id`, `item_key`: an entry id or
  `announcement:<id>`). Only unread items the user may see are stored when they are read.
- Never unread: entries of releases dated on or before the account's creation day, history
  releases, announcements published before the account was created. A brand-new account sees
  nothing in the window; it starts with the next release.
- The window opens once per app load when something is unread and the user's setting
  `whats_new_auto_open` (Settings > Browsing > General, also a toggle in the window and on the page)
  is on; off, only the dot shows. It lists the unread announcements, then the unread entries
  grouped by release. Closing it (Got it, X, Esc, backdrop, a link, See all) marks what it showed
  as read.
- The page lists everything the user may see (history releases too). What was unread keeps its
  dot during the visit and is marked read when the page opens.
- Read on one tab or device: the personal SSE event `settings:whats_new` (data `{unread}`)
  updates the dot everywhere else.

## Announcements

Users holding `announcements:publish` publish announcements from **Settings > Community > Announcements**:
a title (1 to 120 characters, one line) and a text (at most 5000 characters) with the same
markdown subset (`web/app/utils/miniMarkdown.ts`: HTML is escaped first, only relative app links
and http(s) links are kept). The server refuses control characters and bidirectional overrides
and stores the text as typed; it is never served as HTML. An announcement is shown to every user
(newest 50 in the window and page), unread for everyone but its author. Editing does not make it
unread again; deleting it removes its read state.

Every publish, edit or delete broadcasts `whats_new:announcements` (no data): the clients reload
their unread count and an open page or Settings tab reloads.

## Permissions

| Permission | Gives | Default grant |
|---|---|---|
| `announcements:publish` | Publish announcements, edit and delete one's own (Settings > Community > Announcements) | none (superusers) |
| `announcements:manage` | Edit and delete every announcement (also opens Settings > Community > Announcements, without the form) | none (superusers) |

Reading What's new only needs a signed-in user. Changelog entries are filtered by their
`permissions` on the server; the payload never contains the permission names.

## API

All routes need a signed-in user.

- `GET /api/v1/whats-new`: `{unread, auto_open, releases: [{id, date, title, history, entries:
  [{id, category, title, description, link?, link_label?, unread}]}], announcements: [{id, key,
  title, body, author, created_at, updated_at, unread, can_edit}]}`. Newest first; releases
  without a visible entry are left out.
- `GET /api/v1/whats-new/status`: `{unread, auto_open}` (the header dot and the startup check).
- `POST /api/v1/whats-new/read`: `{keys: [...]}` (at most 200; unknown keys, items already read
  and items the user may not see are ignored) or `{all: true}`. Answers `{unread, auto_open}`.
  `400` without keys nor all.
- `GET /api/v1/announcements` (`announcements:publish` or `announcements:manage`):
  `{announcements: [...]}`, newest 200, with `can_edit`.
- `POST /api/v1/announcements` (`announcements:publish`): `{title, body}`, answers `201` with the
  announcement. `400` on an invalid title or body.
- `PUT /api/v1/announcements/:id` (`announcements:publish` or `announcements:manage`):
  `{title, body}`. `403` on someone else's announcement without `announcements:manage`, `404`
  unknown.
- `DELETE /api/v1/announcements/:id`: same rights, `204`.

## Code

- Changelog: `internal/changelog/` (parse and validate, `releases/*.yaml`).
- Server: `internal/core/whats_new_service.go`, `internal/data/whats_new_repository.go`,
  `internal/api/v1/handler/whats_new.go` (on `SettingsHandler`), migration 119
  (`docs/DATABASE.md`, "What's new").
- Front: `stores/whatsNew.ts` (started by `header/LiveSources.vue`),
  `components/whats-new/` (`Modal`, `Release`, `Entry`, `Announcement`), `pages/whats-new.vue`,
  `components/header/WhatsNewButton.vue` (header item `whats_new`, `docs/NAVIGATION.md`),
  `components/settings/Announcements.vue` and `settings/announcements/Editor.vue`,
  `utils/whatsNew.ts`.
