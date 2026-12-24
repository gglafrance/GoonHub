package core

import (
	"context"
	"fmt"
	"sync"
	"time"

	"goonhub/internal/apperrors"
	"goonhub/internal/data"
	"goonhub/internal/tv"
)

const (
	// tvNowTTL and tvGuideTTL bound the age of the views shared by every viewer; a change
	// clears them (changed)
	tvNowTTL   = 5 * time.Second
	tvGuideTTL = time.Minute
	// tvNowRows is how many programmes of a channel are read to find what is next: the rest of
	// a block of short videos comes first
	tvNowRows = 200
	// tvTuneRows is how many programmes a player gets when it tunes in
	tvTuneRows = 30
	// tvGuideStep aligns the guide, so that viewers share its cache
	tvGuideStep = 30 * time.Minute
	// tvGuideTiny: following programmes shorter than this are shown as one in the guide
	tvGuideTiny = 2 * time.Minute
	// tvPreviewRows and tvPreviewHours bound the schedule shown by a preview
	tvPreviewRows  = 300
	tvPreviewHours = 24
	// tvWatchSlack is how long after its programme a watch may still be recorded
	tvWatchSlack = 24 * time.Hour
)

// Kinds of a TVEntry.
const (
	TVEntryScene = "scene"
	// TVEntryBlock is several short videos shown as one entry
	TVEntryBlock = "block"
	// TVEntryUnavailable is a scene that is gone, about to be replaced: nothing is said of it
	TVEntryUnavailable = "unavailable"
)

// TVEntry is a programme as shown: a scene, or a block of short videos (Count videos, the scene
// being the first one still to end).
type TVEntry struct {
	Kind     string
	StartsAt time.Time
	EndsAt   time.Time
	Count    int
	SceneID  uint
	Scene    data.TVSceneInfo
}

// TVChannelNow is a channel with what is on: Now is nil while it is off air.
type TVChannelNow struct {
	Channel data.TVChannel
	Now     *TVEntry
	Next    *TVEntry
	// Viewers is nil when the instance does not show them
	Viewers *int
}

// TVChannelGuide is the guide of a channel.
type TVChannelGuide struct {
	Channel data.TVChannel
	Entries []TVEntry
}

func tvEntry(row *data.TVProgrammeRow) TVEntry {
	e := TVEntry{Kind: TVEntryUnavailable, StartsAt: row.StartsAt, EndsAt: row.EndsAt, Count: 1}
	if row.Live && row.SceneID != nil {
		e.Kind, e.SceneID, e.Scene = TVEntryScene, *row.SceneID, row.TVSceneInfo
	}
	return e
}

// tvEntries turns the programmes of one channel (in order) into entries: a block is one entry,
// as are, with tiny, the programmes too short for a guide that follow each other.
func tvEntries(rows []data.TVProgrammeRow, tiny bool) []TVEntry {
	out := []TVEntry{}
	var lastBlock int64
	lastTiny := false
	for i := range rows {
		row := &rows[i]
		short := tiny && row.Block == 0 && row.EndsAt.Sub(row.StartsAt) < tvGuideTiny
		if n := len(out); n > 0 && ((row.Block != 0 && row.Block == lastBlock) || (short && lastTiny)) {
			e := &out[n-1]
			e.EndsAt = row.EndsAt
			e.Count++
			if e.Kind == TVEntryUnavailable && row.Live && row.SceneID != nil {
				e.SceneID, e.Scene = *row.SceneID, row.TVSceneInfo
			}
			e.Kind = TVEntryBlock
			continue
		}
		e := tvEntry(row)
		if row.Block != 0 {
			e.Kind = TVEntryBlock
			// The rows may start in the middle of the block, named after its start
			if start := time.Unix(row.Block, 0); start.Before(e.StartsAt) && e.StartsAt.Sub(start) < 2*time.Hour {
				e.StartsAt = start
			}
		}
		out = append(out, e)
		lastBlock, lastTiny = row.Block, short
	}
	return out
}

func tvRowsByChannel(rows []data.TVProgrammeRow) map[uint][]data.TVProgrammeRow {
	out := map[uint][]data.TVProgrammeRow{}
	for _, row := range rows {
		out[row.ChannelID] = append(out[row.ChannelID], row)
	}
	return out
}

// tvViewCache keeps the views of every channel for a moment: many viewers cost one query. What
// a viewer may see is applied after.
type tvViewCache struct {
	mu      sync.Mutex
	entries map[string]tvViewEntry
	version int
}

type tvViewEntry struct {
	value any
	until time.Time
}

func (c *tvViewCache) clear() {
	c.mu.Lock()
	c.entries = nil
	c.version++
	c.mu.Unlock()
}

