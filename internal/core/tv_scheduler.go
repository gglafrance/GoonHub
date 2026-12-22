package core

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
	"time"

	"go.uber.org/zap"

	"goonhub/internal/apperrors"
	"goonhub/internal/data"
	"goonhub/internal/tv"
)

const (
	tvTickInterval = 30 * time.Second
	// tvWakeDelay lets a burst of changes (a bulk deletion) end before the schedules are read
	tvWakeDelay = 2 * time.Second
	// tvRetryDelay is how long a channel that can't be scheduled (nothing matches, search down)
	// is left alone
	tvRetryDelay = 5 * time.Minute
	tvPoolTTL    = 5 * time.Minute
	// tvFileLookahead: the videos about to air are checked on disk, tvFileRecheck apart; a
	// missing one is left out of the schedules for tvFileExclusion
	tvFileLookahead = 10 * time.Minute
	tvFileRecheck   = 15 * time.Minute
	tvFileExclusion = 24 * time.Hour
	tvFileTimeout   = 10 * time.Second
	// tvHoleMax is the longest time left empty by a replaced programme: beyond, what follows is
	// moved earlier
	tvHoleMax       = 2 * time.Minute
	tvPruneInterval = time.Hour
	tvStopWait      = 20 * time.Second
)

const tvNothingMatches = "No scene matches the rules of this channel"

// Start runs the background work until Stop: it keeps the schedules ahead and replaces the
// programmes whose scene is gone, right after a deletion and every tvTickInterval.
func (s *TVService) Start() {
	s.startOne.Do(func() { go s.run() })
}

func (s *TVService) run() {
	defer close(s.done)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		<-s.stop
		cancel()
	}()
	var events <-chan SceneEvent
	if s.eventBus != nil {
		id, ch := s.eventBus.SubscribeBuffered(500)
		defer s.eventBus.Unsubscribe(id)
		events = ch
	}
	ticker := time.NewTicker(tvTickInterval)
	defer ticker.Stop()
	soon := time.NewTimer(tvWakeDelay)
	defer soon.Stop()
	for {
		select {
		case <-s.stop:
			return
		case ev := <-events:
			switch ev.Type {
			case "scene:trashed", "scene:deleted", "scenes_bulk_trashed", "scenes_bulk_deleted":
				s.pools.clear()
				soon.Reset(tvWakeDelay)
			}
			continue
		case <-s.wake:
			soon.Reset(tvWakeDelay)
			continue
		case <-soon.C:
		case <-ticker.C:
		}
		s.Tick(ctx)
	}
}

// Stop ends the background work.
func (s *TVService) Stop() {
	s.stopOne.Do(func() { close(s.stop) })
	s.live.stop()
	started := true
	s.startOne.Do(func() { started = false }) // never started: nothing to wait for
	if !started {
		return
	}
	select {
	case <-s.done:
	case <-time.After(tvStopWait):
		s.logger.Warn("The TV scheduler did not stop in time")
	}
}

