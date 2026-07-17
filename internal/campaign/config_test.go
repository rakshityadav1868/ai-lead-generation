package campaign

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestDefaultConfig(t *testing.T) {
	cfg := DefaultConfig()

	if cfg.Goal != GoalFindNewCustomers {
		t.Errorf("expected default goal %q, got %q", GoalFindNewCustomers, cfg.Goal)
	}

	if len(cfg.BuyingSignals) != 3 {
		t.Errorf("expected 3 default buying signals, got %d", len(cfg.BuyingSignals))
	}

	if cfg.BuyingSignals[0] != SignalJobChange || cfg.BuyingSignals[1] != SignalHiring || cfg.BuyingSignals[2] != SignalCompetitorEngagement {
		t.Errorf("expected job_change, hiring, competitor_engagement, got %v", cfg.BuyingSignals)
	}

	if cfg.JobChangeMaxDays != DefaultJobChangeMaxDays {
		t.Errorf("expected job_change_max_days %d, got %d", DefaultJobChangeMaxDays, cfg.JobChangeMaxDays)
	}

	if err := cfg.Validate(); err != nil {
		t.Fatalf("DefaultConfig should be Clay-ready: %v", err)
	}

	if cfg.CommunicationStyle != StyleProfessional {
		t.Errorf("expected default style %q, got %q", StyleProfessional, cfg.CommunicationStyle)
	}

	if cfg.Metadata.Version != "1.0.0" {
		t.Errorf("expected default version '1.0.0', got %q", cfg.Metadata.Version)
	}
}

func TestValidation_RejectsIncompleteICP(t *testing.T) {
	cfg := DefaultConfig()
	cfg.DecisionMakerRoles = nil
	if err := cfg.Validate(); err == nil {
		t.Fatal("expected error for empty titles")
	}

	cfg = DefaultConfig()
	cfg.IdealCustomer.Countries = []string{"Global", "Worldwide"}
	if err := cfg.Validate(); err == nil {
		t.Fatal("expected error for Global-only regions")
	}

	cfg = DefaultConfig()
	cfg.IdealCustomer.CompanySizes = nil
	cfg.IdealCustomer.EmployeeMin = 0
	cfg.IdealCustomer.EmployeeMax = 0
	if err := cfg.Validate(); err == nil {
		t.Fatal("expected error without size or employee band")
	}

	cfg = DefaultConfig()
	cfg.IdealCustomer.Industries = nil
	if err := cfg.Validate(); err == nil {
		t.Fatal("expected error without industries")
	}
}

func TestValidation_Valid(t *testing.T) {
	cfg := CampaignConfig{
		Goal: GoalBookDemos,
		IdealCustomer: IdealCustomer{
			Industries:   []string{"SaaS", "FinTech"},
			Countries:    []string{"USA", "Canada"},
			CompanySizes: []CompanySize{CompanySizeStartup, CompanySizeSMB},
		},
		DecisionMakerRoles: []string{"CEO", "Founder"},
		BuyingSignals:      []BuyingSignal{SignalRecentlyRaisedFunding, SignalHiring, SignalProductLaunch},
		SearchFilters: SearchFilters{
			RevenueRange:  "$1M-$10M",
			FundingStage:  "Series A",
			EmployeeCount: "10-50",
		},
		Exclusions: Exclusions{
			Competitors:  []string{"competitor.com"},
			CompanySizes: []CompanySize{CompanySizeEnterprise},
			Technologies: []string{"PHP"},
		},
		CommunicationStyle: StyleFriendly,
		ReferenceCompanies: []string{"Stripe", "Vercel"},
		CustomInstructions: "Only B2B businesses",
	}

	if err := cfg.Validate(); err != nil {
		t.Fatalf("expected validation to pass, got error: %v", err)
	}
}

