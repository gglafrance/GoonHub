//go:build wireinject
// +build wireinject

package wire

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"goonhub/internal/api"
	"goonhub/internal/api/middleware"
	"goonhub/internal/api/v1/handler"
	"goonhub/internal/changelog"
	"goonhub/internal/config"
	"goonhub/internal/core"
	"goonhub/internal/data"
	chClient "goonhub/internal/infrastructure/clickhouse"
	"goonhub/internal/infrastructure/logging"
	"goonhub/internal/infrastructure/meilisearch"
	"goonhub/internal/infrastructure/persistence/postgres"
	"goonhub/internal/infrastructure/qbittorrent"
	"goonhub/internal/infrastructure/server"
	"goonhub/internal/jobs"
	"goonhub/internal/streaming"
	"goonhub/internal/swipe"
	"goonhub/internal/together"
	"goonhub/internal/workers"
	"goonhub/pkg/ffmpeg"
	"goonhub/pkg/integrity"

	"github.com/gin-gonic/gin"
	"github.com/google/wire"
	"golang.org/x/time/rate"
	"gorm.io/gorm"
)

// InitializeServer creates a fully wired server instance
func InitializeServer(cfgPath string) (*server.Server, error) {
	wire.Build(
		// ============================================================
		// CONFIGURATION & INFRASTRUCTURE
		// ============================================================
		config.Load,
		logging.New,
		postgres.NewDB,

		// ============================================================
		// DATA LAYER - REPOSITORIES
		// ============================================================

		// User & Auth Repositories
		provideUserRepository,
		provideRevokedTokenRepository,
		provideSessionRepository,
		provideUserSettingsRepository,
		provideRoleRepository,
		providePermissionRepository,

		// Scene Repositories
		provideSceneRepository,
		provideTagRepository,
		provideActorRepository,
		provideStudioRepository,
		provideInteractionRepository,
		provideActorInteractionRepository,
		provideStudioInteractionRepository,
		provideWatchHistoryRepository,
		provideReplayHeatmapRepository,

		// Job & Processing Repositories
		provideJobHistoryRepository,
		providePoolConfigRepository,
		provideJobScheduleRepository,
		provideProcessingConfigRepository,
		provideTriggerConfigRepository,
		provideDLQRepository,
		provideRetryConfigRepository,
		provideScenePhaseFailureRepository,

		// Storage & Scan Repositories
		provideStoragePathRepository,
		provideScanHistoryRepository,
		provideSceneCopyRepository,
		provideSceneTextRepository,
		provideExplorerRepository,

		// Search Config Repository
		provideSearchConfigRepository,

		// App Settings Repository
		provideAppSettingsRepository,

		// Saved Search Repository
		provideSavedSearchRepository,

		// Marker Repository
		provideMarkerRepository,
		provideMarkerLabelRepository,

		// Playlist Repository
		providePlaylistRepository,

		// Share Link Repository
		provideShareLinkRepository,

		// Duplication Repositories
		provideDuplicateGroupRepository,
		provideDuplicationConfigRepository,

		// Library Health Repository
		provideLibraryHealthRepository,
		provideIntegrityRepository,
		data.NewFingerprintAnalysisRepository,
		data.NewSegmentRepository,

		// Import Repository
		provideImportRepository,

		// Social Repositories
		provideSocialRepository,
		provideProfileRepository,
		providePrivacyRepository,
		providePresenceRepository,
		provideNavLayoutRepository,
		provideWhatsNewRepository,
		provideInstanceAppearanceRepository,
		provideMessageRepository,
		provideWatchLaterRepository,
		provideMosaicRepository,
		provideSwipeRepository,
		providePMVRepository,
		provideLibraryMapRepository,
		provideDuelRepository,
		provideTierListRepository,
		provideTVRepository,
		provideActivityRepository,

		// Audit Log Repository
		provideAuditRepository,
		provideWebhookRepository,

		// Remote Worker Repositories
		provideWorkerRepository,
		provideJobLeaseRepository,

		// Goon2gether Repositories
		provideLobbyRepository,
		provideEmoteRepository,
		provideRouletteRepository,

		// ============================================================
		// EXTERNAL SERVICES
		// ============================================================
		provideClickHouseClient,
		provideMeilisearchClient,

		// ============================================================
		// CORE SERVICES
		// ============================================================

		// Event Bus (used by many services)
		provideEventBus,

		// Audit log (docs/AUDIT_LOG.md) and Discord webhooks (docs/WEBHOOKS.md)
		provideAuditService,
		provideWebhookService,

		// Auth & User Services
		provideSessionService,
		provideAuthService,
		provideUserService,
		provideSettingsService,
		provideNavLayoutService,
		provideChangelog,
		provideWhatsNewService,
		provideAppearanceService,
		provideRBACService,
		provideAdminService,

		// Scene & Content Services
		provideSceneService,
		provideTagService,
		provideActorService,
		provideStudioService,
		provideInteractionService,
		provideActorInteractionService,
		provideStudioInteractionService,
		provideSearchService,
		provideWatchHistoryService,
		provideReplayHeatmapService,
		provideRelatedScenesService,

		// Processing & Job Services
		provideSceneProcessingService,
		provideJobHistoryService,
		provideJobStatusService,
		provideJobSchedulingService,
		provideJobQueueFeeder,
		provideTriggerScheduler,
		provideRetryScheduler,
		provideDLQService,
		provideSceneFailureService,

		// Storage & Scan Services
		provideStoragePathService,
		provideMediaFileGuard,
		provideScanService,
		provideSceneCopyService,
		provideExplorerService,

		// External API Services
		providePornDBService,

		// Saved Search Service
		provideSavedSearchService,

		// Homepage Service
		provideHomepageService,

		// Marker Service
		provideMarkerService,

		// Playlist Service
		providePlaylistService,

		// Share Service
		provideShareService,

		// Duplication Services
		provideMatchingService,
		provideSceneFingerprintIndex,
		provideDuplicateService,

		// Library Health Service
		provideLibraryHealthService,
		provideIntegrityService,
		provideSegmentService,

		// Import Service
		provideImportService,

		// Streaming Manager
		provideStreamManager,
		provideTranscoder,

		// Social Services
		providePrivacyService,
		provideSocialService,
		provideProfileService,
		providePresenceService,
		provideLobbyInvites,
		provideMessageService,
		provideWatchLaterService,
		provideMosaicService,
		providePMVService,
		provideLibraryMapService,
		provideRankedPools,
		provideDuelService,
		provideTierListService,
		provideTVService,
		provideActivityService,

		// Remote Workers
		provideWorkerService,
		providePushDispatcher,

		// Goon2gether (watch lobbies, emotes)
		provideEmoteService,
		provideTogetherHub,

		// Swipe Match (docs/SWIPE_MATCH.md)
		provideSwipeService,

		// ============================================================
		// API LAYER - MIDDLEWARE
		// ============================================================
		provideRateLimiter,
		provideOGMiddleware,

		// ============================================================
		// API LAYER - HANDLERS
		// ============================================================

		// Auth & User Handlers
		provideAuthHandler,
		provideAdminHandler,
		provideSettingsHandler,

		// Scene & Content Handlers
		provideSceneHandler,
		provideTagHandler,
		provideActorHandler,
		provideStudioHandler,
		provideInteractionHandler,
		provideActorInteractionHandler,
		provideStudioInteractionHandler,
		provideSearchHandler,
		provideWatchHistoryHandler,

		// Job & Processing Handlers
		provideJobHandler,
		providePoolConfigHandler,
		provideProcessingConfigHandler,
		provideTriggerConfigHandler,
		provideDLQHandler,
		provideRetryConfigHandler,

		// Real-time & Storage Handlers
		provideSSEHandler,
		provideStoragePathHandler,
		provideScanHandler,
		provideExplorerHandler,

		// External API Handlers
		providePornDBHandler,

		// Saved Search Handler
		provideSavedSearchHandler,

		// Homepage Handler
		provideHomepageHandler,

		// Marker Handler
		provideMarkerHandler,

		// Playlist Handler
		providePlaylistHandler,

		// Import Handler
		provideImportHandler,

		// Stream Stats Handler
		provideStreamStatsHandler,

		// Share Handler
		provideShareHandler,

		// Duplicate Handler
		provideDuplicateHandler,

		// Library Health Handler
		provideLibraryHealthHandler,
		provideIntegrityHandler,
		handler.NewTracklistHandler,

		// Remote Worker Handler
		provideWorkerHandler,

		// Goon2gether Handler
		provideTogetherHandler,
		// Social Handler
		provideSocialHandler,
		provideProfileHandler,
		providePresenceHandler,
		provideMessageHandler,
		provideWatchLaterHandler,
		provideFeedHandler,
		provideMosaicHandler,
		provideSwipeHandler,
		providePMVHandler,
		provideLibraryMapHandler,
		provideDuelHandler,
		provideTierListHandler,
		provideTVHandler,
		provideInviteRepository,
		provideInviteService,
		provideInviteHandler,

		// qBittorrent integration (docs/TORRENTS.md)
		provideQBittorrentSettingsRepository,
		provideTorrentRepository,
		provideQBittorrentFactory,
		provideTorrentHooks,
		provideTorrentIntegration,
		provideTorrentService,
		provideTorrentAddService,
		provideTorrentSettingsService,
		provideTorrentClientSettingsService,
		provideTorrentLinkRepository,
		provideTorrentSceneEditor,
		provideTorrentLinkService,
		provideTorrentLinkHandler,
		provideTorrentSeedRepository,
		provideTorrentRSSFollowRepository,
		provideTorrentSeedService,
		provideTorrentRSSService,
		provideTorrentSeedHandler,
		provideTorrentRSSHandler,
		// Tracker index (docs/TRACKER_INDEX.md)
		provideTrackerIndexRepository,
		provideTrackerIndexService,
		provideTorrentIndexerHandler,
		provideTorrentPreviewService,
		provideTorrentPreviewHandler,
		provideTorrentRouteModules,
		provideTorrentHandler,
		// qBittorrent ops feature (health, bulk, disk guard, throttling, notifications)
		provideTorrentOpsRepository,
		provideTorrentOpsSettingsService,
		provideTorrentDiskService,
		provideTorrentThrottleService,
		provideTorrentNotifyService,
		provideTorrentHealthService,
		provideTorrentBulkService,
		provideTorrentOpsHandler,
		// Audit Log Handler and router extras
		provideAuditHandler,
		provideWebhookHandler,
		provideRouterExtras,

		// ============================================================
		// ROUTER & SERVER
		// ============================================================
		provideRouter,
		provideShareServer,
		provideServer,
		provideTrashCleanupWorker,
	)
	return &server.Server{}, nil
}

// ============================================================================
// DATA LAYER PROVIDERS - Repositories
// ============================================================================

// --- User & Auth Repositories ---

func provideUserRepository(db *gorm.DB) data.UserRepository {
	return data.NewUserRepository(db)
}

func provideRevokedTokenRepository(db *gorm.DB) data.RevokedTokenRepository {
	return data.NewRevokedTokenRepository(db)
}

func provideSessionRepository(db *gorm.DB) data.SessionRepository {
	return data.NewSessionRepository(db)
}

func provideUserSettingsRepository(db *gorm.DB) data.UserSettingsRepository {
	return data.NewUserSettingsRepository(db)
}

func provideRoleRepository(db *gorm.DB) data.RoleRepository {
	return data.NewRoleRepository(db)
}

func providePermissionRepository(db *gorm.DB) data.PermissionRepository {
	return data.NewPermissionRepository(db)
}

// --- Scene Repositories ---

func provideSceneRepository(db *gorm.DB) data.SceneRepository {
	return data.NewSceneRepository(db)
}

func provideTagRepository(db *gorm.DB) data.TagRepository {
	return data.NewTagRepository(db)
}

func provideActorRepository(db *gorm.DB) data.ActorRepository {
	return data.NewActorRepository(db)
}