// Wake runs the background work soon.
func (s *TVService) Wake() {
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

func (s *TVService) forgetRetry(id uint) {
	s.stateMu.Lock()
	delete(s.retryAt, id)
	s.stateMu.Unlock()
}

func (s *TVService) forgetRetries() {
	s.stateMu.Lock()
	s.retryAt = map[uint]time.Time{}
	s.stateMu.Unlock()
}

func (s *TVService) waitRetry(id uint) {
	s.stateMu.Lock()
	s.retryAt[id] = s.now().Add(tvRetryDelay)
	s.stateMu.Unlock()
}

func (s *TVService) waiting(id uint) bool {
	s.stateMu.Lock()
	defer s.stateMu.Unlock()
	return s.now().Before(s.retryAt[id])
}

// excludedScenes returns the scenes left out because their file is missing.
func (s *TVService) excludedScenes() map[uint]bool {
	s.stateMu.Lock()
	defer s.stateMu.Unlock()
	now, out := s.now(), map[uint]bool{}
	for id, until := range s.excluded {
		if now.After(until) {
			delete(s.excluded, id)
			continue
		}
		out[id] = true
	}
	return out
}

// Tick does the background work once: nothing while the TV is off.
func (s *TVService) Tick(ctx context.Context) {
	cfg := s.Settings()
	if !cfg.Enabled {
		return
	}
	channels, err := s.repo.ListAllChannels()
	if err != nil {
		s.logger.Error("Failed to list the TV channels", zap.Error(err))
		return
	}
	active := make([]data.TVChannel, 0, len(channels))
	for _, ch := range channels {
		if ch.Enabled && (ch.OwnerUserID == nil || cfg.PersonalEnabled) {
			active = append(active, ch)
		}
	}
	changed := s.repairGone(ctx, active)
	changed = s.extendAll(ctx, active, cfg) || changed
	s.prune(channels, cfg)
	if changed {
		s.changed()
	}
}

// extendAll makes the schedules that are outdated, and extends those that end too soon.
func (s *TVService) extendAll(ctx context.Context, channels []data.TVChannel, cfg TVSettings) bool {
	ids := make([]uint, len(channels))
	for i := range channels {
		ids[i] = channels[i].ID
	}
	ends, err := s.repo.ScheduleEnds(ids)
	if err != nil {
		s.logger.Error("Failed to read the ends of the TV schedules", zap.Error(err))
		return false
	}
	changed := false
	for i := range channels {
		ch := &channels[i]
		if ctx.Err() != nil {
			return changed
		}
		if s.waiting(ch.ID) || (!ch.Outdated && ends[ch.ID].After(tvExtendBefore(s.now(), cfg))) {
			continue
		}
		if ch.Outdated {
			err = s.rebuild(ctx, ch)
		} else {
			err = s.extend(ch, cfg)
		}
		if errors.Is(err, data.ErrTVChannelChanged) {
			continue // changed meanwhile: the next run has it
		}
		if err != nil {
			s.logger.Warn("Failed to schedule a TV channel", zap.Uint("channel_id", ch.ID), zap.Error(err))
		}
		changed = true
	}
	return changed
}

// tvExtendBefore is the end under which a schedule is extended: a sixth of the horizon is used
// before the scenes are searched again, an hour at least.
func tvExtendBefore(now time.Time, cfg TVSettings) time.Time {
	horizon := time.Duration(cfg.HorizonHours) * time.Hour
	return now.Add(horizon - max(horizon/6, time.Hour))
}

// tvPlan is what a channel airs, ready for the generator.
type tvPlan struct {
	input tv.Input
	rules []TVRuleCount
}

// TVRuleCount says how many scenes the rules of a channel, or of one of its slots, match, and
// how many may air (length, short videos). Slot is -1 for the channel's own rules.
type TVRuleCount struct {
	Slot     int `json:"slot"`
	Matching int `json:"matching"`
	Usable   int `json:"usable"`
}

// tvChannelOptions merges the options of a channel in the settings of the instance.
func tvChannelOptions(cfg TVSettings, o data.TVChannelOptions) (tv.Options, int, int) {
	value := func(v *int, instance int) int {
		if v != nil {
			return *v
		}
		return instance
	}
	mode := cfg.ShortMode
	if o.ShortMode != nil {
		mode = *o.ShortMode
	}
	return tv.Options{
		Gap:         time.Duration(value(o.GapSeconds, cfg.GapSeconds)) * time.Second,
		Repeat:      time.Duration(value(o.RepeatHours, cfg.RepeatHours)) * time.Hour,
		ShortMode:   mode,
		ShortMax:    cfg.ShortMaxSeconds,
		BlockLength: time.Duration(cfg.ShortBlockMinutes) * time.Minute,
		Overrun:     time.Duration(cfg.OverrunMinutes) * time.Minute,
	}, value(o.MinDuration, cfg.MinDuration), value(o.MaxDuration, cfg.MaxDuration)
}

// tvTimetable reads the time slots of a channel (checked when it was saved).
func tvTimetable(slots data.TVSlots, loc *time.Location) (tv.Timetable, error) {
	table := tv.Timetable{Location: loc}
	for _, slot := range slots {
		out := tv.Slot{}
		for _, day := range slot.Days {
			if day >= 0 && day < 7 {
				out.Days[day] = true
			}
		}
		var err error
		if out.Start, err = tv.ParseClock(slot.Start); err != nil {
			return table, err
		}
		if out.End, err = tv.ParseClock(slot.End); err != nil {
			return table, err
		}
		table.Slots = append(table.Slots, out)
	}
	return table, nil
}

// plan reads what a channel airs, outside of any lock (it searches the library).
func (s *TVService) plan(ch *data.TVChannel, cfg TVSettings) (*tvPlan, error) {
	table, err := tvTimetable(ch.Slots, cfg.Location())
	if err != nil {
		return nil, err
	}
	options, minDuration, maxDuration := tvChannelOptions(cfg, ch.Options)
	plan := &tvPlan{input: tv.Input{Seed: ch.Seed, Timetable: table, Options: options, Pools: map[int]tv.Pool{}}}
	excluded := s.excludedScenes()
	for i := tv.BaseRule; i < len(ch.Slots); i++ {
		rules := ch.Rules
		if i >= 0 {
			rules = ch.Slots[i].Rules
		}
		pool, err := s.pool(rules)
		if err != nil {
			return nil, err
		}
		count := TVRuleCount{Slot: i, Matching: len(pool.Scenes)}
		pool.Scenes = tv.Usable(pool.Scenes, minDuration, maxDuration, options)
		if len(excluded) > 0 {
			kept := pool.Scenes[:0]
			for _, scene := range pool.Scenes {
				if !excluded[scene.ID] {
					kept = append(kept, scene)
				}
			}
			pool.Scenes = kept
		}
		count.Usable = len(pool.Scenes)
		plan.input.Pools[i] = pool
		plan.rules = append(plan.rules, count)
	}
	return plan, nil
}

func (p *tvPlan) empty() bool {
	for _, count := range p.rules {
		if count.Usable > 0 {
			return false
		}
	}
	return true
}

// generate computes the programmes of [from, to) after what the locked schedule holds.
func (p *tvPlan) generate(tx data.TVScheduleEditor, from, to time.Time) (tv.Result, error) {
	airings, err := tx.Airings(from.Add(-p.input.Options.Repeat))
	if err != nil {
		return tv.Result{}, err
	}
	in := p.input
	in.From, in.To = from, to
	in.LastAired = make(map[uint]time.Time, len(airings))
	for id, times := range airings {
		in.LastAired[id] = times[len(times)-1]
	}
	return tv.Generate(in), nil
}

func tvProgrammes(programmes []tv.Programme) []data.TVProgramme {
	out := make([]data.TVProgramme, len(programmes))
	for i, p := range programmes {
		id := p.SceneID
		out[i] = data.TVProgramme{SceneID: &id, StartsAt: p.Start, EndsAt: p.End, Block: p.Block}
	}
	return out
}

// extend adds programmes after the last one, up to the horizon.
func (s *TVService) extend(ch *data.TVChannel, cfg TVSettings) error {
	plan, err := s.planOrWait(ch, cfg)
	if err != nil {
		return err
	}
	return s.repo.EditSchedule(ch.ID, ch.Version, func(tx data.TVScheduleEditor) error {
		now := s.now().Truncate(time.Second)
		end, ok, err := tx.End()
		if err != nil {
			return err
		}
		if ok && end.After(tvExtendBefore(now, cfg)) {
			return nil // another server did it meanwhile
		}
		from := now
		if next := end.Add(plan.input.Options.Gap); ok && next.After(now) {
			from = next
		}
		return s.store(tx, ch, plan, from, now, cfg)
	})
}

// store generates and inserts the programmes from an instant to the horizon.
func (s *TVService) store(tx data.TVScheduleEditor, ch *data.TVChannel, plan *tvPlan, from, now time.Time, cfg TVSettings) error {
	res, err := plan.generate(tx, from, now.Add(time.Duration(cfg.HorizonHours)*time.Hour))
	if err != nil {
		return err
	}
	if err := tx.Insert(tvProgrammes(res.Programmes)); err != nil {
		return err
	}
	message := ""
	if plan.empty() {
		message = tvNothingMatches
	}
	n := len(res.Programmes)
	if n == 0 || !res.Programmes[n-1].End.After(tvExtendBefore(now, cfg)) {
		s.waitRetry(ch.ID) // it ends too soon (nothing matches at that time): not at every run
	}
	return tx.SetScheduled(message, now)
}

// planOrWait is plan; when it fails, the channel says why and is left alone for a while.
func (s *TVService) planOrWait(ch *data.TVChannel, cfg TVSettings) (*tvPlan, error) {
	plan, err := s.plan(ch, cfg)
	if err != nil {
		s.waitRetry(ch.ID)
		if dbErr := s.repo.SetScheduleError(ch.ID, "The scenes of this channel could not be searched. Trying again soon.", s.now()); dbErr != nil {
			s.logger.Warn("Failed to store the state of a TV channel", zap.Uint("channel_id", ch.ID), zap.Error(dbErr))
		}
	}
	return plan, err
}

// keepTVCurrent finds where a new schedule starts: after the programme on air, which is kept, or
// now. Every programme to come is deleted.
func keepTVCurrent(tx data.TVScheduleEditor, now time.Time, gap time.Duration) (time.Time, error) {
	from := now
	rows, err := tx.NotOver(now)
	if err != nil {
		return from, err
	}
	if len(rows) > 0 && !rows[0].StartsAt.After(now) {
		from = rows[0].EndsAt.Add(gap)
	}
	return from, tx.DeleteFrom(now.Add(time.Microsecond))
}

// rebuild makes the schedule of a channel again after the programme on air.
func (s *TVService) rebuild(ctx context.Context, ch *data.TVChannel) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	cfg := s.Settings()
	plan, err := s.planOrWait(ch, cfg)
	if err != nil {
		return err
	}
	return s.repo.EditSchedule(ch.ID, ch.Version, func(tx data.TVScheduleEditor) error {
		now := s.now().Truncate(time.Second)
		from, err := keepTVCurrent(tx, now, plan.input.Options.Gap)
		if err != nil {
			return err
		}
		return s.store(tx, ch, plan, from, now, cfg)
	})
}

