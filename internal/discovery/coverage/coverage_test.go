package coverage

import (
	"path/filepath"
	"testing"
	"time"
)

func TestQueryPerformanceTracker(t *testing.T) {
	tmpDir := t.TempDir()
	path := filepath.Join(tmpDir, "query_performance.json")

	tracker := NewTracker()
	tracker.RecordPage("AI Platform", "AI", 5, 2, 0)
	tracker.RecordPage("AI Platform", "AI", 3, 1, 0)
	tracker.RecordDuration("AI Platform", 100*time.Millisecond)

	if len(tracker.Performance) != 1 {
		t.Fatalf("Expected 1 query recorded, got %d", len(tracker.Performance))
	}

	p := tracker.Performance["AI Platform"]
	if p.Pages != 2 {
		t.Errorf("Expected 2 pages, got %d", p.Pages)
	}
	if p.Companies != 11 { // (5+2) + (3+1) = 11
		t.Errorf("Expected 11 companies, got %d", p.Companies)
	}
	if p.Duplicates != 3 { // 2 + 1 = 3
		t.Errorf("Expected 3 duplicates, got %d", p.Duplicates)
	}
	if p.NewCompanies != 8 { // 5 + 3 = 8
		t.Errorf("Expected 8 new companies, got %d", p.NewCompanies)
	}
	if p.Efficiency != 5.5 { // 11 / 2 = 5.5
		t.Errorf("Expected 5.5 efficiency, got %f", p.Efficiency)
	}

	err := tracker.SaveToFile(path)
	if err != nil {
		t.Fatalf("SaveToFile failed: %v", err)
	}

	loaded, err := LoadTrackerFromFile(path)
	if err != nil {
		t.Fatalf("LoadTrackerFromFile failed: %v", err)
	}

	if len(loaded.Performance) != 1 {
		t.Errorf("Expected 1 performance record loaded, got %d", len(loaded.Performance))
	}
}

func TestSearchBudgetManager(t *testing.T) {
	bm := NewBudgetManager(10, 50, 10*time.Minute, "coverage-first", 1, 10, 1.0)
	tracker := NewTracker()

	// Initial allocation
	b := bm.AllocateBudget("AI Platform", "AI", tracker)
	if b != 5 { // (1 + 10) / 2 = 5
		t.Errorf("Expected base allocation 5, got %d", b)
	}
	bm.RecordCrawl("AI", b)

	// Record poor category efficiency
	tracker.RecordPage("AI Platform", "AI", 0, 0, 0) // efficiency: 0
	b2 := bm.AllocateBudget("Another AI Query", "AI", tracker)
	if b2 != 4 { // Base allocation 5, efficiency 0 < 1.0 -> decreases to 4
		t.Errorf("Expected adjusted allocation 4, got %d", b2)
	}

	// Verify remaining pages is never negative
	bm.RecordCrawl("AI", 100)
	if rem := bm.RemainingPages(); rem != 0 {
		t.Errorf("Expected remaining pages to be 0 when limit is exceeded, got %d", rem)
	}
}