func provideStudioRepository(db *gorm.DB) data.StudioRepository {
	return data.NewStudioRepository(db)
}

func provideInteractionRepository(db *gorm.DB) data.InteractionRepository {
	return data.NewInteractionRepository(db)
}

func provideActorInteractionRepository(db *gorm.DB) data.ActorInteractionRepository {
	return data.NewActorInteractionRepository(db)
}

func provideStudioInteractionRepository(db *gorm.DB) data.StudioInteractionRepository {
	return data.NewStudioInteractionRepository(db)
}

func provideWatchHistoryRepository(db *gorm.DB) data.WatchHistoryRepository {
	return data.NewWatchHistoryRepository(db)
}

func provideReplayHeatmapRepository(db *gorm.DB) data.ReplayHeatmapRepository {
	return data.NewReplayHeatmapRepository(db)
}

// --- Job & Processing Repositories ---

func provideJobHistoryRepository(db *gorm.DB) data.JobHistoryRepository {
	return data.NewJobHistoryRepository(db)
}

func providePoolConfigRepository(db *gorm.DB) data.PoolConfigRepository {
	return data.NewPoolConfigRepository(db)
}

func provideJobScheduleRepository(db *gorm.DB) data.JobScheduleRepository {
	return data.NewJobScheduleRepository(db)
}

func provideProcessingConfigRepository(db *gorm.DB) data.ProcessingConfigRepository {
	return data.NewProcessingConfigRepository(db)
}

func provideTriggerConfigRepository(db *gorm.DB) data.TriggerConfigRepository {
	return data.NewTriggerConfigRepository(db)
}

func provideDLQRepository(db *gorm.DB) data.DLQRepository {
	return data.NewDLQRepository(db)
}

func provideScenePhaseFailureRepository(db *gorm.DB) data.ScenePhaseFailureRepository {
	return data.NewScenePhaseFailureRepository(db)
}

func provideRetryConfigRepository(db *gorm.DB) data.RetryConfigRepository {
	return data.NewRetryConfigRepository(db)
}

// --- Storage & Scan Repositories ---

func provideStoragePathRepository(db *gorm.DB) data.StoragePathRepository {
	return data.NewStoragePathRepository(db)
}

func provideScanHistoryRepository(db *gorm.DB) data.ScanHistoryRepository {
	return data.NewScanHistoryRepository(db)
}

func provideSceneCopyRepository(db *gorm.DB) data.SceneCopyRepository {
	return data.NewSceneCopyRepository(db)
}

func provideSceneTextRepository(db *gorm.DB) data.SceneTextRepository {
	return data.NewSceneTextRepository(db)
}

func provideExplorerRepository(db *gorm.DB) data.ExplorerRepository {
	return data.NewExplorerRepository(db)
}

func provideSearchConfigRepository(db *gorm.DB) data.SearchConfigRepository {
	return data.NewSearchConfigRepository(db)
}

func provideAppSettingsRepository(db *gorm.DB) data.AppSettingsRepository {
	// Cached: read on hot paths, written only through this repository (Upsert clears it)
	return data.NewCachedAppSettingsRepository(data.NewAppSettingsRepository(db))
}

func provideSavedSearchRepository(db *gorm.DB) data.SavedSearchRepository {
	return data.NewSavedSearchRepository(db)
}

func provideMarkerRepository(db *gorm.DB) data.MarkerRepository {
	return data.NewMarkerRepository(db)
}

func provideMarkerLabelRepository(db *gorm.DB) data.MarkerLabelRepository {
	return data.NewMarkerLabelRepository(db)
}

func providePlaylistRepository(db *gorm.DB) data.PlaylistRepository {
	return data.NewPlaylistRepository(db)
}

func provideShareLinkRepository(db *gorm.DB) data.ShareLinkRepository {
	return data.NewShareLinkRepository(db)
}

// --- Social Repositories ---

func provideSocialRepository(db *gorm.DB) data.SocialRepository {
	return data.NewSocialRepository(db)
}

func providePrivacyRepository(db *gorm.DB) data.PrivacyRepository {
	return data.NewPrivacyRepository(db)
}

func provideNavLayoutRepository(db *gorm.DB) data.NavLayoutRepository {
	return data.NewNavLayoutRepository(db)
}

func provideWhatsNewRepository(db *gorm.DB) data.WhatsNewRepository {
	return data.NewWhatsNewRepository(db)
}

func provideInstanceAppearanceRepository(db *gorm.DB) data.InstanceAppearanceRepository {
	return data.NewInstanceAppearanceRepository(db)
}

func providePresenceRepository(db *gorm.DB) data.PresenceRepository {
	return data.NewPresenceRepository(db)
}

// ============================================================================
// EXTERNAL SERVICE PROVIDERS
// ============================================================================

func provideMeilisearchClient(cfg *config.Config, searchConfigRepo data.SearchConfigRepository, logger *logging.Logger) (*meilisearch.Client, error) {
	var maxTotalHits int64 = 100000
	record, err := searchConfigRepo.Get()
	if err != nil {
		logger.Warn(fmt.Sprintf("failed to read search config from DB, using default maxTotalHits: %v", err))
	} else if record != nil {
		maxTotalHits = record.MaxTotalHits
	}

	client, err := meilisearch.NewClient(
		cfg.Meilisearch.Host,
		cfg.Meilisearch.APIKey,
		cfg.Meilisearch.IndexName,
		maxTotalHits,
		logger.Logger,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to connect to meilisearch: %w", err)
	}
	client.SetIDFetchParallelism(cfg.Meilisearch.IDFetchParallelism)
	return client, nil
}

// ============================================================================
// CORE SERVICE PROVIDERS
// ============================================================================

// --- Event Bus ---

func provideEventBus(logger *logging.Logger) *core.EventBus {
	return core.NewEventBus(logger.Logger)
}

// --- Auth & User Services ---

// provideSessionService tracks one session per token (docs/SESSIONS.md).
func provideSessionService(repo data.SessionRepository, revokedRepo data.RevokedTokenRepository, userRepo data.UserRepository, rbac *core.RBACService, eventBus *core.EventBus, cfg *config.Config, logger *logging.Logger) *core.SessionService {
	sc := cfg.Auth.Sessions
	return core.NewSessionService(repo, revokedRepo, userRepo, rbac, eventBus, core.SessionConfig{
		TouchInterval:   sc.TouchInterval,
		CacheTTL:        sc.CacheTTL,
		Retention:       sc.Retention,
		CleanupInterval: sc.CleanupInterval,
		FlushInterval:   sc.FlushInterval,
		CountryHeader:   sc.CountryHeader,
	}, logger.Logger)
}

func provideAuthService(userRepo data.UserRepository, revokedRepo data.RevokedTokenRepository, sessions *core.SessionService, cfg *config.Config, logger *logging.Logger) (*core.AuthService, error) {
	svc, err := core.NewAuthService(
		userRepo, revokedRepo,
		cfg.Auth.PasetoSecret, cfg.Auth.TokenDuration,
		cfg.Auth.LockoutThreshold, cfg.Auth.LockoutDuration,
		logger.Logger,
	)
	if err != nil {
		return nil, err
	}
	svc.SetSessions(sessions)
	return svc, nil
}

func provideUserService(userRepo data.UserRepository, logger *logging.Logger) *core.UserService {
	return core.NewUserService(userRepo, logger.Logger)
}

// provideChangelog parses the What's new changelog embedded in the binary (docs/WHATS_NEW.md);
// an invalid changelog stops the startup (a test checks it before).
func provideChangelog() (*changelog.Changelog, error) {
	cl, err := changelog.Load()
	if err != nil {
		return nil, fmt.Errorf("invalid What's new changelog: %w", err)
	}
	return cl, nil
}

func provideWhatsNewService(repo data.WhatsNewRepository, settingsRepo data.UserSettingsRepository, cl *changelog.Changelog, eventBus *core.EventBus, logger *logging.Logger) *core.WhatsNewService {
	return core.NewWhatsNewService(repo, settingsRepo, cl, eventBus, logger.Logger)
}

func provideNavLayoutService(repo data.NavLayoutRepository, eventBus *core.EventBus, logger *logging.Logger) *core.NavLayoutService {
	return core.NewNavLayoutService(repo, eventBus, logger.Logger)
}

func provideAppearanceService(repo data.InstanceAppearanceRepository, eventBus *core.EventBus, logger *logging.Logger) *core.AppearanceService {
	return core.NewAppearanceService(repo, eventBus, logger.Logger)
}

func provideSettingsService(settingsRepo data.UserSettingsRepository, userRepo data.UserRepository, sessions *core.SessionService, logger *logging.Logger) *core.SettingsService {
	svc := core.NewSettingsService(settingsRepo, userRepo, logger.Logger)
	svc.SetSessions(sessions)
	return svc
}

func provideRBACService(roleRepo data.RoleRepository, permRepo data.PermissionRepository, userRepo data.UserRepository, logger *logging.Logger) *core.RBACService {
	svc, err := core.NewRBACService(roleRepo, permRepo, userRepo, logger.Logger)
	if err != nil {
		panic(err)
	}
	// Permission catalog: new permissions with their default grants (docs/RBAC.md)
	if err := svc.SyncCatalog(); err != nil {
		panic(err)
	}
	return svc
}

func provideAdminService(userRepo data.UserRepository, roleRepo data.RoleRepository, rbac *core.RBACService, sessions *core.SessionService, logger *logging.Logger) *core.AdminService {
	svc := core.NewAdminService(userRepo, roleRepo, rbac, logger.Logger)
	svc.SetSessions(sessions)
	return svc
}

// --- Scene & Content Services ---

func provideSceneService(repo data.SceneRepository, cfg *config.Config, processingService *core.SceneProcessingService, eventBus *core.EventBus, logger *logging.Logger, jobHistoryRepo data.JobHistoryRepository, dlqRepo data.DLQRepository, appSettingsRepo data.AppSettingsRepository, fingerprintIndex core.SceneFingerprintIndex, mediaGuard *core.MediaFileGuard) *core.SceneService {
	return core.NewSceneService(repo, cfg.Processing.VideoDir, cfg.Processing.MetadataDir, processingService, eventBus, logger.Logger, jobHistoryRepo, dlqRepo, appSettingsRepo, fingerprintIndex, mediaGuard)
}

func provideTagService(tagRepo data.TagRepository, sceneRepo data.SceneRepository, logger *logging.Logger) *core.TagService {
	return core.NewTagService(tagRepo, sceneRepo, logger.Logger)
}

func provideActorService(actorRepo data.ActorRepository, sceneRepo data.SceneRepository, logger *logging.Logger) *core.ActorService {
	return core.NewActorService(actorRepo, sceneRepo, logger.Logger)
}

func provideStudioService(studioRepo data.StudioRepository, sceneRepo data.SceneRepository, logger *logging.Logger) *core.StudioService {
	return core.NewStudioService(studioRepo, sceneRepo, logger.Logger)
}

func provideInteractionService(repo data.InteractionRepository, logger *logging.Logger) *core.InteractionService {
	return core.NewInteractionService(repo, logger.Logger)
}

func provideActorInteractionService(repo data.ActorInteractionRepository, logger *logging.Logger) *core.ActorInteractionService {
	return core.NewActorInteractionService(repo, logger.Logger)
}

func provideStudioInteractionService(repo data.StudioInteractionRepository, logger *logging.Logger) *core.StudioInteractionService {
	return core.NewStudioInteractionService(repo, logger.Logger)
}

func provideSearchService(meiliClient *meilisearch.Client, sceneRepo data.SceneRepository, interactionRepo data.InteractionRepository, tagRepo data.TagRepository, actorRepo data.ActorRepository, markerRepo data.MarkerRepository, sceneCopyRepo data.SceneCopyRepository, textRepo data.SceneTextRepository, logger *logging.Logger) *core.SearchService {
	svc := core.NewSearchService(meiliClient, sceneRepo, interactionRepo, tagRepo, actorRepo, markerRepo, logger.Logger)
	svc.SetAlternativeTitleSource(sceneCopyRepo)
	// the Exact text mode of the search (docs/SEARCH.md)
	svc.SetTextRepository(textRepo)
	return svc
}