// Regenerate makes another schedule for a channel, after the programme on air: with the seed of
// a preview (it is then the schedule previewed), or a new one.
func (s *TVService) Regenerate(ctx context.Context, scope TVScope, id uint, seed *int64) (*data.TVChannel, error) {
	if seed == nil {
		fresh := newTVSeed()
		seed = &fresh
	}
	s.pools.clear()
	return s.UpdateChannel(ctx, scope, id, TVChannelInput{Seed: seed})
}

// RegenerateAll makes every schedule again in the background (after a change of the settings).
func (s *TVService) RegenerateAll() error {
	if !s.Settings().Enabled {
		return apperrors.ErrTVDisabled
	}
	if err := s.repo.MarkOutdated(); err != nil {
		return err
	}
	s.pools.clear()
	s.forgetRetries()
	s.Wake()
	return nil
}

// repairGone replaces the programmes that can't air anymore: scene trashed or deleted, file
// missing. What follows does not move, unless nothing is short enough to fill the hole.
func (s *TVService) repairGone(ctx context.Context, channels []data.TVChannel) bool {
	now := s.now()
	gone, err := s.repo.ChannelsWithGoneScenes(now)
	if err != nil {
		s.logger.Error("Failed to look for the gone scenes of the TV schedules", zap.Error(err))
	}
	broken := make(map[uint]bool, len(gone))
	for _, id := range gone {
		broken[id] = true
	}
	for _, id := range s.checkFiles(channels) {
		broken[id] = true
	}
	if len(broken) == 0 {
		return false
	}
	s.pools.clear() // they may hold the scenes that are gone
	changed := false
	for i := range channels {
		if !broken[channels[i].ID] || ctx.Err() != nil {
			continue
		}
		if err := s.repair(&channels[i]); err != nil {
			if !errors.Is(err, data.ErrTVChannelChanged) {
				s.logger.Warn("Failed to replace programmes of a TV channel", zap.Uint("channel_id", channels[i].ID), zap.Error(err))
			}
			continue
		}
		changed = true
	}
	return changed
}

