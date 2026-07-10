// Command dbseed imports the existing JSON pipeline artifacts into PostgreSQL
// so the database becomes the source of truth without re-running any engine.
// It is idempotent: every import UPSERTs, so re-running refreshes rows.
//
//	go run ./cmd/dbseed
//
// Files read (all optional — missing files are skipped with a notice):
//
//	business-profile.json   → business_profiles
//	campaign-config.json    → campaigns
//	lead-search-plan.json   → lead_search_plans
//	discovery-results.json  → companies + evidence + signals + graph metadata
//	people-results.json     → people + contacts + evidence
//	qualified-leads.json    → qualifications (paired with people-results order)
//	.outreach/outreach.json → outreach_messages
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/business"
	"github.com/rakshityadav1868/ai-lead-generation/internal/campaign"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/qualification"
	"github.com/rakshityadav1868/ai-lead-generation/internal/graph"
	"github.com/rakshityadav1868/ai-lead-generation/internal/outreach"
	"github.com/rakshityadav1868/ai-lead-generation/internal/people"
	"github.com/rakshityadav1868/ai-lead-generation/internal/planner"
	"github.com/rakshityadav1868/ai-lead-generation/internal/store"
)

func main() {
	store.LoadDotEnv(".env")

	var (
		profilePath   = flag.String("profile", "business-profile.json", "BusinessProfile JSON")
		campaignPath  = flag.String("campaign", "campaign-config.json", "CampaignConfig JSON")
		planPath      = flag.String("plan", "lead-search-plan.json", "LeadSearchPlan JSON")
		discoveryPath = flag.String("discovery", "discovery-results.json", "Discovery knowledge graph JSON")
		peoplePath    = flag.String("people", "people-results.json", "People enrichment results JSON")
		qualifiedPath = flag.String("qualified", "qualified-leads.json", "Qualified leads JSON")
		outreachPath  = flag.String("outreach", ".outreach/outreach.json", "Outreach run result JSON")
	)
	flag.Parse()

	if os.Getenv("DATABASE_URL") == "" {
		fatal("DATABASE_URL is not set. Add your Supabase connection string to .env")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	st, err := store.OpenFromEnv(ctx)
	if err != nil {
		fatal("connect: %v", err)
	}
	defer st.Close()

	if err := st.Migrate(ctx); err != nil {
		fatal("migrate: %v", err)
	}
	fmt.Println("✓ schema up to date")

	// ── 1. Business profile ───────────────────────────────────────────────────
	profileID := ""
	var profile business.BusinessProfile
	if loadJSON(*profilePath, &profile) {
		profileID, err = st.UpsertBusinessProfile(ctx, &profile)
		if err != nil {
			fatal("business profile: %v", err)
		}
		fmt.Printf("✓ business profile %q → %s\n", profile.Name, profileID)
	}

	// ── 2. Campaign ───────────────────────────────────────────────────────────
	cfg, err := campaign.LoadFromFile(*campaignPath)
	if err != nil {
		fatal("campaign config is required (%s): %v", *campaignPath, err)
	}
	campaignID, err := st.UpsertCampaign(ctx, cfg, profileID)
	if err != nil {
		fatal("campaign: %v", err)
	}
	fmt.Printf("✓ campaign %q → %s\n", cfg.Metadata.Name, campaignID)

	// ── 3. Lead search plan ───────────────────────────────────────────────────
	var plan planner.LeadSearchPlan
	if loadJSON(*planPath, &plan) {
		planID, err := st.SaveLeadSearchPlan(ctx, campaignID, &plan)
		if err != nil {
			fatal("plan: %v", err)
		}
		fmt.Printf("✓ lead search plan → %s\n", planID)
	}

	// ── 4. Discovery graph ────────────────────────────────────────────────────
	var g graph.KnowledgeGraph
	if loadJSON(*discoveryPath, &g) {
		n, err := st.SaveDiscoveryGraph(ctx, campaignID, &g)
		if err != nil {
			fatal("discovery: %v", err)
		}
		fmt.Printf("✓ discovery: %d companies\n", n)
	}

	// ── 5. People ─────────────────────────────────────────────────────────────
	var peopleResult *people.PeopleResult
	if _, err := os.Stat(*peoplePath); err == nil {
		peopleResult, err = people.Load(*peoplePath)
		if err != nil {
			fatal("people: %v", err)
		}
		n, err := st.SavePeopleResult(ctx, campaignID, peopleResult)
		if err != nil {
			fatal("people: %v", err)
		}
		fmt.Printf("✓ people: %d persons\n", n)
	} else {
		fmt.Printf("- skipped %s (not found)\n", *peoplePath)
	}

	// ── 6. Qualifications ─────────────────────────────────────────────────────
	// qualified-leads.json carries no company identity; entries are produced in
	// people-results order, so pair them by index with companies that have people
	// (mirrors how the dashboard matched them before this migration).
	var leadResults []*qualification.LeadResult
	if loadJSON(*qualifiedPath, &leadResults) && peopleResult != nil {
		var withPeople []people.CompanyPeople
		for _, cp := range peopleResult.Companies {
			if len(cp.People) > 0 {
				withPeople = append(withPeople, cp)
			}
		}
		var dbLeads []store.QualifiedLead
		for i, res := range leadResults {
			if res == nil {
				continue
			}
			summary := qualification.CompanySummary{}
			if i < len(withPeople) {
				summary.Name = withPeople[i].CompanyName
				summary.Website = withPeople[i].Website
				if strings.Contains(withPeople[i].CompanyID, "linkedin.com/") {
					summary.LinkedInURL = withPeople[i].CompanyID
				}
			}
			if summary.Name == "" && res.Explanation != nil {
				summary.Name = res.Explanation.BestContact // last resort key
			}
			dbLeads = append(dbLeads, store.QualifiedLead{Company: summary, Result: res})
		}
		n, err := st.SaveQualifiedLeads(ctx, campaignID, dbLeads)
		if err != nil {
			fatal("qualifications: %v", err)
		}
		fmt.Printf("✓ qualifications: %d leads\n", n)
	}

	// ── 7. Outreach drafts ────────────────────────────────────────────────────
	var outreachResult outreach.Result
	if loadJSON(*outreachPath, &outreachResult) {
		n, err := st.SaveOutreachResult(ctx, campaignID, &outreachResult)
		if err != nil {
			fatal("outreach: %v", err)
		}
		fmt.Printf("✓ outreach: %d drafts\n", n)
	}

	// ── 8. Agent record ───────────────────────────────────────────────────────
	if err := st.RefreshAgentStats(ctx, campaignID, cfg.Metadata.Name); err != nil {
		fatal("agent stats: %v", err)
	}
	fmt.Println("✓ agent stats refreshed")
	fmt.Println("\nDone — PostgreSQL is now the source of truth for this campaign.")
}

// loadJSON reads path into v, returning false (with a notice) when the file is
// missing or unreadable.
func loadJSON(path string, v any) bool {
	data, err := os.ReadFile(path)
	if err != nil {
		fmt.Printf("- skipped %s (not found)\n", path)
		return false
	}
	if err := json.Unmarshal(data, v); err != nil {
		fatal("parse %s: %v", path, err)
	}
	return true
}

func fatal(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "error: "+format+"\n", args...)
	os.Exit(1)
}