func provideWatchHistoryService(repo data.WatchHistoryRepository, sceneRepo data.SceneRepository, searchService *core.SearchService, logger *logging.Logger) *core.WatchHistoryService {
	return core.NewWatchHistoryService(repo, sceneRepo, searchService, logger.Logger)
}

func provideReplayHeatmapService(repo data.ReplayHeatmapRepository, sceneRepo data.SceneRepository, settingsRepo data.UserSettingsRepository, logger *logging.Logger) *core.ReplayHeatmapService {
	return core.NewReplayHeatmapService(repo, sceneRepo, settingsRepo, logger.Logger)
}

func provideRelatedScenesService(
	sceneRepo data.SceneRepository,
	tagRepo data.TagRepository,
	actorRepo data.ActorRepository,
	studioRepo data.StudioRepository,
	actorInteractionRepo data.ActorInteractionRepository,
	studioInteractionRepo data.StudioInteractionRepository,
	watchHistoryRepo data.WatchHistoryRepository,
	logger *logging.Logger,
) *core.RelatedScenesService {
	return core.NewRelatedScenesService(sceneRepo, tagRepo, actorRepo, studioRepo, actorInteractionRepo, studioInteractionRepo, watchHistoryRepo, logger.Logger)
}

// --- Processing & Job Services ---

func provideSceneProcessingService(repo data.SceneRepository, markerService *core.MarkerService, cfg *config.Config, logger *logging.Logger, eventBus *core.EventBus, jobHistory *core.JobHistoryService, poolConfigRepo data.PoolConfigRepository, processingConfigRepo data.ProcessingConfigRepository, triggerConfigRepo data.TriggerConfigRepository, failures *core.SceneFailureService) *core.SceneProcessingService {
	svc := core.NewSceneProcessingService(repo, markerService, cfg.Processing, logger.Logger, eventBus, jobHistory, poolConfigRepo, processingConfigRepo, triggerConfigRepo, &cfg.Duplication)
	// "missing" runs skip the failing scenes; the Retry action of the Failing view queues here
	svc.SetFailingChecker(failures)
	failures.SetSubmitter(svc)
	// The pool manager has merged the DB-persisted config over the file config; hand the
	// preview settings to the marker service too, or a restart reverts them to the file defaults
	markerService.ApplyQualityConfig(svc.GetProcessingQualityConfig())
	return svc
}

func provideJobHistoryService(repo data.JobHistoryRepository, cfg *config.Config, logger *logging.Logger, failures *core.SceneFailureService) *core.JobHistoryService {
	svc := core.NewJobHistoryService(repo, cfg.Processing, logger.Logger)
	svc.SetFailureTracker(failures)
	return svc
}

func provideSceneFailureService(repo data.ScenePhaseFailureRepository, sceneRepo data.SceneRepository, cfg *config.Config, logger *logging.Logger) *core.SceneFailureService {
	return core.NewSceneFailureService(repo, sceneRepo, cfg.Processing, logger.Logger)
}

func provideJobStatusService(jobHistoryService *core.JobHistoryService, processingService *core.SceneProcessingService, logger *logging.Logger) *core.JobStatusService {
	return core.NewJobStatusService(jobHistoryService, processingService, logger.Logger)
}

func provideJobSchedulingService(repo data.JobScheduleRepository, processingService *core.SceneProcessingService, jobHistoryRepo data.JobHistoryRepository, logger *logging.Logger) *core.JobSchedulingService {
	return core.NewJobSchedulingService(repo, processingService.GetPoolManager(), jobHistoryRepo, logger.Logger)
}

func provideJobQueueFeeder(jobHistoryRepo data.JobHistoryRepository, sceneRepo data.SceneRepository, markerService *core.MarkerService, processingService *core.SceneProcessingService, dupConfigRepo data.DuplicationConfigRepository, schedulingService *core.JobSchedulingService, eventBus *core.EventBus, integrityRepo data.IntegrityRepository, cfg *config.Config, logger *logging.Logger) *core.JobQueueFeeder {
	feeder := core.NewJobQueueFeeder(jobHistoryRepo, sceneRepo, markerService, markerService, processingService.GetPoolManager(), cfg.Duplication.Enabled, dupConfigRepo, logger.Logger)
	feeder.SetScheduler(schedulingService)
	feeder.SetEventBus(eventBus)
	// Integrity check phase (docs/INTEGRITY_CHECK.md): read-only ffprobe/ffmpeg runs
	processingService.GetPoolManager().SetIntegrityConfig(cfg.Integrity)
	feeder.SetIntegrity(integrityRepo, integrity.NewChecker(ffmpeg.FFprobePath(), ffmpeg.FFMpegPath()))
	return feeder
}

func provideTriggerScheduler(triggerConfigRepo data.TriggerConfigRepository, sceneRepo data.SceneRepository, processingService *core.SceneProcessingService, logger *logging.Logger) *core.TriggerScheduler {
	return core.NewTriggerScheduler(triggerConfigRepo, sceneRepo, processingService, logger.Logger)
}

func provideRetryScheduler(jobHistoryRepo data.JobHistoryRepository, dlqRepo data.DLQRepository, retryConfigRepo data.RetryConfigRepository, sceneRepo data.SceneRepository, eventBus *core.EventBus, logger *logging.Logger, failures *core.SceneFailureService) *core.RetryScheduler {
	rs := core.NewRetryScheduler(jobHistoryRepo, dlqRepo, retryConfigRepo, sceneRepo, eventBus, logger.Logger)
	rs.SetFailingChecker(failures)
	return rs
}

func provideDLQService(dlqRepo data.DLQRepository, jobHistoryRepo data.JobHistoryRepository, sceneRepo data.SceneRepository, eventBus *core.EventBus, logger *logging.Logger) *core.DLQService {
	return core.NewDLQService(dlqRepo, jobHistoryRepo, sceneRepo, eventBus, logger.Logger)
}

// --- Storage & Scan Services ---

func provideMediaFileGuard(repo data.StoragePathRepository, logger *logging.Logger) *core.MediaFileGuard {
	return core.NewMediaFileGuard(repo, logger.Logger)
}

func provideStoragePathService(repo data.StoragePathRepository, logger *logging.Logger) *core.StoragePathService {
	return core.NewStoragePathService(repo, logger.Logger)
}

func provideSceneCopyService(copyRepo data.SceneCopyRepository, sceneRepo data.SceneRepository, storagePathService *core.StoragePathService, guard *core.MediaFileGuard, processingService *core.SceneProcessingService, searchService *core.SearchService, logger *logging.Logger) *core.SceneCopyService {
	svc := core.NewSceneCopyService(copyRepo, sceneRepo, storagePathService, guard, processingService, logger.Logger)
	if searchService != nil {
		svc.SetIndexer(searchService)
	}
	return svc
}

func provideScanService(storagePathService *core.StoragePathService, sceneRepo data.SceneRepository, sceneCopyRepo data.SceneCopyRepository, scanHistoryRepo data.ScanHistoryRepository, processingService *core.SceneProcessingService, eventBus *core.EventBus, torrents *core.TorrentIntegration, logger *logging.Logger) *core.ScanService {
	svc := core.NewScanService(storagePathService, sceneRepo, sceneCopyRepo, scanHistoryRepo, processingService, eventBus, logger.Logger)
	// files of incomplete torrent downloads never become scenes (docs/TORRENTS.md)
	svc.SetTorrentFileGuard(torrents)
	return svc
}

func provideExplorerService(explorerRepo data.ExplorerRepository, storagePathRepo data.StoragePathRepository, sceneRepo data.SceneRepository, tagRepo data.TagRepository, actorRepo data.ActorRepository, jobHistoryRepo data.JobHistoryRepository, eventBus *core.EventBus, logger *logging.Logger, cfg *config.Config, fingerprintIndex core.SceneFingerprintIndex, mediaGuard *core.MediaFileGuard) *core.ExplorerService {
	return core.NewExplorerService(explorerRepo, storagePathRepo, sceneRepo, tagRepo, actorRepo, jobHistoryRepo, eventBus, logger.Logger, cfg.Processing.MetadataDir, fingerprintIndex, mediaGuard)
}

// --- External API Services ---

func providePornDBService(cfg *config.Config, logger *logging.Logger) *core.PornDBService {
	return core.NewPornDBService(cfg.PornDB.APIKey, logger.Logger)
}

func provideSavedSearchService(repo data.SavedSearchRepository, logger *logging.Logger) *core.SavedSearchService {
	return core.NewSavedSearchService(repo, logger.Logger)
}

func provideHomepageService(
	settingsService *core.SettingsService,
	searchService *core.SearchService,
	savedSearchService *core.SavedSearchService,
	playlistService *core.PlaylistService,
	watchHistoryRepo data.WatchHistoryRepository,
	interactionRepo data.InteractionRepository,
	sceneRepo data.SceneRepository,
	tagRepo data.TagRepository,
	actorRepo data.ActorRepository,
	studioRepo data.StudioRepository,
	db *gorm.DB,
	markerRepo data.MarkerRepository,
	relatedScenesService *core.RelatedScenesService,
	jobHistoryRepo data.JobHistoryRepository,
	duplicateService *core.DuplicateService,
	storagePathRepo data.StoragePathRepository,
	libraryMap *core.LibraryMapService,
	rbacService *core.RBACService,
	tvService *core.TVService,
	logger *logging.Logger,
) *core.HomepageService {
	svc := core.NewHomepageService(
		settingsService,
		searchService,
		savedSearchService,
		playlistService,
		watchHistoryRepo,
		interactionRepo,
		sceneRepo,
		tagRepo,
		actorRepo,
		studioRepo,
		logger.Logger,
	)
	svc.SetWidgetDeps(core.HomepageWidgetDeps{
		TV:            tvService,
		DB:            db,
		Markers:       markerRepo,
		RelatedScenes: relatedScenesService,
		JobHistory:    jobHistoryRepo,
		Duplicates:    duplicateService,
		StoragePaths:  storagePathRepo,
		LibraryMap:    libraryMap,
		Permissions:   rbacService,
	})
	return svc
}

func provideMarkerService(markerRepo data.MarkerRepository, labelRepo data.MarkerLabelRepository, sceneRepo data.SceneRepository, tagRepo data.TagRepository, cfg *config.Config, logger *logging.Logger) *core.MarkerService {
	return core.NewMarkerService(markerRepo, labelRepo, sceneRepo, tagRepo, cfg, logger.Logger)
}

func providePlaylistService(repo data.PlaylistRepository, sceneRepo data.SceneRepository, tagRepo data.TagRepository, socialRepo data.SocialRepository, searchService *core.SearchService, appSettingsRepo data.AppSettingsRepository, privacyService *core.PrivacyService, rbacService *core.RBACService, eventBus *core.EventBus, cfg *config.Config, logger *logging.Logger) *core.PlaylistService {
	svc := core.NewPlaylistService(repo, sceneRepo, tagRepo, socialRepo, cfg.Playlists, logger.Logger)
	// Smart playlists are resolved by the scene search (docs/SMART_PLAYLISTS.md), up to the
	// cap of the admin settings
	svc.SetSmartSearcher(searchService)
	svc.SetAppSettings(appSettingsRepo)
	// Collaborative playlists (docs/COLLABORATIVE_PLAYLISTS.md): the invitees' privacy and
	// permissions, live events to the members
	svc.SetCollaboration(privacyService, rbacService, eventBus)
	return svc
}

// --- Share Service ---