func (s *TVService) repair(ch *data.TVChannel) error {
	plan, err := s.plan(ch, s.Settings())
	if err != nil {
		return err
	}
	excluded := s.excludedScenes()
	return s.repo.EditSchedule(ch.ID, ch.Version, func(tx data.TVScheduleEditor) error {
		now := s.now().Truncate(time.Second)
		rows, err := tx.NotOver(now)
		if err != nil {
			return err
		}
		airings, err := tx.Airings(now.Add(-plan.input.Options.Repeat))
		if err != nil {
			return err
		}
		var moved time.Duration // how much earlier the rest of the schedule is by now
		for i := range rows {
			row := &rows[i]
			if row.Live && row.SceneID != nil && !excluded[*row.SceneID] {
				continue
			}
			start, end := row.StartsAt.Add(-moved), row.EndsAt.Add(-moved)
			if start.Before(now) {
				start = now
				err = tx.Cut(row.ID, now)
			} else {
				err = tx.Delete([]uint{row.ID})
			}
			if err != nil {
				return err
			}
			pool := plan.input.Pools[plan.input.Timetable.At(start)]
			if len(pool.Scenes) == 0 {
				pool = plan.input.Pools[tv.BaseRule]
			}
			fill, left := tv.Fill(plan.input.Seed, start, end, pool.Scenes, airings, plan.input.Options, row.Block)
			if err := tx.Insert(tvProgrammes(fill)); err != nil {
				return err
			}
			for _, p := range fill {
				airings[p.SceneID] = append(airings[p.SceneID], p.Start)
			}
			if left > tvHoleMax {
				if err := tx.Shift(end, -left); err != nil {
					return err
				}
				moved += left
			}
		}
		return nil
	})
}

