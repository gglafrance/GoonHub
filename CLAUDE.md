# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Project Overview

Goonhub is a self-hosted video library application with a Go backend and Nuxt 4 (Vue 3) frontend. Scenes are uploaded, processed (thumbnails, sprite sheets, VTT files generated via ffmpeg), and streamed. The frontend is embedded into the Go binary for single-binary production deployment. Features include RBAC, real-time updates via SSE, dynamic worker pool configuration, scheduled job triggers, and Meilisearch-powered full-text search.

## Development Commands

### Database & Search (PostgreSQL + Meilisearch)

```bash
# Start PostgreSQL and Meilisearch via Docker
cd docker && docker compose up -d

# Verify healthy
docker compose ps

# Connect via psql
docker exec -it goonhub-postgres psql -U goonhub -d goonhub
```

### Backend (Go)

```bash
# Run directly
GOONHUB_CONFIG=config-dev.yaml go run ./cmd/server

# Regenerate Wire dependency injection (after changing providers in wire.go)
go run github.com/google/wire/cmd/wire ./internal/wire

# Build production binary (requires frontend build first)
go build -o goonhub ./cmd/server
```

### Frontend (Nuxt 4 / Vue 3)

```bash
cd web

# Dev server on :3000 (proxies /api, /thumbnails, /sprites, /vtt to backend on :8080)
bun run dev

# Production build (output to web/dist, embedded into Go binary)
bun run build

# Linter checks
bun run lint

# Type checks (vue-tsc on the Nuxt tsconfigs, needs .nuxt: run after bun install)
bun run typecheck

# Unit tests (bun test)
bun run test
```

### Testing (Go Backend)

```bash
# Regenerate mocks (required after changing repository interfaces in internal/data/)
make mocks

# Run all tests
make test

# Run tests with race detector (critical for concurrency tests)
make test-race

# Run tests with coverage report
make test-cover

# Run specific package tests
go test -v ./internal/core/
go test -v ./internal/jobs/
go test -v ./pkg/ffmpeg/
go test -v ./internal/api/middleware/
go test -v ./internal/api/v1/handler/
```

Tests that need a service are **skipped silently** without it (`go test -v ... | grep SKIP`). To run them all, ffmpeg, ffprobe and fpcalc must be on the PATH and these variables set, each with a disposable service (never a real library):

- `GOONHUB_TEST_POSTGRES_DSN`, `GOONHUB_TEST_IMPORT_POSTGRES_DSN`, `GOONHUB_TEST_MIGRATION_POSTGRES_DSN`: an empty database. The packages share it: give one to each or use `-p 1`.
- `GOONHUB_TEST_MEILISEARCH_URL`, `GOONHUB_TEST_MEILISEARCH_KEY`
- `GOONHUB_TEST_CLICKHOUSE_HOST`, `GOONHUB_TEST_CLICKHOUSE_PASSWORD`
- `GOONHUB_TEST_QBITTORRENT_*`: see "Testing" in `docs/TORRENTS.md`

### Full Stack Development

Run the Go backend on port 8080 and Nuxt dev server on port 3000 simultaneously. The Nuxt dev server proxies API routes to the backend.

## Architecture

### Backend Structure

- `cmd/server/main.go` - Entry point, initializes via Wire DI
- `internal/wire/` - Google Wire dependency injection (run `wire ./internal/wire/` after changing providers)
- `internal/config/` - Viper-based config, loaded from YAML file or `GOONHUB_*` env vars
- `internal/api/` - Gin HTTP router, routes, middleware (CORS, auth, rate limiting, RBAC)
- `internal/api/v1/handler/` - Request handlers (scene, auth, admin, settings, SSE, job history)
- `internal/api/v1/request/` - Request DTOs (admin, auth, settings)
- `internal/api/v1/response/` - Response DTOs and envelopes (auth, pagination, error responses)
- `internal/core/` - Business logic services:
    - `scene_service.go` - Scene CRUD operations
    - `scene_processing_service.go` - Processing orchestration and queue status
    - `search_service.go` - Search orchestration using Meilisearch
    - `auth_service.go` - PASETO token management
    - `user_service.go` - User management
    - `admin_service.go` - Admin operations
    - `rbac_service.go` - Role-Based Access Control
    - `settings_service.go` - User settings management
    - `job_history_service.go` - Job history, retention, and pending job management
    - `job_status_service.go` - Aggregated job status for real-time header display
    - `job_queue_feeder.go` - DB-backed queue feeder that polls pending jobs and submits to worker pools
    - `event_bus.go` - EventBus for real-time SSE event publishing
    - `trigger_scheduler.go` - Cron-based scheduled triggers for processing phases