// provideShareService creates the share links; links can share a marker range (read through
// the message repository, docs/MESSAGES.md).
func provideShareService(shareLinkRepo data.ShareLinkRepository, sceneRepo data.SceneRepository, messageRepo data.MessageRepository, cfg *config.Config, logger *logging.Logger) *core.ShareService {
	s := core.NewShareService(shareLinkRepo, sceneRepo, logger.Logger)
	s.SetMarkers(messageRepo, cfg.Playlists.MarkerDefaultDuration)
	return s
}

// --- Duplication Repositories ---

func provideDuplicateGroupRepository(db *gorm.DB) data.DuplicateGroupRepository {
	return data.NewDuplicateGroupRepository(db)
}

func provideImportRepository(db *gorm.DB) data.ImportRepository {
	return data.NewImportRepository(db)
}

func provideDuplicationConfigRepository(db *gorm.DB) data.DuplicationConfigRepository {
	return data.NewDuplicationConfigRepository(db)
}

// --- ClickHouse & Duplication Services ---

func provideClickHouseClient(cfg *config.Config, logger *logging.Logger) (*chClient.Client, error) {
	if !cfg.Duplication.Enabled {
		return nil, nil
	}
	return chClient.NewClient(cfg.ClickHouse, logger.Logger)
}

func provideMatchingService(clickhouse *chClient.Client, sceneRepo data.SceneRepository, dupGroupRepo data.DuplicateGroupRepository, dupConfigRepo data.DuplicationConfigRepository, logger *logging.Logger) *core.MatchingService {
	if clickhouse == nil {
		return nil
	}
	return core.NewMatchingService(clickhouse, sceneRepo, dupGroupRepo, dupConfigRepo, logger.Logger)
}

func provideSceneFingerprintIndex(matchingService *core.MatchingService) core.SceneFingerprintIndex {
	if matchingService == nil {
		return nil
	}
	return matchingService
}

func provideDuplicateService(dupGroupRepo data.DuplicateGroupRepository, sceneRepo data.SceneRepository, tagRepo data.TagRepository, actorRepo data.ActorRepository, markerRepo data.MarkerRepository, interactionRepo data.InteractionRepository, sceneService *core.SceneService, dupConfigRepo data.DuplicationConfigRepository, markerService *core.MarkerService, audit *core.AuditService, logger *logging.Logger) *core.DuplicateService {
	svc := core.NewDuplicateService(dupGroupRepo, sceneRepo, tagRepo, actorRepo, markerRepo, interactionRepo, sceneService, logger.Logger)
	svc.SetConfigRepo(dupConfigRepo)
	svc.SetMarkerService(markerService)
	// Scheduled deletions of resolved duplicates are recorded in the audit log
	svc.SetAuditor(audit)
	return svc
}

// --- Streaming Manager ---

func provideStreamManager(cfg *config.Config, sceneRepo data.SceneRepository, logger *logging.Logger) *streaming.Manager {
	return streaming.NewManager(&cfg.Streaming, sceneRepo, logger.Logger)
}

func provideTranscoder(cfg *config.Config, appSettingsRepo data.AppSettingsRepository, logger *logging.Logger) *streaming.Transcoder {
	transcoder := streaming.NewTranscoder(cfg.Streaming.Transcode, appSettingsRepo, logger.Logger)
	cache, err := streaming.NewTranscodeCache(cfg.Streaming.Transcode.Cache, logger.Logger)
	if err != nil {
		// Conversions still work, each one running ffmpeg as before
		logger.Error(fmt.Sprintf("transcode cache disabled: %v", err))
	} else if cache != nil {
		transcoder.SetCache(cache)
		cache.Start()
	}
	return transcoder
}

// ============================================================================
// API MIDDLEWARE PROVIDERS
// ============================================================================

func provideRateLimiter(cfg *config.Config) *middleware.IPRateLimiter {
	rl := rate.Every(time.Minute / time.Duration(cfg.Auth.LoginRateLimit))
	return middleware.NewIPRateLimiter(rl, cfg.Auth.LoginRateBurst)
}

func provideOGMiddleware(sceneRepo data.SceneRepository, actorRepo data.ActorRepository, studioRepo data.StudioRepository, playlistRepo data.PlaylistRepository, shareLinkRepo data.ShareLinkRepository, appSettingsRepo data.AppSettingsRepository, logger *logging.Logger) *middleware.OGMiddleware {
	return middleware.NewOGMiddleware(sceneRepo, actorRepo, studioRepo, playlistRepo, shareLinkRepo, appSettingsRepo, logger)
}

// ============================================================================
// API HANDLER PROVIDERS
// ============================================================================

// --- Auth & User Handlers ---

func provideAuthHandler(authService *core.AuthService, userService *core.UserService, sessions *core.SessionService, cfg *config.Config) *handler.AuthHandler {
	secureCookies := cfg.Environment == "production"
	if cfg.Server.SecureCookies != nil {
		secureCookies = *cfg.Server.SecureCookies
	}
	h := handler.NewAuthHandlerWithConfig(authService, userService, cfg.Auth.TokenDuration, secureCookies)
	h.Sessions = handler.NewSessionHandler(sessions, secureCookies)
	return h
}

func provideAdminHandler(adminService *core.AdminService, rbacService *core.RBACService, sceneService *core.SceneService, appSettingsRepo data.AppSettingsRepository, invites *core.InviteService, playlistService *core.PlaylistService, mosaicService *core.MosaicService) *handler.AdminHandler {
	h := handler.NewAdminHandler(adminService, rbacService, sceneService, appSettingsRepo)
	h.Invites = invites
	h.SmartPlaylists = playlistService
	h.Mosaics = mosaicService
	return h
}

func provideSettingsHandler(settingsService *core.SettingsService, navLayoutService *core.NavLayoutService, appearanceService *core.AppearanceService, whatsNewService *core.WhatsNewService, cfg *config.Config) *handler.SettingsHandler {
	h := handler.NewSettingsHandler(settingsService, cfg.Pagination.MaxItemsPerPage)
	h.NavLayout = navLayoutService
	h.Appearance = appearanceService
	h.WhatsNew = whatsNewService
	return h
}

// --- Scene & Content Handlers ---

func provideSceneHandler(service *core.SceneService, processingService *core.SceneProcessingService, tagService *core.TagService, searchService *core.SearchService, relatedScenesService *core.RelatedScenesService, markerService *core.MarkerService, streamManager *streaming.Manager, transcoder *streaming.Transcoder, interactionRepo data.InteractionRepository, tagRepo data.TagRepository, actorRepo data.ActorRepository, cfg *config.Config) *handler.SceneHandler {
	return handler.NewSceneHandler(service, processingService, tagService, searchService, relatedScenesService, markerService, streamManager, transcoder, interactionRepo, tagRepo, actorRepo, cfg.Pagination.MaxItemsPerPage)
}

func provideTagHandler(tagService *core.TagService) *handler.TagHandler {
	return handler.NewTagHandler(tagService)
}

func provideActorHandler(actorService *core.ActorService, cfg *config.Config) *handler.ActorHandler {
	return handler.NewActorHandler(actorService, cfg.Processing.ActorImageDir, cfg.Pagination.MaxItemsPerPage)
}

func provideStudioHandler(studioService *core.StudioService, cfg *config.Config) *handler.StudioHandler {
	return handler.NewStudioHandler(studioService, cfg.Processing.StudioLogoDir, cfg.Pagination.MaxItemsPerPage)
}

func provideInteractionHandler(service *core.InteractionService) *handler.InteractionHandler {
	return handler.NewInteractionHandler(service)
}

func provideActorInteractionHandler(service *core.ActorInteractionService, actorRepo data.ActorRepository) *handler.ActorInteractionHandler {
	return handler.NewActorInteractionHandler(service, actorRepo)
}

func provideStudioInteractionHandler(service *core.StudioInteractionService, studioRepo data.StudioRepository) *handler.StudioInteractionHandler {
	return handler.NewStudioInteractionHandler(service, studioRepo)
}

func provideSearchHandler(searchService *core.SearchService, searchConfigRepo data.SearchConfigRepository) *handler.SearchHandler {
	return handler.NewSearchHandler(searchService, searchConfigRepo)
}

func provideWatchHistoryHandler(service *core.WatchHistoryService, heatmapService *core.ReplayHeatmapService, markerService *core.MarkerService, interactionRepo data.InteractionRepository, tagRepo data.TagRepository, actorRepo data.ActorRepository, watchLater *core.WatchLaterService, libraryMap *core.LibraryMapService) *handler.WatchHistoryHandler {
	h := handler.NewWatchHistoryHandler(service, heatmapService).WithCardData(markerService, interactionRepo, tagRepo, actorRepo)
	h.WatchLater = watchLater
	h.LibraryMap = libraryMap
	return h
}

// --- Job & Processing Handlers ---

func provideJobHandler(jobHistoryService *core.JobHistoryService, processingService *core.SceneProcessingService, jobQueueFeeder *core.JobQueueFeeder, failures *core.SceneFailureService) *handler.JobHandler {
	return handler.NewJobHandler(jobHistoryService, processingService, jobQueueFeeder, failures)
}

func providePoolConfigHandler(processingService *core.SceneProcessingService, poolConfigRepo data.PoolConfigRepository, schedulingService *core.JobSchedulingService) *handler.PoolConfigHandler {
	return handler.NewPoolConfigHandler(processingService, poolConfigRepo, schedulingService)
}

func provideProcessingConfigHandler(processingService *core.SceneProcessingService, processingConfigRepo data.ProcessingConfigRepository, markerService *core.MarkerService) *handler.ProcessingConfigHandler {
	return handler.NewProcessingConfigHandler(processingService, processingConfigRepo, markerService)
}

func provideTriggerConfigHandler(triggerConfigRepo data.TriggerConfigRepository, processingService *core.SceneProcessingService, triggerScheduler *core.TriggerScheduler) *handler.TriggerConfigHandler {
	return handler.NewTriggerConfigHandler(triggerConfigRepo, processingService, triggerScheduler)
}

func provideDLQHandler(dlqService *core.DLQService) *handler.DLQHandler {
	return handler.NewDLQHandler(dlqService)
}

func provideRetryConfigHandler(retryConfigRepo data.RetryConfigRepository, retryScheduler *core.RetryScheduler) *handler.RetryConfigHandler {
	return handler.NewRetryConfigHandler(retryConfigRepo, retryScheduler)
}

// --- Real-time & Storage Handlers ---

func provideSSEHandler(eventBus *core.EventBus, authService *core.AuthService, jobStatusService *core.JobStatusService, rbacService *core.RBACService, presence *core.PresenceService, sessions *core.SessionService, logger *logging.Logger) *handler.SSEHandler {
	h := handler.NewSSEHandler(eventBus, authService, jobStatusService, rbacService, logger.Logger)
	h.SetPresence(presence)
	h.SetSessions(sessions)
	return h
}

func provideStoragePathHandler(service *core.StoragePathService) *handler.StoragePathHandler {
	return handler.NewStoragePathHandler(service)
}

func provideScanHandler(scanService *core.ScanService, copyService *core.SceneCopyService) *handler.ScanHandler {
	return handler.NewScanHandler(scanService, copyService)
}

func provideExplorerHandler(explorerService *core.ExplorerService, tagRepo data.TagRepository, actorRepo data.ActorRepository, interactionRepo data.InteractionRepository) *handler.ExplorerHandler {
	return handler.NewExplorerHandler(explorerService, tagRepo, actorRepo, interactionRepo)
}

// --- External API Handlers ---

func providePornDBHandler(pornDBService *core.PornDBService) *handler.PornDBHandler {
	return handler.NewPornDBHandler(pornDBService)
}

func provideSavedSearchHandler(service *core.SavedSearchService) *handler.SavedSearchHandler {
	return handler.NewSavedSearchHandler(service)
}

func provideHomepageHandler(homepageService *core.HomepageService) *handler.HomepageHandler {
	return handler.NewHomepageHandler(homepageService)
}