// tvFileMissing tells whether a video is really gone: the file does not exist while the nearest
// folder that does is not empty. An empty one is the mount point of a storage that is not there:
// nothing is concluded then.
func tvFileMissing(path string) bool {
	if path == "" {
		return false
	}
	if _, err := os.Stat(path); !errors.Is(err, fs.ErrNotExist) {
		return false
	}
	for dir := filepath.Dir(path); ; dir = filepath.Dir(dir) {
		f, err := os.Open(dir)
		if errors.Is(err, fs.ErrNotExist) && dir != filepath.Dir(dir) {
			continue
		}
		if err != nil {
			return false
		}
		_, err = f.Readdirnames(1)
		_ = f.Close()
		return !errors.Is(err, io.EOF) && err == nil
	}
}

// checkFiles looks on disk for the videos about to air and returns the channels where one is
// missing. A storage that does not answer is given up after tvFileTimeout.
func (s *TVService) checkFiles(channels []data.TVChannel) []uint {
	ids := make([]uint, len(channels))
	for i := range channels {
		ids[i] = channels[i].ID
	}
	now := s.now()
	files, err := s.repo.UpcomingFiles(ids, now, now.Add(tvFileLookahead))
	if err != nil {
		s.logger.Error("Failed to read the next videos of the TV channels", zap.Error(err))
		return nil
	}
	s.stateMu.Lock()
	for id, seen := range s.fileSeen {
		if now.Sub(seen) > tvFileRecheck {
			delete(s.fileSeen, id)
		}
	}
	todo := map[uint]string{}
	for _, file := range files {
		if _, seen := s.fileSeen[file.SceneID]; !seen {
			todo[file.SceneID] = file.StoredPath
			s.fileSeen[file.SceneID] = now
		}
	}
	s.stateMu.Unlock()
	if len(todo) > 0 {
		var mu sync.Mutex
		missing := []uint{}
		done := make(chan struct{})
		go func() {
			defer close(done)
			for id, path := range todo {
				if s.fileMissing(path) {
					mu.Lock()
					missing = append(missing, id)
					mu.Unlock()
				}
			}
		}()
		timeout := time.NewTimer(tvFileTimeout)
		defer timeout.Stop()
		select {
		case <-done:
		case <-timeout.C:
			s.logger.Warn("The storage of the next TV programmes does not answer in time")
		}
		mu.Lock()
		s.stateMu.Lock()
		for _, id := range missing {
			s.excluded[id] = now.Add(tvFileExclusion)
			s.logger.Warn("Video missing on disk, taken off the TV schedules", zap.Uint("scene_id", id))
		}
		s.stateMu.Unlock()
		mu.Unlock()
	}
	excluded := s.excludedScenes()
	var out []uint
	for _, file := range files {
		if excluded[file.SceneID] {
			out = append(out, file.ChannelID)
		}
	}
	return out
}

