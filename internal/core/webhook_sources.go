package core

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"goonhub/internal/data"

	"go.uber.org/zap"
)

// formatWebhookBytes shows a size in binary units ("14.2 GB").
func formatWebhookBytes(b int64) string {
	const unit = 1024
	if b < unit {
		return fmt.Sprintf("%d B", b)
	}
	div, exp := int64(unit), 0
	for n := b / unit; n >= unit && exp < 4; n /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(b)/float64(div), "KMGTP"[exp])
}

// formatWebhookDuration shows a duration rounded to the second ("4m12s").
func formatWebhookDuration(d time.Duration) string {
	return d.Round(time.Second).String()
}

// detailInt reads a number of audit details (int after Record, float64 after a JSON round trip).
func detailInt(d map[string]any, key string) int64 {
	switch v := d[key].(type) {
	case int:
		return int64(v)
	case int64:
		return v
	case uint:
		return int64(v)
	case float64:
		return int64(v)
	case json.Number:
		n, _ := v.Int64()
		return n
	}
	return 0
}

func detailString(d map[string]any, key string) string {
	if s, ok := d[key].(string); ok {
		return s
	}
	return ""
}

// onAuditEntry turns a stored audit entry into webhook events (called by the audit writer:
// only builds events and hands them over).
func (s *WebhookService) onAuditEntry(e data.AuditEntry) {
	for _, ev := range webhookEventsFromAudit(e) {
		s.Emit(ev)
	}
}

// auditActorName is who did an audited action.
func auditActorName(e data.AuditEntry) string {
	if e.ActorKind == data.AuditActorSystem {
		return "System"
	}
	if e.ActorUsername != "" {
		return e.ActorUsername
	}
	return "Someone"
}

