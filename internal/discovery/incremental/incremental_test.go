package incremental

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/merge"
)

func TestFingerprintDeterministic(t *testing.T) {
	c1 := merge.CandidateCompany{
		Name:          "Test Corp",
		Website:       "https://test.corp",
		LinkedInURL:   "https://linkedin.com/company/test-corp",
		Industry:      "SaaS",
		EmployeeCount: "10-50",
		Signals:       []string{"Buying Signal A", "Buying Signal B"},
		Specialities:  []string{"AI", "Cloud"},
	}

	c2 := merge.CandidateCompany{
		Name:          "Test Corp",
		Website:       "https://test.corp",
		LinkedInURL:   "https://linkedin.com/company/test-corp",
		Industry:      "SaaS",
		EmployeeCount: "10-50",
		Signals:       []string{"Buying Signal B", "Buying Signal A"}, // swapped
		Specialities:  []string{"Cloud", "AI"},                        // swapped
	}

	f1 := GenerateFingerprint(c1)
	f2 := GenerateFingerprint(c2)

	if f1 != f2 {
		t.Errorf("Expected fingerprints to be identical for same data despite array order, got %s and %s", f1, f2)
	}

	c2.EmployeeCount = "51-200"
	f3 := GenerateFingerprint(c2)
	if f1 == f3 {
		t.Error("Expected fingerprints to differ when fields are updated")
	}
}

func TestDiscoveryStatePersistence(t *testing.T) {
	tmpDir := t.TempDir()
	path := filepath.Join(tmpDir, "state.json")

	state := NewDiscoveryState()
	c := merge.CandidateCompany{
		ID:          "test-id",
		Name:        "Test Corp",
		LinkedInURL: "https://linkedin.com/company/test-corp",
	}
	fp := GenerateFingerprint(c)

	cState := CompanyState{
		ID:             c.ID,
		Name:           c.Name,
		LinkedInURL:    c.LinkedInURL,
		Fingerprint:    fp,
		DiscoveryDate:  time.Now(),
		LastSeen:       time.Now(),
		DiscoveryCount: 1,
		CompanyRecord:  c,
		Status:         "NEW",
	}

	state.UpsertCompany(cState)

	err := state.SaveToFile(path)
	if err != nil {
		t.Fatalf("SaveToFile failed: %v", err)
	}

	loaded, err := LoadDiscoveryState(path)
	if err != nil {
		t.Fatalf("LoadDiscoveryState failed: %v", err)
	}

	found, exists := loaded.FindCompany(c)
	if !exists {
		t.Fatal("Expected to find company in loaded state")
	}
	if found.Name != "Test Corp" {
		t.Errorf("Expected name 'Test Corp', got %s", found.Name)
	}
}

func TestDetectStaleCompanies(t *testing.T) {
	state := NewDiscoveryState()
	now := time.Now()

	c1 := CompanyState{ID: "c1", LastSeen: now.Add(-40 * 24 * time.Hour), Status: "NEW"}
	c2 := CompanyState{ID: "c2", LastSeen: now.Add(-10 * 24 * time.Hour), Status: "NEW"}

	state.UpsertCompany(c1)
	state.UpsertCompany(c2)

	staleCount := state.DetectStaleCompanies(now, 30*24*time.Hour)
	if staleCount != 1 {
		t.Errorf("Expected 1 stale company, got %d", staleCount)
	}

	loadedC1 := state.Companies["c1"]
	if loadedC1.Status != "STALE" {
		t.Errorf("Expected c1 status STALE, got %s", loadedC1.Status)
	}

	loadedC2 := state.Companies["c2"]
	if loadedC2.Status != "NEW" {
		t.Errorf("Expected c2 status NEW, got %s", loadedC2.Status)
	}
}

func TestCompanyMatchesSuffixAndDomain(t *testing.T) {
	state := NewDiscoveryState()

	existing := CompanyState{
		ID:   "existing-id",
		Name: "Google LLC",
		CompanyRecord: merge.CandidateCompany{
			Name:    "Google LLC",
			Website: "https://google.com/",
		},
	}
	state.UpsertCompany(existing)

	// Test 1: Suffix mismatch ("Google LLC" vs "Google Inc" or "Google")
	candidate1 := merge.CandidateCompany{
		Name: "Google Inc",
	}
	_, found := state.FindCompany(candidate1)
	if !found {
		t.Error("Expected to match company with suffix difference (Google Inc vs Google LLC)")
	}

	// Test 2: Website domain mismatch fallback checks
	candidate2 := merge.CandidateCompany{
		Name:    "Google",
		Website: "http://www.google.com/about",
	}
	_, found2 := state.FindCompany(candidate2)
	if !found2 {
		t.Error("Expected to match company on cleaned website domain")
	}
}