func tvCached[T any](c *tvViewCache, key string, now time.Time, ttl time.Duration, read func() (T, error)) (T, error) {
	c.mu.Lock()
	entry, ok := c.entries[key]
	version := c.version
	c.mu.Unlock()
	if ok && now.Before(entry.until) {
		return entry.value.(T), nil
	}
	value, err := read()
	if err != nil {
		return value, err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.version != version {
		return value, nil // changed while reading: not kept
	}
	for k, e := range c.entries {
		if !now.Before(e.until) {
			delete(c.entries, k)
		}
	}
	if c.entries == nil {
		c.entries = map[string]tvViewEntry{}
	}
	c.entries[key] = tvViewEntry{value: value, until: now.Add(ttl)}
	return value, nil
}

// onAirChannels returns every channel that is on (cached, whoever may see them).
func (s *TVService) onAirChannels() ([]data.TVChannel, error) {
	return tvCached(&s.views, "channels", s.now(), tvGuideTTL, func() ([]data.TVChannel, error) {
		all, err := s.repo.ListAllChannels()
		if err != nil {
			return nil, err
		}
		on := []data.TVChannel{}
		for _, ch := range all {
			if ch.Enabled {
				on = append(on, ch)
			}
		}
		return on, nil
	})
}

func tvChannelIDs(channels []data.TVChannel) []uint {
	ids := make([]uint, len(channels))
	for i := range channels {
		ids[i] = channels[i].ID
	}
	return ids
}

// Now returns the time the views are computed at (the clients follow the clock of the server).
func (s *TVService) Now() time.Time { return s.now() }

// OnNow returns the channels of a viewer with what is on and what is next.
func (s *TVService) OnNow(viewer *UserAccess) ([]TVChannelNow, error) {
	cfg := s.Settings()
	if !cfg.Enabled {
		return nil, apperrors.ErrTVDisabled
	}
	channels, err := s.onAirChannels()
	if err != nil {
		return nil, fmt.Errorf("failed to list the channels: %w", err)
	}
	now := s.now()
	audiences := s.viewers.rooms(now)
	rows, err := tvCached(&s.views, "now", now, tvNowTTL, func() (map[uint][]data.TVProgrammeRow, error) {
		rows, err := s.repo.NextProgrammes(tvChannelIDs(channels), now, tvNowRows)
		return tvRowsByChannel(rows), err
	})
	if err != nil {
		return nil, fmt.Errorf("failed to read what is on: %w", err)
	}
	out := []TVChannelNow{}
	for i := range channels {
		ch := channels[i]
		if !s.mayWatch(&ch, viewer) {
			continue
		}
		item := TVChannelNow{Channel: ch}
		// The rows may be a few seconds old: those over by now are skipped
		next := rows[ch.ID]
		for len(next) > 0 && !next[0].EndsAt.After(now) {
			next = next[1:]
		}
		entries := tvEntries(next, false)
		if len(entries) > 0 && !entries[0].StartsAt.After(now) {
			item.Now = &entries[0]
			entries = entries[1:]
		}
		if len(entries) > 0 {
			item.Next = &entries[0]
		}
		if cfg.ShowViewers {
			n := audiences[ch.ID].visible()
			item.Viewers = &n
		}
		out = append(out, item)
	}
	return out, nil
}

// watchable returns a channel the viewer may watch.
func (s *TVService) watchable(viewer *UserAccess, id uint) (*data.TVChannel, error) {
	if !s.Settings().Enabled {
		return nil, apperrors.ErrTVDisabled
	}
	channels, err := s.onAirChannels()
	if err != nil {
		return nil, fmt.Errorf("failed to list the channels: %w", err)
	}
	for i := range channels {
		if channels[i].ID == id && s.mayWatch(&channels[i], viewer) {
			ch := channels[i]
			return &ch, nil
		}
	}
	return nil, apperrors.ErrTVChannelNotFound
}

// Tune returns a channel with its next programmes one by one (blocks are not grouped): what a
// player needs to follow it.
func (s *TVService) Tune(viewer *UserAccess, id uint) (*data.TVChannel, []TVEntry, error) {
	ch, err := s.watchable(viewer, id)
	if err != nil {
		return nil, nil, err
	}
	rows, err := s.repo.NextProgrammes([]uint{id}, s.now(), tvTuneRows)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to read the programmes: %w", err)
	}
	entries := make([]TVEntry, len(rows))
	for i := range rows {
		entries[i] = tvEntry(&rows[i])
	}
	return ch, entries, nil
}