// webhookEventsFromAudit maps an audit entry to its typed event (webhookAuditSources) and to
// the audit.action event.
func webhookEventsFromAudit(e data.AuditEntry) []WebhookEvent {
	var out []WebhookEvent
	ok := e.Status == data.AuditStatusSuccess
	details := map[string]any(e.Details)
	switch webhookAuditSources[e.Action] {
	case WebhookEventScenesAdded:
		if ok {
			item := WebhookItem{Title: e.ResourceLabel}
			if e.ResourceType == "scene" && e.ResourceID != "" {
				item.Path = "/watch/" + e.ResourceID
				item.Image = sceneImage(e.ResourceID)
			}
			if item.Title == "" {
				verb := "Uploaded"
				if e.Action == "import.scene" {
					verb = "Imported"
				}
				item.Title = verb + " by " + auditActorName(e)
			}
			out = append(out, WebhookEvent{Type: WebhookEventScenesAdded, Items: []WebhookItem{item}, Count: 1, Path: "/search?sort=created_at_desc"})
		}
	case WebhookEventTrashPurged:
		deleted, failed := detailInt(details, "deleted"), detailInt(details, "failed")
		what := "Trash auto-purge"
		if e.Action == AuditActionDupScheduledDel {
			what = "Scheduled deletion of resolved duplicates"
		}
		fields := []WebhookField{{"Deleted", strconv.FormatInt(deleted, 10), true}}
		if size := detailInt(details, "size_bytes"); size > 0 {
			fields = append(fields, WebhookField{"Freed", formatWebhookBytes(size), true})
		}
		if failed > 0 {
			fields = append(fields, WebhookField{"Failed", strconv.FormatInt(failed, 10), true})
		}
		if days := detailInt(details, "retention_days"); days > 0 {
			fields = append(fields, WebhookField{"Retention", fmt.Sprintf("%d days", days), true})
		}
		desc := ""
		if titles, okT := details["titles"].([]any); okT && len(titles) > 0 {
			var names []string
			for i, t := range titles {
				if i == 5 {
					break
				}
				if s, okS := t.(string); okS && s != "" {
					names = append(names, "• "+escapeDiscordMarkdown(cutText(s, 120)))
				}
			}
			desc = strings.Join(names, "\n")
		}
		out = append(out, WebhookEvent{
			Type: WebhookEventTrashPurged, Title: fmt.Sprintf("%s deleted %s", what, plural(int(deleted), "scene", "scenes")),
			Description: desc, Fields: fields, Count: int(deleted), Failed: !ok, Path: "/settings?tab=audit",
		})
	case WebhookEventLoginFailed:
		who := e.ActorUsername
		if who == "" {
			who = "(no username)"
		}
		title := who
		if e.IP != "" {
			title += " from " + e.IP
		}
		if e.Action == AuditActionLoginBlocked {
			title += " (locked)"
		}
		out = append(out, WebhookEvent{Type: WebhookEventLoginFailed, Items: []WebhookItem{{Title: title}}, Count: 1, Path: "/settings?tab=audit"})
	case WebhookEventLockout:
		fields := []WebhookField{}
		if e.IP != "" {
			fields = append(fields, WebhookField{"IP", e.IP, true})
		}
		out = append(out, WebhookEvent{
			Type: WebhookEventLockout, Title: fmt.Sprintf("Account %s locked after failed sign-ins", e.ActorUsername),
			Fields: fields, Path: "/settings?tab=audit", Failed: true,
		})
	case WebhookEventUserCreated:
		if ok {
			name := detailString(details, "username")
			if name == "" {
				name = e.ResourceLabel
			}
			ev := WebhookEvent{Type: WebhookEventUserCreated, Title: "New user: " + name, Fields: []WebhookField{{"By", auditActorName(e), true}}}
			if role := detailString(details, "role"); role != "" {
				ev.Fields = append([]WebhookField{{"Role", role, true}}, ev.Fields...)
			}
			if name != "" {
				ev.Path = "/u/" + name
			}
			out = append(out, ev)
		}
	case WebhookEventPublicLobby:
		if ok && detailString(details, "visibility") == "public" {
			title := auditActorName(e) + " opened a public lobby"
			if name := detailString(details, "name"); name != "" {
				title += ": " + name
			}
			out = append(out, WebhookEvent{Type: WebhookEventPublicLobby, Title: title, Path: "/together"})
		}
	}

	// Every entry is an audit.action candidate (the webhook filters pick them)
	result := "Succeeded"
	if !ok {
		result = "Failed"
		if e.HTTPStatus != nil {
			result += fmt.Sprintf(" (%d)", *e.HTTPStatus)
		}
	}
	summary := e.Summary
	if summary == "" {
		summary = e.Action
	}
	fields := []WebhookField{{"Action", "`" + e.Action + "`", true}, {"Result", result, true}}
	if msg := detailString(details, "error"); msg != "" && !ok {
		fields = append(fields, WebhookField{"Error", msg, false})
	}
	if n := detailInt(details, "count"); n > 1 {
		fields = append(fields, WebhookField{"Items", strconv.FormatInt(n, 10), true})
	}
	desc := e.ResourceLabel
	if desc == "" && e.ResourceType != "" && e.ResourceID != "" {
		desc = e.ResourceType + " #" + e.ResourceID
	}
	out = append(out, WebhookEvent{
		Type: WebhookEventAuditAction, Severity: e.Severity, Title: auditActorName(e) + ": " + summary,
		Description: escapeDiscordMarkdown(desc), Fields: fields, Path: "/settings?tab=audit",
		Image:  auditResourceImage(e.ResourceType, e.ResourceID),
		Failed: !ok, Action: e.Action, Category: e.Category, AuditSeverity: e.Severity, At: e.CreatedAt,
	})
	return out
}

func (s *WebhookService) runBus(done <-chan struct{}, ch <-chan SceneEvent) {
	for {
		select {
		case <-done:
			return
		case ev, ok := <-ch:
			if !ok {
				return
			}
			s.mu.RLock()
			wantBus := s.wantBus
			s.mu.RUnlock()
			for _, out := range webhookEventsFromBus(ev, wantBus) {
				s.Emit(out)
			}
		}
	}
}

// busData returns the data of a live event as a map (structs through JSON).
func busData(v any) map[string]any {
	switch t := v.(type) {
	case nil:
		return nil
	case map[string]any:
		return t
	}
	raw, err := json.Marshal(v)
	if err != nil {
		return nil
	}
	var m map[string]any
	if json.Unmarshal(raw, &m) != nil {
		return nil
	}
	return m
}