func provideMarkerHandler(markerService *core.MarkerService, labelRepo data.MarkerLabelRepository, tagRepo data.TagRepository, db *gorm.DB, cfg *config.Config, logger *logging.Logger) *handler.MarkerHandler {
	h := handler.NewMarkerHandler(markerService, cfg.Pagination.MaxItemsPerPage)
	h.SetLabelService(core.NewMarkerLabelService(labelRepo, tagRepo, logger.Logger))
	h.SetSavedFilterService(core.NewSavedMarkerFilterService(data.NewSavedMarkerFilterRepository(db), logger.Logger))
	return h
}

func providePlaylistHandler(service *core.PlaylistService, interactionRepo data.InteractionRepository, cfg *config.Config) *handler.PlaylistHandler {
	h := handler.NewPlaylistHandler(service, cfg.Pagination.MaxItemsPerPage)
	// The playlist page marks the scenes the viewer watched to the end
	h.Watched = interactionRepo
	return h
}

func provideImportService(
	importRepo data.ImportRepository,
	sceneRepo data.SceneRepository,
	tagRepo data.TagRepository,
	actorRepo data.ActorRepository,
	studioRepo data.StudioRepository,
	storagePathRepo data.StoragePathRepository,
	userRepo data.UserRepository,
	interactionRepo data.InteractionRepository,
	searchService *core.SearchService,
	logger *logging.Logger,
) *core.ImportService {
	return core.NewImportService(importRepo, sceneRepo, tagRepo, actorRepo, studioRepo, storagePathRepo, userRepo, interactionRepo, searchService, logger.Logger)
}

func provideImportHandler(service *core.ImportService, logger *logging.Logger) *handler.ImportHandler {
	return handler.NewImportHandler(service, logger.Logger)
}

func provideStreamStatsHandler(streamManager *streaming.Manager) *handler.StreamStatsHandler {
	return handler.NewStreamStatsHandler(streamManager)
}

func provideShareHandler(shareService *core.ShareService, authService *core.AuthService, streamManager *streaming.Manager, transcoder *streaming.Transcoder, rbacService *core.RBACService, cfg *config.Config) *handler.ShareHandler {
	h := handler.NewShareHandler(shareService, authService, streamManager, transcoder, cfg.Sharing.BaseURL)
	h.Access = rbacService
	return h
}

// --- Social ---

func providePrivacyService(repo data.PrivacyRepository, socialRepo data.SocialRepository, logger *logging.Logger) *core.PrivacyService {
	return core.NewPrivacyService(repo, socialRepo, logger.Logger)
}

func provideSocialService(repo data.SocialRepository, privacy *core.PrivacyService, eventBus *core.EventBus, cfg *config.Config, logger *logging.Logger) *core.SocialService {
	return core.NewSocialService(repo, privacy, eventBus, cfg.Social, logger.Logger)
}

func provideSocialHandler(social *core.SocialService, privacy *core.PrivacyService, cfg *config.Config) *handler.SocialHandler {
	return handler.NewSocialHandler(social, privacy, cfg.Pagination.MaxItemsPerPage)
}

// --- Profiles ---

func provideProfileRepository(db *gorm.DB) data.ProfileRepository {
	return data.NewProfileRepository(db)
}

func provideProfileService(repo data.ProfileRepository, socialRepo data.SocialRepository, markerRepo data.MarkerRepository, social *core.SocialService, privacy *core.PrivacyService, homepage *core.HomepageService, searchService *core.SearchService, tagRepo data.TagRepository, savedSearchRepo data.SavedSearchRepository, interactionRepo data.InteractionRepository, libraryMap *core.LibraryMapService, cfg *config.Config, tierLists *core.TierListService, logger *logging.Logger) *core.ProfileService {
	svc := core.NewProfileService(repo, socialRepo, markerRepo, social, privacy, homepage, cfg.Profiles, logger.Logger).
		WithCustomLists(searchService, tagRepo, savedSearchRepo).
		WithListFigures(interactionRepo).
		WithTierLists(tierLists)
	svc.SetLibraryMap(libraryMap)
	return svc
}

func provideProfileHandler(profiles *core.ProfileService, cfg *config.Config, markerService *core.MarkerService, interactionRepo data.InteractionRepository, tagRepo data.TagRepository, actorRepo data.ActorRepository) *handler.ProfileHandler {
	return handler.NewProfileHandler(profiles, cfg.Pagination.MaxItemsPerPage).WithCardData(markerService, interactionRepo, tagRepo, actorRepo)
}

// providePresenceService creates the presence (docs/PRESENCE.md), subscribed to the privacy
// and social changes. Its loop is started and stopped by the server.
func providePresenceService(repo data.PresenceRepository, privacy *core.PrivacyService, social *core.SocialService, sceneRepo data.SceneRepository, rbacService *core.RBACService, eventBus *core.EventBus, cfg *config.Config, logger *logging.Logger) *core.PresenceService {
	return core.NewPresenceService(repo, privacy, social, sceneRepo, rbacService, eventBus, cfg.Presence, logger.Logger)
}

func providePresenceHandler(presence *core.PresenceService) *handler.PresenceHandler {
	return handler.NewPresenceHandler(presence)
}

// --- Messages ---

func provideMessageRepository(db *gorm.DB) data.MessageRepository {
	return data.NewMessageRepository(db)
}

// provideLobbyInvites gives the messages the lobby invites of Goon2gether (nil when it is
// disabled: lobby invites are refused).
func provideLobbyInvites(cfg *config.Config, hub *together.Hub) core.LobbyInvites {
	if !cfg.Goon2gether.Enabled || hub == nil {
		return nil
	}
	return hub
}

// provideMessageService creates the messages (docs/MESSAGES.md), subscribed to the relation
// changes (whether one can still write). The server emotes of Goon2gether are accepted as
// reactions while it is enabled.
func provideMessageService(repo data.MessageRepository, socialRepo data.SocialRepository, social *core.SocialService, rbacService *core.RBACService, lobbies core.LobbyInvites, emotes *together.EmoteService, tierLists *core.TierListService, eventBus *core.EventBus, cfg *config.Config, logger *logging.Logger) *core.MessageService {
	s := core.NewMessageService(repo, socialRepo, social, rbacService, lobbies, eventBus, cfg.Messages, logger.Logger)
	s.SetTierLists(tierLists)
	if cfg.Goon2gether.Enabled && emotes != nil {
		s.SetEmotes(emotes)
	}
	return s
}

func provideMessageHandler(messages *core.MessageService, cfg *config.Config) *handler.MessageHandler {
	return handler.NewMessageHandler(messages, cfg.Pagination.MaxItemsPerPage)
}

// --- Watch later (docs/WATCH_LATER.md) ---

func provideWatchLaterRepository(db *gorm.DB) data.WatchLaterRepository {
	return data.NewWatchLaterRepository(db)
}

func provideWatchLaterService(repo data.WatchLaterRepository, sceneRepo data.SceneRepository, settingsRepo data.UserSettingsRepository, eventBus *core.EventBus, cfg *config.Config, logger *logging.Logger) *core.WatchLaterService {
	return core.NewWatchLaterService(repo, sceneRepo, settingsRepo, eventBus, cfg.WatchLater.MaxItems, logger.Logger)
}

// --- Friends activity feed (docs/ACTIVITY_FEED.md) ---

func provideActivityRepository(db *gorm.DB) data.ActivityRepository {
	return data.NewActivityRepository(db)
}

// provideActivityService creates the friends activity feed and hooks it into the services where
// the recorded actions happen: likes, ratings and O, markers, playlists, profile lists,
// friendships and follows, public lobbies. Its pushes and retention cleanup run with the server.
func provideActivityService(
	repo data.ActivityRepository,
	privacy *core.PrivacyService,
	eventBus *core.EventBus,
	cfg *config.Config,
	interactionService *core.InteractionService,
	markerService *core.MarkerService,
	playlistService *core.PlaylistService,
	socialService *core.SocialService,
	profileService *core.ProfileService,
	hub *together.Hub,
	logger *logging.Logger,
) *core.ActivityService {
	svc := core.NewActivityService(repo, privacy, eventBus, cfg.Social, logger.Logger)
	interactionService.SetActivity(svc)
	markerService.SetActivity(svc)
	playlistService.SetActivity(svc)
	socialService.SetActivity(svc)
	profileService.SetActivity(svc)
	if hub != nil {
		hub.OnPublicLobbyOpened(svc.LobbyOpened)
	}
	return svc
}

// --- Swipe Match (docs/SWIPE_MATCH.md) ---

func provideSwipeRepository(db *gorm.DB) data.SwipeRepository {
	return data.NewSwipeRepository(db)
}

// provideSwipeService creates Swipe Match and hooks it into the messages (invitation cards) and
// the relation changes (a former friend leaves the sessions). The matches fill the Goon2gether
// rooms while it is enabled.
func provideSwipeService(repo data.SwipeRepository, socialRepo data.SocialRepository, privacyService *core.PrivacyService, rbacService *core.RBACService, eventBus *core.EventBus, searchService *core.SearchService, tagRepo data.TagRepository, savedSearches *core.SavedSearchService, playlists *core.PlaylistService, tastes data.RouletteRepository, messages *core.MessageService, social *core.SocialService, hub *together.Hub, cfg *config.Config, logger *logging.Logger) *swipe.Service {
	decks := swipe.NewDeckBuilder(repo, searchService, tagRepo, savedSearches, playlists, tastes, privacyService)
	svc := swipe.NewService(repo, socialRepo, privacyService, rbacService, eventBus, decks, logger.Logger)
	svc.SetMessenger(messages)
	if cfg.Goon2gether.Enabled && hub != nil {
		svc.SetRooms(hub, cfg.Goon2gether.MaxQueueItems)
	}
	messages.SetSwipeInvites(svc)
	social.OnRelationChange(svc.RelationChanged)
	return svc
}

func provideSwipeHandler(service *swipe.Service) *handler.SwipeHandler {
	return handler.NewSwipeHandler(service)
}

// --- TV channels (docs/TV_CHANNELS.md) ---

func provideTVRepository(db *gorm.DB) data.TVRepository {
	return data.NewTVRepository(db)
}

func provideTVService(repo data.TVRepository, search *core.SearchService, tagRepo data.TagRepository, eventBus *core.EventBus, history *core.WatchHistoryService, presence *core.PresenceService, rbacService *core.RBACService, socialRepo data.SocialRepository, emotes *together.EmoteService, cfg *config.Config, logger *logging.Logger) *core.TVService {
	deps := core.TVServiceDeps{
		Repo: repo, Search: search, Tags: tagRepo, EventBus: eventBus, History: history, Presence: presence,
		Access: rbacService, Users: socialRepo, Logger: logger.Logger,
	}
	// The emotes belong to Goon2gether, as in the messages
	if cfg.Goon2gether.Enabled && emotes != nil {
		deps.Emotes = emotes
	}
	return core.NewTVService(deps)
}

func provideTVHandler(service *core.TVService) *handler.TVHandler {
	return handler.NewTVHandler(service)
}

// --- Saved mosaics (docs/MOSAIC.md) ---

func provideMosaicRepository(db *gorm.DB) data.MosaicRepository {
	return data.NewMosaicRepository(db)
}

func provideMosaicService(repo data.MosaicRepository, appSettingsRepo data.AppSettingsRepository, eventBus *core.EventBus, cfg *config.Config, logger *logging.Logger) *core.MosaicService {
	svc := core.NewMosaicService(repo, eventBus, cfg.Mosaic.MaxPerUser, logger.Logger)
	// The limit per account can be set in the admin settings
	svc.SetAppSettings(appSettingsRepo)
	return svc
}

func provideMosaicHandler(service *core.MosaicService) *handler.MosaicHandler {
	return handler.NewMosaicHandler(service)
}

// --- PMV generator (docs/PMV.md) ---