// Guide returns the programmes of the channels of a viewer from an instant (aligned on the half
// hour) for some hours, within what the instance shows. from is zero for now.
func (s *TVService) Guide(viewer *UserAccess, from time.Time, hours int) (start, end time.Time, guide []TVChannelGuide, err error) {
	cfg := s.Settings()
	if !cfg.Enabled {
		return start, end, nil, apperrors.ErrTVDisabled
	}
	if !cfg.GuideEnabled {
		return start, end, nil, apperrors.NewForbiddenError("the TV guide is turned off on this instance")
	}
	now := s.now()
	first, last := now.Truncate(tvGuideStep), now.Add(time.Duration(cfg.HorizonHours)*time.Hour)
	start = from.Truncate(tvGuideStep)
	if start.Before(first) {
		start = first
	}
	if start.After(last) {
		start = last.Truncate(tvGuideStep)
	}
	if hours <= 0 || hours > cfg.GuideHours {
		hours = cfg.GuideHours
	}
	end = start.Add(time.Duration(hours) * time.Hour)
	channels, err := s.onAirChannels()
	if err != nil {
		return start, end, nil, fmt.Errorf("failed to list the channels: %w", err)
	}
	entries, err := tvCached(&s.views, fmt.Sprintf("guide:%d:%d", start.Unix(), hours), now, tvGuideTTL, func() (map[uint][]TVEntry, error) {
		rows, err := s.repo.Programmes(tvChannelIDs(channels), start, end)
		out := map[uint][]TVEntry{}
		for id, list := range tvRowsByChannel(rows) {
			out[id] = tvEntries(list, true)
		}
		return out, err
	})
	if err != nil {
		return start, end, nil, fmt.Errorf("failed to read the guide: %w", err)
	}
	guide = []TVChannelGuide{}
	for i := range channels {
		if s.mayWatch(&channels[i], viewer) {
			list := entries[channels[i].ID]
			if list == nil {
				list = []TVEntry{}
			}
			guide = append(guide, TVChannelGuide{Channel: channels[i], Entries: list})
		}
	}
	return start, end, guide, nil
}

// Schedule returns what a channel of a scope airs in the next hours, for its editor (the
// channel or the TV may be off).
func (s *TVService) Schedule(scope TVScope, id uint, hours int) ([]TVEntry, error) {
	if _, err := s.Channel(scope, id); err != nil {
		return nil, err
	}
	now := s.now()
	rows, err := s.repo.Programmes([]uint{id}, now, now.Add(time.Duration(min(max(hours, 1), tvPreviewHours))*time.Hour))
	if err != nil {
		return nil, fmt.Errorf("failed to read the schedule: %w", err)
	}
	entries := tvEntries(rows, true)
	return entries[:min(len(entries), tvPreviewRows)], nil
}

// TVPreview is the schedule a channel would have. Saving it with the same Seed gives it, as long
// as the programme on air (From is its end) and the library are the same.
type TVPreview struct {
	Seed  int64
	From  time.Time
	Until time.Time
	Rules []TVRuleCount
	// Entries of the first tvPreviewHours; the counts are for the whole schedule
	Entries       []TVEntry
	Programmes    int
	Scenes        int
	Repeats       int
	OffAirSeconds int64
}

// PreviewChannel computes the schedule of a channel with changes (id 0: a new channel), without
// storing anything. It works while the TV is off, to prepare the channels.
func (s *TVService) PreviewChannel(scope TVScope, id uint, in TVChannelInput) (*TVPreview, error) {
	cfg := s.Settings()
	ch := &data.TVChannel{OwnerUserID: scope.Owner, Name: "preview", Audience: data.TVAudienceEveryone, Roles: []string{}}
	if id != 0 {
		stored, err := s.Channel(scope, id)
		if err != nil {
			return nil, err
		}
		ch = stored
	} else if err := s.checkScope(scope); err != nil {
		return nil, err
	}
	// Only what the schedule depends on: an editor previews before the rest is filled in
	if in.Seed == nil {
		seed := newTVSeed()
		in.Seed = &seed
	}
	if err := applyTVInput(ch, TVChannelInput{Rules: in.Rules, Slots: in.Slots, Options: in.Options, Seed: in.Seed}); err != nil {
		return nil, err
	}
	plan, err := s.plan(ch, cfg)
	if err != nil {
		return nil, err
	}
	now := s.now().Truncate(time.Second)
	until := now.Add(time.Duration(cfg.HorizonHours) * time.Hour)
	from := now
	airings := map[uint][]time.Time{}
	if id != 0 {
		rows, err := s.repo.Programmes([]uint{id}, now.Add(-plan.input.Options.Repeat), now.Add(time.Second))
		if err != nil {
			return nil, fmt.Errorf("failed to read the schedule: %w", err)
		}
		for i := range rows {
			if rows[i].EndsAt.After(now) && !rows[i].StartsAt.After(now) {
				from = rows[i].EndsAt.Add(plan.input.Options.Gap)
			}
			if rows[i].SceneID != nil && !rows[i].StartsAt.After(now) {
				airings[*rows[i].SceneID] = append(airings[*rows[i].SceneID], rows[i].StartsAt)
			}
		}
	}
	plan.input.From, plan.input.To = from, until
	plan.input.LastAired = map[uint]time.Time{}
	for sceneID, times := range airings {
		// As when it is stored: what aired within the repeat delay before the first programme
		if last := times[len(times)-1]; last.After(from.Add(-plan.input.Options.Repeat)) {
			plan.input.LastAired[sceneID] = last
		}
	}
	res := tv.Generate(plan.input)
	out := &TVPreview{Seed: ch.Seed, From: from, Until: until, Rules: plan.rules, Programmes: len(res.Programmes),
		Repeats: res.Repeats, OffAirSeconds: int64(res.OffAir.Seconds())}
	distinct := map[uint]bool{}
	shown := []tv.Programme{}
	limit := from.Add(tvPreviewHours * time.Hour)
	for _, p := range res.Programmes {
		distinct[p.SceneID] = true
		if p.Start.Before(limit) {
			shown = append(shown, p)
		}
	}
	out.Scenes = len(distinct)
	out.Entries, err = s.describe(shown)
	return out, err
}