func TestNormalize(t *testing.T) {
	cfg := CampaignConfig{
		Goal: "Other: sell software",
		IdealCustomer: IdealCustomer{
			Industries:   []string{"saas", "SaaS", "fintech", "healthcare"},
			Countries:    []string{"usa", "USA", "uk"},
			CompanySizes: []CompanySize{CompanySizeStartup, CompanySizeStartup},
		},
		DecisionMakerRoles: []string{"ceo", "CTO", "ceo"},
		BuyingSignals:      []BuyingSignal{SignalHiring, SignalHiring},
		SearchFilters: SearchFilters{
			FundingStage: "seed",
		},
		Exclusions: Exclusions{
			Competitors:  []string{"COMPETITOR.COM"},
			Technologies: []string{"php", "js", "JavaScript"},
		},
		ReferenceCompanies: []string{"stripe", "STRIPE", "linear"},
	}

	cfg.Normalize()

	// Goal other description title cased
	if cfg.Goal != "Other: Sell Software" {
		t.Errorf("expected goal 'Other: Sell Software', got %q", cfg.Goal)
	}

	// Industries normalized and deduplicated
	if len(cfg.IdealCustomer.Industries) != 3 {
		t.Fatalf("expected 3 industries after normalization, got %d", len(cfg.IdealCustomer.Industries))
	}
	if cfg.IdealCustomer.Industries[0] != "SaaS" || cfg.IdealCustomer.Industries[1] != "FinTech" || cfg.IdealCustomer.Industries[2] != "Healthcare" {
		t.Errorf("unexpected normalized industries: %v", cfg.IdealCustomer.Industries)
	}

	// Countries normalized and deduplicated
	if len(cfg.IdealCustomer.Countries) != 2 {
		t.Fatalf("expected 2 countries after normalization, got %d", len(cfg.IdealCustomer.Countries))
	}
	if cfg.IdealCustomer.Countries[0] != "United States" || cfg.IdealCustomer.Countries[1] != "United Kingdom" {
		t.Errorf("unexpected normalized countries: %v", cfg.IdealCustomer.Countries)
	}

	// Company sizes deduplicated
	if len(cfg.IdealCustomer.CompanySizes) != 1 || cfg.IdealCustomer.CompanySizes[0] != CompanySizeStartup {
		t.Errorf("unexpected company sizes: %v", cfg.IdealCustomer.CompanySizes)
	}

	// Roles normalized and deduplicated
	if len(cfg.DecisionMakerRoles) != 2 {
		t.Fatalf("expected 2 roles after normalization, got %d", len(cfg.DecisionMakerRoles))
	}
	if cfg.DecisionMakerRoles[0] != "CEO" || cfg.DecisionMakerRoles[1] != "CTO" {
		t.Errorf("unexpected normalized roles: %v", cfg.DecisionMakerRoles)
	}

	// Funding stage normalized
	if cfg.SearchFilters.FundingStage != "Seed" {
		t.Errorf("expected funding stage 'Seed', got %q", cfg.SearchFilters.FundingStage)
	}

	// Exclusions competitors lowercased domain names
	if len(cfg.Exclusions.Competitors) != 1 || cfg.Exclusions.Competitors[0] != "competitor.com" {
		t.Errorf("unexpected excluded competitors: %v", cfg.Exclusions.Competitors)
	}

	// Exclusions tech normalized
	if len(cfg.Exclusions.Technologies) != 2 {
		t.Fatalf("expected 2 technologies, got %d", len(cfg.Exclusions.Technologies))
	}
	if cfg.Exclusions.Technologies[0] != "PHP" || cfg.Exclusions.Technologies[1] != "JavaScript" {
		t.Errorf("unexpected normalized tech: %v", cfg.Exclusions.Technologies)
	}

	// Reference companies title cased and deduplicated
	if len(cfg.ReferenceCompanies) != 2 {
		t.Fatalf("expected 2 reference companies, got %d", len(cfg.ReferenceCompanies))
	}
	if cfg.ReferenceCompanies[0] != "Stripe" || cfg.ReferenceCompanies[1] != "Linear" {
		t.Errorf("unexpected normalized reference companies: %v", cfg.ReferenceCompanies)
	}
}

