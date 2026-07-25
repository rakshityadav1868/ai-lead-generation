package safety

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"time"
)

type Metrics struct {
	RequestsMinute       float64       `json:"requests_per_minute"`
	AverageDelay         time.Duration `json:"average_delay_ns"`
	AverageDelayHuman    string        `json:"average_delay"`
	ChallengeCount       int           `json:"challenge_count"`
	RetryCount           int           `json:"retry_count"`
	PagesVisited         int           `json:"pages_visited"`
	CompaniesDiscovered  int           `json:"companies_discovered"`
	AccountHealthScore   int           `json:"account_health_score"`
	SessionDuration      time.Duration `json:"session_duration_ns"`
	SessionDurationHuman string        `json:"session_duration"`
}

type MetricsCollector struct {
	mu            sync.Mutex
	startTime     time.Time
	totalRequests int
	totalDelay    time.Duration
	challenges    int
	retries       int
	pages         int
	companies     int
	healthScore   int
	dir           string
}

func NewMetricsCollector(dir string) *MetricsCollector {
	if dir == "" {
		dir = ".discovery"
	}
	_ = os.MkdirAll(dir, 0755)
	return &MetricsCollector{
		startTime:   time.Now(),
		healthScore: 100,
		dir:         dir,
	}
}

func (m *MetricsCollector) RecordRequest() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.totalRequests++
}

func (m *MetricsCollector) RecordDelay(d time.Duration) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.totalDelay += d
}

func (m *MetricsCollector) RecordChallenge() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.challenges++
}

func (m *MetricsCollector) RecordRetry() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.retries++
}

func (m *MetricsCollector) RecordPageVisited() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.pages++
}

func (m *MetricsCollector) RecordCompanyDiscovered() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.companies++
}

func (m *MetricsCollector) SetHealth(score int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.healthScore = score
}

func (m *MetricsCollector) GetMetrics() Metrics {
	m.mu.Lock()
	defer m.mu.Unlock()

	duration := time.Since(m.startTime)
	rpm := 0.0
	if duration.Minutes() > 0 {
		rpm = float64(m.totalRequests) / duration.Minutes()
	}

	avgDelay := time.Duration(0)
	if m.totalRequests > 0 {
		avgDelay = m.totalDelay / time.Duration(m.totalRequests)
	}

	return Metrics{
		RequestsMinute:       rpm,
		AverageDelay:         avgDelay,
		AverageDelayHuman:    avgDelay.Round(time.Millisecond).String(),
		ChallengeCount:       m.challenges,
		RetryCount:           m.retries,
		PagesVisited:         m.pages,
		CompaniesDiscovered:  m.companies,
		AccountHealthScore:   m.healthScore,
		SessionDuration:      duration,
		SessionDurationHuman: duration.Round(time.Second).String(),
	}
}

func (m *MetricsCollector) Save() {
	filePath := filepath.Join(m.dir, "safety_metrics.json")
	metrics := m.GetMetrics()
	data, err := json.MarshalIndent(metrics, "", "  ")
	if err == nil {
		_ = os.WriteFile(filePath, data, 0644)
	}
}
