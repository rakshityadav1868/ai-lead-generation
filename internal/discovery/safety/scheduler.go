package safety

import (
	"context"
	"fmt"
	"math/rand"
	"sync"
	"time"
)

type SafetyScheduler struct {
	mu           sync.Mutex
	sequential   sync.Mutex // Serializes browser requests when health score is < 80
	cfg          Config
	health       *HealthTracker
	budget       *RiskBudget
	behavior     *BehaviorEngine
	Checkpoint   *CheckpointManager
	Metrics      *MetricsCollector
	
	sessionStart time.Time
	lastRotation time.Time
	isPaused     bool
}

func NewSafetyScheduler(cfg Config, checkpointDir string) *SafetyScheduler {
	return &SafetyScheduler{
		cfg:          cfg,
		health:       NewHealthTracker(cfg.Profile),
		budget:       NewRiskBudget(cfg.RiskBudget),
		behavior:     NewBehaviorEngine(),
		Checkpoint:   NewCheckpointManager(checkpointDir),
		Metrics:      NewMetricsCollector(checkpointDir),
		sessionStart: time.Now(),
		lastRotation: time.Now(),
	}
}

// BeforeAction validates budget, checks session rotation break, and executes adaptive human delay.
// It returns a boolean indicating if the sequential lock was acquired.
func (s *SafetyScheduler) BeforeAction(ctx context.Context, action ActionType, url string) (bool, error) {
	// 1. Budget Checks
	riskPoints := 1
	switch action {
	case ActionSearch:
		riskPoints = RiskSearch
	case ActionProfileVisit:
		riskPoints = RiskCompanyVisit
	case ActionClick:
		riskPoints = RiskClick
	case ActionScroll:
		riskPoints = RiskScroll
	case ActionInteract:
		riskPoints = RiskInteraction
	}

	if !s.budget.CanAfford(riskPoints) {
		return false, fmt.Errorf("safety_scheduler: action rejected due to insufficient risk budget (remaining: %d, required: %d)", 
			s.budget.GetRemaining(), riskPoints)
	}

	// 2. Health Checks
	score, profile := s.health.GetHealth()
	if score < 40 {
		return false, fmt.Errorf("safety_scheduler: account health is critical (%d), stopping session immediately", score)
	}

	// 3. Concurrency serialization check
	locked := false
	if score < 80 {
		select {
		case <-ctx.Done():
			return false, ctx.Err()
		default:
			s.sequential.Lock()
			locked = true
		}
	}

	// 4. Session Break / Rotation Check
	// If crawling has been active for 25 minutes, trigger a 5-10 minute break
	s.mu.Lock()
	if time.Since(s.lastRotation) >= 25*time.Minute {
		s.lastRotation = time.Now() // reset
		breakDuration := time.Duration(5+rand.Intn(5)) * time.Minute
		s.isPaused = true
		s.mu.Unlock()

		fmt.Printf("\n[Safety Scheduler] Running session rotation. Taking a %s break to reduce automation profile...\n", breakDuration)
		select {
		case <-ctx.Done():
			if locked {
				s.sequential.Unlock()
			}
			return false, ctx.Err()
		case <-time.After(breakDuration):
		}

		s.mu.Lock()
		s.isPaused = false
		s.mu.Unlock()
		fmt.Println("[Safety Scheduler] Break complete, resuming discovery session...")
	} else {
		s.mu.Unlock()
	}

	// 5. Calculate and execute delay
	delay := s.behavior.GetDelay(action, profile, score)
	s.Metrics.RecordDelay(delay)
	s.Metrics.RecordRequest()

	select {
	case <-ctx.Done():
		if locked {
			s.sequential.Unlock()
		}
		return false, ctx.Err()
	case <-time.After(delay):
	}

	// 6. Consume budget points
	s.budget.Consume(riskPoints)
	s.Metrics.SetHealth(score)

	return locked, nil
}

// AfterAction evaluates the crawl result/error and reports to the Health Tracker.
// It releases the sequential lock if it was acquired.
func (s *SafetyScheduler) AfterAction(ctx context.Context, action EventType, url string, statusCode int, html string, err error, locked bool) error {
	if locked {
		defer s.sequential.Unlock()
	}
	redirected := false
	emptyPage := false
	captcha := false
	challenge := false
	rateLimited := false
	timeout := false

	if err != nil {
		timeout = true
	}

	if statusCode == 429 {
		rateLimited = true
	} else if statusCode == 302 || statusCode == 301 {
		redirected = true
	}

	// Detect Captcha / Login challenge in URL/HTML redirects
	if redirected && (url == "/uas/login" || url == "/uas/challenge") {
		challenge = true
	}

	// Detect signature in error or status
	errStr := ""
	if err != nil {
		errStr = err.Error()
	}
	if errStr != "" {
		if errStr == "rate_limited" || statusCode == 429 {
			rateLimited = true
		}
	}
	if statusCode == 403 || statusCode == 429 {
		rateLimited = true
	}

	// Check if page rendered empty (no elements parsed)
	if html != "" && len(html) < 200 {
		emptyPage = true
	}

	// Trigger specific events
	var eventType EventType = EventSuccess
	if captcha {
		eventType = EventCaptcha
		s.Metrics.RecordChallenge()
	} else if challenge {
		eventType = EventLoginChallenge
		s.Metrics.RecordChallenge()
	} else if rateLimited {
		eventType = EventRateLimited
		s.Metrics.RecordRetry()
	} else if emptyPage {
		eventType = EventEmptyPage
	} else if timeout {
		eventType = EventTimeout
	}

	s.health.Update(SafetyEvent{
		Type:       eventType,
		StatusCode: statusCode,
		Redirected: redirected,
		URL:        url,
	})

	score, _ := s.health.GetHealth()
	s.Metrics.SetHealth(score)
	s.Metrics.RecordPageVisited()

	if eventType == EventSuccess && action == EventProfileVisit {
		s.Metrics.RecordCompanyDiscovered()
	}

	if score < 40 {
		return fmt.Errorf("safety_scheduler: account health has dropped to critical (%d). session stopped", score)
	}

	return nil
}

func (s *SafetyScheduler) GetActiveWorkers(maxConfigured int) int {
	score, _ := s.health.GetHealth()
	if score >= 80 {
		return maxConfigured
	} else if score >= 60 {
		return 1 // Concurrency restricted to 1 during Warning
	} else {
		return 1 // Sequential during High Risk
	}
}

func (s *SafetyScheduler) Health() *HealthTracker {
	return s.health
}

func (s *SafetyScheduler) Budget() *RiskBudget {
	return s.budget
}

// Reset restores the risk budget to its initial value and clears session rotation state.
// Must be called after a cooldown completes so the fresh browser session starts with a full budget.
func (s *SafetyScheduler) Reset() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.budget.SetRemaining(s.budget.InitialBudget)
	s.sessionStart = time.Now()
	s.lastRotation = time.Now()
	s.isPaused = false
}

// IsBudgetExhausted returns true when the remaining budget cannot cover even the cheapest
// navigation action (a profile visit costs RiskCompanyVisit points).
func (s *SafetyScheduler) IsBudgetExhausted() bool {
	return !s.budget.CanAfford(RiskCompanyVisit)
}

func (s *SafetyScheduler) HumanScroll(ctx context.Context, browser BrowserEvaluator, count int) error {
	return HumanScroll(ctx, browser, count)
}