// webhookEventsFromBus maps a live event to its typed event (webhookBusSources) and, when a
// webhook listens to them, to the bus.event event.
func webhookEventsFromBus(ev SceneEvent, wantBus bool) []WebhookEvent {
	var out []WebhookEvent
	switch webhookBusSources[ev.Type] {
	case WebhookEventScenesAdded:
		d := busData(ev.Data)
		id := detailInt(d, "scene_id")
		title := detailString(d, "title")
		if title == "" {
			title = fmt.Sprintf("Scene #%d", id)
		}
		item := WebhookItem{Title: title}
		if id > 0 {
			item.Path = fmt.Sprintf("/watch/%d", id)
			item.Image = sceneImage(strconv.FormatInt(id, 10))
		}
		out = append(out, WebhookEvent{Type: WebhookEventScenesAdded, Items: []WebhookItem{item}, Count: 1, Path: "/search?sort=created_at_desc"})
	case WebhookEventScanStarted:
		out = append(out, WebhookEvent{Type: WebhookEventScanStarted, Title: "Library scan started", Path: "/settings?tab=storage"})
	case WebhookEventScanFinished:
		if scan, ok := ev.Data.(*data.ScanHistory); ok && scan != nil {
			status := strings.TrimPrefix(ev.Type, "scan:")
			w := WebhookEvent{
				Type: WebhookEventScanFinished, Title: "Library scan " + status, Path: "/settings?tab=storage",
				Failed: status == "failed", Count: scan.VideosAdded,
				Fields: []WebhookField{
					{"Added", strconv.Itoa(scan.VideosAdded), true},
					{"Removed", strconv.Itoa(scan.VideosRemoved), true},
					{"Moved", strconv.Itoa(scan.VideosMoved), true},
					{"Copies", strconv.Itoa(scan.CopiesFound), true},
					{"Errors", strconv.Itoa(scan.Errors), true},
				},
			}
			if scan.CompletedAt != nil {
				w.Fields = append(w.Fields, WebhookField{"Duration", formatWebhookDuration(scan.CompletedAt.Sub(scan.StartedAt)), true})
			}
			switch status {
			case "failed":
				w.Severity = WebhookSeverityWarning
			case "completed":
				w.Severity = WebhookSeveritySuccess
			}
			out = append(out, w)
		}
	case WebhookEventJobsFailed:
		phase := detailString(busData(ev.Data), "phase")
		if phase == "" {
			phase = "unknown phase"
		}
		out = append(out, WebhookEvent{Type: WebhookEventJobsFailed, Items: []WebhookItem{{Title: phase}}, Count: 1, Path: "/settings?tab=jobs&subtab=history&status=failed"})
	case WebhookEventJobsDeadLetter:
		phase := detailString(busData(ev.Data), "phase")
		if phase == "" {
			phase = "unknown phase"
		}
		out = append(out, WebhookEvent{Type: WebhookEventJobsDeadLetter, Items: []WebhookItem{{Title: phase}}, Count: 1, Path: "/settings?tab=jobs&subtab=dlq"})
	case WebhookEventTorrentCompleted, WebhookEventTorrentError, WebhookEventTorrentDiskGuard:
		out = append(out, torrentWebhookEvents(ev)...)
	}
	if wantBus && ev.UserID == 0 {
		out = append(out, webhookBusEvent(ev))
	}
	return out
}

// webhookBusEvent is the generic message of a live event: its type and up to ten small
// fields of its data (secret-looking keys left out).
func webhookBusEvent(ev SceneEvent) WebhookEvent {
	out := WebhookEvent{Type: WebhookEventBusEvent, Title: ev.Type, BusType: ev.Type}
	if ev.SceneID > 0 {
		out.Path = fmt.Sprintf("/watch/%d", ev.SceneID)
		out.Image = sceneImage(strconv.FormatUint(uint64(ev.SceneID), 10))
		out.Fields = append(out.Fields, WebhookField{"scene_id", strconv.FormatUint(uint64(ev.SceneID), 10), true})
	}
	d := busData(ev.Data)
	keys := make([]string, 0, len(d))
	for k := range d {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if len(out.Fields) >= 10 {
			break
		}
		if isAuditSecretKey(k) {
			continue
		}
		var val string
		switch v := d[k].(type) {
		case string:
			val = v
		case bool, float64, int, int64, uint, json.Number:
			val = fmt.Sprint(v)
		default:
			continue
		}
		if val == "" {
			continue
		}
		out.Fields = append(out.Fields, WebhookField{k, cutText(escapeDiscordMarkdown(val), 200), true})
	}
	return out
}

