package core

import (
	"context"
	"sync"
	"time"

	"goonhub/internal/config"
	"goonhub/internal/data"

	"go.uber.org/zap"
)

// ActivityService records the actions of the users for the friends activity feed and reads
// the feed of a viewer (docs/ACTIVITY_FEED.md). Recording is called by the services where the
// action happens (likes, ratings, O, markers, playlists, profile lists, friendships, follows,
// public lobbies): it is cheap (one or two queries), never fails the action (errors are logged)
// and coalesces repeated actions. Everything is filtered when the feed is read: what is stored
// is never shown without the privacy, permission and visibility checks of the viewer.
type ActivityService struct {
	repo     data.ActivityRepository
	privacy  *PrivacyService
	eventBus *EventBus
	cfg      config.SocialConfig
	logger   *zap.Logger
	now      func() time.Time

	// Live "new activities" pushes, made by one goroutine (Start) so that the action does not
	// wait for the audience lookup (bounded queue: pushes beyond it are dropped).
	pushes    chan activityPush
	stop      chan struct{}
	wg        sync.WaitGroup
	startOnce sync.Once
	stopOnce  sync.Once
}

// activityPush is a new activity whose audience should be told.
type activityPush struct {
	actorID uint
	kind    string
}

// activityWriteTimeout bounds the queries of a recording (they run outside the request).
const activityWriteTimeout = 5 * time.Second

// activityPushBuffer is the number of pending pushes; more are dropped (the next feed read or
// unread count is still exact).
const activityPushBuffer = 256

// activityCleanupBatch is the number of rows deleted per statement by the retention cleanup.
const activityCleanupBatch = 5000

func NewActivityService(repo data.ActivityRepository, privacy *PrivacyService, eventBus *EventBus, cfg config.SocialConfig, logger *zap.Logger) *ActivityService {
	return &ActivityService{
		repo:     repo,
		privacy:  privacy,
		eventBus: eventBus,
		cfg:      cfg,
		logger:   logger.With(zap.String("service", "activity")),
		now:      func() time.Time { return time.Now().UTC() },
		pushes:   make(chan activityPush, activityPushBuffer),
		stop:     make(chan struct{}),
	}
}

// coalesceWindow is the window in which a repeated action updates the same activity and an
// undo removes it.
func (s *ActivityService) coalesceWindow() time.Duration {
	if s.cfg.ActivityCoalesceMinutes <= 0 {
		return 0
	}
	return time.Duration(s.cfg.ActivityCoalesceMinutes) * time.Minute
}

// groupWindow is the time span of one feed item (activities of one user and kind).
func (s *ActivityService) groupWindow() time.Duration {
	if s.cfg.ActivityGroupWindowMinutes <= 0 {
		return 6 * time.Hour
	}
	return time.Duration(s.cfg.ActivityGroupWindowMinutes) * time.Minute
}

// Start runs the pushes and the retention cleanup until Stop.
func (s *ActivityService) Start() {
	if s == nil {
		return
	}
	s.startOnce.Do(func() {
		s.wg.Add(2)
		go s.pushLoop()
		go s.cleanupLoop()
	})
}

// Stop ends the goroutines of Start (pending pushes are dropped).
func (s *ActivityService) Stop() {
	if s == nil || s.stop == nil {
		return
	}
	s.stopOnce.Do(func() {
		close(s.stop)
		s.wg.Wait()
	})
}

func (s *ActivityService) pushLoop() {
	defer s.wg.Done()
	for {
		select {
		case <-s.stop:
			return
		case p := <-s.pushes:
			ctx, cancel := context.WithTimeout(context.Background(), activityWriteTimeout)
			s.pushNew(ctx, p)
			cancel()
		}
	}
}

func (s *ActivityService) cleanupLoop() {
	defer s.wg.Done()
	interval := time.Duration(s.cfg.ActivityCleanupMinutes) * time.Minute
	if interval <= 0 {
		interval = time.Hour
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	s.Cleanup(context.Background())
	for {
		select {
		case <-s.stop:
			return
		case <-ticker.C:
			s.Cleanup(context.Background())
		}
	}
}

// Cleanup deletes the activities older than the retention (social.activity_retention_days,
// 0 keeps them forever). Returns the number of rows deleted.
func (s *ActivityService) Cleanup(ctx context.Context) int64 {
	if s.cfg.ActivityRetentionDays <= 0 {
		return 0
	}
	before := s.now().Add(-time.Duration(s.cfg.ActivityRetentionDays) * 24 * time.Hour)
	var total int64
	for {
		n, err := s.repo.DeleteOlderThan(ctx, before, activityCleanupBatch)
		if err != nil {
			s.logger.Warn("failed to delete old activities", zap.Error(err))
			break
		}
		total += n
		if n < activityCleanupBatch {
			break
		}
		select {
		case <-s.stop:
			return total
		default:
		}
	}
	if total > 0 {
		s.logger.Info("old activities deleted", zap.Int64("count", total), zap.Int("retention_days", s.cfg.ActivityRetentionDays))
	}
	return total
}

// pushNew tells the users whose feed may show a new activity of the actor (followers and
// friends in the audience of the actor's feed item and of the kind's items) that their feed
// has news. The event carries nothing: the client asks for its unread count, which applies
// every read-time check.
func (s *ActivityService) pushNew(ctx context.Context, p activityPush) {
	if s.eventBus == nil {
		return
	}
	spec, ok := activityKindByName(p.kind)
	if !ok {
		return
	}
	ids, err := s.repo.FeedAudienceIDs(ctx, p.actorID)
	if err != nil {
		s.logger.Warn("failed to read the feed audience", zap.Uint("user_id", p.actorID), zap.Error(err))
		return
	}
	if len(ids) == 0 {
		return
	}
	for _, item := range append([]string{PrivacyFeed}, spec.PrivacyItems...) {
		members, err := s.privacy.AudienceMembers(ctx, p.actorID, item)
		if err != nil {
			s.logger.Warn("failed to read a privacy audience", zap.String("item", item), zap.Error(err))
			return
		}
		kept := ids[:0]
		for _, id := range ids {
			if members.Contains(id) {
				kept = append(kept, id)
			}
		}
		ids = kept
		if len(ids) == 0 {
			return
		}
	}
	s.eventBus.PublishToUsers(ids, SceneEvent{Type: EventFeedNew})
}

// queuePush queues the push of a new activity (dropped when the queue is full).
func (s *ActivityService) queuePush(actorID uint, kind string) {
	if s.pushes == nil {
		return
	}
	select {
	case s.pushes <- activityPush{actorID: actorID, kind: kind}:
	default:
	}
}
