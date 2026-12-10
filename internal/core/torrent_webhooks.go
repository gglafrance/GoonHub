package core

import (
	"fmt"
	"strconv"
)

// Webhook event types of the qBittorrent integration (docs/WEBHOOKS.md, docs/TORRENTS.md),
// listed in webhookEventList and fed by the live events (webhookBusSources): a torrent
// completed (torrent:completed), entered an error state (torrent:error), the disk guard
// stopped or started downloads (torrent:disk_guard).
var (
	torrentWebhookCompleted = WebhookEventType{
		Key: WebhookEventTorrentCompleted, Category: "torrents", Label: "Torrent completed",
		Description: "Torrents that finished downloading in qBittorrent, as one digest per window", Severity: WebhookSeveritySuccess,
		Digest: true, Filters: []string{WebhookFilterMinCount},
		digestTitle: func(n int) string { return plural(n, "torrent completed", "torrents completed") },
		sample: func() WebhookEvent {
			return WebhookEvent{Type: WebhookEventTorrentCompleted, Count: 2, Path: "/torrents", Items: []WebhookItem{
				{Title: "Studio pack 2024", Path: "/torrents/12"}, {Title: "Sunset session 1080p", Path: "/torrents/13"},
			}}
		},
	}
	torrentWebhookError = WebhookEventType{
		Key: WebhookEventTorrentError, Category: "torrents", Label: "Torrent error",
		Description: "Torrents that entered an error state (error, missing files), as one digest per window", Severity: WebhookSeverityWarning,
		Digest: true, Filters: []string{WebhookFilterMinCount},
		digestTitle: func(n int) string { return plural(n, "torrent in error", "torrents in error") },
		sample: func() WebhookEvent {
			return WebhookEvent{Type: WebhookEventTorrentError, Count: 1, Path: "/torrents/health", Items: []WebhookItem{
				{Title: "Studio pack 2024 (missing files)", Path: "/torrents/12"},
			}}
		},
	}
	torrentWebhookDiskGuard = WebhookEventType{
		Key: WebhookEventTorrentDiskGuard, Category: "torrents", Label: "Disk guard",
		Description: "The disk guard stopped downloads because free space ran low, or started them again", Severity: WebhookSeverityWarning,
		sample: func() WebhookEvent {
			return WebhookEvent{Type: WebhookEventTorrentDiskGuard, Title: "Disk guard stopped 3 downloads on Data2", Path: "/torrents/health",
				Fields: []WebhookField{{"Free", "18.2 GiB", true}, {"Torrents", "3", true}}}
		},
	}
)

// torrentWebhookEvents maps a torrent live event to its webhook event.
func torrentWebhookEvents(ev SceneEvent) []WebhookEvent {
	d := busData(ev.Data)
	id := detailInt(d, "id")
	name := detailString(d, "name") // digest item titles are escaped by the formatter
	page := "/torrents"
	if id > 0 {
		page = fmt.Sprintf("/torrents/%d", id)
	}
	switch ev.Type {
	case TorrentCompletedEvent:
		return []WebhookEvent{{Type: WebhookEventTorrentCompleted, Count: 1, Path: "/torrents", Items: []WebhookItem{{Title: name, Path: page}}}}
	case TorrentErrorEvent:
		title := name
		if detailString(d, "state") == "missingFiles" {
			title += " (missing files)"
		}
		return []WebhookEvent{{Type: WebhookEventTorrentError, Count: 1, Path: "/torrents/health", Items: []WebhookItem{{Title: title, Path: page}}}}
	case TorrentDiskGuardEvent:
		count := detailInt(d, "count")
		storage := escapeDiscordMarkdown(detailString(d, "storage_name"))
		w := WebhookEvent{Type: WebhookEventTorrentDiskGuard, Path: "/torrents/health", Count: int(count),
			Fields: []WebhookField{{"Free", formatWebhookBytes(detailInt(d, "free")), true}, {"Torrents", strconv.FormatInt(count, 10), true}}}
		if detailString(d, "action") == "resumed" {
			w.Severity = WebhookSeveritySuccess
			w.Title = fmt.Sprintf("Disk guard started %s again on %s", plural(int(count), "download", "downloads"), storage)
		} else {
			w.Title = fmt.Sprintf("Disk guard stopped %s on %s", plural(int(count), "download", "downloads"), storage)
		}
		var names []string
		switch v := d["names"].(type) {
		case []string:
			names = v
		case []any:
			for _, n := range v {
				if s, ok := n.(string); ok {
					names = append(names, s)
				}
			}
		}
		for i, n := range names {
			if i == 0 {
				w.Description = escapeDiscordMarkdown(n)
			} else {
				w.Description += "\n" + escapeDiscordMarkdown(n)
			}
		}
		return []WebhookEvent{w}
	}
	return nil
}