// DuplicatesFound is the hook of the matching service: a scene was found to duplicate others.
func (s *WebhookService) DuplicatesFound(sceneID uint, matched int) {
	s.Emit(WebhookEvent{
		Type: WebhookEventDuplicatesFound, Count: 1, Path: "/duplicates",
		Items: []WebhookItem{{
			Title: fmt.Sprintf("Scene #%d (%s)", sceneID, plural(matched, "match", "matches")), Path: fmt.Sprintf("/watch/%d", sceneID),
			Image: sceneImage(strconv.FormatUint(uint64(sceneID), 10)),
		}},
	})
}

// HealthCheckFinished is the hook of the library health service: a finished check that found
// missing or unreadable files is reported.
func (s *WebhookService) HealthCheckFinished(check data.LibraryHealthCheck) {
	problems := check.Missing + check.Unreadable
	if problems == 0 {
		return
	}
	s.Emit(WebhookEvent{
		Type: WebhookEventHealthProblems, Title: fmt.Sprintf("Library health check found %s", plural(problems, "problem", "problems")),
		Count: problems, Path: "/settings?tab=health",
		Fields: []WebhookField{
			{"Missing", strconv.Itoa(check.Missing), true},
			{"Unreadable", strconv.Itoa(check.Unreadable), true},
			{"Checked", strconv.Itoa(check.Checked), true},
		},
	})
}

func (s *WebhookService) runMonitor(done <-chan struct{}) {
	// First pass: learn the current state without reporting it
	s.checkWorkers(true)
	s.checkDisks()
	ticker := time.NewTicker(s.cfg.MonitorInterval)
	defer ticker.Stop()
	for {
		select {
		case <-done:
			return
		case <-ticker.C:
			s.checkWorkers(false)
			s.checkDisks()
			// changes made outside the API (SQL) are picked up too
			_ = s.reload(context.Background())
		}
	}
}

// checkWorkers reports the remote workers that came online or went offline.
func (s *WebhookService) checkWorkers(initial bool) {
	if s.workers == nil {
		return
	}
	list, err := s.workers()
	if err != nil {
		s.logger.Debug("Webhook monitor: failed to list workers", zap.Error(err))
		return
	}
	for _, w := range list {
		prev, known := s.workerStatus[w.ID]
		s.workerStatus[w.ID] = w.Status
		if initial || !known || prev == w.Status {
			continue
		}
		switch {
		case w.Status == webhookWorkerOnline:
			s.Emit(WebhookEvent{Type: WebhookEventWorkerOnline, Title: fmt.Sprintf("Remote worker %s is online", w.Name), Path: "/settings?tab=workers"})
		case prev == webhookWorkerOnline && w.Status == webhookWorkerOffline:
			s.Emit(WebhookEvent{Type: WebhookEventWorkerOffline, Title: fmt.Sprintf("Remote worker %s is offline", w.Name), Path: "/settings?tab=workers"})
		}
	}
}

// checkDisks reports a storage path whose free space fell under low_disk_percent, once until
// it is back above (plus one point).
func (s *WebhookService) checkDisks() {
	if s.storage == nil || s.cfg.LowDiskPercent <= 0 {
		return
	}
	paths, usage, err := s.storage.ListWithDiskUsage()
	if err != nil {
		s.logger.Debug("Webhook monitor: failed to read the disk usage", zap.Error(err))
		return
	}
	for _, p := range paths {
		u := usage[p.ID]
		if u == nil || u.TotalBytes == 0 {
			continue
		}
		freePct := float64(u.FreeBytes) / float64(u.TotalBytes) * 100
		switch {
		case freePct < s.cfg.LowDiskPercent && !s.diskLow[p.ID]:
			s.diskLow[p.ID] = true
			s.Emit(WebhookEvent{
				Type: WebhookEventLowDiskSpace, Title: "Low disk space on " + p.Name, Path: "/settings?tab=storage",
				Fields: []WebhookField{
					{"Free", fmt.Sprintf("%s (%.1f%%)", formatWebhookBytes(int64(u.FreeBytes)), freePct), true},
					{"Total", formatWebhookBytes(int64(u.TotalBytes)), true},
				},
			})
		case freePct >= s.cfg.LowDiskPercent+1:
			s.diskLow[p.ID] = false
		}
	}
}
