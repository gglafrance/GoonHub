package swipe

import (
	"fmt"
	"time"

	"go.uber.org/zap"

	"goonhub/internal/apperrors"
	"goonhub/internal/data"
)

// shutdownTimeout bounds the wait for a sweep at shutdown.
const shutdownTimeout = 5 * time.Second

// Settings gives the instance settings (Settings > Swipe Match).
func (s *Service) Settings() (*data.SwipeSettings, error) {
	st, err := s.repo.GetSettings()
	if err != nil {
		return nil, internalErr("failed to read the Swipe Match settings", err)
	}
	return st, nil
}

// UpdateSettings saves the instance settings. The running sessions keep their deck, members and
// expiry; turned off, nobody reaches them until it is on again.
func (s *Service) UpdateSettings(a Actor, in data.SwipeSettings) (*data.SwipeSettings, error) {
	for _, f := range []struct {
		field     string
		value     int
		low, high int
	}{
		{"max_participants", in.MaxParticipants, 2, 50},
		{"max_deck_size", in.MaxDeckSize, minDeckSize, 1000},
		{"default_deck_size", in.DefaultDeckSize, minDeckSize, in.MaxDeckSize},
		{"default_min_duration", in.DefaultMinDuration, 0, maxDuration},
		{"session_lifetime_hours", in.SessionLifetimeHours, 1, 8760},
		{"max_active_sessions", in.MaxActiveSessions, 1, 100},
		{"retention_days", in.RetentionDays, 0, 3650},
	} {
		if f.value < f.low || f.value > f.high {
			return nil, apperrors.NewValidationErrorWithField(f.field, fmt.Sprintf("%s must be between %d and %d", f.field, f.low, f.high))
		}
	}
	in.UpdatedBy = &a.ID
	if err := s.repo.SaveSettings(&in); err != nil {
		return nil, internalErr("failed to save the Swipe Match settings", err)
	}
	s.logger.Info("Swipe Match settings updated", zap.Uint("user_id", a.ID), zap.Bool("enabled", in.Enabled))
	return s.Settings()
}

// Start runs the sweep of the expired sessions until Stop.
func (s *Service) Start() {
	s.manager.Go("swipe-sweep", func(done <-chan struct{}) {
		ticker := time.NewTicker(sweepInterval)
		defer ticker.Stop()
		for {
			s.Sweep()
			select {
			case <-done:
				return
			case <-ticker.C:
			}
		}
	})
}

// Stop ends the sweep.
func (s *Service) Stop() {
	s.stopOnce.Do(func() {
		if err := s.manager.Shutdown(shutdownTimeout); err != nil {
			s.logger.Warn("Swipe Match did not stop in time", zap.Error(err))
		}
	})
}

// Sweep closes the sessions past their expiry (or left with one member) and deletes those
// ended longer ago than the retention. Their votes go with them; no scene is touched.
func (s *Service) Sweep() {
	now := s.now()
	over, err := s.repo.EndDue(now)
	if err != nil {
		s.logger.Error("Failed to close the expired Swipe Match sessions", zap.Error(err))
		return
	}
	for i := range over {
		s.notifyOver(&over[i], ChangeEnded)
	}
	st, err := s.repo.GetSettings()
	if err != nil {
		s.logger.Error("Failed to read the Swipe Match settings", zap.Error(err))
		return
	}
	if st.RetentionDays <= 0 {
		return
	}
	n, err := s.repo.PurgeEnded(now.AddDate(0, 0, -st.RetentionDays))
	if err != nil {
		s.logger.Error("Failed to delete the old Swipe Match sessions", zap.Error(err))
	} else if n > 0 {
		s.logger.Info("Old Swipe Match sessions deleted", zap.Int64("count", n))
	}
}
