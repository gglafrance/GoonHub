package core

import (
	"sort"
	"strings"
	"time"

	"goonhub/internal/data"
	"goonhub/internal/infrastructure/qbittorrent"
)

// Seeding rotation planner (docs/TORRENTS.md, "Seeding policies, trackers and RSS"): a pure
// function of the torrents, their rotation states, the policies and the settings. It decides
// which complete torrents should seed within the global and per-tracker caps, and which
// start/stop actions get there. The service applies the plan (or shows it as a dry run).
//
// Rules:
//   - Downloading torrents (progress < 1) are never touched and do not count.
//   - Every seeding torrent counts against the caps. The rotation only stops torrents it
//     manages (qBittorrent tag), never one the user started by hand, never an excluded one.
//   - A managed torrent the user stopped by hand after the rotation started it (or started
//     after the rotation stopped it) gets a manual override: left alone until re-enabled.
//   - Pinned torrents always seed (they bypass the caps but count).
//   - Candidates are grouped: below the minimum seeding time (hit-and-run protection) first,
//     then below the target ratio, then the ones that met their targets (when the policy
//     keeps them). Inside a group, the running ones come first (a running torrent is only
//     displaced by a torrent of a better group), then the policy's criteria order them; the
//     groups are filled round robin across trackers.
//   - A torrent the rotation started stays at least min_active_minutes; a managed torrent
//     without upload for idle_minutes (once past its minimum seeding time) is rotated out
//     and gets a cooldown before it is started again.
//   - At most max_changes_per_run stops and starts per run, never above the caps.

// Seeding criteria of a policy's priority order.
const (
	SeedByHnR            = "hnr"
	SeedByRatio          = "ratio"
	SeedByLeechers       = "leechers"
	SeedBySeeders        = "seeders"
	SeedByOldest         = "oldest"
	SeedByNewest         = "newest"
	SeedByRecentActivity = "recent_activity"
	SeedBySmallest       = "smallest"
	SeedByLargest        = "largest"
)

// SeedCriterionInfo describes a criterion for the UI.
type SeedCriterionInfo struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

// SeedCriteria are the known criteria, in their default order of mention.
var SeedCriteria = []SeedCriterionInfo{
	{SeedByHnR, "Furthest from the minimum seeding time"},
	{SeedByRatio, "Lowest ratio"},
	{SeedByLeechers, "Most leechers"},
	{SeedBySeeders, "Fewest seeders"},
	{SeedByOldest, "Oldest added"},
	{SeedByNewest, "Newest added"},
	{SeedByRecentActivity, "Most recent activity"},
	{SeedBySmallest, "Smallest"},
	{SeedByLargest, "Largest"},
}

// DefaultSeedPriorityOrder is the order of a new policy.
var DefaultSeedPriorityOrder = []string{SeedByHnR, SeedByRatio, SeedByLeechers, SeedByOldest}

func isSeedCriterion(id string) bool {
	for _, c := range SeedCriteria {
		if c.ID == id {
			return true
		}
	}
	return false
}

// Priority groups of the candidates.
const (
	SeedGroupHnR       = "hnr"
	SeedGroupRatio     = "ratio"
	SeedGroupSatisfied = "satisfied"
)

var seedGroupOrder = []string{SeedGroupHnR, SeedGroupRatio, SeedGroupSatisfied}

// Reasons of the decisions (the UI explains them).
const (
	SeedReasonDownloading     = "downloading"
	SeedReasonExcluded        = "excluded"
	SeedReasonExcludedCat     = "excluded_category"
	SeedReasonExcludedTag     = "excluded_tag"
	SeedReasonError           = "error"
	SeedReasonMissingFiles    = "missing_files"
	SeedReasonUnregistered    = "unregistered"
	SeedReasonOverrideStopped = "override_stopped"
	SeedReasonOverrideStarted = "override_started"
	SeedReasonUnmanaged       = "unmanaged"
	SeedReasonPinned          = "pinned"
	SeedReasonPolicyDisabled  = "policy_disabled"
	SeedReasonMaxSeedingTime  = "max_seeding_time"
	SeedReasonSatisfied       = "satisfied"
	SeedReasonCooldown        = "cooldown"
	SeedReasonIdle            = "idle"
	SeedReasonSticky          = "sticky"
	SeedReasonSelectedHnR     = "selected_hnr"
	SeedReasonSelectedRatio   = "selected_ratio"
	SeedReasonSelectedExtra   = "selected_extra"
	SeedReasonGlobalCap       = "global_cap"
	SeedReasonTrackerCap      = "tracker_cap"
	SeedReasonChangeLimit     = "change_limit"
	SeedReasonUnknownState    = "unknown_state"
)

