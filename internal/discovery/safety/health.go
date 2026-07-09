package safety

import (
	"sync"
	"time"
)

type EventType string

const (
	EventSearch         EventType = "Search"
	EventProfileVisit   EventType = "ProfileVisit"
	EventClick          EventType = "Click"
	EventScroll         EventType = "Scroll"
	EventCaptcha        EventType = "Captcha"
	EventLoginChallenge EventType = "LoginChallenge"
	EventRateLimited    EventType = "RateLimited"
	EventEmptyPage      EventType = "EmptyPage"
	EventTimeout        EventType = "Timeout"
	EventSuccess        EventType = "Success"
)

type SafetyEvent struct {
	Type       EventType
	Duration   time.Duration
	StatusCode int
	Redirected bool
	URL        string
}

type HealthTracker struct {
	mu           sync.RWMutex
	Score        int           // Scale 0-100 (Default: 100)
	Profile      SafetyProfile // Dynamic active profile
	LastRecovery time.Time
	StartProfile SafetyProfile // User configured profile
}

func NewHealthTracker(startProfile SafetyProfile) *HealthTracker {
	return &HealthTracker{
		Score:        100,
		Profile:      startProfile,
		LastRecovery: time.Now(),
		StartProfile: startProfile,
	}
}

// GetHealth returns a copy of tracker values safely
func (h *HealthTracker) GetHealth() (int, SafetyProfile) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return h.Score, h.Profile
}

// SetScore forces a specific health score (primarily for testing/emergencies)
func (h *HealthTracker) SetScore(score int) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.Score = score
	h.updateProfile()
}

// Update calculates the new score and dynamically adjusts the active Safety Profile
func (h *HealthTracker) Update(ev SafetyEvent) {
	h.mu.Lock()
	defer h.mu.Unlock()

	switch ev.Type {
	case EventCaptcha, EventLoginChallenge:
		h.Score = 0 // Immediate emergency stop
	case EventRateLimited:
		h.Score -= 25
	case EventEmptyPage:
		h.Score -= 10
	case EventTimeout:
		h.Score -= 5
	case EventSuccess:
		// Recover slowly: +5 points on success, max once per 10 seconds to avoid rapid bounce
		if h.Score < 100 && time.Since(h.LastRecovery) >= 10*time.Second {
			h.Score += 5
			if h.Score > 100 {
				h.Score = 100
			}
			h.LastRecovery = time.Now()
		}
	}

	if h.Score < 0 {
		h.Score = 0
	}

	h.updateProfile()
}

// updateProfile calculates the appropriate active safety profile based on the health score.
// Must be called with lock held.
func (h *HealthTracker) updateProfile() {
	if h.Score >= 80 {
		h.Profile = h.StartProfile
	} else if h.Score >= 60 {
		// Downgrade if starting was Fast
		if h.StartProfile == ProfileFast {
			h.Profile = ProfileBalanced
		} else {
			h.Profile = ProfileSafe
		}
	} else {
		// Health < 60
		h.Profile = ProfileSafe
	}
}