- `internal/data/` - GORM models and repository interfaces/implementations:
    - `scene_models.go` - Scene, SceneTag, SceneActor models
    - `models.go` - User, Role, Permission, RolePermission, RevokedToken, UserSettings
    - `job_models.go` - JobHistory (with Priority field), DLQEntry, RetryConfigRecord, job status constants (`JobStatusPending`, `JobStatusRunning`, etc.)
    - `repository.go` - Core repository interfaces (SceneRepository, UserRepository, RevokedTokenRepository, UserSettingsRepository)
    - `rbac_repository.go` - RBACRepository for roles/permissions
    - `job_history_repository.go` - JobHistoryRepository (includes `ClaimPendingJobs`, `CountPendingByPhase`, `ExistsPendingOrRunning` for DB-backed queue)
    - `pool_config_repository.go` - PoolConfigRepository (dynamic worker pool settings)
    - `processing_config_repository.go` - ProcessingConfigRepository (quality/concurrency settings)
    - `trigger_config_repository.go` - TriggerConfigRepository (cron/after_job/on_import triggers)
- `internal/infrastructure/` - Server, logging (zap), PostgreSQL persistence, Meilisearch client
- `internal/infrastructure/meilisearch/` - Meilisearch client wrapper (indexing, search, health checks)
- `internal/infrastructure/persistence/postgres/` - GORM PostgreSQL initializer with connection pooling
- `internal/infrastructure/persistence/migrator/` - golang-migrate based schema migrations (`migrations/`, embedded in the binary)
- `internal/infrastructure/clickhouse/` - ClickHouse client (fingerprint index)
- `internal/jobs/` - Worker pools, scene processing jobs (metadata, thumbnail, sprites, animated thumbnails, fingerprint, integrity) and the commit of their results
- `internal/core/processing/` - Processing pipeline: pools per phase, job submission, result handling, phase tracking
- `internal/core/matching/` - Matching of fingerprints (audio, visual, shared passages)
- `internal/streaming/` - Video streaming: limits per client, ranges, path cache, on-the-fly conversion (remux/transcode) and its cache
- `internal/playability/` - Whether a browser plays a file, and the conversion it needs
- `internal/scenethumb/` - Generated thumbnail files of the scenes
- `internal/workers/` - Server side of the remote workers (goonhub-worker): leases with fencing generations, claim/push, artifact staging and verified commit, expiry sweep, phase routing. Contract: `docs/REMOTE_WORKERS.md`
- `internal/core/message_service.go` - Messages between users and shares (conversations, read state, typing, share cards resolved per reader): `docs/MESSAGES.md`
- `internal/together/` - Goon2gether (synchronized watch lobbies): the hub holding the live lobbies (playback state, queue, history of the played items, members, chat, WebSocket clients with bounded send buffers, one tick goroutine), the roulette (`roulette*.go`: a scene drawn from the members' shared tastes, vetoes) and the custom emotes. Contract and protocol: `docs/GOON2GETHER.md`
- `internal/apperrors/` - Typed error system with domain-specific errors:
    - `errors.go` - Base AppError interface and common error types (NotFoundError, ValidationError, ConflictError, InternalError, ForbiddenError, UnauthorizedError)
    - `scene.go` - Scene-specific errors (ErrSceneNotFound, ErrInvalidFileExtension, ErrSceneDimensionsNotAvailable)
    - `auth.go` - Auth-specific errors (ErrInvalidCredentials, ErrTokenExpired, ErrInsufficientPermissions)
    - `codes.go` - Error code constants for API responses
- `internal/lifecycle/` - Lifecycle management for graceful shutdown:
    - `manager.go` - LifecycleManager with Go() for tracked goroutines and Shutdown() for coordinated cleanup
- `internal/mocks/` - Generated mock implementations for all repository interfaces (via `go.uber.org/mock`)
- `pkg/ffmpeg/` - ffmpeg wrapper for metadata extraction, thumbnails, VTT generation
- `pkg/compute/` - Computations of the phases shared by the server and the remote worker (sprites, animated thumbnails, fingerprints; `hwaccel/` = GPU detection and choice, used by the worker)
- `pkg/chromaprint/`, `pkg/dhash/`, `pkg/oshash/` - Audio, visual and file hashes
- `pkg/workerproto/` - Protocol between the server and the remote workers
- `worker/` - The remote worker (goonhub-worker), a **Go module of its own** (`worker/go.mod`): `./...` at the root does not build, vet or test it, run the commands in `worker/` too (`make test` and `make test-race` do)
- `web.go` - `embed.FS` directive embedding `web/dist` into the binary

### Frontend Structure (web/app/)

- Nuxt 4 directory structure with `app/` subdirectory
- `pages/` - Routes: index (scene grid), login, watch/[id], settings
- `components/` - Organized by feature:
    - Root: `AppHeader`, `SceneCard`, `SceneGrid`, `ScenePlayer`, `SceneUpload`, `SceneMetadata`, `UploadIndicator`, `Pagination`, `ErrorAlert`, `LoadingSpinner`
    - `header/` - `JobStatus` (real-time job indicator), `JobStatusPopup` (detailed breakdown by phase), `LayoutBar` (one header bar in three zones from the user's layout), `Entry` (one item), `NavFolder` (dropdown folder, the default one is "Manage"), `LiveSources` (starts the live badges once), `mobile/` (phones below md: `TopBar`, bottom `TabBar`, `MenuSheet`, built by `utils/mobileNav.ts`; chrome heights in the CSS variables `--app-header-h` / `--app-bottom-nav-h`, use them for sticky and fixed-bottom elements). Items and permissions in `utils/navRegistry.ts`, layout logic in `utils/navLayout.ts`: see `docs/NAVIGATION.md`
    - `settings/` - The settings pages: sections and pages in `utils/settingsTabs.ts`, shell in `settings/shell/`, row components (`Section`, `Switch`, `Choice`, `Select`, `Number`, `Range`, `Text`, `Row`), one save bar (`useDraftSetting`, `useSettingsObject`, `useSettingsForm`; no Save button inside a page), search index in `utils/settingsSearch.ts`: read `docs/SETTINGS.md` before adding a setting
    - `settings/jobs/` - `HistoryTab`, `QueueStatus`, `ActiveJobs`, `Workers`, `Processing`, `Triggers`, `Retry`, `DLQ`, `Manual`
    - `settings/` modals - `UserCreateModal`, `UserEditRoleModal`, `UserResetPasswordModal`, `UserDeleteModal`
    - `watch/` - `Details` (orchestrator), `DetailTabs`, `Jobs`, `Actors`
    - `watch/details/` - `TitleEditor`, `DescriptionEditor`, `ReleaseDateEditor`, `RatingPanel`, `InteractionsBar`, `TagManager`
    - `search/` - `SearchFilters` (orchestrator), `SearchBar`, `SearchResults`
    - `search/filters/` - `FilterSection`, `FilterTags`, `FilterActors`, `FilterDuration`, `FilterDateRange`, `FilterSelect`, `FilterLiked`, `FilterRatingRange`, `FilterJizzRange`
    - `picker/` - `PickerModal`: search picker (Videos and Markers tabs, the search page interface on its own store instance) to pick scenes or markers; see `docs/SEARCH_PICKER.md`. Search components read their store with `useSearchContext()`
    - `ui/` - Reusable `ErrorAlert`, `LoadingSpinner`
- `stores/` - Pinia stores: `auth` (sessionStorage), `scenes`, `upload`, `settings`, `search`, `jobStatus` (real-time job counts via SSE)
- `composables/` - Organized by domain:
    - `api/` - Domain-specific API composables (see API Composables section below)
    - `useApi.ts` - Unified API facade re-exporting all domain composables (backwards-compatible)
    - `useSettingsMessage`, `useFormatter`, `useThumbnailPreview`, `useSSE`, `useVttParser`
    - `useSceneRating`, `useSceneLike`, `useSceneJizzCount` - Scene interaction state
    - `useWatchTracking` - Scene player tracking
    - `useJobFormatting`, `useJobPagination`, `useJobAutoRefresh` - Job management utilities
- `types/` - TypeScript interfaces: `scene`, `auth`, `settings`, `admin`, `jobs`, `tag`
- `assets/css/main.css` - Tailwind CSS 4 entry point

### API Composables (web/app/composables/api/)

API functions are organized into domain-specific composables for better code organization:

- `useApiCore.ts` - Shared fetch helper with auth/error handling
- `useApiScenes.ts` - Scene CRUD, search, streaming, interactions, watch tracking
- `useApiSettings.ts` - User settings (player, app, tags, password)
- `useApiAdmin.ts` - Users, roles, permissions management
- `useApiJobs.ts` - Job history, pool config, processing config, triggers, retry config
- `useApiTags.ts` - Tag CRUD, scene-tag associations
- `useApiActors.ts` - Actor CRUD, associations, interactions
- `useApiPornDB.ts` - PornDB search, performers, scenes, metadata
- `useApiStorage.ts` - Storage paths, validation, scanning
- `useApiDLQ.ts` - Dead letter queue operations

For backwards compatibility, `useApi()` re-exports all functions from domain composables. New code should prefer importing domain-specific composables directly (e.g., `useApiScenes()` instead of `useApi()`).

### Key Patterns

- **DI**: Google Wire generates `wire_gen.go`; edit `wire.go` then regenerate
- **Auth**: PASETO tokens, admin user auto-created on startup, token revocation via DB
- **RBAC**: Roles and permissions managed via database, enforced by middleware
- **Scene Processing Pipeline**: Upload -> save file -> create DB record -> create pending job in DB -> JobQueueFeeder claims job -> worker pool executes -> extract metadata -> generate thumbnails (multi-resolution) -> generate sprite sheets -> generate VTT -> update DB
- **DB-Backed Job Queue**: Jobs are created with `status='pending'` in `job_history` table (non-blocking). `JobQueueFeeder` polls DB every 2 seconds, claims up to 50 pending jobs using `FOR UPDATE SKIP LOCKED`, and submits to worker pool channels (1000 capacity buffer). This pattern handles 80,000+ videos without blocking: DB acts as infinite overflow, channel acts as immediate buffer. Deduplication is enforced via unique index on `(scene_id, phase)` for active jobs. Orphaned jobs (running > 5 minutes on startup) are automatically recovered and marked failed for retry.
- **Real-Time Updates (SSE)**: EventBus publishes SceneEvents -> SSEHandler streams to connected clients via Server-Sent Events. Authenticated by the session cookie, like the API. 30-second keepalive pings. Buffered channel (50 events) prevents blocking.
- **Trigger Scheduler**: Cron-based scheduling via robfig/cron/v3. Supports trigger types: `on_import`, `after_job`, `manual`, `scheduled`. Includes cycle detection for after_job dependencies.
- **Dynamic Configuration**: Worker pool size, processing quality, and trigger schedules are stored in DB and configurable at runtime via admin API.
- **Queue Status Monitoring**: `SceneProcessingService.GetQueueStatus()` returns queued jobs per phase for frontend display.
- **Meilisearch Full-Text Search**: SearchService orchestrates search operations via Meilisearch. Meilisearch handles full-text search and attribute filtering (tags, actors, studio, duration, resolution, date). PostgreSQL handles user-specific filters (liked, rating, jizz_count) via pre-filtering scene IDs which are then passed to Meilisearch. Scenes are indexed on: upload, update, delete, tag changes, and metadata extraction completion.
- **Typed Error Handling**: Services return typed errors from `internal/apperrors/` package. Handlers use type-checking functions (`apperrors.IsNotFound()`, `apperrors.IsValidation()`) and `response.Error()` helper for consistent API error responses with proper HTTP status codes and error codes.
- **Response Envelopes**: Standardized API responses via `internal/api/v1/response/envelope.go`. Use `response.OK()`, `response.Created()`, `response.Error()` helpers. Paginated responses use `PaginatedResponse[T]` with `Pagination` metadata.
- **Lifecycle Management**: Use `lifecycle.Manager` (`internal/lifecycle/`) for tracked goroutines. Call `lifecycle.Go(name, fn)` instead of raw `go func()` to ensure graceful shutdown coordination.
- **Static Assets**: Thumbnails, sprites, VTT files served from configured directories (`processing.thumbnail_dir`, `processing.sprite_dir`, `processing.vtt_dir`). Defaults: `./data/thumbnails`, `./data/sprites`, `./data/vtt`
- **Frontend Proxy**: In dev, Vite proxies `/api`, `/thumbnails`, `/sprites`, `/vtt` to `:8080`
- **Custom Elements**: Vue compiler configured to treat `media-*`, `videojs-video`, `media-theme` as custom elements
- **Auto Imports**: Pinia stores and composables auto-imported via Nuxt config

### Configuration

Config loaded via Viper: YAML file path set by `GOONHUB_CONFIG` env var. All config keys can be overridden with `GOONHUB_` prefixed env vars (dots become underscores, e.g. `GOONHUB_SERVER_PORT`).

### Database

- **PostgreSQL 18** is the database (run via `docker/docker-compose.yml`)
- Migrations are managed by `golang-migrate` (embedded in binary, run automatically on startup)
- **IMPORTANT:** Before making any database schema changes or additions, read `docs/DATABASE.md` for the complete schema reference, naming conventions, and architectural patterns

### External Dependencies

- **ffmpeg/ffprobe** must be available on PATH for scene processing
- **PostgreSQL 18** via Docker (see `docker/` directory)
- **Meilisearch v1.33** via Docker (required for search functionality)

### Tech Stack Versions

- Go 1.24 (toolchain 1.24.12)
- Nuxt 4.2 / Vue 3.5
- Gin 1.11, GORM 1.31
- Pinia 3.0, Tailwind CSS 4.1
- video.js 8.23, media-chrome 4.17
- Meilisearch v1.33, meilisearch-go v0.27.0

## Coding Conventions

### Go Backend

- Never ignore errors; wrap with context: `fmt.Errorf("failed to do X: %w", err)`
- Use constructor injection; register new components in `internal/wire/wire.go`
- Do not hardcode values; add them to `internal/config/` structs
- Use Worker Pool pattern for concurrency (no unbounded goroutines)
- All API responses are JSON with `snake_case` keys; Go structs use PascalCase
- **Typed errors:** Return typed errors from `internal/apperrors/` instead of raw `fmt.Errorf()`. In services, wrap `gorm.ErrRecordNotFound` with `apperrors.NewNotFoundError()`. In handlers, use `apperrors.IsNotFound(err)` for type checking and `response.Error(c, err)` for consistent responses.
- **Response helpers:** Use `response.OK()`, `response.Created()`, `response.NoContent()`, `response.Error()` from `internal/api/v1/response/` instead of raw `c.JSON()` for consistent API responses.
- **Testing is mandatory:** After modifying Go backend code, always run `make test-race` to verify no regressions or data races. When adding new service methods or handlers, add corresponding tests in the same package.

### Go Testing Conventions

- Standard library `testing` only (no testify) — use `t.Fatalf`/`t.Fatal` for assertions
- Mock repository interfaces via `go.uber.org/mock` — mocks live in `internal/mocks/` and are generated with `make mocks`
- Use table-driven tests for validation boundaries (volumes, sort orders, file extensions)
- Concurrency tests must pass with `-race` flag
- Use `t.TempDir()` for file-based tests (auto-cleaned)
- Tests are same-package (white-box) for services, allowing access to unexported fields
- Use `gin.SetMode(gin.TestMode)` in handler/middleware tests
- Use `zap.NewNop()` for logger dependencies in tests
- For typed error testing: mock repos should return `gorm.ErrRecordNotFound` for not-found cases; assert with `apperrors.IsNotFound(err)`

### Vue/Nuxt Conventions

- **Component decomposition:** When a component exceeds ~150 lines, extract logical sections into sub-components under `components/<feature>/<subfeature>/`. Nuxt auto-imports them as `<FeatureSubfeatureComponent />` (e.g., `components/watch/details/TitleEditor.vue` becomes `<WatchDetailsTitleEditor />`).
- **Orchestrator pattern:** Parent components should be thin orchestrators (~100-150 lines) that handle tab state, layout, and conditional rendering. They compose sub-components and pass minimal props. Examples: `Details.vue` orchestrates editor components, `Jobs.vue` orchestrates tab content, `SearchFilters.vue` orchestrates filter components.
- **Self-sufficient components:** Each sub-component manages its own state via stores and composables. Use `defineExpose()` to expose reload methods when parent needs to trigger refresh (e.g., after metadata update).
- **Composables for shared patterns:** Extract repeated ref+logic patterns into `composables/use*.ts`. Nuxt auto-imports them. Examples:
    - `useSceneRating()` for star rating with hover states
    - `useJobFormatting()` for duration/time/status formatting
    - `useJobPagination()` for pagination with localStorage persistence
- **API composables by domain:** Use domain-specific API composables (e.g., `useApiScenes()`, `useApiTags()`) instead of the unified `useApi()` for better tree-shaking and code organization.
- **Reusable filter pattern:** For collapsible filter sections, use the `FilterSection.vue` wrapper component that handles expand/collapse state and badge display.
- **Modal pattern:** Modals receive `visible` + entity props and emit `close` + success events (`created`, `updated`, `deleted`). Modals own their form/loading state and display errors internally. Always wrap with `<Teleport to="body">`.
- **No manual imports for auto-imported APIs:** Never import `ref`, `computed`, `watch`, `onMounted` from Vue, or stores/composables — Nuxt auto-imports them. Only use explicit `import type` for TypeScript types from `~/types/`.
- **Data loading with `v-if` tabs:** Components rendered with `v-if` mount fresh each time the tab activates — use `onMounted` to load data (no watcher needed on the parent).
- **Watchers for store sync:** When form fields mirror store state, use `watch(() => store.state, syncFn)` + `onMounted(syncFn)` to keep local refs in sync.
- **Type checks must pass:** run `bun run typecheck` (vue-tsc) after frontend changes, it must pass with 0 errors. Type template refs to components with `ref<InstanceType<typeof Comp> | null>(null)` (`import type Comp from '~/components/Comp.vue'`) and what they `defineExpose()`; no `any`, `@ts-ignore` or `@ts-expect-error` to silence an error.

### Frontend Aesthetics

The UI follows a **Deep Space SaaS Aesthetic**—sophisticated, dark, and highly technical:

- **Color & Theme:** Strict **Deep Dark Mode** with deep midnight/void black backgrounds (`#050505` to `#0F0F0F`). Use subtle white borders (10-15% opacity) to define panels rather than shadows.
    - **Accents:** Sharp, glowing **Lava Red/Coral** (`#FF4D4D`) for primary highlights, active tabs, and gradients
    - **Status Colors:** Vibrant emerald green for toggle switches and "active" states
- **Layout & Structure:** Dense, information-rich layouts with clear hierarchy. Floating elements use backdrop-filter: blur() with low opacity backgrounds to create depth
- **Typography:** Technical, geometric sans-serif (Inter, Geist, SF Pro). High hierarchy: bright white headers, muted grey (60%) secondary text. Relatively small font sizes (12-14px) for information density
- **Interaction:** Immediate, subtle hover effects (lighten or 1px border glow). Snappy toggle transitions. Pill-shaped or rounded rectangle inputs with subtle inner glows
- **Texture & Depth:** Use borders and subtle gradients to separate layers. Input fields and cards should feel crisp and defined against the deep background
- Avoid: Light themes, high-brightness backgrounds, purple/blue AI gradients (stick to Red/Black/White palette), large chunky padding, flat design without depth

### Prohibited

- No emoji in log messages or code comments
- No data deletion without explicit confirmation

### Project Memories

When working on GoonHub, remember:

- Always import icons using NuxtIcon from `@nuxt/icons` (no direct SVG imports)
- After any Go backend change, run `make test-race` before considering the task complete
- When adding new repository interface methods, regenerate mocks with `make mocks`
- PASETO key must be exactly 32 bytes for v2 symmetric encryption
- Routes are gated by permission (`middleware.RequirePermission` / `RequireAnyPermission`), never by role name; see `docs/RBAC.md` for the catalog and what each permission hides. A superuser role passes every check
- Use `<UiFormattedDate :datetime=".." />` for absolute dates (follows the user date format setting; `utc` for calendar dates, `time` to add the time) and `<NuxtTime :datetime=".." relative />` for relative times. In scripts, use `useDateFormatter()` (`formatDate`, `formatDateTime`)
- API composables are in `composables/api/` - prefer domain-specific imports (e.g., `useApiScenes()`) over unified `useApi()`
- Component sub-directories follow pattern: `components/<feature>/<subfeature>/` auto-imports as `<FeatureSubfeatureComponent />`
- Use typed errors from `internal/apperrors/` - check with `apperrors.IsNotFound()`, `apperrors.IsValidation()`, etc.
- In handlers, use `response.Error(c, err)` for automatic HTTP status and error code mapping
- Never add a `Co-Authored-By` line to git commit messages
- Before any database schema change, read `docs/DATABASE.md` for schema reference and conventions
- Audit log (`docs/AUDIT_LOG.md`): mutating API requests are recorded by `middleware.Audit` from the route catalog `internal/api/audit_catalog.go` (a new route gets a generic entry; give it a catalog line and an action in `core/audit_catalog.go`), background deletions call `AuditService.Record` (non-blocking, nil-safe). Never put secrets in details; social, presence and message routes are excluded on purpose
- Discord webhooks (`docs/WEBHOOKS.md`): event catalog in `core/webhook_catalog.go` (a new type is one entry plus one source mapping line, or `WebhookService.Emit`), fed by the audit log, the event bus and hooks; the webhook URL is a secret (masked in the API, never logged nor audited)
- The header bars are laid out per account (`docs/NAVIGATION.md`): a new header item goes in both registries (`web/app/utils/navRegistry.ts` and `internal/core/nav_layout_catalog.go`, a test checks they match) with its permission; its live state is started in `header/LiveSources.vue`, not in the item
- Messages between users and shares (videos, markers, playlists, lobby invites): `core/message_*.go`, `docs/MESSAGES.md`. Private to the participants (no admin bypass), the recipient's message policy is checked at send time, share cards are resolved for the reader (never file info). The single Share dialog is `components/share/ShareModal.vue` (`ShareButton`): "Send to friends" and "Link". Reactions on messages (both chats, emoji and `:name:` emotes): `core/message_reactions.go`, `together/chat_reactions.go`, `components/chat/Reactions.vue`, `utils/reactions.ts`
- Smart playlists (kind `smart`, rules = saved search filters, resolved for the viewer by the search): `docs/SMART_PLAYLISTS.md`, `core/playlist_smart_service.go`; saved criteria are validated and mapped to the search by `core/scene_filters.go` (shared with the profile custom lists)
- Playlist page views (Player with the queue, Gallery, List, Compact; `?view=`, last view per playlist in localStorage, account default `user_settings.playlist_view`): `docs/PLAYLISTS.md` "Views", `utils/playlistView.ts`, `components/playlist/{view,player,list,gallery,hero}/`; the inline player reuses `ScenePlayer`, `usePlaylistPlayer` (`setPlaylist`, `loop`) and `usePlaylistItemPlayback`. The smart playlist cap is the admin setting `app_settings.smart_playlist_max_items` over `playlists.smart_max_items`, cut to the search max hits (`PlaylistService.SmartLimits`)
- Who sees a playlist (audiences private/friends/mutuals/followers/public, shares by name, likes, duplicate, unpublish): `docs/PLAYLISTS.md`. Every read path of playlists goes through `data.PlaylistVisibleSQL` (lists, profile block, share cards) or `PlaylistService.canView` (one playlist)
- Mini-player (`docs/MINI_PLAYER.md`, setting `user_settings.mini_player`): leaving the watch page while it plays hands the very video.js player (and the detached playback scope of `ScenePlayer`: conversion, tracking, presence, heatmap) to `stores/miniPlayer.ts` / `components/mini-player/`; a watch page of the same scene takes it back by handoff (`takeOver`). Pages that play their own video are listed in `isMiniPlayerBlockedPath` (`utils/miniPlayer.ts`): add a new one there
- Mosaic player (`docs/MOSAIC.md`): up to 9 scenes, markers or ranges at once, each tile a plain `<video>` (`useMosaicPlayback`) with its own sound, the player in `components/mosaic/Player.vue`. Hub `/mosaic` (`mosaic:use`), unsaved `/mosaic/new` with the state in the URL (`t`, `a`, `mv`, `f`, `utils/mosaic.ts`, `useMosaicUrlState`), saved `/mosaic/<uuid>` (`mosaic:save`, table `user_mosaics`, `core/mosaic_service.go`, `/api/v1/mosaics`): autosave with `expected_version` (409 `MOSAIC_VERSION_CONFLICT`), live `mosaic:changed`, merge of concurrent changes in `rebaseMosaicState` (`utils/mosaicCollections.ts`, `useMosaicServerSync`); one "Add to mosaic" menu everywhere (`components/mosaic/AddMenu.vue`, `stores/mosaics.ts`). Tiles are absolute boxes from `computeMosaicLayout` (`utils/mosaicLayout.ts`: smart = biggest smallest video from the aspect ratios, or grid; per mosaic `layout`, `l=grid` in the URL), rendered in a stable DOM order so a move never reloads a video. The source choice of the players (direct, remux, transcode, HEVC, fallbacks) is shared in `utils/playbackPlan.ts`: change it there for both `useTranscodePlayback` and the mosaic. Mosaic tiles record no view, history nor resume point
- Swipe Match (`docs/SWIPE_MATCH.md`): shared deck of scenes swiped by several users, `internal/swipe`, `data/swipe_repository.go`, `/match`. A refusal must never be told to anybody: no answer, event, count or log may differ between "refused" and "not voted yet" (non-interference test in `internal/swipe/service_integration_test.go`)
- PMV generator (`docs/PMV.md`): music videos of short excerpts cut on the beat, played in the browser (no rendered file). Beat analysis `pkg/beat` and generator `internal/pmv` are pure Go; `core/pmv_*.go` (`PMVService`), migration 151, settings in `pmv_settings`, music in `pmv.music_dir` (GoonHub data, never a media directory). Player: `utils/pmvEngine.ts` (music = clock, pool of videos, late cuts counted) with `usePmvPlayer`; editor `usePmvEditor`, `components/pmv/`
- Library map (`docs/LIBRARY_MAP.md`): `/map`, a treemap (`utils/treemap.ts`) of tags, actors, folders... under a fog that recedes with the share of scenes watched, counted by SQL aggregates in `data/library_map_repository.go` and cached per user in `core/library_map_service.go` (`OnWatched` clears it: call it from any new code that records a watch); its state is in the URL (`parseMapQuery`), expeditions play with `?queue=expedition`. A friend's exploration (privacy item `exploration`) is only ever sent as a rough level per zone, never numbers nor scenes. Settings are one JSON row (`library_map_settings`)
- Duels and tier lists: `docs/DUELS.md`, `docs/TIER_LISTS.md`; code that merges scenes, actors, studios or markers must call `mergeRankedItem` (`internal/data/duel_replay.go`)
- TV channels (`docs/TV_CHANNELS.md`, off by default): a channel is a stored schedule (`tv_programmes`), never a running stream. Pure planning in `internal/tv` (timetable, picker, schedule), service `core/tv_*.go` (settings, rules, worker, views, viewers), `data/tv_repository.go` (schedules written under a row lock with a version check), routes `/api/v1/tv` and `/api/v1/admin/tv`. Rules = saved search filters resolved with no viewer: nothing personal, no size. Client: `stores/tv.ts` (state, server clock), `composables/useTvPlayer.ts` (live position, on `useMosaicPlayback`), `utils/tv.ts`, `components/tv/`, editors in `components/tv/manage/` Live side: chat, floating reactions and viewer counts in `core/tv_live.go` (in memory, bounded; targeted SSE events `tv:*`, access checked again per event), `composables/useTvLive.ts`, `components/tv/ChatPanel.vue`
- Collaborative playlists (owner, managers, editors; invitations under the `playlist_invites` privacy item; `added_by` on the items; `items_version` with `expected_version` and `409 PLAYLIST_VERSION_CONFLICT` on reorders and bulk removals; `playlist:*` targeted SSE events): `docs/COLLABORATIVE_PLAYLISTS.md`, `core/playlist_collab_service.go`. Item changes check the role in the service (`itemsEditablePlaylist`, `playlistForEdit`), never ownership alone; smart playlists are never collaborative
- Watch later (personal queue of scenes and markers, separate from the playlists): `core/watch_later_service.go`, `data/watch_later_repository.go`, `stores/watchLater.ts`, `components/watch-later/`, play mode `?queue=watch-later` on the watch page through `usePlaylistPlayer.loadQueue`; see `docs/WATCH_LATER.md`
- Colors are themeable per account (`docs/THEMES.md`): use the tokens (`bg-void`, `bg-panel`, `text-lava`, `bg-lava/10`, `border-border`, `text-dim`...) and in CSS `var(--color-lava)` / `color-mix(in srgb, var(--color-lava) 30%, transparent)`, never hex values like `#ff4d4d` or `rgba(255, 77, 77, ...)`, or the theme and accent color will not apply
- Sessions (`docs/SESSIONS.md`): one `user_sessions` row per token (`sid` claim), validated from memory by `SessionService.Authenticate` (cache, throttled last activity, legacy tokens adopted), revoked sessions refused and their SSE streams and Goon2gether sockets closed (`SessionService.Watch`). Use `AuthService.ValidateRequest` with the request's client to validate a token; a password change or reset revokes sessions. `session:*` events are broadcast for server-side consumers only (never sent over SSE)
- Invitation links to create accounts (`core/invite_service.go`, `data/invite_repository.go`, public page `pages/invite/[code].vue`, Settings > People > Invitations): `docs/INVITES.md`. Codes stored hashed, delegation re-checked at sign-up, the redemption locks the invite row
- qBittorrent integration (Torrents, `docs/TORRENTS.md`): `pkg/torrentmeta` (parse/build .torrent, magnets; qBittorrent id = truncated v2 hash for any torrent with a v2 part), client `internal/infrastructure/qbittorrent` (fake server `qbtfake`, real one with `scripts/qbittorrent-it.sh`), runtime `core/torrent_integration.go` + `torrent_sync_worker.go`, extension points in `core/torrent_hooks.go` (hooks, inspect annotators, add modes, background tasks), `handler.TorrentRouteModule`, `utils/torrentPages.ts`, `utils/torrentTabs.ts`. Never move/delete/rename torrent data: no setLocation, autoTMM always false, explicit save paths, delete with files only with `torrents:delete_files` + confirm. qBittorrent serves its WebAPI on its main thread: every request goes through the limiter (`qbittorrent.LimitedClient`, 2 in flight, user requests marked `qbittorrent.Interactive(ctx)` first), request paths use the snapshot or short timeouts (`TorrentIntegration.FilesOf`), background work backs off with `TorrentIntegration.Busy()` / `WaitResponsive` (docs/TORRENTS.md, "Load on qBittorrent")
- Tracker index (`docs/TRACKER_INDEX.md`): drivers in `internal/infrastructure/trackers` (one package per tracker, `core.TrackerDrivers()`), every request paced by the account `Session` (interactive first), never a download while indexing, never a write on the tracker; service `core/tracker_index_*.go` (crawl per account, search on `tracker_torrents` with `searchquery`, live mode, exclusions with tombstones, signed image proxy, qBittorrent matching), handler `torrent_indexer.go`, migration 138. Secrets (passwords, cookies, proxy passwords) are write-only, never logged nor audited
- Information about a user shown to other users (profile blocks, lists, presence, activity) must go through the privacy framework (`PrivacyService.CanView` / `VisibleTo`, catalog in `core/privacy_catalog.go`, no admin bypass) and personal live events through `EventBus.PublishToUser`; see `docs/SOCIAL.md`. Presence (online, away, now watching, invisible mode) is in `core/presence_*.go` and `utils/presenceTracker.ts` (what counts as activity); add activity types as described in `docs/PRESENCE.md`
- Friends activity feed (`docs/ACTIVITY_FEED.md`): services record actions through `ActivityService` (nil-safe `SetActivity` hooks, coalesced, never failing the action), and the feed is filtered at read time (`feed` privacy item + the kind's item, permissions, content visibility in `data.ActivityRepository.ListFeed`). A new kind is one `ActivityCatalog` entry, a DB check value, a hook and its read-time condition
- Integrity check of the media files (`docs/INTEGRITY_CHECK.md`): job phase `integrity` (own pool, trigger `manual` by default, local only: not a remote worker phase), check in `pkg/integrity` (ffprobe + ffmpeg to the null muxer, READ ONLY: never modify, move or delete a file, never trash a scene), results in `scene_integrity_checks` (`data/integrity_repository.go`), `core/integrity_service.go`, Settings > Health > Corrupt files (`components/settings/health/Integrity.vue`), watch page `components/watch/IntegrityPanel.vue`; permissions `integrity:view`, `integrity:run`; the mode travels in the job's `force_target`
- Fingerprint analyses (`docs/TRACKLISTS.md`): features computed from the stored fingerprints and the ClickHouse index, never from the videos nor the duplicate groups. `core/analysis_runner.go` (queue fed by `FingerprintCommitter.OnIndexed`, library run started by an administrator only, one batch at a time), `core/matching/segments.go` (every passage of a pair), batched lookups in `clickhouse/shared_lookup.go`; tracklists in `core/segment_service.go` and `core/tracklist.go` (who uses whom, decided when reading). Settings > Tracklists, `components/settings/analysis/`
- Scene search text (`docs/SEARCH.md`): one server parser `internal/searchquery` (modes smart / words / exact, "Search in" fields, `"phrase"`, `-x`, `title:`/`file:`/`desc:`/`actor:`/`tag:`/`studio:`, `OR`) resolved by `core.ResolveTextSearch` inside `SearchService.SearchIDs` for every caller; Smart and All words in Meilisearch (`planMeili`, extra clauses as ID sets), Exact text in PostgreSQL (`data.SceneTextRepository`, pg_trgm indexes of migration 135) as an ID pre-filter; `match_type` old values (broad, strict, frequency) are mapped, never refused; the file field is never searched without `files:view_paths`. UI in `components/search/text/` (included by `SearchBar`), logic in `utils/searchText.ts`
- A user-facing feature gets a What's new entry: `internal/changelog/releases/*.yaml` (one file per release, embedded, validated by tests; ids are never renamed, `permissions` hides it from users who cannot use it). See `docs/WHATS_NEW.md`