// seedOverrideGrace is how long after an action of the rotation the state of a torrent is not
// read as a manual override (qBittorrent and the sync need a moment to reflect it).
const seedOverrideGrace = 2 * time.Minute

// SeedTorrent is one torrent as the planner sees it.
type SeedTorrent struct {
	DBID        uint
	Hash        string
	Name        string
	Host        string
	Category    string
	Tags        []string
	State       string
	Progress    float64
	Ratio       float64
	SeedingTime int64 // seconds
	Leechers    int64 // swarm leechers (scrape) or connected ones
	Seeders     int64
	Size        int64
	Uploaded    int64
	Downloaded  int64
	AddedAt     time.Time
	// LastActivity is the last time data was sent or received
	LastActivity time.Time
	// Managed: carries the rotation's qBittorrent tag
	Managed bool
	// Missing: files missing on disk; Unregistered: the tracker does not know it any more
	Missing      bool
	Unregistered bool
	// Seed is the rotation state (zero value when none)
	Seed data.TorrentSeedingState
}

// SeedPlanInput is everything the planner needs.
type SeedPlanInput struct {
	Now      time.Time
	Settings data.TorrentSeedingSettings
	Policies []data.TorrentSeedingPolicy
	Torrents []SeedTorrent
}

// SeedDecision is what the rotation thinks of one torrent.
type SeedDecision struct {
	// Active: seeding now; Desired: should seed after the plan
	Active  bool   `json:"active"`
	Desired bool   `json:"desired"`
	Managed bool   `json:"managed"`
	Action  string `json:"action,omitempty"`
	Reason  string `json:"reason"`
	Group   string `json:"group,omitempty"`
	// Rank among the candidates of its tracker (1 = first), 0 when not a candidate
	Rank     int  `json:"rank,omitempty"`
	PolicyID uint `json:"policy_id"`
}

// SeedPlanItem is one start or stop of the plan.
type SeedPlanItem struct {
	DBID   uint   `json:"id"`
	Hash   string `json:"torrent_id"`
	Name   string `json:"name"`
	Host   string `json:"tracker_host"`
	Reason string `json:"reason"`
	Group  string `json:"group,omitempty"`
}

// SeedOverrideChange is a manual override detected (or converted) by the planner.
type SeedOverrideChange struct {
	SeedPlanItem
	Override string `json:"override"`
}

// SeedTrackerPlan summarizes the plan of one tracker host.
type SeedTrackerPlan struct {
	Host        string `json:"tracker_host"`
	PolicyID    uint   `json:"policy_id"`
	Cap         int    `json:"cap"`
	ActiveNow   int    `json:"active_now"`
	ActiveAfter int    `json:"active_after"`
	Candidates  int    `json:"candidates"`
	HnRNeeded   int    `json:"hnr_needed"`
	Starts      int    `json:"starts"`
	Stops       int    `json:"stops"`
}

// SeedPlan is the result of the planner.
type SeedPlan struct {
	Start       []SeedPlanItem          `json:"start"`
	Stop        []SeedPlanItem          `json:"stop"`
	Overrides   []SeedOverrideChange    `json:"overrides"`
	Trackers    []SeedTrackerPlan       `json:"trackers"`
	Cap         int                     `json:"cap"`
	ActiveNow   int                     `json:"active_now"`
	ActiveAfter int                     `json:"active_after"`
	Decisions   map[string]SeedDecision `json:"-"`
}

// seedRunning reports whether a state is a running one (not stopped, not in error).
func seedRunning(state string) bool {
	return state != "" && state != qbittorrent.StateUnknown && !IsStoppedState(state) && !IsErrorState(state)
}