func providePMVRepository(db *gorm.DB) data.PMVRepository {
	return data.NewPMVRepository(db)
}

func providePMVService(repo data.PMVRepository, playlists *core.PlaylistService, transcoder *streaming.Transcoder, streams *streaming.Manager, cfg *config.Config, logger *logging.Logger) *core.PMVService {
	service := core.NewPMVService(repo, playlists, core.PMVOptions{
		MusicDir:       cfg.PMV.MusicDir,
		MarkerDuration: cfg.Playlists.MarkerDefaultDuration,
		Limits: core.PMVLimits{
			MaxStreams:     streams.Stats().Stream.MaxPerIP,
			MaxConversions: transcoder.Settings().MaxConcurrent,
		},
		Transcoding: transcoder.Enabled,
	}, logger.Logger)
	service.Start()
	return service
}

func providePMVHandler(service *core.PMVService) *handler.PMVHandler {
	return handler.NewPMVHandler(service)
}

// --- Library map (docs/LIBRARY_MAP.md) ---

func provideLibraryMapRepository(db *gorm.DB) data.LibraryMapRepository {
	return data.NewLibraryMapRepository(db)
}

func provideLibraryMapService(repo data.LibraryMapRepository, socialRepo data.SocialRepository, privacy *core.PrivacyService, eventBus *core.EventBus, logger *logging.Logger) *core.LibraryMapService {
	return core.NewLibraryMapService(repo, socialRepo, privacy, eventBus, logger.Logger)
}

// provideLibraryMapHandler: without Goon2gether, exploring together is refused.
func provideLibraryMapHandler(service *core.LibraryMapService, rbacService *core.RBACService, hub *together.Hub, cfg *config.Config) *handler.LibraryMapHandler {
	h := handler.NewLibraryMapHandler(service, rbacService)
	if cfg.Goon2gether.Enabled && hub != nil {
		h.Lobbies = hub
	}
	return h
}

// --- Duels and tier lists (docs/DUELS.md, docs/TIER_LISTS.md) ---

func provideDuelRepository(db *gorm.DB) data.DuelRepository {
	return data.NewDuelRepository(db)
}

func provideTierListRepository(db *gorm.DB) data.TierListRepository {
	return data.NewTierListRepository(db)
}

func provideRankedPools(repo data.DuelRepository, lists data.TierListRepository, playlists *core.PlaylistService, searches data.SavedSearchRepository, searchService *core.SearchService, tagRepo data.TagRepository) *core.RankedPools {
	return core.NewRankedPools(repo, lists, playlists, searches, searchService, tagRepo)
}

func provideDuelService(repo data.DuelRepository, pools *core.RankedPools, logger *logging.Logger) *core.DuelService {
	return core.NewDuelService(repo, pools, logger.Logger)
}

func provideTierListService(repo data.TierListRepository, duels data.DuelRepository, pools *core.RankedPools, playlists *core.PlaylistService, eventBus *core.EventBus, logger *logging.Logger) *core.TierListService {
	return core.NewTierListService(repo, duels, pools, playlists, eventBus, logger.Logger)
}

func provideDuelHandler(service *core.DuelService) *handler.DuelHandler {
	return handler.NewDuelHandler(service)
}

func provideTierListHandler(service *core.TierListService) *handler.TierListHandler {
	return handler.NewTierListHandler(service)
}

func provideFeedHandler(service *core.ActivityService) *handler.FeedHandler {
	return handler.NewFeedHandler(service)
}

func provideWatchLaterHandler(service *core.WatchLaterService) *handler.WatchLaterHandler {
	return handler.NewWatchLaterHandler(service)
}

// --- Invites (docs/INVITES.md) ---

func provideInviteRepository(db *gorm.DB) data.InviteRepository {
	return data.NewInviteRepository(db)
}

func provideInviteService(repo data.InviteRepository, rbacService *core.RBACService, social *core.SocialService, eventBus *core.EventBus, cfg *config.Config, logger *logging.Logger) *core.InviteService {
	return core.NewInviteService(repo, rbacService, social, eventBus, cfg.Invites, logger.Logger)
}

func provideInviteHandler(invites *core.InviteService, authHandler *handler.AuthHandler, cfg *config.Config, logger *logging.Logger) *handler.InviteHandler {
	perMinute := cfg.Invites.RatePerMinute
	if perMinute <= 0 {
		perMinute = 10
	}
	burst := cfg.Invites.RateBurst
	if burst <= 0 {
		burst = 5
	}
	limiter := middleware.NewIPRateLimiter(rate.Every(time.Minute/time.Duration(perMinute)), burst)
	return handler.NewInviteHandler(invites, authHandler, limiter, logger.Logger, cfg.Pagination.MaxItemsPerPage)
}

// --- Library Health ---

func provideLibraryHealthRepository(db *gorm.DB) data.LibraryHealthRepository {
	return data.NewLibraryHealthRepository(db)
}

func provideLibraryHealthService(repo data.LibraryHealthRepository, sceneRepo data.SceneRepository, storagePathService *core.StoragePathService, processingService *core.SceneProcessingService, searchService *core.SearchService, cfg *config.Config, logger *logging.Logger) *core.LibraryHealthService {
	svc := core.NewLibraryHealthService(repo, sceneRepo, storagePathService, processingService, cfg.LibraryHealth.StatConcurrency, logger.Logger)
	if searchService != nil {
		svc.SetIndexer(searchService)
	}
	// A task left running by a restart will never finish: mark it failed
	svc.RecoverInterruptedChecks()
	return svc
}

// --- Fingerprint analyses (docs/TRACKLISTS.md) ---

// provideSegmentService creates the tracklists; without ClickHouse the stored results are still
// served.
func provideSegmentService(repo data.SegmentRepository, analysis data.FingerprintAnalysisRepository, clickhouse *chClient.Client, markers *core.MarkerService, playlists *core.PlaylistService, logger *logging.Logger) *core.SegmentService {
	return core.NewSegmentService(repo, analysis, fingerprintIndex(clickhouse), markers, playlists, logger.Logger)
}

func fingerprintIndex(clickhouse *chClient.Client) core.FingerprintIndex {
	if clickhouse == nil {
		return nil // not a nil client in a non-nil interface
	}
	return clickhouse
}

func provideIntegrityRepository(db *gorm.DB) data.IntegrityRepository {
	return data.NewIntegrityRepository(db)
}

func provideIntegrityService(repo data.IntegrityRepository, sceneRepo data.SceneRepository, processingService *core.SceneProcessingService, logger *logging.Logger) *core.IntegrityService {
	return core.NewIntegrityService(repo, sceneRepo, processingService, logger.Logger)
}

func provideIntegrityHandler(service *core.IntegrityService) *handler.IntegrityHandler {
	return handler.NewIntegrityHandler(service)
}

func provideLibraryHealthHandler(service *core.LibraryHealthService) *handler.LibraryHealthHandler {
	return handler.NewLibraryHealthHandler(service)
}

func provideDuplicateHandler(duplicateService *core.DuplicateService, dupConfigRepo data.DuplicationConfigRepository) *handler.DuplicateHandler {
	return handler.NewDuplicateHandler(duplicateService, dupConfigRepo)
}

// ============================================================================
// ROUTER & SERVER PROVIDERS
// ============================================================================

func provideRouter(
	logger *logging.Logger,
	cfg *config.Config,
	sceneHandler *handler.SceneHandler,
	authHandler *handler.AuthHandler,
	settingsHandler *handler.SettingsHandler,
	adminHandler *handler.AdminHandler,
	jobHandler *handler.JobHandler,
	poolConfigHandler *handler.PoolConfigHandler,
	processingConfigHandler *handler.ProcessingConfigHandler,
	triggerConfigHandler *handler.TriggerConfigHandler,
	dlqHandler *handler.DLQHandler,
	retryConfigHandler *handler.RetryConfigHandler,
	sseHandler *handler.SSEHandler,
	tagHandler *handler.TagHandler,
	actorHandler *handler.ActorHandler,
	studioHandler *handler.StudioHandler,
	interactionHandler *handler.InteractionHandler,
	actorInteractionHandler *handler.ActorInteractionHandler,
	studioInteractionHandler *handler.StudioInteractionHandler,
	searchHandler *handler.SearchHandler,
	watchHistoryHandler *handler.WatchHistoryHandler,
	storagePathHandler *handler.StoragePathHandler,
	scanHandler *handler.ScanHandler,
	explorerHandler *handler.ExplorerHandler,
	pornDBHandler *handler.PornDBHandler,
	savedSearchHandler *handler.SavedSearchHandler,
	homepageHandler *handler.HomepageHandler,
	markerHandler *handler.MarkerHandler,
	importHandler *handler.ImportHandler,
	streamStatsHandler *handler.StreamStatsHandler,
	playlistHandler *handler.PlaylistHandler,
	shareHandler *handler.ShareHandler,
	duplicateHandler *handler.DuplicateHandler,
	libraryHealthHandler *handler.LibraryHealthHandler,
	workerHandler *handler.WorkerHandler,
	togetherHandler *handler.TogetherHandler,
	socialHandler *handler.SocialHandler,
	profileHandler *handler.ProfileHandler,
	presenceHandler *handler.PresenceHandler,
	messageHandler *handler.MessageHandler,
	watchLaterHandler *handler.WatchLaterHandler,
	inviteHandler *handler.InviteHandler,
	authService *core.AuthService,
	rbacService *core.RBACService,
	rateLimiter *middleware.IPRateLimiter,
	ogMiddleware *middleware.OGMiddleware,
	extras api.RouterExtras,
) *gin.Engine {
	return api.NewRouter(
		logger, cfg,
		sceneHandler, authHandler, settingsHandler, adminHandler,
		jobHandler, poolConfigHandler, processingConfigHandler, triggerConfigHandler,
		dlqHandler, retryConfigHandler, sseHandler, tagHandler, actorHandler, studioHandler, interactionHandler,
		actorInteractionHandler, studioInteractionHandler, searchHandler, watchHistoryHandler, storagePathHandler, scanHandler,
		explorerHandler, pornDBHandler, savedSearchHandler, homepageHandler, markerHandler, importHandler, streamStatsHandler,
		playlistHandler, shareHandler, duplicateHandler, libraryHealthHandler, workerHandler, socialHandler, presenceHandler, togetherHandler, profileHandler, messageHandler, watchLaterHandler, inviteHandler, authService, rbacService, rateLimiter, ogMiddleware, extras,
	)
}

func provideShareServer(
	cfg *config.Config,
	shareHandler *handler.ShareHandler,
	ogMiddleware *middleware.OGMiddleware,
	logger *logging.Logger,
) *server.ShareServer {
	if cfg.Sharing.Port == "" {
		return nil
	}
	router := api.NewShareRouter(cfg, shareHandler, ogMiddleware, logger)
	return server.NewShareServer(router, cfg.Sharing.Port, cfg, logger)
}

