# Tracker index

GoonHub links the user's own accounts on private torrent trackers, indexes their torrents
locally and searches them (or, when the index of an account is off, searches the tracker live).
Part of the Torrents section (`docs/TORRENTS.md`): the page is **Torrents > Search**, the settings
**Settings > Torrents > Trackers**. Supported trackers: **gaytor.rent** and **gay-torrents.net**.

## Rules

1. **Read only.** The drivers only read pages of the trackers: no post, vote, thank, comment,
   wishlist, hide, nor any change of an account preference (gaytor.rent's `setview` is never sent).
2. **No download while indexing.** Trackers count `.torrent` downloads (gaytor.rent has a daily
   quota tied to the ratio). Only the **Add** button of a result downloads one, on a user action.
3. **Pacing.** Every request of an account goes through its pacer: the crawl waits
   `request_interval_ms` (3 s by default) between two requests; a user waiting (search, details,
   Add) goes first, 0.7 s apart, and pushes the crawl back. A `429` backs everything off
   (`Retry-After`, 30 s by default).
4. **Secrets stay server side.** Tracker user names, passwords, cookies and proxy passwords are
   write-only (`has_username`, `has_password`, `has_cookies`), never logged, never in an error message (errors never carry
   a URL), never in the audit log.
5. **Pictures are proxied, never stored.** The API gives signed addresses
   (`/api/v1/torrents/indexer/image?tr=&u=&s=`, HMAC with a key drawn at start): the proxy only
   fetches addresses the server gave out (a GET with the account cookies on any tracker page could
   change something), on the hosts of the tracker, and only answers images. Browsers cache them a
   week.
6. **Proxy or direct, never a silent fallback.** An account goes through its proxy or directly;
   when the proxy fails the request fails. A proxy an account uses cannot be deleted.

## Architecture

| Layer | Files |
|---|---|
| Drivers | `internal/infrastructure/trackers` (`Driver`, `Session`, `Pacer`, proxies, parsing helpers), `trackers/gaytor`, `trackers/gaytorrents` (fixtures in `testdata/`) |
| Storage | migration 138, `data/tracker_index_models.go`, `data/tracker_index_repository.go` |
| Service | `core/tracker_index_service.go` (accounts, proxies, exclusions, sessions), `tracker_index_crawler.go` (crawl), `tracker_index_search.go` (search, details, files, Add, images, qBittorrent matching) |
| API | `api/v1/handler/torrent_indexer.go` (a `TorrentRouteModule`) |
| Frontend | `pages/torrents/search.vue`, `components/torrents/indexer/*`, `components/settings/torrents/Trackers.vue` + `trackers/*`, `composables/api/useApiTrackerIndex.ts`, `useTrackerIndexSearch.ts`, `useTrackerIndexAdd.ts`, `utils/trackerIndex.ts` (URL state, query, error texts), `types/trackerIndex.ts` |

### Drivers

A driver (`trackers.Driver`) reads one tracker: `Info` (name, sign-in methods, categories,
notes, image hosts), `Login`, `Verify`, `List` (a page of the newest torrents, or of a search),
`Details`, `Files`, `Download`, `DetailsURL`. A new tracker is one package and one line in
`core.TrackerDrivers()`.

| | gaytor.rent | gay-torrents.net |
|---|---|---|
| Sign in | cookies + User-Agent of a signed-in browser (the login form has a Cloudflare Turnstile) | user name + password (vBulletin form; GoonHub signs in again when the session ends and saves the session cookies), or cookies |
| List | JSON search API `/api/v1/search/view?view=modern` (50 rows, keyset `cursor`, newest first) | `torrentslist.php?sort=0&order=1&page=N` (20 rows + stickies; oldest first for stable pages during the backfill, newest first for the refresh) |
| Live search | the same API with `search=` | `GT_torrents/GT_ajax_search.php?filename=` (XML, words of 4+ letters required) |
| List gives | title, category + subcategories, full description (BBCode), pictures (thumb + full), date (UTC), size (rounded), files count, seeders, leechers, snatched, freeleech, studio/starring lines | title, category, size, uploader, seeders, leechers, date, freeleech (`[FL]`/`[FFL]`) |
| Details give | tags, exact size, pictures, uploader, rating | tags, pictures, full description, info URL (IMDb...), resolution, bitrate, health |
| Files | `/api/v1/torrents/<id>/filelist` | `GT_torrents/getfiles.php?id=` |
| Download | `/download.php/<id>/<title>.torrent` (counted, quota) | `torrentdetails.php?torrentid=<id>&do=download` |

The tags of both trackers are only on the details page, read in the background (below).

## Crawl

One goroutine per enabled account whose index is on (`TrackerIndexService.Start`, restarted when
its settings or its proxy change). Each step does one thing, by priority:

1. **Refresh** every `refresh_minutes` (30): newest pages until a page brings no new torrent (40
   pages at most; the very first one reads one page). The new torrents get `details_wanted`.
2. **Details** of the wanted torrents (`details_mode` `new` or `all`).
3. **Backfill**: one page of the whole list (resumable cursor in `tracker_crawl_states`).
4. With `details_mode` `all`: details of the older torrents, newest first.
5. After `resync_days` (14; 0 = never) the backfill starts again (seeders, removals).

Stored values: a list page refreshes the figures (seeders, leechers, snatched, freeleech) and
fills the content only while the details were not read; the details win for the description,
pictures and size (exact bytes). Failures: a refused session (`signed_out`) pauses the account
for an hour and shows on the settings; other errors back off from 30 s to 30 minutes. A details
page that is gone or unreadable is marked failed (`retry_details` reads them again).

Volumes: gaytor.rent ~700,000 torrents (14,000 pages, about 12 hours at 3 s), gay-torrents.net
~190,000 (9,500 pages, about 8 hours). Details of every torrent (`all`) take weeks at 3 s: the
default `new` reads the details of the new torrents and of the torrents a user opens.

## Search

`internal/searchquery` parses the text (modes `smart` / `words` / `exact`, `"phrase"`, `-word`,
`OR`, `title:`, `tag:`, `desc:`, `studio:`, `actor:`, `file:`), `core/tracker_index_search.go`
turns it into SQL on `tracker_torrents`:

- `search_tsv` (trigger of migration 138): title (weight A), category, subcategories, tags,
  uploader, studio, starring (B), the first 4,000 characters of the description (C), config
  `simple`; `meta_text` is that middle part as plain text.
- **Smart**: every word as a prefix in `search_tsv`, or a similar word of the title (pg_trgm
  `<%`, threshold `TrackerWordSimilarity` 0.5 set per query: one wrong letter); ranked by
  `ts_rank_cd` + `word_similarity`. **All words**: whole words. **Exact**: literal substring of the
  title or `meta_text` (trigram indexes).
- `tag:x` is a tag prefix (smart) or the exact tag; `desc:` a substring of the description.
- Filters: trackers, categories (main or sub, by id or name), tags (all of) and excluded tags,
  size, added dates, minimum seeders, freeleech, hide dead; sorts relevance, added, seeders,
  leechers, size, snatched, title. The count stops at 10,000 (`capped`).

**Live** (accounts with `index_enabled` false, or `source=live`): the positive words go to the
tracker's search; filters, excluded words and exclusion rules are applied to its page; nothing
is stored. Each live tracker answers its own section with a `next` cursor.

**In qBittorrent**: every result is compared with the torrents of qBittorrent of the same
tracker host: the `.torrent` comment holding the tracker id, else the same normalized name and
the same size (exact when the details gave the bytes, else within the rounding of the list).

## Saved searches

`tracker_saved_searches` (migration 139): per user, a name and the URL query of the search page
(`q`, `mode`, filters, `sort`, `order`, `per_page`; the page and the live cursors are not saved),
100 at most, names unique per user. One may be the default (`is_default`, one per user): the page
opens with it when its URL has no query. Without a default the page hides dead torrents
(`hide_dead`, `hide_dead=0` shows them). Personal: not in the audit log.

## Wishlist

Torrents to download later, per user (`tracker_wishlist`, migration 140, 1,000 at most): a star
on the results and the details, and the page **Torrents > Wishlist** (item with its picture,
figures and qBittorrent state from the index, a note, Add, remove). The title, size and
category are copied when the torrent is added (from the index, or the tracker's details page).
A checker reads the details page of every wanted item every 6 hours (20 per 15 minutes, paced
like the crawl); a torrent the tracker deleted turns `gone` (the session is checked first: a
signed-out page is not a deletion). Webhooks (`docs/WEBHOOKS.md`): `trackers.wishlist_added`,
`trackers.wishlist_removed` (removed by its user, or deleted on the tracker). Search results and
details carry `wishlisted` and `wishlist_id` for the user asking. Personal: not in the audit
log.

## Exclusions

Rules `{tracker?, field: tag | category | keyword | uploader, value, scope}` (lower case; a
category rule also matches the subcategories; keyword = substring of the title):

- `search`: hidden from the results (index and live) unless `show_excluded`.
- `index`: also never stored: the matching torrents become tombstones (`excluded`, content
  emptied, kept so the crawl does not read them again), checked again when the details bring the
  tags. Deleting the rule revives them (their details are read again).

`dry_run: true` counts the indexed torrents a rule matches.

## Proxies

`tracker_proxies`: `socks5h` (the proxy resolves the names: no DNS request leaves without it;
recommended), `socks5`, `http`, `https`, with optional credentials. The test opens an address
echo service through the proxy and shows the exit address. Environment proxy variables are
ignored.

## Permissions

| Permission | Gives |
|---|---|
| `torrents:indexer` | Torrents > Search: search, facets, status, details, files, pictures |
| `torrents:indexer_manage` | Settings > Torrents > Trackers: accounts (secrets), proxies, exclusions, crawl control |

**Add** also needs `torrents:add`. The routes are under `/torrents` (qBittorrent integration
enabled); the settings under `/admin/torrents`.

## API

| Route | Permission | |
|---|---|---|
| `GET /torrents/indexer/search` | indexer | query below -> `{accounts, index, live, sort, text_query}` |
| `GET /torrents/indexer/facets` | indexer | `{categories: [{tracker, name, categories: [{id, name, parent}], counts: {id: n}}], tags: [{value, count}]}` |
| `GET /torrents/indexer/status` | indexer | `{accounts}` (account views; settings blanked without manage) |
| `GET /torrents/indexer/image?tr=&u=&s=` | indexer | the picture (signed address from the API) |
| `GET /torrents/indexer/torrents/:tracker/:eid?refresh=` | indexer | detail view |
| `GET /torrents/indexer/torrents/:tracker/:eid/files` | indexer | `{files: [{path, size}]}` |
| `POST /torrents/indexer/torrents/:tracker/:eid/inspect` | indexer + add | downloads the `.torrent` -> `{items}` of `POST /torrents/inspect` (open the Add dialog) |
| `GET/POST /torrents/indexer/saved-searches`, `PUT/DELETE .../saved-searches/:id` | indexer | the user's own: `{name, params: {key: [values]}, is_default}` -> `{id, name, params, is_default, updated_at}`; list `{searches}` |
| `GET/POST /torrents/indexer/wishlist`, `PATCH/DELETE .../wishlist/:id` | indexer | the user's own: POST `{tracker, external_id, note}` -> the item (already wished: the existing one), PATCH `{note}` -> `{ok}`, GET -> `{items: [{id, key, tracker, tracker_name, external_id, title, size, category_name, note, status (wanted, gone), gone_at, checked_at, created_at, details_url, torrent?, in_client?}]}` |
| `GET /admin/torrents/indexer/accounts` | manage | `{accounts}` (every supported tracker, configured or not) |
| `PUT /admin/torrents/indexer/accounts/:tracker` | manage | `{enabled, auth_kind, username?, password?, cookies?, user_agent, proxy_id, index_enabled, request_interval_ms, refresh_minutes, details_mode, resync_days}` (user name/password/cookies omitted = keep, `""` = clear) |
| `POST /admin/torrents/indexer/accounts/:tracker/test` | manage | same body (omitted secrets = stored ones) -> `{ok, error, code, account: {username, facts}, total, latency_ms}` |
| `POST /admin/torrents/indexer/accounts/:tracker/crawl` | manage | `{action: run_now \| pause \| resume \| restart_backfill \| retry_details \| purge, confirm}` |
| `GET/POST /admin/torrents/indexer/proxies`, `PUT/DELETE .../proxies/:id` | manage | `{name, scheme, host, port, username, password?}`; delete of a used proxy: 409 |
| `POST /admin/torrents/indexer/proxies/test` | manage | `{id?, scheme, host, port, username, password?}` -> `{ok, error, latency_ms, exit_ip}` |
| `GET/POST /admin/torrents/indexer/exclusions`, `DELETE .../exclusions/:id` | manage | `{tracker, field, value, scope, dry_run}` -> `{rule, matching, excluded}`; delete -> `{revived}` |

**Search query**: `q`, `mode` (smart, words, exact), `trackers` (comma separated), `source`
(`live`), `categories`, `tags`, `exclude_tags`, `size_min`, `size_max` (bytes), `added_after`,
`added_before` (`YYYY-MM-DD` or RFC 3339), `min_seeders`, `freeleech`, `hide_dead`,
`show_excluded`, `sort` (relevance, added, seeders, leechers, size, snatched, title), `order`
(asc, desc), `page`, `per_page` (100 at most), `cursor[<tracker>]` (next page of a live section).

**Torrent view**: `key` (`tracker:external_id`), `tracker`, `tracker_name`, `external_id`,
`title`, `category`, `category_name`, `subcategories`, `tags`, `tags_known`, `description` (600
characters in lists, full in the detail view), `size`, `size_exact`, `file_count`, `seeders`,
`leechers`, `snatched`, `uploader`, `added_at`, `freeleech`, `images: [{thumb, full}]` (proxied),
`extra` (`studio`, `starring`, `running time`, `info_url`, `resolution`...), `details_url`,
`source` (`index`, `live`), `has_details`, `in_client: {id, name, method}`. Detail view adds
`files`, `files_known`, `details_fetched_at`, `first_seen_at`, `last_seen_at`.

**Account view**: `tracker`, `info` (driver info: `name`, `base_url`, `auth`, `categories`,
`notes`), `configured`, `id`, the settings, `has_username`, `has_password`, `has_cookies`, `account_name`,
`status` (`ok`, `signed_out`, `error`), `last_error`, `last_check_at`, `crawl` (`running`,
`activity`, `paused`, `backfill_done`, `backfill_pages`, `remote_total`, `last_refresh_at`,
`last_refresh_new`, `next_refresh_at`, `last_error`...), `stats` (`torrents`, `with_details`,
`details_queued`, `excluded`, `newest`).

Errors of the trackers: `502 TRACKER_SIGNED_OUT | TRACKER_UNREACHABLE | TRACKER_UNEXPECTED |
TRACKER_BAD_CREDENTIALS`, `429 TRACKER_RATE_LIMITED`, `409 TRACKER_QUOTA` (download quota used
up). The `code` of a live section uses the same values (`TRACKER_CONFIG` when the account cannot
be used). A main category id (`porn` on gay-torrents.net) also matches its subcategories
(`porn/Anal`), in filters and exclusion rules. Facets list the categories of the enabled
accounts and the tags of the indexed ones.

## Getting the cookies of gaytor.rent

gaytor.rent ties a session to its browser and its connection: cookies used from another address
or with another User-Agent are refused, and the tracker then signs that session out everywhere
(the browser too). So the session of GoonHub must be its own, created through the same exit as
the account (its proxy, or direct) and used with the same User-Agent. A cookie account needs a
User-Agent (refused without it).

With the VPN proxy of the test server (`~/tracker-vpn`, its SOCKS also listens on the server's
loopback `127.0.0.1:1081`):

1. Tunnel from the PC: `ssh -N -L 1081:127.0.0.1:1081 dandan2611@tempcache`.
2. A browser profile used only for this, through the tunnel (DNS through the proxy too):
   `chrome.exe --user-data-dir="%LOCALAPPDATA%\goonhub-trackers" --proxy-server="socks5://127.0.0.1:1081"`.
   Check the exit address (Switzerland) on any "what is my IP" page.
3. Sign in on gaytor.rent there with "Keep me signed in: 1 year".
4. F12 > Network, reload a page, select the request of the page and copy the value of its
   `Cookie` request header and of its `User-Agent` header.
5. Paste both in Settings > Torrents > Trackers, Test, enable, Save. Close the profile without
   signing out (signing out ends the session of GoonHub).

## Testing

`go test ./internal/infrastructure/trackers/...` (parsers on fixtures, session, pacer, proxies),
`go test -run 'Tracker|BuildText|Exclusion|LiveFilter|ClientMatcher|ImageSignature' ./internal/core/`
(the integration test needs `GOONHUB_TEST_IMPORT_POSTGRES_DSN`: crawl with a fake driver, search,
exclusions, live mode, purge).
