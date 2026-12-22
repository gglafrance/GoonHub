package server

import (
	"context"
	"errors"
	"fmt"
	"goonhub/internal/config"
	"goonhub/internal/core"
	"goonhub/internal/data"
	"goonhub/internal/infrastructure/logging"
	"goonhub/internal/streaming"
	"goonhub/internal/swipe"
	"goonhub/internal/together"
	"goonhub/internal/workers"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

type Server struct {
	router            *gin.Engine
	logger            *logging.Logger
	cfg               *config.Config
	processingService *core.SceneProcessingService
	userService       *core.UserService
	jobHistoryService *core.JobHistoryService
	jobHistoryRepo    data.JobHistoryRepository
	jobQueueFeeder    *core.JobQueueFeeder
	triggerScheduler  *core.TriggerScheduler
	sceneService      *core.SceneService
	tagService        *core.TagService
	searchService     *core.SearchService
	scanService       *core.ScanService
	explorerService   *core.ExplorerService
	retryScheduler    *core.RetryScheduler
	dlqService        *core.DLQService
	actorService      *core.ActorService
	studioService     *core.StudioService
	matchingService   *core.MatchingService
	duplicateService  *core.DuplicateService
	markerService     *core.MarkerService
	shareServer       *ShareServer
	transcoder        *streaming.Transcoder
	workerService     *workers.Service
	pushDispatcher    *workers.PushDispatcher
	togetherHub       *together.Hub
	presenceService   *core.PresenceService
	messageService    *core.MessageService
	trashCleanup      *core.TrashCleanupWorker
	torrents          *core.TorrentIntegration
	audit             *core.AuditService
	webhooks          *core.WebhookService
	sessions          *core.SessionService
	activity          *core.ActivityService
	swipe             *swipe.Service
	tv                *core.TVService
	analyses          []*core.AnalysisRunner
	srv               *http.Server
}

// SetActivity gives the server the friends activity feed (its live pushes and retention
// cleanup run while the server runs; docs/ACTIVITY_FEED.md).
func (s *Server) SetActivity(a *core.ActivityService) {
	s.activity = a
}

// SetSwipe gives the server Swipe Match (the sweep of its expired sessions runs while the
// server runs; docs/SWIPE_MATCH.md).
func (s *Server) SetSwipe(sw *swipe.Service) {
	s.swipe = sw
}

// SetTV gives the server the TV channels (their schedules are kept ahead while the server runs;
// docs/TV_CHANNELS.md).
func (s *Server) SetTV(tv *core.TVService) {
	s.tv = tv
}

// SetFingerprintAnalyses gives the server the analyses of the stored fingerprints
// (docs/TRACKLISTS.md): they run while the server runs.
func (s *Server) SetFingerprintAnalyses(runners ...*core.AnalysisRunner) { s.analyses = runners }

// SetPresence sets the presence service (its loop runs while the server runs; the last seen
// times are saved at shutdown).
func (s *Server) SetPresence(p *core.PresenceService) {
	s.presenceService = p
}

// SetTorrents gives the server the qBittorrent integration (started with the server when
// enabled in the settings, stopped at shutdown; docs/TORRENTS.md).
func (s *Server) SetTorrents(t *core.TorrentIntegration) {
	s.torrents = t
}

// SetTrashCleanup gives the server the worker purging the expired trash (it runs while the
// server runs).
func (s *Server) SetTrashCleanup(w *core.TrashCleanupWorker) {
	s.trashCleanup = w
}

// SetAudit gives the server the audit log (its writer runs while the server runs and is
// flushed after the HTTP shutdown, so the last requests are recorded).
func (s *Server) SetAudit(a *core.AuditService) {
	s.audit = a
}

// SetWebhooks gives the server the Discord webhooks (started after the services, stopped
// after the audit log so its last entries can still be handed over).
func (s *Server) SetWebhooks(w *core.WebhookService) {
	s.webhooks = w
}

// SetSessions gives the server the session service (its activity saves and cleanup run with
// the server, the queued activities are saved at shutdown).
func (s *Server) SetSessions(sessions *core.SessionService) {
	s.sessions = sessions
}

// SetMessages gives the server the message service (its retention cleanup runs with the
// server).
func (s *Server) SetMessages(m *core.MessageService) {
	s.messageService = m
}

func NewHTTPServer(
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
	shareServer *ShareServer,
	transcoder *streaming.Transcoder,
	workerService *workers.Service,
	pushDispatcher *workers.PushDispatcher,
	togetherHub *together.Hub,
) *Server {
	return &Server{
		router:            router,
		logger:            logger,
		cfg:               cfg,
		processingService: processingService,
		userService:       userService,
		jobHistoryService: jobHistoryService,
		jobHistoryRepo:    jobHistoryRepo,
		jobQueueFeeder:    jobQueueFeeder,
		triggerScheduler:  triggerScheduler,
		sceneService:      sceneService,
		tagService:        tagService,
		searchService:     searchService,
		scanService:       scanService,
		explorerService:   explorerService,
		retryScheduler:    retryScheduler,
		dlqService:        dlqService,
		actorService:      actorService,
		studioService:     studioService,
		matchingService:   matchingService,
		duplicateService:  duplicateService,
		markerService:     markerService,
		shareServer:       shareServer,
		transcoder:        transcoder,
		workerService:     workerService,
		pushDispatcher:    pushDispatcher,
		togetherHub:       togetherHub,
	}
}

func (s *Server) Start() error {
	if err := s.userService.EnsureAdminExists(s.cfg.Auth.AdminUsername, s.cfg.Auth.AdminPassword, s.cfg.Environment); err != nil {
		return fmt.Errorf("failed to ensure admin user exists: %w", err)
	}

	// Audit log writer first: the services started below may record entries
	if s.audit != nil {
		s.audit.Start()
	}

	// Wire up search indexer to services that need it
	if s.searchService != nil {
		if s.sceneService != nil {
			s.sceneService.SetIndexer(s.searchService)
		}
		if s.tagService != nil {
			s.tagService.SetIndexer(s.searchService)
		}
		if s.processingService != nil {
			s.processingService.SetIndexer(s.searchService)
		}
		if s.scanService != nil {
			s.scanService.SetIndexer(s.searchService)
		}
		if s.explorerService != nil {
			s.explorerService.SetIndexer(s.searchService)
			s.explorerService.SetSearchService(s.searchService)
		}
		if s.actorService != nil {
			s.actorService.SetIndexer(s.searchService)
		}
		if s.studioService != nil {
			s.studioService.SetIndexer(s.searchService)
		}
		s.logger.Info("Search indexer wired to services")
	}

	// Studio aliases given by name resolve to the studio's name
	if s.studioService != nil {
		if s.sceneService != nil {
			s.sceneService.SetStudioResolver(s.studioService)
		}
		if s.explorerService != nil {
			s.explorerService.SetStudioResolver(s.studioService)
		}
	}

	// Wire up matching service to processing service for fingerprint matching
	if s.matchingService != nil && s.processingService != nil {
		s.processingService.SetMatchingService(s.matchingService)
		s.logger.Info("Matching service wired to processing service")
	}

	// Fingerprint analyses (tracklists): new fingerprints are queued; a library run is only
	// started by an administrator
	for _, a := range s.analyses {
		if s.processingService != nil {
			s.processingService.GetPoolManager().FingerprintCommitter().OnIndexed(a.FingerprintCompleted)
		}
		a.Start()
	}

	// Recover any interrupted scans from previous runs
	if s.scanService != nil {
		s.scanService.RecoverInterruptedScans()
	}

	// Wire up scan service to trigger scheduler for scheduled scans
	if s.triggerScheduler != nil && s.scanService != nil {
		s.triggerScheduler.SetScanService(s.scanService)
	}

	// Configure job queue feeder with shutdown config timeouts
	if s.jobQueueFeeder != nil {
		s.jobQueueFeeder.SetOrphanTimeout(s.cfg.Shutdown.OrphanTimeout)
		s.jobQueueFeeder.SetStuckPendingTime(s.cfg.Shutdown.StuckPendingTime)
	}

	if s.processingService != nil {
		s.processingService.Start()
	}

	// Marker thumbnails are made in the background so new markers show at once
	if s.markerService != nil {
		s.markerService.Start()
	}

	// Start job queue feeder AFTER processing service starts
	// The feeder moves pending jobs from DB to worker pools
	if s.jobQueueFeeder != nil {
		s.jobQueueFeeder.Start()
	}

	// Remote workers: startup lease grace, lease expiry sweep, staging janitor, push dispatcher
	if s.workerService != nil {
		s.workerService.Start(s.pushDispatcher)
	}

	if s.jobHistoryService != nil {
		s.jobHistoryService.StartCleanupTicker()
	}

	// Goon2gether: lobby ticks (auto-advance, holds, host grace) and idle lobby cleanup
	if s.togetherHub != nil && s.cfg.Goon2gether.Enabled {
		s.togetherHub.Start()
	}

	if s.triggerScheduler != nil {
		s.triggerScheduler.Start()
	}

	if s.presenceService != nil {
		s.presenceService.Start()
	}

	if s.messageService != nil {
		s.messageService.Start()
	}

	// Discord webhooks: listeners, dispatcher, monitors (docs/WEBHOOKS.md)
	if s.webhooks != nil {
		s.webhooks.Start()
	}

	// Permanently delete the scenes kept in the trash longer than the retention
	if s.torrents != nil {
		s.torrents.Start()
	}
	if s.trashCleanup != nil {
		s.trashCleanup.Start()
	}
	if s.activity != nil {
		s.activity.Start()
	}
	if s.swipe != nil {
		s.swipe.Start()
	}
	if s.tv != nil {
		s.tv.Start()
	}

	// Session activity saves and cleanup of the stale sessions
	if s.sessions != nil {
		s.sessions.Start()
	}

	// Apply the scheduled deletions of resolved duplicates, and classify the duplicate group
	// members recorded before their relation (identical, contained...) was stored
	if s.matchingService != nil {
		// Segments missing or cleared (migration 089): recomputed from the stored fingerprints
		s.matchingService.StartSegmentBackfill()
	}
	if s.duplicateService != nil {
		s.duplicateService.StartRelationBackfill()
		s.duplicateService.StartDeletionCleanupTicker()
	}

	// Wire up retry scheduler and DLQ service to processing service
	if s.retryScheduler != nil {
		s.retryScheduler.SetProcessingService(s.processingService)
		s.retryScheduler.SetJobHistoryService(s.jobHistoryService)
		s.retryScheduler.Start()
	}

	if s.dlqService != nil {
		s.dlqService.SetProcessingService(s.processingService)
	}

	// Wire retry scheduler to job history service for automatic retry scheduling
	if s.jobHistoryService != nil && s.retryScheduler != nil {
		s.jobHistoryService.SetRetryScheduler(s.retryScheduler)
	}

	// Wire processing service to job history service for manual job retries
	if s.jobHistoryService != nil && s.processingService != nil {
		s.jobHistoryService.SetProcessingService(s.processingService)
	}

	s.srv = &http.Server{
		Addr:    ":" + s.cfg.Server.Port,
		Handler: s.router,
		// ReadHeaderTimeout limits only the header-reading phase, protecting
		// against slowloris attacks without interfering with keep-alive
		// connections that may idle between range requests.
		ReadHeaderTimeout: s.cfg.Server.ReadTimeout,
		ReadTimeout:       s.cfg.Server.ReadTimeout,
		// WriteTimeout: 0 disables the timeout, required for video streaming.
		// Video streams can be hours long and must not be killed by timeout.
		WriteTimeout: 0,
		IdleTimeout:  s.cfg.Server.IdleTimeout,
	}

	go func() {
		// Check if TLS is configured
		if s.cfg.Server.TLSCertFile != "" && s.cfg.Server.TLSKeyFile != "" {
			s.logger.Info("Starting HTTPS server",
				zap.String("port", s.cfg.Server.Port),
				zap.String("cert", s.cfg.Server.TLSCertFile),
			)
			if err := s.srv.ListenAndServeTLS(s.cfg.Server.TLSCertFile, s.cfg.Server.TLSKeyFile); err != nil && !errors.Is(err, http.ErrServerClosed) {
				s.logger.Fatal("HTTPS server start failed", zap.Error(err))
			}
		} else {
			s.logger.Info("Starting HTTP server", zap.String("port", s.cfg.Server.Port))
			if s.cfg.Environment == "production" {
				s.logger.Warn("Running HTTP without TLS in production - configure tls_cert_file and tls_key_file for HTTPS")
			}
			if err := s.srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
				s.logger.Fatal("HTTP server start failed", zap.Error(err))
			}
		}
	}()

	// Start dedicated share server (no-op if nil / not configured)
	s.shareServer.Start()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	// ===========================================================================
	// MULTI-PHASE GRACEFUL SHUTDOWN
	// ===========================================================================
	s.logger.Info("Initiating graceful shutdown...",
		zap.Duration("graceful_timeout", s.cfg.Shutdown.GracefulTimeout),
		zap.Duration("job_completion_wait", s.cfg.Shutdown.JobCompletionWait),
	)

	// ---------------------------------------------------------------------------
	// PHASE 1: STOP INTAKE
	// Stop accepting new jobs - feeder, scheduler, retry all stop polling
	// ---------------------------------------------------------------------------
	s.logger.Info("PHASE 1: Stopping job intake...")

	// From now on a job that fails or is cancelled is interrupted by the shutdown: it does not
	// count as a failure of its scene and is put back to pending at the next startup.
	if s.jobHistoryService != nil {
		s.jobHistoryService.BeginShutdown()
	}

	if s.jobQueueFeeder != nil {
		s.jobQueueFeeder.Stop()
		s.logger.Info("Job queue feeder stopped")
	}

	// Remote leases stay in the database: workers resume them after the restart
	if s.workerService != nil {
		s.workerService.Stop()
		s.logger.Info("Remote worker loops stopped")
	}

	if s.triggerScheduler != nil {
		s.triggerScheduler.Stop()
		s.logger.Info("Trigger scheduler stopped")
	}

	if s.duplicateService != nil {
		s.duplicateService.StopDeletionCleanupTicker()
	}

	for _, a := range s.analyses {
		a.Stop()
	}

	if s.torrents != nil {
		s.torrents.Stop()
	}
	if s.trashCleanup != nil {
		s.trashCleanup.Stop()
		s.logger.Info("Trash cleanup worker stopped")
	}
	if s.activity != nil {
		s.activity.Stop()
	}
	if s.swipe != nil {
		s.swipe.Stop()
	}
	if s.tv != nil {
		s.tv.Stop()
	}

	if s.sessions != nil {
		s.sessions.Stop()
		s.logger.Info("Session service stopped")
	}

	if s.retryScheduler != nil {
		s.retryScheduler.Stop()
		s.logger.Info("Retry scheduler stopped")
	}

	// ---------------------------------------------------------------------------
	// PHASE 2: COMPLETE IN-FLIGHT WORK
	// Wait for currently executing jobs to finish (with timeout)
	// Also drains channel buffers and returns those job IDs
	// ---------------------------------------------------------------------------
	s.logger.Info("PHASE 2: Waiting for in-flight jobs to complete...")

	if s.markerService != nil {
		s.markerService.Stop(s.cfg.Shutdown.JobCompletionWait)
	}

	var bufferedJobs map[string][]string
	if s.processingService != nil {
		bufferedJobs = s.processingService.GracefulStop(s.cfg.Shutdown.JobCompletionWait)
	}

	// ---------------------------------------------------------------------------
	// PHASE 3: RECLAIM BUFFERED JOBS
	// Reset buffered jobs back to pending so they'll be picked up on restart
	// Mark any remaining running jobs as failed (retryable)
	// ---------------------------------------------------------------------------
	s.logger.Info("PHASE 3: Reclaiming buffered jobs...")

	if s.jobHistoryRepo != nil {
		totalReclaimed := int64(0)
		for phase, jobIDs := range bufferedJobs {
			if len(jobIDs) > 0 {
				count, err := s.jobHistoryRepo.ResetJobsToPending(jobIDs)
				if err != nil {
					s.logger.Error("Failed to reset buffered jobs to pending",
						zap.String("phase", phase),
						zap.Error(err),
					)
				} else {
					totalReclaimed += count
					s.logger.Info("Reset buffered jobs to pending",
						zap.String("phase", phase),
						zap.Int64("count", count),
					)
				}
			}
		}

		// Mark any remaining running jobs as interrupted (failed but retryable)
		interruptedCount, err := s.jobHistoryRepo.MarkRunningAsInterrupted()
		if err != nil {
			s.logger.Error("Failed to mark running jobs as interrupted", zap.Error(err))
		} else if interruptedCount > 0 {
			s.logger.Info("Marked running jobs as interrupted",
				zap.Int64("count", interruptedCount),
			)
		}

		s.logger.Info("Phase 3 complete",
			zap.Int64("jobs_reset_to_pending", totalReclaimed),
			zap.Int64("jobs_marked_interrupted", interruptedCount),
		)
	}

	// ---------------------------------------------------------------------------
	// PHASE 4: CLEANUP
	// Stop remaining services and HTTP server
	// ---------------------------------------------------------------------------
	s.logger.Info("PHASE 4: Final cleanup...")

	if s.jobHistoryService != nil {
		s.jobHistoryService.StopCleanupTicker()
	}

	// Goon2gether: save the lobby playback and close the WebSockets (hijacked connections are
	// not closed by the HTTP shutdown)
	if s.togetherHub != nil {
		s.togetherHub.Stop()
	}

	if s.presenceService != nil {
		s.presenceService.Stop()
	}

	if s.messageService != nil {
		s.messageService.Stop()
	}

	// Kill the on-the-fly conversions: their streams would hold the HTTP shutdown
	if s.transcoder != nil {
		s.transcoder.Stop()
	}

	// Shutdown HTTP servers with remaining graceful timeout
	ctx, cancel := context.WithTimeout(context.Background(), s.cfg.Shutdown.GracefulTimeout)
	defer cancel()

	if err := s.shareServer.Shutdown(ctx); err != nil {
		s.logger.Error("Share server shutdown error", zap.Error(err))
	}

	err := s.srv.Shutdown(ctx)

	// Write the audit entries still queued (the last requests and worker runs)
	if s.audit != nil {
		s.audit.Stop(10 * time.Second)
	}
	if s.webhooks != nil {
		s.webhooks.Stop(5 * time.Second)
	}

	if err != nil {
		return fmt.Errorf("server forced to shutdown: %w", err)
	}

	s.logger.Info("Server shutdown complete")
	return nil
}