// describe turns generated programmes into entries.
func (s *TVService) describe(programmes []tv.Programme) ([]TVEntry, error) {
	rows := make([]data.TVProgrammeRow, len(programmes))
	for i, p := range tvProgrammes(programmes) {
		rows[i] = data.TVProgrammeRow{TVProgramme: p, Live: true}
	}
	entries := tvEntries(rows, true)
	entries = entries[:min(len(entries), tvPreviewRows)]
	ids := make([]uint, len(entries))
	for i := range entries {
		ids[i] = entries[i].SceneID
	}
	infos, err := s.repo.SceneInfos(ids)
	if err != nil {
		return nil, fmt.Errorf("failed to read the scenes of the preview: %w", err)
	}
	for i := range entries {
		entries[i].Scene = infos[entries[i].SceneID]
	}
	return entries, nil
}

// RecordWatch adds a scene watched on a channel to the history of the viewer (views, activity),
// when the instance counts them. It must have been on that channel lately. The resume position
// does not move: the viewer did not choose where they were in the scene.
func (s *TVService) RecordWatch(viewer *UserAccess, channelID, sceneID uint, duration int) (bool, error) {
	if _, err := s.watchable(viewer, channelID); err != nil {
		return false, err
	}
	if !s.Settings().CountViews || s.history == nil {
		return false, nil
	}
	if duration < 0 {
		return false, apperrors.NewValidationErrorWithField("duration", "invalid duration")
	}
	now := s.now()
	aired, err := s.repo.SceneAired(channelID, sceneID, now.Add(-tvWatchSlack), now)
	if err != nil {
		return false, fmt.Errorf("failed to check the programme: %w", err)
	}
	if !aired {
		return false, apperrors.NewValidationErrorWithField("scene_id", "this scene was not on this channel")
	}
	return true, s.history.RecordWatchKeepResume(viewer.UserID, sceneID, min(duration, int(tvWatchSlack.Seconds())))
}

// TVPulse answers a heartbeat: how many people watch the channel (nil when the instance does not
// show it) and the revision of its chat (0: none), for a client that missed an event.
type TVPulse struct {
	Viewers *int  `json:"viewers"`
	ChatRev int64 `json:"chat_rev"`
}

// Heartbeat says that a tab of the viewer is on a channel: it is counted, and gets the events of
// the channel.
func (s *TVService) Heartbeat(ctx context.Context, viewer *UserAccess, channelID uint, tabID string) (*TVPulse, error) {
	ch, err := s.watchable(viewer, channelID)
	if err != nil {
		return nil, err
	}
	now, cfg, pulse := s.now(), s.Settings(), &TVPulse{}
	if s.viewers.beat(ctx, viewer.UserID, tabID, channelID, now) {
		s.flushSoon()
	}
	if cfg.ShowViewers {
		n := s.viewers.count(channelID, now)
		pulse.Viewers = &n
	}
	if cfg.ChatEnabled && ch.ChatEnabled {
		s.live.mu.Lock()
		if room := s.live.rooms[channelID]; room != nil {
			pulse.ChatRev = room.rev
		}
		s.live.mu.Unlock()
	}
	return pulse, nil
}

// Leave says that a tab does not watch the TV anymore.
func (s *TVService) Leave(viewer *UserAccess, tabID string) {
	s.viewers.leave(viewer.UserID, tabID)
	s.flushSoon()
}