// prune deletes the programmes over for longer than any repeat delay, once in a while.
func (s *TVService) prune(channels []data.TVChannel, cfg TVSettings) {
	now := s.now()
	s.stateMu.Lock()
	due := now.Sub(s.lastPrune) >= tvPruneInterval
	if due {
		s.lastPrune = now
	}
	s.stateMu.Unlock()
	if !due {
		return
	}
	keep := max(cfg.RepeatHours, 24)
	for _, ch := range channels {
		if ch.Options.RepeatHours != nil {
			keep = max(keep, *ch.Options.RepeatHours)
		}
	}
	if _, err := s.repo.PruneProgrammes(now.Add(-time.Duration(keep) * time.Hour)); err != nil {
		s.logger.Warn("Failed to delete the old TV programmes", zap.Error(err))
	}
}

// tvPoolCache keeps the scenes of the rules for a few minutes: a preview then a save, or
// channels with the same rules, search once.
type tvPoolCache struct {
	mu      sync.Mutex
	entries map[string]tvPoolEntry
}

type tvPoolEntry struct {
	pool tv.Pool
	at   time.Time
}

func (c *tvPoolCache) clear() {
	c.mu.Lock()
	c.entries = nil
	c.mu.Unlock()
}

// pool is resolvePool through the cache. The pool is shared: tv.Usable copies its scenes.
func (s *TVService) pool(rules data.TVRules) (tv.Pool, error) {
	raw, err := json.Marshal(rules)
	if err != nil {
		return tv.Pool{}, err
	}
	key, now := string(raw), s.now()
	s.pools.mu.Lock()
	entry, ok := s.pools.entries[key]
	s.pools.mu.Unlock()
	if ok && now.Sub(entry.at) < tvPoolTTL {
		return entry.pool, nil
	}
	pool, err := s.resolvePool(rules)
	if err != nil {
		return pool, err
	}
	s.pools.mu.Lock()
	defer s.pools.mu.Unlock()
	for k, e := range s.pools.entries {
		if now.Sub(e.at) >= tvPoolTTL {
			delete(s.pools.entries, k)
		}
	}
	if s.pools.entries == nil {
		s.pools.entries = map[string]tvPoolEntry{}
	}
	s.pools.entries[key] = tvPoolEntry{pool: pool, at: now}
	return pool, nil
}
