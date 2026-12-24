package api

import (
	"goonhub/internal/api/middleware"
	"goonhub/internal/api/v1/handler"
	"goonhub/internal/config"
	"goonhub/internal/core"

	"github.com/gin-gonic/gin"
)

// RouterExtras carries the optional parts of the router (audit log, docs/AUDIT_LOG.md). A
// zero value disables them.
type RouterExtras struct {
	// Audit records the requests; nil (or audit.enabled false) records nothing
	Audit *core.AuditService
	// AuditConfig gives the route exclusions and the sign-in recording
	AuditConfig config.AuditConfig
	// AuditHandler serves /audit; nil: no routes
	AuditHandler *handler.AuditHandler
	// Users finds the account of a sign-in username (login entries)
	Users middleware.UserLookup
	// WebhookHandler serves /admin/webhooks (docs/WEBHOOKS.md); nil: no routes
	WebhookHandler *handler.WebhookHandler
	// TorrentHandler serves /torrents and /admin/torrents (docs/TORRENTS.md); nil: no routes
	TorrentHandler *handler.TorrentHandler
	// FeedHandler serves /social/feed (docs/ACTIVITY_FEED.md); nil: no routes
	FeedHandler *handler.FeedHandler
	// IntegrityHandler serves /admin/integrity and /scenes/:id/integrity
	// (docs/INTEGRITY_CHECK.md); nil: no routes
	IntegrityHandler *handler.IntegrityHandler
	// MosaicHandler serves /mosaics, the saved mosaics (docs/MOSAIC.md); nil: no routes
	MosaicHandler *handler.MosaicHandler
	// SwipeHandler serves /swipe and /admin/swipe-settings, Swipe Match (docs/SWIPE_MATCH.md);
	// nil: no routes
	SwipeHandler *handler.SwipeHandler
	// PMVHandler serves /pmv and /admin/pmv, the PMV generator (docs/PMV.md); nil: no routes
	PMVHandler *handler.PMVHandler
	// LibraryMapHandler serves /library-map (docs/LIBRARY_MAP.md); nil: no routes
	LibraryMapHandler *handler.LibraryMapHandler
	// DuelHandler serves /duels and /admin/duel-settings (docs/DUELS.md); nil: no routes
	DuelHandler *handler.DuelHandler
	// TierListHandler serves /tier-lists (docs/TIER_LISTS.md); nil: no routes
	TierListHandler *handler.TierListHandler
	// TVHandler serves /tv and /admin/tv, the TV channels (docs/TV_CHANNELS.md); nil: no routes
	TVHandler *handler.TVHandler
	// TracklistHandler serves /scenes/:id/tracklist and /admin/tracklists (docs/TRACKLISTS.md);
	// nil: no routes
	TracklistHandler *handler.TracklistHandler
}

func (e RouterExtras) auditEnabled() bool {
	return e.Audit != nil && e.AuditConfig.Enabled
}

// noop lets the request through.
func noop(c *gin.Context) { c.Next() }

// requestAudit is the audit middleware of the protected API.
func (e RouterExtras) requestAudit() gin.HandlerFunc {
	if !e.auditEnabled() {
		return noop
	}
	return middleware.Audit(e.Audit, middleware.AuditOptions{
		Routes:   auditRoutes,
		Excluded: middleware.BuildAuditExclusions(auditExcludedRoutes, e.AuditConfig.IncludeRoutes, e.AuditConfig.ExcludeRoutes),
	})
}

// loginAudit records the sign-ins.
func (e RouterExtras) loginAudit(auth *core.AuthService) gin.HandlerFunc {
	if !e.auditEnabled() {
		return noop
	}
	var lockout middleware.LockoutChecker
	if auth != nil {
		lockout = auth
	}
	return middleware.AuditLogin(e.Audit, lockout, e.Users, e.AuditConfig.RecordLoginSuccess)
}
