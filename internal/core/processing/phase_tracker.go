package processing

import (
	"fmt"
	"goonhub/internal/data"
	"maps"
	"sync"
)

// PhaseTracker manages trigger configuration cache and phase state tracking
type PhaseTracker struct {
	triggerConfigRepo  data.TriggerConfigRepository
	duplicationEnabled bool
	triggerCache       []data.TriggerConfigRecord
	triggerCacheMu     sync.RWMutex

	phasesMu sync.Mutex
	phases   map[uint]PhaseState // by scene, from its metadata to its last awaited phase
}

// PhaseState is the set of phases done since the metadata of a scene
type PhaseState map[string]bool

// awaitedPhases are the phases a scene waits for, when they follow the metadata, before it is
// completed. The integrity check is not one of them.
var awaitedPhases = map[string]bool{data.PhaseThumbnail: true, data.PhaseSprites: true, data.PhaseAnimatedThumbnails: true, data.PhaseFingerprint: true}

// NewPhaseTracker creates a new PhaseTracker
func NewPhaseTracker(triggerConfigRepo data.TriggerConfigRepository, duplicationEnabled bool) *PhaseTracker {
	return &PhaseTracker{
		triggerConfigRepo:  triggerConfigRepo,
		duplicationEnabled: duplicationEnabled,
		phases:             map[uint]PhaseState{},
	}
}

func (pt *PhaseTracker) isPhaseEnabled(phase string) bool {
	return phase != data.PhaseFingerprint || pt.duplicationEnabled
}

// RefreshTriggerCache reloads the trigger configuration from the database
func (pt *PhaseTracker) RefreshTriggerCache() error {
	if pt.triggerConfigRepo == nil {
		return nil
	}
	configs, err := pt.triggerConfigRepo.GetAll()
	if err != nil {
		return fmt.Errorf("failed to load trigger configs: %w", err)
	}
	pt.triggerCacheMu.Lock()
	pt.triggerCache = configs
	pt.triggerCacheMu.Unlock()
	return nil
}

// GetTriggerForPhase returns the trigger configuration for a specific phase
func (pt *PhaseTracker) GetTriggerForPhase(phase string) *data.TriggerConfigRecord {
	pt.triggerCacheMu.RLock()
	defer pt.triggerCacheMu.RUnlock()
	for i := range pt.triggerCache {
		if pt.triggerCache[i].Phase == phase {
			return &pt.triggerCache[i]
		}
	}
	return nil
}

// ShouldAutoDispatch returns whether a phase should be automatically dispatched
func (pt *PhaseTracker) ShouldAutoDispatch(phase string) bool {
	if !pt.isPhaseEnabled(phase) {
		return false
	}
	trigger := pt.GetTriggerForPhase(phase)
	if trigger == nil {
		// Default behavior: metadata=on_import, thumbnail/sprites=after_job(metadata)
		return true
	}
	return trigger.TriggerType == "on_import" || trigger.TriggerType == "after_job"
}

// GetPhasesTriggeredAfter returns phases that should be triggered after a completed phase
func (pt *PhaseTracker) GetPhasesTriggeredAfter(completedPhase string) []string {
	pt.triggerCacheMu.RLock()
	defer pt.triggerCacheMu.RUnlock()

	var phases []string
	for _, cfg := range pt.triggerCache {
		if !pt.isPhaseEnabled(cfg.Phase) {
			continue
		}
		if cfg.TriggerType == "after_job" && cfg.AfterPhase != nil && *cfg.AfterPhase == completedPhase {
			phases = append(phases, cfg.Phase)
		}
	}
	return phases
}

// InitPhaseState starts following the phases of a scene after its metadata
func (pt *PhaseTracker) InitPhaseState(sceneID uint) {
	pt.phasesMu.Lock()
	defer pt.phasesMu.Unlock()
	pt.phases[sceneID] = PhaseState{}
}

// GetPhaseState returns the phases done for a scene; false when the scene is not followed
func (pt *PhaseTracker) GetPhaseState(sceneID uint) (PhaseState, bool) {
	pt.phasesMu.Lock()
	defer pt.phasesMu.Unlock()
	state, ok := pt.phases[sceneID]
	return maps.Clone(state), ok
}

// MarkPhaseComplete marks a phase as complete for a scene
func (pt *PhaseTracker) MarkPhaseComplete(sceneID uint, phase string) {
	pt.phasesMu.Lock()
	defer pt.phasesMu.Unlock()
	if state, ok := pt.phases[sceneID]; ok {
		state[phase] = true
	}
}

// ClearPhaseState removes phase state tracking for a scene
func (pt *PhaseTracker) ClearPhaseState(sceneID uint) {
	pt.phasesMu.Lock()
	defer pt.phasesMu.Unlock()
	delete(pt.phases, sceneID)
}

// CheckAllPhasesComplete checks if all phases in the pipeline are complete for a scene.
// Returns true, once, if all phases are complete and the scene should be marked as completed:
// the check and the end of the tracking are one step, as each pool reports its results from its
// own goroutine.
func (pt *PhaseTracker) CheckAllPhasesComplete(sceneID uint, completedPhase string) bool {
	pipeline := pt.GetPhasesTriggeredAfter(data.PhaseMetadata)

	pt.phasesMu.Lock()
	defer pt.phasesMu.Unlock()
	state, ok := pt.phases[sceneID]
	if !ok {
		// No phase state means this was a standalone trigger (manual/scheduled)
		// or metadata completed with no auto-follow phases
		return completedPhase == data.PhaseMetadata && len(pipeline) == 0
	}
	for _, phase := range pipeline {
		if awaitedPhases[phase] && !state[phase] {
			return false
		}
	}
	delete(pt.phases, sceneID)
	return true
}
