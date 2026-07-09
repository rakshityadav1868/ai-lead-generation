package safety

import "time"

type SafetyProfile string

const (
	ProfileSafe     SafetyProfile = "Safe"
	ProfileBalanced SafetyProfile = "Balanced"
	ProfileFast     SafetyProfile = "Fast"
)

type ActionType string

const (
	ActionSearch       ActionType = "Search"
	ActionProfileVisit ActionType = "ProfileVisit"
	ActionClick        ActionType = "Click"
	ActionScroll       ActionType = "Scroll"
	ActionInteract     ActionType = "Interact"
)

type ProfileDelays struct {
	SearchMin    time.Duration `json:"search_min"`
	SearchMax    time.Duration `json:"search_max"`
	ProfileMin   time.Duration `json:"profile_min"`
	ProfileMax   time.Duration `json:"profile_max"`
	ScrollMin    time.Duration `json:"scroll_min"`
	ScrollMax    time.Duration `json:"scroll_max"`
	ReadingPause time.Duration `json:"reading_pause"`
}

var Profiles = map[SafetyProfile]ProfileDelays{
	ProfileSafe: {
		SearchMin:    6 * time.Second,
		SearchMax:    14 * time.Second,
		ProfileMin:   4 * time.Second,
		ProfileMax:   10 * time.Second,
		ScrollMin:    2 * time.Second,
		ScrollMax:    5 * time.Second,
		ReadingPause: 12 * time.Second,
	},
	ProfileBalanced: {
		SearchMin:    3 * time.Second,
		SearchMax:    8 * time.Second,
		ProfileMin:   2 * time.Second,
		ProfileMax:   6 * time.Second,
		ScrollMin:    1 * time.Second,
		ScrollMax:    3 * time.Second,
		ReadingPause: 5 * time.Second,
	},
	ProfileFast: {
		SearchMin:    1 * time.Second,
		SearchMax:    3 * time.Second,
		ProfileMin:   1 * time.Second,
		ProfileMax:   2 * time.Second,
		ScrollMin:    500 * time.Millisecond,
		ScrollMax:    1 * time.Second,
		ReadingPause: 1 * time.Second,
	},
}

type Config struct {
	Profile          SafetyProfile `json:"profile"`
	MaxSearches      int           `json:"max_searches"`
	MaxProfileVisits int           `json:"max_profile_visits"`
	MaxPagesPerQuery int           `json:"max_pages_per_query"`
	MaxRuntime       time.Duration `json:"max_runtime"`
	RiskBudget       int           `json:"risk_budget"`
}

func DefaultConfig() Config {
	return Config{
		Profile:          ProfileBalanced,
		MaxSearches:      500,
		MaxProfileVisits: 1000,
		MaxPagesPerQuery: 5,
		MaxRuntime:       2 * time.Hour,
		RiskBudget:       10000,
	}
}
