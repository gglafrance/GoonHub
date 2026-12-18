package core

import (
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"goonhub/internal/data"
	"goonhub/internal/infrastructure/qbittorrent"
)

// Tracker dashboard (GET /torrents/trackers): statistics per tracker host computed from the
// live torrents, the tracker messages of the running torrents (read periodically, passkeys
// removed) and the daily snapshots (torrent_tracker_snapshots).

// TrackerTorrentRef is a torrent listed on the tracker dashboard.
type TrackerTorrentRef struct {
	ID          uint   `json:"id"`
	Name        string `json:"name"`
	State       string `json:"state"`
	SeedingTime int64  `json:"seeding_time"`
	// Remaining seeding time (seconds) before the minimum of the policy (hit-and-run list)
	Remaining int64 `json:"remaining,omitempty"`
	// Kind of issue: unregistered, tracker_error, error, missing_files
	Kind    string `json:"kind,omitempty"`
	Message string `json:"message,omitempty"`
}

// TrackerPolicySummary is the policy applied to a tracker.
type TrackerPolicySummary struct {
	ID                uint    `json:"id"`
	Default           bool    `json:"default"`
	Enabled           bool    `json:"enabled"`
	MinSeedingMinutes int     `json:"min_seeding_minutes"`
	TargetRatio       float64 `json:"target_ratio"`
	MaxActive         int     `json:"max_active"`
}

// TrackerStats are the statistics of one tracker host.
type TrackerStats struct {
	Host        string               `json:"tracker_host"`
	Policy      TrackerPolicySummary `json:"policy"`
	Torrents    int                  `json:"torrents"`
	Complete    int                  `json:"complete"`
	Downloading int                  `json:"downloading"`
	Seeding     int                  `json:"seeding"`
	Stopped     int                  `json:"stopped"`
	Managed     int                  `json:"managed"`
	// files:view_size
	TotalSize  *int64 `json:"total_size,omitempty"`
	Uploaded   *int64 `json:"uploaded,omitempty"`
	Downloaded *int64 `json:"downloaded,omitempty"`
	// Ratio is uploaded / downloaded (nil when nothing was downloaded); AverageRatio the mean
	// of the torrents' ratios
	Ratio        *float64 `json:"ratio"`
	AverageRatio float64  `json:"average_ratio"`
	// Seeding time of the complete torrents (seconds)
	SeedingTimeTotal  int64 `json:"seeding_time_total"`
	SeedingTimeAvg    int64 `json:"seeding_time_avg"`
	SeedingTimeMedian int64 `json:"seeding_time_median"`
	// MetMinimum: complete torrents past the minimum seeding time of their policy
	MetMinimum int `json:"met_minimum"`
	// HnRRisk: complete torrents below the minimum seeding time and not seeding (first 200)
	HnRRisk      []TrackerTorrentRef `json:"hnr_risk"`
	HnRRiskCount int                 `json:"hnr_risk_count"`
	// Issues: unregistered, tracker errors, errored torrents, missing files (first 200)
	Issues     []TrackerTorrentRef `json:"issues"`
	IssueCount int                 `json:"issue_count"`
	// URLs: announce URLs (torrents:trackers only, they carry passkeys)
	URLs []string `json:"urls,omitempty"`

	uploaded, downloaded, totalSize int64
}

// trackerListLimit bounds the torrent lists of a tracker.
const trackerListLimit = 200

// trackerMessage is the last tracker state read for a torrent.
type trackerMessage struct {
	Status       int
	Msg          string
	Unregistered bool
	Error        bool
	CheckedAt    time.Time
}

// unregisteredPattern matches the messages of trackers that do not know a torrent any more.
var unregisteredPattern = regexp.MustCompile(`(?i)unregistered|not registered|torrent not found|infohash not found|unknown torrent|torrent does not exist|torrent (has been |was )?deleted|trumped|nuked`)

// isUnregisteredMessage reports whether a tracker message says the torrent is unknown.
func isUnregisteredMessage(msg string) bool {
	return msg != "" && unregisteredPattern.MatchString(msg)
}