// seedPolicies indexes the policies by host, with the default one.
type seedPolicies struct {
	byHost map[string]*data.TorrentSeedingPolicy
	def    *data.TorrentSeedingPolicy
}

// DefaultTorrentSeedingPolicy is the default policy used when none is stored.
func DefaultTorrentSeedingPolicy() data.TorrentSeedingPolicy {
	return data.TorrentSeedingPolicy{Enabled: true, MinSeedingMinutes: 4320, TargetRatio: 1, SeedSatisfied: true,
		IdleMinutes: 360, CooldownMinutes: 1440, PriorityOrder: append([]string{}, DefaultSeedPriorityOrder...),
		ExcludeCategories: []string{}, ExcludeTags: []string{}}
}

func newSeedPolicies(list []data.TorrentSeedingPolicy) seedPolicies {
	out := seedPolicies{byHost: map[string]*data.TorrentSeedingPolicy{}}
	for i := range list {
		p := &list[i]
		if p.TrackerHost == "" {
			out.def = p
		} else {
			out.byHost[strings.ToLower(p.TrackerHost)] = p
		}
	}
	if out.def == nil {
		d := DefaultTorrentSeedingPolicy()
		out.def = &d
	}
	return out
}

func (sp seedPolicies) forHost(host string) *data.TorrentSeedingPolicy {
	if p, ok := sp.byHost[strings.ToLower(host)]; ok {
		return p
	}
	return sp.def
}

// seedGroup returns the priority group of a complete torrent under a policy.
func seedGroup(t *SeedTorrent, p *data.TorrentSeedingPolicy) string {
	if t.SeedingTime < int64(p.MinSeedingMinutes)*60 {
		return SeedGroupHnR
	}
	if p.TargetRatio > 0 && t.Ratio < p.TargetRatio {
		return SeedGroupRatio
	}
	return SeedGroupSatisfied
}

// SeedHnRRemaining is the seeding time (seconds) a torrent still needs for its policy.
func SeedHnRRemaining(seedingTime int64, p *data.TorrentSeedingPolicy) int64 {
	return max(0, int64(p.MinSeedingMinutes)*60-seedingTime)
}

func containsFold(list []string, v string) bool {
	for _, x := range list {
		if strings.EqualFold(strings.TrimSpace(x), v) {
			return true
		}
	}
	return false
}

// seedLess orders two candidates of the same group and policy by the policy's criteria,
// then running ones first (less churn), then by hash (stable).
func seedLess(a, b *SeedTorrent, p *data.TorrentSeedingPolicy, active map[string]bool) bool {
	for _, c := range p.PriorityOrder {
		switch c {
		case SeedByHnR:
			ra, rb := SeedHnRRemaining(a.SeedingTime, p), SeedHnRRemaining(b.SeedingTime, p)
			if ra != rb {
				return ra > rb
			}
		case SeedByRatio:
			if a.Ratio != b.Ratio {
				return a.Ratio < b.Ratio
			}
		case SeedByLeechers:
			if a.Leechers != b.Leechers {
				return a.Leechers > b.Leechers
			}
		case SeedBySeeders:
			if a.Seeders != b.Seeders {
				return a.Seeders < b.Seeders
			}
		case SeedByOldest:
			if !a.AddedAt.Equal(b.AddedAt) {
				return a.AddedAt.Before(b.AddedAt)
			}
		case SeedByNewest:
			if !a.AddedAt.Equal(b.AddedAt) {
				return a.AddedAt.After(b.AddedAt)
			}
		case SeedByRecentActivity:
			if !a.LastActivity.Equal(b.LastActivity) {
				return a.LastActivity.After(b.LastActivity)
			}
		case SeedBySmallest:
			if a.Size != b.Size {
				return a.Size < b.Size
			}
		case SeedByLargest:
			if a.Size != b.Size {
				return a.Size > b.Size
			}
		}
	}
	if active[a.Hash] != active[b.Hash] {
		return active[a.Hash]
	}
	return a.Hash < b.Hash
}

