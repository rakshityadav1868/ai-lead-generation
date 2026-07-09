package safety

import (
	"math/rand"
	"sync"
	"time"
)

type BehaviorEngine struct {
	mu         sync.Mutex
	lastAction ActionType
}

func NewBehaviorEngine() *BehaviorEngine {
	return &BehaviorEngine{}
}

// GetDelay calculates a human-like delay for the action based on the active profile,
// the sequence transition, and the current health score.
func (b *BehaviorEngine) GetDelay(action ActionType, profile SafetyProfile, healthScore int) time.Duration {
	b.mu.Lock()
	defer b.mu.Unlock()

	delays, ok := Profiles[profile]
	if !ok {
		delays = Profiles[ProfileSafe]
	}
	var minD, maxD time.Duration

	switch action {
	case ActionSearch:
		minD, maxD = delays.SearchMin, delays.SearchMax
		// Sequence penalty: consecutive searches require extra time to simulate reading results
		if b.lastAction == ActionSearch {
			minD += 5 * time.Second
			maxD += 10 * time.Second
		}
	case ActionProfileVisit:
		minD, maxD = delays.ProfileMin, delays.ProfileMax
	case ActionInteract, ActionClick:
		// Interaction base delay
		minD = 1 * time.Second
		maxD = 4 * time.Second
		if profile == ProfileSafe {
			minD = 3 * time.Second
			maxD = 8 * time.Second
		} else if profile == ProfileBalanced {
			minD = 2 * time.Second
			maxD = 5 * time.Second
		}
	case ActionScroll:
		minD, maxD = delays.ScrollMin, delays.ScrollMax
	default:
		minD, maxD = 1*time.Second, 3*time.Second
	}

	// Calculate random base duration
	delta := maxD - minD
	var baseDelay time.Duration
	if delta <= 0 {
		baseDelay = minD
	} else {
		baseDelay = minD + time.Duration(rand.Int63n(int64(delta)))
	}

	// Apply health score scaling factor:
	// 80-100 = 1.0x
	// 60-79  = 1.5x
	// 40-59  = 3.0x
	var scale float64 = 1.0
	if healthScore >= 80 {
		scale = 1.0
	} else if healthScore >= 60 {
		scale = 1.5
	} else {
		scale = 3.0
	}

	finalDelay := time.Duration(float64(baseDelay) * scale)

	// Simulated 10% chance of a long "reading/idle break" (8-20s) on profile visits or searches
	if (action == ActionProfileVisit || action == ActionSearch) && rand.Float64() < 0.10 {
		readingPause := delays.ReadingPause
		if readingPause <= 0 {
			readingPause = 10 * time.Second
		}
		// Jitter reading pause
		readingPause = time.Duration(float64(readingPause) * (0.8 + rand.Float64()*0.4))
		finalDelay += readingPause
	}

	b.lastAction = action
	return finalDelay
}