// passkeyPattern finds long hexadecimal or base64-like tokens (passkeys echoed in messages).
var passkeyPattern = regexp.MustCompile(`[A-Za-z0-9]{24,}`)

// urlPattern finds URLs in a message.
var urlPattern = regexp.MustCompile(`(?i)\b(?:https?|udp)://[^\s"'<>]+`)

// redactTrackerMessage removes announce URLs and passkey-like tokens from a tracker message.
func redactTrackerMessage(msg string, urls ...string) string {
	for _, u := range urls {
		msg = redactPasskeys(msg, u)
	}
	msg = urlPattern.ReplaceAllString(msg, "[tracker]")
	return passkeyPattern.ReplaceAllString(msg, "[redacted]")
}

// trackerMessageOf summarizes the trackers of a torrent: unregistered when a tracker says so,
// error when no tracker works and one reports an error.
func trackerMessageOf(trackers []qbittorrent.Tracker, now time.Time) trackerMessage {
	out := trackerMessage{Status: -1, CheckedAt: now}
	working := false
	var urls []string
	for _, t := range trackers {
		if strings.HasPrefix(t.URL, "** [") { // DHT, PeX, LSD
			continue
		}
		urls = append(urls, t.URL)
		if t.Status == qbittorrent.TrackerWorking {
			working = true
		}
		if out.Status < 0 || (t.Msg != "" && out.Msg == "") {
			out.Status = t.Status
		}
		if t.Msg != "" && out.Msg == "" {
			out.Msg = t.Msg
		}
		if isUnregisteredMessage(t.Msg) && t.Status != qbittorrent.TrackerWorking {
			out.Unregistered = true
			out.Msg = t.Msg
		}
		if t.Status == qbittorrent.TrackerNotWorking && out.Msg == "" {
			out.Msg = t.Msg
		}
	}
	if !working && !out.Unregistered {
		for _, t := range trackers {
			if t.Status == qbittorrent.TrackerNotWorking {
				out.Error = true
				if t.Msg != "" {
					out.Msg = t.Msg
				}
			}
		}
	}
	if working && !out.Unregistered {
		out.Msg = ""
	}
	out.Msg = redactTrackerMessage(out.Msg, urls...)
	return out
}

// trackerMessageCache keeps the last tracker messages by torrent hash.
type trackerMessageCache struct {
	mu        sync.RWMutex
	byHash    map[string]trackerMessage
	checkedAt time.Time
}

func (c *trackerMessageCache) get(hash string) (trackerMessage, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	m, ok := c.byHash[hash]
	return m, ok
}

func (c *trackerMessageCache) all() map[string]trackerMessage {
	c.mu.RLock()
	defer c.mu.RUnlock()
	out := make(map[string]trackerMessage, len(c.byHash))
	for k, v := range c.byHash {
		out[k] = v
	}
	return out
}

// update stores new messages and drops the torrents no longer present.
func (c *trackerMessageCache) update(msgs map[string]trackerMessage, present map[string]bool, at time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.byHash == nil {
		c.byHash = map[string]trackerMessage{}
	}
	for k, v := range msgs {
		c.byHash[k] = v
	}
	for k := range c.byHash {
		if !present[k] {
			delete(c.byHash, k)
		}
	}
	c.checkedAt = at
}

func (c *trackerMessageCache) lastCheck() time.Time {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.checkedAt
}

func (c *trackerMessageCache) reset() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.byHash = nil
	c.checkedAt = time.Time{}
}