// detectOverride returns the override a torrent's state implies (or its current one).
func detectOverride(t *SeedTorrent, now time.Time) string {
	st := t.Seed
	running, stopped := seedRunning(t.State), IsStoppedState(t.State)
	switch st.Override {
	case data.SeedOverrideStarted:
		if stopped {
			return data.SeedOverrideStopped
		}
		return st.Override
	case data.SeedOverrideStopped:
		if running {
			return data.SeedOverrideStarted
		}
		return st.Override
	}
	if !t.Managed || st.LastAction == "" || st.LastActionAt == nil || now.Sub(*st.LastActionAt) < seedOverrideGrace {
		return ""
	}
	if st.LastAction == data.SeedActionStart && stopped {
		return data.SeedOverrideStopped
	}
	if st.LastAction == data.SeedActionStop && running {
		return data.SeedOverrideStarted
	}
	return ""
}

// PlanSeeding computes the rotation plan.
func PlanSeeding(in SeedPlanInput) *SeedPlan {
	now := in.Now
	set := in.Settings
	policies := newSeedPolicies(in.Policies)
	plan := &SeedPlan{Start: []SeedPlanItem{}, Stop: []SeedPlanItem{}, Overrides: []SeedOverrideChange{},
		Trackers: []SeedTrackerPlan{}, Cap: set.MaxActive, Decisions: map[string]SeedDecision{}}

	type hostState struct {
		policy    *data.TorrentSeedingPolicy
		used      int // slots taken by the torrents the rotation keeps (fixed, pinned, sticky, selected)
		activeNow int
		cands     map[string][]*SeedTorrent
		count     int
		hnr       int
		starts    int
		stops     int
	}
	hosts := map[string]*hostState{}
	hostOf := func(t *SeedTorrent) *hostState {
		h, ok := hosts[t.Host]
		if !ok {
			h = &hostState{policy: policies.forHost(t.Host), cands: map[string][]*SeedTorrent{}}
			hosts[t.Host] = h
		}
		return h
	}
	item := func(t *SeedTorrent, reason, group string) SeedPlanItem {
		return SeedPlanItem{DBID: t.DBID, Hash: t.Hash, Name: t.Name, Host: t.Host, Reason: reason, Group: group}
	}

	active := map[string]bool{}
	globalUsed := 0
	var pinnedStarts []*SeedTorrent
	var ineligibleStops []SeedPlanItem // managed active torrents that must stop
	var competing []*SeedTorrent       // managed active candidates (may be displaced)
	minActive := time.Duration(set.MinActiveMinutes) * time.Minute

	for i := range in.Torrents {
		t := &in.Torrents[i]
		if t.Progress < 1 {
			plan.Decisions[t.Hash] = SeedDecision{Reason: SeedReasonDownloading, Managed: t.Managed}
			continue
		}
		h := hostOf(t)
		p := h.policy
		isActive := seedRunning(t.State)
		if isActive {
			active[t.Hash] = true
			plan.ActiveNow++
			h.activeNow++
		}
		d := SeedDecision{Active: isActive, Managed: t.Managed, PolicyID: p.ID}
		group := seedGroup(t, p)
		if group == SeedGroupHnR {
			h.hnr++
		}

		if ov := detectOverride(t, now); ov != t.Seed.Override {
			plan.Overrides = append(plan.Overrides, SeedOverrideChange{SeedPlanItem: item(t, "override_"+ov, group), Override: ov})
			t.Seed.Override = ov
		}

		// fixed: the rotation never changes these; running ones take their slot
		fixed := func(reason string) {
			d.Reason, d.Desired = reason, isActive
			if isActive {
				globalUsed++
				h.used++
			}
		}
		// stopIfManaged: a managed running torrent the rotation must stop; else fixed
		stopIfManaged := func(reason string) {
			if isActive && t.Managed {
				d.Reason, d.Action = reason, data.SeedActionStop
				ineligibleStops = append(ineligibleStops, item(t, reason, group))
				return
			}
			fixed(reason)
		}

		switch {
		case t.Seed.Excluded:
			fixed(SeedReasonExcluded)
		case IsErrorState(t.State):
			fixed(SeedReasonError)
		case t.Seed.Override == data.SeedOverrideStopped:
			fixed(SeedReasonOverrideStopped)
		case t.Seed.Override == data.SeedOverrideStarted:
			fixed(SeedReasonOverrideStarted)
		case containsFold(p.ExcludeCategories, t.Category) && t.Category != "":
			fixed(SeedReasonExcludedCat)
		case hasExcludedTag(t.Tags, p.ExcludeTags):
			fixed(SeedReasonExcludedTag)
		case t.Missing:
			stopIfManaged(SeedReasonMissingFiles)
		case t.Seed.Pinned:
			d.Reason, d.Desired = SeedReasonPinned, true
			globalUsed++
			h.used++
			if !isActive && IsStoppedState(t.State) {
				d.Action = data.SeedActionStart
				pinnedStarts = append(pinnedStarts, t)
			}
		case !p.Enabled:
			fixed(SeedReasonPolicyDisabled)
		case isActive && !t.Managed:
			fixed(SeedReasonUnmanaged)
		case t.Unregistered:
			stopIfManaged(SeedReasonUnregistered)
		case p.MaxSeedingMinutes != nil && group == SeedGroupSatisfied && t.SeedingTime >= int64(*p.MaxSeedingMinutes)*60:
			stopIfManaged(SeedReasonMaxSeedingTime)
		case group == SeedGroupSatisfied && !p.SeedSatisfied:
			stopIfManaged(SeedReasonSatisfied)
		case isActive:
			// managed and eligible
			startedAt := t.Seed.LastActionAt
			sticky := t.Seed.LastAction == data.SeedActionStart && startedAt != nil && now.Sub(*startedAt) < minActive
			idle := group != SeedGroupHnR && p.IdleMinutes > 0 && !sticky &&
				now.Sub(t.LastActivity) >= time.Duration(p.IdleMinutes)*time.Minute &&
				(startedAt == nil || now.Sub(*startedAt) >= time.Duration(p.IdleMinutes)*time.Minute)
			switch {
			case sticky:
				d.Reason, d.Desired, d.Group = SeedReasonSticky, true, group
				globalUsed++
				h.used++
			case idle:
				d.Reason, d.Action, d.Group = SeedReasonIdle, data.SeedActionStop, group
				ineligibleStops = append(ineligibleStops, item(t, SeedReasonIdle, group))
			default:
				d.Group = group
				h.cands[group] = append(h.cands[group], t)
				h.count++
				competing = append(competing, t)
			}
		case !IsStoppedState(t.State):
			// unknown state: leave it
			fixed(SeedReasonUnknownState)
		case group != SeedGroupHnR && t.Seed.RotatedOutAt != nil && now.Sub(*t.Seed.RotatedOutAt) < time.Duration(p.CooldownMinutes)*time.Minute:
			d.Reason = SeedReasonCooldown
		default:
			d.Group = group
			h.cands[group] = append(h.cands[group], t)
			h.count++
		}
		plan.Decisions[t.Hash] = d
	}

	// sort the candidates of every host and group, and rank them
	hostNames := make([]string, 0, len(hosts))
	for name, h := range hosts {
		hostNames = append(hostNames, name)
		rank := 0
		for _, g := range seedGroupOrder {
			list := h.cands[g]
			// running candidates first: a running torrent is only displaced by one of a
			// better group, never swapped for a stopped one of its own group (churn)
			sort.SliceStable(list, func(i, j int) bool {
				if active[list[i].Hash] != active[list[j].Hash] {
					return active[list[i].Hash]
				}
				return seedLess(list[i], list[j], h.policy, active)
			})
			for _, t := range list {
				rank++
				d := plan.Decisions[t.Hash]
				d.Rank = rank
				plan.Decisions[t.Hash] = d
			}
		}
	}
	sort.Strings(hostNames)

	// fill the free slots group by group, round robin across trackers
	selected := map[string]bool{}
	var selectedOrder []*SeedTorrent
	hostFull := func(h *hostState) bool { return h.policy.MaxActive > 0 && h.used >= h.policy.MaxActive }
	for _, g := range seedGroupOrder {
		next := map[string]int{}
		for {
			progressed := false
			for _, name := range hostNames {
				h := hosts[name]
				list := h.cands[g]
				if next[name] >= len(list) || globalUsed >= set.MaxActive || hostFull(h) {
					continue
				}
				t := list[next[name]]
				next[name]++
				selected[t.Hash] = true
				selectedOrder = append(selectedOrder, t)
				globalUsed++
				h.used++
				progressed = true
			}
			if !progressed {
				break
			}
		}
	}
	selectedReason := map[string]string{SeedGroupHnR: SeedReasonSelectedHnR, SeedGroupRatio: SeedReasonSelectedRatio, SeedGroupSatisfied: SeedReasonSelectedExtra}
	for _, name := range hostNames {
		h := hosts[name]
		for _, g := range seedGroupOrder {
			for _, t := range h.cands[g] {
				d := plan.Decisions[t.Hash]
				if selected[t.Hash] {
					d.Desired, d.Reason = true, selectedReason[g]
				} else {
					d.Reason = SeedReasonGlobalCap
					if hostFull(h) {
						d.Reason = SeedReasonTrackerCap
					}
				}
				plan.Decisions[t.Hash] = d
			}
		}
	}

	// stops: ineligible ones first, then the displaced ones from the lowest priority
	stops := append([]SeedPlanItem{}, ineligibleStops...)
	for i := len(competing) - 1; i >= 0; i-- {
		t := competing[i]
		if selected[t.Hash] {
			continue
		}
		d := plan.Decisions[t.Hash]
		d.Action = data.SeedActionStop
		plan.Decisions[t.Hash] = d
		stops = append(stops, item(t, d.Reason, d.Group))
	}
	// competing is in input order: displaced stops sorted by rank descending (lowest priority first)
	displaced := stops[len(ineligibleStops):]
	sort.SliceStable(displaced, func(i, j int) bool {
		return plan.Decisions[displaced[i].Hash].Rank > plan.Decisions[displaced[j].Hash].Rank
	})
	limit := max(1, set.MaxChangesPerRun)
	activeAfter := plan.ActiveNow
	hostActive := map[string]int{}
	for name, h := range hosts {
		hostActive[name] = h.activeNow
	}
	for i, s := range stops {
		if i >= limit {
			d := plan.Decisions[s.Hash]
			d.Action, d.Desired, d.Reason = "", true, SeedReasonChangeLimit
			plan.Decisions[s.Hash] = d
			continue
		}
		plan.Stop = append(plan.Stop, s)
		activeAfter--
		hostActive[s.Host]--
		hosts[s.Host].stops++
	}

	// starts: pinned ones (bypass the caps), then the selected stopped ones in selection order
	for _, t := range pinnedStarts {
		plan.Start = append(plan.Start, item(t, SeedReasonPinned, ""))
		activeAfter++
		hostActive[t.Host]++
		hosts[t.Host].starts++
	}
	starts := 0
	for _, t := range selectedOrder {
		if active[t.Hash] {
			continue
		}
		h := hosts[t.Host]
		d := plan.Decisions[t.Hash]
		switch {
		case starts >= limit:
			d.Desired, d.Reason = false, SeedReasonChangeLimit
		case activeAfter >= set.MaxActive:
			d.Desired, d.Reason = false, SeedReasonGlobalCap
		case h.policy.MaxActive > 0 && hostActive[t.Host] >= h.policy.MaxActive:
			d.Desired, d.Reason = false, SeedReasonTrackerCap
		default:
			d.Action = data.SeedActionStart
			plan.Start = append(plan.Start, item(t, d.Reason, d.Group))
			starts++
			activeAfter++
			hostActive[t.Host]++
			h.starts++
		}
		plan.Decisions[t.Hash] = d
	}
	plan.ActiveAfter = activeAfter
	for _, name := range hostNames {
		h := hosts[name]
		plan.Trackers = append(plan.Trackers, SeedTrackerPlan{Host: name, PolicyID: h.policy.ID, Cap: h.policy.MaxActive,
			ActiveNow: h.activeNow, ActiveAfter: hostActive[name], Candidates: h.count, HnRNeeded: h.hnr,
			Starts: h.starts, Stops: h.stops})
	}
	return plan
}

func hasExcludedTag(tags, excluded []string) bool {
	for _, t := range tags {
		if containsFold(excluded, t) {
			return true
		}
	}
	return false
}