func TestValidation_Limits(t *testing.T) {
	// 1. Industries Limit
	cfg := DefaultConfig()
	cfg.IdealCustomer.Industries = nil
	for i := 0; i < 11; i++ {
		cfg.IdealCustomer.Industries = append(cfg.IdealCustomer.Industries, fmt.Sprintf("Industry %d", i))
	}
	if err := cfg.Validate(); err == nil {
		t.Error("expected error for >10 industries, got nil")
	}

	// 2. Countries Limit
	cfg = DefaultConfig()
	cfg.IdealCustomer.Countries = nil
	for i := 0; i < 21; i++ {
		cfg.IdealCustomer.Countries = append(cfg.IdealCustomer.Countries, fmt.Sprintf("Country %d", i))
	}
	if err := cfg.Validate(); err == nil {
		t.Error("expected error for >20 countries, got nil")
	}

	// 3. Roles Limit
	cfg = DefaultConfig()
	cfg.DecisionMakerRoles = nil
	for i := 0; i < 11; i++ {
		cfg.DecisionMakerRoles = append(cfg.DecisionMakerRoles, fmt.Sprintf("Role %d", i))
	}
	if err := cfg.Validate(); err == nil {
		t.Error("expected error for >10 roles, got nil")
	}

	// 4. Buying Signals Limit
	cfg = DefaultConfig()
	cfg.BuyingSignals = []BuyingSignal{
		SignalRecentlyRaisedFunding, SignalHiring, SignalProductLaunch, SignalGrowingEngTeam,
		SignalGrowingSalesTeam, SignalHiringSDRs, SignalHiringCS, SignalAIAdoption,
		SignalLookingForAutomation, SignalActiveOnLinkedIn, SignalNewExecutiveHired,
	}
	if err := cfg.Validate(); err == nil {
		t.Error("expected error for >10 buying signals, got nil")
	}

	// 5. Reference Companies Limit
	cfg = DefaultConfig()
	for i := 0; i < 21; i++ {
		cfg.ReferenceCompanies = append(cfg.ReferenceCompanies, fmt.Sprintf("Company %d", i))
	}
	if err := cfg.Validate(); err == nil {
		t.Error("expected error for >20 reference companies, got nil")
	}
}

func TestSaveAndLoad_Refined(t *testing.T) {
	tempDir, err := os.MkdirTemp("", "campaign-test-refined")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tempDir)

	filePath := filepath.Join(tempDir, "campaign-config-refined.json")

	cfg := DefaultConfig()
	cfg.Goal = GoalSellProduct
	cfg.IdealCustomer.Industries = []string{"healthcare"} // will normalize to Healthcare
	// Keep roles/geo/size from DefaultConfig so Validate passes.

	if err := SaveToFile(&cfg, filePath); err != nil {
		t.Fatalf("failed to save: %v", err)
	}

	loaded, err := LoadFromFile(filePath)
	if err != nil {
		t.Fatalf("failed to load: %v", err)
	}

	// Check CampaignID was generated (UUID)
	if loaded.CampaignID == "" {
		t.Error("expected CampaignID to be automatically generated, got empty string")
	}
	if len(loaded.CampaignID) != 36 {
		t.Errorf("expected 36 char UUID, got length %d", len(loaded.CampaignID))
	}

	// Check Metadata CreatedAt and UpdatedAt were set
	if loaded.Metadata.CreatedAt.IsZero() || loaded.Metadata.UpdatedAt.IsZero() {
		t.Error("expected CreatedAt and UpdatedAt to be populated in metadata")
	}

	// Check Industry was normalized
	if len(loaded.IdealCustomer.Industries) != 1 || loaded.IdealCustomer.Industries[0] != "Healthcare" {
		t.Errorf("expected normalized industry 'Healthcare', got %v", loaded.IdealCustomer.Industries)
	}
}