// aggregateTrackerStats computes the statistics per tracker host (every value, not redacted).
func aggregateTrackerStats(torrents []SeedTorrent, policies []data.TorrentSeedingPolicy, messages map[string]trackerMessage) []TrackerStats {
	sp := newSeedPolicies(policies)
	byHost := map[string]*TrackerStats{}
	seeding := map[string][]int64{}
	ratios := map[string]float64{}
	for i := range torrents {
		t := &torrents[i]
		st, ok := byHost[t.Host]
		p := sp.forHost(t.Host)
		if !ok {
			st = &TrackerStats{Host: t.Host, HnRRisk: []TrackerTorrentRef{}, Issues: []TrackerTorrentRef{},
				Policy: TrackerPolicySummary{ID: p.ID, Default: p.TrackerHost == "", Enabled: p.Enabled,
					MinSeedingMinutes: p.MinSeedingMinutes, TargetRatio: p.TargetRatio, MaxActive: p.MaxActive}}
			byHost[t.Host] = st
		}
		st.Torrents++
		st.totalSize += t.Size
		st.uploaded += t.Uploaded
		st.downloaded += t.Downloaded
		ratios[t.Host] += t.Ratio
		if t.Managed {
			st.Managed++
		}
		running := seedRunning(t.State)
		complete := t.Progress >= 1
		switch {
		case complete && running:
			st.Seeding++
		case !complete && running:
			st.Downloading++
		case IsStoppedState(t.State):
			st.Stopped++
		}
		ref := TrackerTorrentRef{ID: t.DBID, Name: t.Name, State: t.State, SeedingTime: t.SeedingTime}
		issue := ""
		msg, hasMsg := messages[t.Hash]
		switch {
		case t.State == qbittorrent.StateMissingFiles || t.Missing:
			issue = "missing_files"
		case hasMsg && msg.Unregistered:
			issue = "unregistered"
		case t.State == qbittorrent.StateError:
			issue = "error"
		case hasMsg && msg.Error:
			issue = "tracker_error"
		}
		if issue != "" {
			st.IssueCount++
			if len(st.Issues) < trackerListLimit {
				ref.Kind = issue
				if hasMsg {
					ref.Message = msg.Msg
				}
				st.Issues = append(st.Issues, ref)
			}
		}
		if !complete {
			continue
		}
		st.Complete++
		seeding[t.Host] = append(seeding[t.Host], t.SeedingTime)
		st.SeedingTimeTotal += t.SeedingTime
		remaining := SeedHnRRemaining(t.SeedingTime, p)
		if remaining == 0 {
			st.MetMinimum++
		} else if !running {
			st.HnRRiskCount++
			r := ref
			r.Kind, r.Message = "", ""
			r.Remaining = remaining
			st.HnRRisk = append(st.HnRRisk, r)
		}
	}
	out := make([]TrackerStats, 0, len(byHost))
	for host, st := range byHost {
		times := seeding[host]
		if len(times) > 0 {
			sort.Slice(times, func(i, j int) bool { return times[i] < times[j] })
			st.SeedingTimeAvg = st.SeedingTimeTotal / int64(len(times))
			mid := len(times) / 2
			if len(times)%2 == 1 {
				st.SeedingTimeMedian = times[mid]
			} else {
				st.SeedingTimeMedian = (times[mid-1] + times[mid]) / 2
			}
		}
		if st.downloaded > 0 {
			r := float64(st.uploaded) / float64(st.downloaded)
			st.Ratio = &r
		}
		if st.Torrents > 0 {
			st.AverageRatio = ratios[host] / float64(st.Torrents)
		}
		sort.SliceStable(st.HnRRisk, func(i, j int) bool { return st.HnRRisk[i].Remaining > st.HnRRisk[j].Remaining })
		if len(st.HnRRisk) > trackerListLimit {
			st.HnRRisk = st.HnRRisk[:trackerListLimit]
		}
		out = append(out, *st)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Torrents != out[j].Torrents {
			return out[i].Torrents > out[j].Torrents
		}
		return out[i].Host < out[j].Host
	})
	return out
}

// trackerSnapshotRows turns the statistics into the rows of a day.
func trackerSnapshotRows(stats []TrackerStats, day time.Time) []data.TorrentTrackerSnapshot {
	d := time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, time.UTC)
	out := make([]data.TorrentTrackerSnapshot, 0, len(stats))
	for _, st := range stats {
		out = append(out, data.TorrentTrackerSnapshot{Day: d, TrackerHost: st.Host, Torrents: st.Torrents,
			TotalSize: st.totalSize, Uploaded: st.uploaded, Downloaded: st.downloaded, Seeding: st.Seeding,
			SeedingTime: st.SeedingTimeTotal, HnrRisk: st.HnRRiskCount})
	}
	return out
}
