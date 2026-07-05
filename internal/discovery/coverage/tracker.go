package coverage

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"time"
)

type QueryPerformance struct {
	Query              string  `json:"query"`
	Category           string  `json:"category,omitempty"`
	Pages              int     `json:"pages"`
	Companies          int     `json:"companies"`
	Duplicates         int     `json:"duplicates"`
	Efficiency         float64 `json:"efficiency"` // Companies / Page
	NewCompanies       int     `json:"new_companies"`
	Posts              int     `json:"posts"`
	QualifiedCompanies int     `json:"qualified_companies"`
	SearchDuration     string  `json:"search_duration,omitempty"`
}

type QueryPerformanceTracker struct {
	mu          sync.Mutex
	Performance map[string]QueryPerformance `json:"performance"`
}

func NewTracker() *QueryPerformanceTracker {
	return &QueryPerformanceTracker{
		Performance: make(map[string]QueryPerformance),
	}
}

func LoadTrackerFromFile(path string) (*QueryPerformanceTracker, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var t QueryPerformanceTracker
	if err := json.Unmarshal(data, &t); err != nil {
		return nil, err
	}
	if t.Performance == nil {
		t.Performance = make(map[string]QueryPerformance)
	}
	return &t, nil
}

func (t *QueryPerformanceTracker) RecordPage(query string, category string, newCompanies int, duplicateCompanies int, postsFound int) {
	t.mu.Lock()
	defer t.mu.Unlock()

	p, exists := t.Performance[query]
	if !exists {
		p = QueryPerformance{
			Query:    query,
			Category: category,
		}
	}

	p.Pages++
	p.NewCompanies += newCompanies
	p.Companies += (newCompanies + duplicateCompanies)
	p.Duplicates += duplicateCompanies
	p.Posts += postsFound

	if p.Pages > 0 {
		p.Efficiency = float64(p.Companies) / float64(p.Pages)
	}

	t.Performance[query] = p
}

func (t *QueryPerformanceTracker) RecordDuration(query string, duration time.Duration) {
	t.mu.Lock()
	defer t.mu.Unlock()

	if p, exists := t.Performance[query]; exists {
		p.SearchDuration = duration.String()
		t.Performance[query] = p
	}
}

func (t *QueryPerformanceTracker) RecordQualification(query string, qualifiedCount int) {
	t.mu.Lock()
	defer t.mu.Unlock()

	if p, exists := t.Performance[query]; exists {
		p.QualifiedCompanies = qualifiedCount
		t.Performance[query] = p
	}
}

func (t *QueryPerformanceTracker) SaveToFile(path string) error {
	t.mu.Lock()
	defer t.mu.Unlock()

	dir := filepath.Dir(path)
	_ = os.MkdirAll(dir, 0755)

	data, err := json.MarshalIndent(t, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0644)
}

func (t *QueryPerformanceTracker) GetCategoryEfficiency(category string) float64 {
	t.mu.Lock()
	defer t.mu.Unlock()

	var totalEfficiency float64
	count := 0
	for _, p := range t.Performance {
		if p.Category == category && p.Pages > 0 {
			totalEfficiency += p.Efficiency
			count++
		}
	}
	if count == 0 {
		return -1
	}
	return totalEfficiency / float64(count)
}