func provideServer(
	router *gin.Engine,
	logger *logging.Logger,
	cfg *config.Config,
	processingService *core.SceneProcessingService,
	userService *core.UserService,
	jobHistoryService *core.JobHistoryService,
	jobHistoryRepo data.JobHistoryRepository,
	jobQueueFeeder *core.JobQueueFeeder,
	triggerScheduler *core.TriggerScheduler,
	sceneService *core.SceneService,
	tagService *core.TagService,
	searchService *core.SearchService,
	scanService *core.ScanService,
	explorerService *core.ExplorerService,
	retryScheduler *core.RetryScheduler,
	dlqService *core.DLQService,
	actorService *core.ActorService,
	studioService *core.StudioService,
	matchingService *core.MatchingService,
	duplicateService *core.DuplicateService,
	markerService *core.MarkerService,
	shareServer *server.ShareServer,
	transcoder *streaming.Transcoder,
	workerService *workers.Service,
	pushDispatcher *workers.PushDispatcher,
	togetherHub *together.Hub,
	presenceService *core.PresenceService,
	messageService *core.MessageService,
	trashCleanup *core.TrashCleanupWorker,
	audit *core.AuditService,
	webhooks *core.WebhookService,
	sessions *core.SessionService,
	torrents *core.TorrentIntegration,
	activity *core.ActivityService,
	swipeService *swipe.Service,
	tvService *core.TVService,
	segments *core.SegmentService,
) *server.Server {
	srv := server.NewHTTPServer(
		router, logger, cfg,
		processingService, userService, jobHistoryService, jobHistoryRepo, jobQueueFeeder, triggerScheduler,
		sceneService, tagService, searchService, scanService, explorerService, retryScheduler, dlqService,
		actorService, studioService, matchingService, duplicateService, markerService, shareServer, transcoder,
		workerService, pushDispatcher, togetherHub,
	)
	srv.SetPresence(presenceService)
	srv.SetMessages(messageService)
	srv.SetTrashCleanup(trashCleanup)
	srv.SetTorrents(torrents)
	srv.SetAudit(audit)
	srv.SetWebhooks(webhooks)
	srv.SetSessions(sessions)
	srv.SetActivity(activity)
	srv.SetSwipe(swipeService)
	srv.SetTV(tvService)
	srv.SetFingerprintAnalyses(segments.Runner())
	return srv
}

func provideTrashCleanupWorker(sceneService *core.SceneService, sceneRepo data.SceneRepository, appSettingsRepo data.AppSettingsRepository, audit *core.AuditService, logger *logging.Logger) *core.TrashCleanupWorker {
	w := core.NewTrashCleanupWorker(sceneService, sceneRepo, appSettingsRepo, logger.Logger)
	// One audit entry per purge run (count, scene IDs, size)
	w.SetAuditor(audit)
	return w
}

// ============================================================================
// DISCORD WEBHOOKS (docs/WEBHOOKS.md)
// ============================================================================

func provideWebhookRepository(db *gorm.DB) data.WebhookRepository {
	return data.NewWebhookRepository(db)
}

// provideWebhookService creates the Discord webhooks, fed by the audit log, the event bus and
// the hooks of the matching (duplicates found) and library health (problems found) services;
// it polls the remote workers and the free disk space. Started and stopped by the server.
func provideWebhookService(repo data.WebhookRepository, db *gorm.DB, cfg *config.Config, eventBus *core.EventBus, audit *core.AuditService, storagePathService *core.StoragePathService, matchingService *core.MatchingService, healthService *core.LibraryHealthService, workerService *workers.Service, logger *logging.Logger) *core.WebhookService {
	svc := core.NewWebhookService(repo, cfg.Webhooks, eventBus, audit, logger.Logger)
	svc.SetStorage(storagePathService)
	svc.SetImageSource(newWebhookImageSource(cfg, db))
	if matchingService != nil {
		matchingService.SetOnDuplicatesFound(svc.DuplicatesFound)
	}
	if healthService != nil {
		healthService.SetOnTaskFinished(svc.HealthCheckFinished)
	}
	if workerService != nil && cfg.Workers.Enabled {
		svc.SetWorkerLister(func() ([]core.WebhookWorkerStatus, error) {
			list, err := workerService.ListWorkers()
			if err != nil {
				return nil, err
			}
			out := make([]core.WebhookWorkerStatus, len(list))
			for i, w := range list {
				out[i] = core.WebhookWorkerStatus{ID: w.ID, Name: w.Name, Status: w.Status}
			}
			return out, nil
		})
	}
	return svc
}

// newWebhookImageSource reads the images of the webhook messages from GoonHub's own
// directories (scene thumbnails, actor pictures, studio logos), never from the media.
func newWebhookImageSource(cfg *config.Config, db *gorm.DB) *core.FileWebhookImageSource {
	byIDOrUUID := func(table, column, id string) (string, error) {
		var out string
		q := db.Table(table).Select(column).Where("deleted_at IS NULL")
		if n, err := strconv.ParseUint(id, 10, 64); err == nil {
			q = q.Where("id = ?", n)
		} else {
			q = q.Where("uuid = ?", id)
		}
		if err := q.Limit(1).Scan(&out).Error; err != nil {
			return "", fmt.Errorf("failed to read the %s image: %w", table, err)
		}
		return out, nil
	}
	return &core.FileWebhookImageSource{
		ThumbnailDir:  cfg.Processing.ThumbnailDir,
		ActorImageDir: cfg.Processing.ActorImageDir,
		StudioLogoDir: cfg.Processing.StudioLogoDir,
		MaxBytes:      cfg.Webhooks.MaxImageBytes,
		ActorImage:    func(id string) (string, error) { return byIDOrUUID("actors", "image_url", id) },
		StudioLogo:    func(id string) (string, error) { return byIDOrUUID("studios", "logo", id) },
		LatestScene: func(ctx context.Context) (uint, error) {
			var id uint
			err := db.WithContext(ctx).Table("scenes").Select("id").
				Where("deleted_at IS NULL AND trashed_at IS NULL AND thumbnail_path <> ''").
				Order("id DESC").Limit(1).Scan(&id).Error
			if err != nil {
				return 0, fmt.Errorf("failed to find a scene for the test message: %w", err)
			}
			return id, nil
		},
	}
}

func provideWebhookHandler(webhooks *core.WebhookService) *handler.WebhookHandler {
	return handler.NewWebhookHandler(webhooks)
}

// ============================================================================
// AUDIT LOG (docs/AUDIT_LOG.md)
// ============================================================================

func provideAuditRepository(db *gorm.DB) data.AuditRepository {
	return data.NewAuditRepository(db)
}

// provideAuditService creates the audit log. Its writer, retention purge and scan listener
// run while the server runs (started and flushed by the server).
func provideAuditService(repo data.AuditRepository, cfg *config.Config, eventBus *core.EventBus, logger *logging.Logger) *core.AuditService {
	return core.NewAuditService(repo, cfg.Audit, eventBus, logger.Logger)
}

func provideAuditHandler(audit *core.AuditService, cfg *config.Config) *handler.AuditHandler {
	return handler.NewAuditHandler(audit, cfg.Pagination.MaxItemsPerPage)
}

// provideRouterExtras gives the router the audit middleware, its routes and the account
// lookup of the sign-in entries.
func provideRouterExtras(audit *core.AuditService, auditHandler *handler.AuditHandler, webhookHandler *handler.WebhookHandler, torrentHandler *handler.TorrentHandler, integrityHandler *handler.IntegrityHandler, feedHandler *handler.FeedHandler, mosaicHandler *handler.MosaicHandler, swipeHandler *handler.SwipeHandler, duelHandler *handler.DuelHandler, pmvHandler *handler.PMVHandler, libraryMapHandler *handler.LibraryMapHandler, tierListHandler *handler.TierListHandler, tvHandler *handler.TVHandler, tracklistHandler *handler.TracklistHandler, userRepo data.UserRepository, cfg *config.Config) api.RouterExtras {
	return api.RouterExtras{
		TorrentHandler:    torrentHandler,
		FeedHandler:       feedHandler,
		IntegrityHandler:  integrityHandler,
		MosaicHandler:     mosaicHandler,
		SwipeHandler:      swipeHandler,
		PMVHandler:        pmvHandler,
		Audit:             audit,
		AuditConfig:       cfg.Audit,
		AuditHandler:      auditHandler,
		WebhookHandler:    webhookHandler,
		LibraryMapHandler: libraryMapHandler,
		DuelHandler:       duelHandler,
		TierListHandler:   tierListHandler,
		TVHandler:         tvHandler,
		TracklistHandler:  tracklistHandler,
		Users: func(username string) (uint, string, bool) {
			u, err := userRepo.GetByUsername(username)
			if err != nil || u == nil {
				return 0, "", false
			}
			return u.ID, u.Username, true
		},
	}
}

// ============================================================================
// REMOTE WORKERS
// ============================================================================

func provideWorkerRepository(db *gorm.DB) data.WorkerRepository {
	return data.NewWorkerRepository(db)
}

func provideJobLeaseRepository(db *gorm.DB) data.JobLeaseRepository {
	return data.NewJobLeaseRepository(db)
}

// provideWorkerService creates the server side of the remote workers and hooks it into the
// local processing (phase routing, remote cancel). With workers.enabled false every phase
// stays local and the worker API answers 404.
func provideWorkerService(
	cfg *config.Config,
	workerRepo data.WorkerRepository,
	leaseRepo data.JobLeaseRepository,
	sceneRepo data.SceneRepository,
	storagePathRepo data.StoragePathRepository,
	dupConfigRepo data.DuplicationConfigRepository,
	processingService *core.SceneProcessingService,
	markerService *core.MarkerService,
	matchingService *core.MatchingService,
	retryScheduler *core.RetryScheduler,
	feeder *core.JobQueueFeeder,
	logger *logging.Logger,
) (*workers.Service, error) {
	stagingRoot := jobs.StagingRoot(cfg.Processing.StagingDir, cfg.Processing.SpriteDir)
	settings, err := workers.NewSettings(cfg.Workers, stagingRoot)
	if err != nil {
		return nil, err
	}
	secret := cfg.Workers.MediaSecret
	if secret == "" {
		generated, err := workers.NewMediaSecret()
		if err != nil {
			return nil, err
		}
		if secret, err = workerRepo.EnsureMediaSecret(generated); err != nil {
			return nil, fmt.Errorf("failed to load the worker media secret: %w", err)
		}
	}
	router := workers.NewRouter(cfg.Workers.Enabled, cfg.Workers.LocalPhases, workerRepo)
	if err := router.Load(); err != nil {
		logger.Error(fmt.Sprintf("Failed to load the worker phase routing, using the config: %v", err))
	}
	var fpIndex workers.FingerprintIndexCleaner
	if matchingService != nil {
		fpIndex = matchingService
	}
	poolManager := processingService.GetPoolManager()
	svc := workers.NewService(workers.Deps{
		Settings:           settings,
		Workers:            workerRepo,
		Leases:             leaseRepo,
		Scenes:             sceneRepo,
		StoragePaths:       storagePathRepo,
		Router:             router,
		Staging:            workers.NewStaging(stagingRoot, settings.MaxArtifactBytes),
		Processing:         poolManager,
		Animated:           markerService,
		Fingerprints:       poolManager.FingerprintCommitter(),
		FingerprintIndex:   fpIndex,
		FingerprintMode:    func() string { return fingerprintMode(dupConfigRepo) },
		DuplicationEnabled: cfg.Duplication.Enabled,
		Results:            processingService,
		Retry:              retryScheduler,
		Gate:               feeder,
		MediaSecret:        []byte(secret),
		Logger:             logger.Logger,
	})
	feeder.SetPhaseRouter(router)
	feeder.SetRemoteCanceller(svc)
	processingService.SetPhaseRouter(router)
	processingService.SetRemoteCanceller(svc)
	return svc, nil
}

func fingerprintMode(repo data.DuplicationConfigRepository) string {
	if repo != nil {
		if c, err := repo.Get(); err == nil && c != nil && c.FingerprintMode != "" {
			return c.FingerprintMode
		}
	}
	return "audio_only"
}

func providePushDispatcher(svc *workers.Service) *workers.PushDispatcher {
	return workers.NewPushDispatcher(svc, nil)
}

func provideWorkerHandler(svc *workers.Service, logger *logging.Logger) *handler.WorkerHandler {
	return handler.NewWorkerHandler(svc, logger.Logger)
}

// ============================================================================
// GOON2GETHER
// ============================================================================

func provideLobbyRepository(db *gorm.DB) data.LobbyRepository {
	return data.NewLobbyRepository(db)
}

func provideEmoteRepository(db *gorm.DB) data.EmoteRepository {
	return data.NewEmoteRepository(db)
}

func provideRouletteRepository(db *gorm.DB) data.RouletteRepository {
	return data.NewRouletteRepository(db)
}

func provideEmoteService(repo data.EmoteRepository, cfg *config.Config, logger *logging.Logger) *together.EmoteService {
	return together.NewEmoteService(repo, cfg.Goon2gether, logger.Logger)
}

func provideTogetherHub(cfg *config.Config, lobbyRepo data.LobbyRepository, sceneRepo data.SceneRepository, rouletteRepo data.RouletteRepository, rbacService *core.RBACService, emotes *together.EmoteService, eventBus *core.EventBus, logger *logging.Logger) *together.Hub {
	hub := together.NewHub(cfg.Goon2gether, lobbyRepo, sceneRepo, rbacService, logger.Logger)
	hub.SetEmotes(emotes)
	hub.SetRoulette(rouletteRepo)
	emotes.OnChange(hub.BroadcastEmotesChanged)
	// The nav badge of the lobby browser (broadcast, filtered to goon2gether:use)
	hub.OnPublicCountChange(func(count int64) {
		eventBus.Publish(core.SceneEvent{Type: "together:public_count", Data: map[string]any{"count": count}})
	})
	return hub
}

// provideTogetherHandler is nil when Goon2gether is disabled (no routes).
func provideTogetherHandler(cfg *config.Config, hub *together.Hub, emotes *together.EmoteService, sessions *core.SessionService, logger *logging.Logger) *handler.TogetherHandler {
	if !cfg.Goon2gether.Enabled {
		return nil
	}
	h := handler.NewTogetherHandler(hub, emotes, handler.OriginPatterns(cfg.Server.AllowedOrigins), logger.Logger)
	h.SetSessions(sessions)
	return h
}

// ============================================================================
// QBITTORRENT INTEGRATION (docs/TORRENTS.md)
// ============================================================================

func provideQBittorrentSettingsRepository(db *gorm.DB) data.QBittorrentSettingsRepository {
	return data.NewQBittorrentSettingsRepository(db)
}

func provideTorrentRepository(db *gorm.DB) data.TorrentRepository {
	return data.NewTorrentRepository(db)
}

func provideQBittorrentFactory() qbittorrent.Factory {
	return qbittorrent.NewFactory()
}

// provideTorrentHooks creates the extension registry: features register their hooks in
// their constructors (they get *core.TorrentHooks), before the integration starts.
func provideTorrentHooks(logger *logging.Logger) *core.TorrentHooks {
	return core.NewTorrentHooks(logger.Logger)
}

func provideTorrentIntegration(settingsRepo data.QBittorrentSettingsRepository, storagePathRepo data.StoragePathRepository, torrentRepo data.TorrentRepository, factory qbittorrent.Factory, hooks *core.TorrentHooks, eventBus *core.EventBus, cfg *config.Config, logger *logging.Logger) *core.TorrentIntegration {
	return core.NewTorrentIntegration(settingsRepo, storagePathRepo, torrentRepo, factory, hooks, eventBus, cfg.QBittorrent.Password, logger.Logger)
}

func provideTorrentService(integration *core.TorrentIntegration, repo data.TorrentRepository, storagePathRepo data.StoragePathRepository, logger *logging.Logger) *core.TorrentService {
	return core.NewTorrentService(integration, repo, storagePathRepo, logger.Logger)
}

func provideTorrentAddService(integration *core.TorrentIntegration, repo data.TorrentRepository, storagePathRepo data.StoragePathRepository, logger *logging.Logger) *core.TorrentAddService {
	return core.NewTorrentAddService(integration, repo, storagePathRepo, logger.Logger)
}

func provideTorrentSettingsService(repo data.QBittorrentSettingsRepository, storagePathRepo data.StoragePathRepository, integration *core.TorrentIntegration, logger *logging.Logger) *core.TorrentSettingsService {
	return core.NewTorrentSettingsService(repo, storagePathRepo, integration, logger.Logger)
}

func provideTorrentClientSettingsService(integration *core.TorrentIntegration, logger *logging.Logger) *core.TorrentClientSettingsService {
	return core.NewTorrentClientSettingsService(integration, logger.Logger)
}

// provideTorrentRouteModules lists the handlers of the torrent features (each adds its
// routes, handler.TorrentRouteModule). A feature adds its handler as a parameter and to the
// list. A feature service with no route (hooks only) is added as a parameter too, so that
// wire builds it (and it registers its hooks).
func provideTorrentRouteModules(link *handler.TorrentLinkHandler, ops *handler.TorrentOpsHandler, seed *handler.TorrentSeedHandler, rss *handler.TorrentRSSHandler, preview *handler.TorrentPreviewHandler, indexer *handler.TorrentIndexerHandler) []handler.TorrentRouteModule {
	return []handler.TorrentRouteModule{link, ops, seed, rss, preview, indexer}
}

func provideTrackerIndexRepository(db *gorm.DB) data.TrackerIndexRepository {
	return data.NewTrackerIndexRepository(db)
}

// provideTrackerIndexService links the tracker accounts and runs their crawl
// (docs/TRACKER_INDEX.md).
func provideTrackerIndexService(repo data.TrackerIndexRepository, torrents data.TorrentRepository, add *core.TorrentAddService, integration *core.TorrentIntegration, webhooks *core.WebhookService, logger *logging.Logger) *core.TrackerIndexService {
	svc := core.NewTrackerIndexService(repo, torrents, add, integration, logger.Logger)
	svc.SetWebhooks(webhooks)
	return svc
}

// provideTorrentIndexerHandler serves the tracker index and starts its crawl.
func provideTorrentIndexerHandler(service *core.TrackerIndexService) *handler.TorrentIndexerHandler {
	return handler.NewTorrentIndexerHandler(service)
}

func provideTorrentOpsRepository(db *gorm.DB) data.TorrentOpsRepository {
	return data.NewTorrentOpsRepository(db)
}

func provideTorrentOpsSettingsService(repo data.TorrentOpsRepository, logger *logging.Logger) *core.TorrentOpsSettingsService {
	return core.NewTorrentOpsSettingsService(repo, logger.Logger)
}

func provideTorrentDiskService(integration *core.TorrentIntegration, storagePathRepo data.StoragePathRepository, settings *core.TorrentOpsSettingsService, eventBus *core.EventBus, logger *logging.Logger) *core.TorrentDiskService {
	return core.NewTorrentDiskService(integration, storagePathRepo, settings, eventBus, logger.Logger)
}

// provideTorrentThrottleService watches the streams of the stream limiter (every video
// request goes through it) to switch qBittorrent to its alternative speed limits.
func provideTorrentThrottleService(integration *core.TorrentIntegration, settings *core.TorrentOpsSettingsService, repo data.TorrentOpsRepository, streamManager *streaming.Manager, eventBus *core.EventBus, logger *logging.Logger) *core.TorrentThrottleService {
	return core.NewTorrentThrottleService(integration, settings, repo, streamManager.Limiter(), eventBus, logger.Logger)
}

func provideTorrentNotifyService(integration *core.TorrentIntegration, settings *core.TorrentOpsSettingsService, eventBus *core.EventBus, logger *logging.Logger) *core.TorrentNotifyService {
	return core.NewTorrentNotifyService(integration, settings, eventBus, logger.Logger)
}

// provideTorrentHealthService: the "Import" repair uses the link feature's targeted import.
func provideTorrentHealthService(integration *core.TorrentIntegration, settings *core.TorrentOpsSettingsService, repo data.TorrentOpsRepository, disk *core.TorrentDiskService, scan *core.ScanService, link *core.TorrentLinkService, eventBus *core.EventBus, logger *logging.Logger) *core.TorrentHealthService {
	health := core.NewTorrentHealthService(integration, settings, repo, disk, scan, eventBus, logger.Logger)
	// the "Import" repair imports just the listed files (targeted import of the link feature)
	health.SetImporter(link.ImportPaths)
	return health
}

func provideTorrentBulkService(torrents *core.TorrentService, logger *logging.Logger) *core.TorrentBulkService {
	return core.NewTorrentBulkService(torrents, logger.Logger)
}

func provideTorrentOpsHandler(health *core.TorrentHealthService, bulk *core.TorrentBulkService, disk *core.TorrentDiskService, throttle *core.TorrentThrottleService, notify *core.TorrentNotifyService, settings *core.TorrentOpsSettingsService) *handler.TorrentOpsHandler {
	return handler.NewTorrentOpsHandler(health, bulk, disk, throttle, notify, settings)
}

// Link feature (docs/TORRENTS.md, "Linking, adoption and import")
func provideTorrentLinkRepository(db *gorm.DB) data.TorrentLinkRepository {
	return data.NewTorrentLinkRepository(db)
}

func provideTorrentSceneEditor(scenes *core.SceneService, tags *core.TagService, studios *core.StudioService) core.TorrentSceneEditor {
	return core.NewTorrentSceneEditor(scenes, tags, studios)
}

func provideTorrentLinkService(integration *core.TorrentIntegration, torrents data.TorrentRepository, repo data.TorrentLinkRepository, scan *core.ScanService, editor core.TorrentSceneEditor, guard *core.MediaFileGuard, logger *logging.Logger) *core.TorrentLinkService {
	return core.NewTorrentLinkService(integration, torrents, repo, scan, editor, guard, logger.Logger)
}

func provideTorrentLinkHandler(service *core.TorrentLinkService) *handler.TorrentLinkHandler {
	return handler.NewTorrentLinkHandler(service)
}

// Seeding policies, tracker dashboard and RSS (docs/TORRENTS.md, "Seeding policies, trackers
// and RSS").
func provideTorrentSeedRepository(db *gorm.DB) data.TorrentSeedRepository {
	return data.NewTorrentSeedRepository(db)
}

func provideTorrentRSSFollowRepository(db *gorm.DB) data.TorrentRSSFollowRepository {
	return data.NewTorrentRSSFollowRepository(db)
}

func provideTorrentSeedService(integration *core.TorrentIntegration, torrentRepo data.TorrentRepository, repo data.TorrentSeedRepository, logger *logging.Logger) *core.TorrentSeedService {
	return core.NewTorrentSeedService(integration, torrentRepo, repo, logger.Logger)
}

func provideTorrentRSSService(integration *core.TorrentIntegration, add *core.TorrentAddService, follows data.TorrentRSSFollowRepository, actors data.ActorRepository, storagePathRepo data.StoragePathRepository, logger *logging.Logger) *core.TorrentRSSService {
	return core.NewTorrentRSSService(integration, add, follows, actors, storagePathRepo, logger.Logger)
}

func provideTorrentSeedHandler(service *core.TorrentSeedService) *handler.TorrentSeedHandler {
	return handler.NewTorrentSeedHandler(service)
}

func provideTorrentRSSHandler(service *core.TorrentRSSService) *handler.TorrentRSSHandler {
	return handler.NewTorrentRSSHandler(service)
}

// provideTorrentPreviewService builds the preview feature (images first, gallery, peeks); it
// registers its start mode, worker and hooks on the integration.
func provideTorrentPreviewService(integration *core.TorrentIntegration, torrentRepo data.TorrentRepository, storagePathRepo data.StoragePathRepository, db *gorm.DB, cfg *config.Config, logger *logging.Logger) *core.TorrentPreviewService {
	return core.NewTorrentPreviewService(integration, data.NewTorrentPreviewRepository(db), torrentRepo, storagePathRepo, cfg.QBittorrent.PreviewCacheDir, logger.Logger)
}

func provideTorrentPreviewHandler(service *core.TorrentPreviewService) *handler.TorrentPreviewHandler {
	return handler.NewTorrentPreviewHandler(service)
}

func provideTorrentHandler(service *core.TorrentService, add *core.TorrentAddService, settings *core.TorrentSettingsService, clientSettings *core.TorrentClientSettingsService, integration *core.TorrentIntegration, modules []handler.TorrentRouteModule) *handler.TorrentHandler {
	return handler.NewTorrentHandler(service, add, settings, clientSettings, integration, modules)
}
