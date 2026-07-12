package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/business"
	"github.com/rakshityadav1868/ai-lead-generation/internal/store"
)

// profileBrief renders the business profile as compact context for prompts.
func profileBrief(p *business.BusinessProfile) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Company: %s\nWebsite: %s\n", p.Name, p.WebsiteURL)
	if p.Tagline != "" {
		fmt.Fprintf(&b, "Tagline: %s\n", p.Tagline)
	}
	if p.Description != "" {
		fmt.Fprintf(&b, "Description: %s\n", p.Description)
	}
	if len(p.Products) > 0 {
		names := make([]string, 0, len(p.Products))
		for _, pr := range p.Products {
			names = append(names, pr.Name)
		}
		fmt.Fprintf(&b, "Products: %s\n", strings.Join(names, ", "))
	}
	if len(p.Features) > 0 {
		names := make([]string, 0, len(p.Features))
		for _, f := range p.Features {
			names = append(names, f.Name)
		}
		fmt.Fprintf(&b, "Features: %s\n", strings.Join(names, ", "))
	}
	if p.BusinessModel != nil {
		fmt.Fprintf(&b, "Business model: %s\n", p.BusinessModel.Type)
	}
	if len(p.TargetIndustries) > 0 {
		fmt.Fprintf(&b, "Target industries: %s\n", strings.Join(p.TargetIndustries, ", "))
	}
	if len(p.TargetCompanySizes) > 0 {
		fmt.Fprintf(&b, "Target company sizes: %s\n", strings.Join(p.TargetCompanySizes, ", "))
	}
	if len(p.BuyerPersonas) > 0 {
		names := make([]string, 0, len(p.BuyerPersonas))
		for _, bp := range p.BuyerPersonas {
			names = append(names, bp.Title)
		}
		fmt.Fprintf(&b, "Buyer personas: %s\n", strings.Join(names, ", "))
	}
	if len(p.PainPoints) > 0 {
		fmt.Fprintf(&b, "Pain points solved: %s\n", strings.Join(p.PainPoints, "; "))
	}
	if len(p.UseCases) > 0 {
		fmt.Fprintf(&b, "Use cases: %s\n", strings.Join(p.UseCases, "; "))
	}
	if len(p.Keywords) > 0 {
		fmt.Fprintf(&b, "Keywords: %s\n", strings.Join(p.Keywords, ", "))
	}
	return b.String()
}

// ─── Step 2a — AI campaign suggestion (pre-fills the goals form) ─────────────

type suggestRequest struct {
	UserID            string `json:"user_id"`
	BusinessProfileID string `json:"business_profile_id"`
}

func (s *server) handleCampaignSuggest(w http.ResponseWriter, r *http.Request) {
	var req suggestRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.BusinessProfileID == "" {
		writeError(w, http.StatusBadRequest, "business_profile_id is required")
		return
	}
	stages := []store.JobStage{
		{Key: "load", Label: "Loading your business profile"},
		{Key: "suggest", Label: "Designing your campaign"},
	}
	jobID, err := s.runJob(req.UserID, "", "campaign_suggest", stages, 3*time.Minute,
		func(ctx context.Context, jobID string) (any, error) {
			s.stage(jobID, "load", "Loading your business profile…", 10)
			profile, err := s.store.GetBusinessProfile(ctx, req.BusinessProfileID)
			if err != nil {
				return nil, err
			}
			s.stage(jobID, "suggest", "Designing your campaign with AI…", 40)

			var suggestion struct {
				CampaignName string   `json:"campaign_name"`
				Goal         string   `json:"goal"`
				Tone         string   `json:"tone"`
				Priority     string   `json:"priority"`
				PainPoints   []string `json:"pain_points"`
				Objections   []string `json:"objections"`
				CTA          string   `json:"cta"`
				Language     string   `json:"language"`
				Rationale    string   `json:"rationale"`
			}
			system := "You are a B2B outbound campaign strategist. Respond with a single JSON object only — no prose, no markdown."
			user := fmt.Sprintf(`Given this business, suggest the best first outbound campaign configuration.

%s

Return JSON with exactly these fields:
{
  "campaign_name": "short campaign name",
  "goal": one of "meetings" | "pipeline" | "replies" | "revenue" | "relationships",
  "tone": one of "professional" | "friendly" | "founder" | "technical" | "direct",
  "priority": one of "reply_rate" | "meetings" | "pipeline" | "revenue",
  "pain_points": [3-5 customer pain points this campaign should lead with],
  "objections": [2-4 likely customer objections],
  "cta": "the call-to-action to use in outreach (one sentence)",
  "language": "outreach language, e.g. English",
  "rationale": "2 sentences on why this configuration fits this business"
}`, profileBrief(profile))

			if err := s.completeJSON(ctx, system, user, &suggestion); err != nil {
				return nil, err
			}
			return suggestion, nil
		})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to start job: %v", err)
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]string{"job_id": jobID})
}

// ─── Step 2b — Campaign strategy synthesis (after the user saves goals) ──────

type campaignJobRequest struct {
	UserID     string `json:"user_id"`
	CampaignID string `json:"campaign_id"`
}

func (s *server) handleCampaignStrategy(w http.ResponseWriter, r *http.Request) {
	var req campaignJobRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.CampaignID == "" {
		writeError(w, http.StatusBadRequest, "campaign_id is required")
		return
	}
	stages := []store.JobStage{
		{Key: "load", Label: "Loading campaign goals"},
		{Key: "strategy", Label: "Building campaign strategy"},
		{Key: "save", Label: "Saving strategy"},
	}
	jobID, err := s.runJob(req.UserID, req.CampaignID, "campaign_strategy", stages, 5*time.Minute,
		func(ctx context.Context, jobID string) (any, error) {
			s.stage(jobID, "load", "Loading campaign goals…", 10)
			profile, answers, err := s.loadCampaignContext(ctx, req.CampaignID)
			if err != nil {
				return nil, err
			}
			s.stage(jobID, "strategy", "Synthesizing campaign, message and offer strategy…", 35)

			var strategy map[string]any
			system := "You are a senior GTM strategist. Respond with a single JSON object only — no prose, no markdown."
			user := fmt.Sprintf(`Design the complete outbound strategy for this campaign.

BUSINESS:
%s

CAMPAIGN ANSWERS (from the founder):
%s

CRITICAL PERSONA RULE: The primary_persona and secondary_persona MUST reflect who actually holds budget authority and business responsibility for the problem this product solves. Derive the buyer role directly from the product's core value prop:
- Sales/CRM/outreach tool → VP Sales, Head of Sales, CRO, Sales Director
- Marketing tool → CMO, VP Marketing, Head of Demand Gen, Marketing Director
- HR/recruiting tool → CHRO, VP People, Head of Talent, Recruiting Manager
- Finance/billing tool → CFO, VP Finance, Head of Finance
- Developer/infra tool → CTO, VP Engineering, Head of Platform
- Data/analytics tool → Chief Data Officer, VP Data, Head of Analytics
- Legal/compliance tool → General Counsel, Chief Compliance Officer
NEVER default to CTO or VP Engineering unless the product is explicitly a developer or infrastructure tool.

Return JSON with exactly these fields:
{
  "campaign_strategy": "3-4 sentence overall campaign strategy",
  "message_strategy": "3-4 sentences: how outreach messages should open, argue and close",
  "offer_positioning": "2-3 sentences: how to position the offer against alternatives",
  "primary_persona": {"title": "...", "department": "...", "seniority": "...", "cares_about": ["..."], "objections": ["..."]},
  "secondary_persona": {"title": "...", "department": "...", "seniority": "...", "cares_about": ["..."], "objections": ["..."]},
  "buying_journey": [{"stage": "...", "buyer_state": "...", "our_move": "..."} for 3-5 stages]
}`, profileBrief(profile), answers)

			if err := s.completeJSON(ctx, system, user, &strategy); err != nil {
				return nil, err
			}

			s.stage(jobID, "save", "Saving strategy…", 85)
			strategyJSON, _ := json.Marshal(strategy)
			if err := s.store.SetCampaignStrategy(ctx, req.CampaignID, strategyJSON); err != nil {
				return nil, err
			}
			return strategy, nil
		})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to start job: %v", err)
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]string{"job_id": jobID})
}

// ─── Step 3 — AI ICP generation ──────────────────────────────────────────────

func (s *server) handleICPGenerate(w http.ResponseWriter, r *http.Request) {
	var req campaignJobRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.CampaignID == "" {
		writeError(w, http.StatusBadRequest, "campaign_id is required")
		return
	}
	stages := []store.JobStage{
		{Key: "load", Label: "Loading campaign strategy"},
		{Key: "icp", Label: "Generating your ideal customer profile"},
		{Key: "save", Label: "Saving ICP"},
	}
	jobID, err := s.runJob(req.UserID, req.CampaignID, "icp_generate", stages, 5*time.Minute,
		func(ctx context.Context, jobID string) (any, error) {
			s.stage(jobID, "load", "Loading campaign strategy…", 10)
			profile, answers, err := s.loadCampaignContext(ctx, req.CampaignID)
			if err != nil {
				return nil, err
			}
			s.stage(jobID, "icp", "Generating buyer personas, targeting and signals…", 35)

			var icp struct {
				BuyerPersonas []map[string]any `json:"buyer_personas"`
				JobTitles     []string         `json:"job_titles"`
				Industries    []string         `json:"industries"`
				CompanySizes  []string         `json:"company_sizes"`
				CompanyTypes  []string         `json:"company_types"`
				Regions       []string         `json:"regions"`
				Exclusions    []string         `json:"exclusions"`
				Competitors   []string         `json:"competitors"`
				Keywords      []string         `json:"keywords"`
				BuyingSignals []string         `json:"buying_signals"`
			}
			system := "You are a B2B targeting expert. Respond with a single JSON object only — no prose, no markdown."
			user := fmt.Sprintf(`Generate the Ideal Customer Profile for this campaign.

BUSINESS:
%s

CAMPAIGN:
%s

CRITICAL PERSONA RULE: buyer_personas and job_titles MUST reflect who actually holds budget authority and business responsibility for the problem this product solves. Derive the buyer roles directly from the product's value prop — do NOT use generic defaults:
- Sales/CRM/outreach/lead gen tool → VP Sales, Head of Sales, CRO, Sales Director, Revenue Operations
- Marketing/SEO/ads tool → CMO, VP Marketing, Head of Demand Gen, Growth Lead
- HR/recruiting/people tool → CHRO, VP People, Head of Talent, Recruiting Manager
- Finance/billing/payments tool → CFO, VP Finance, Head of Finance, Controller
- Developer/API/infra tool → CTO, VP Engineering, Head of Platform, Staff Engineer
- Data/analytics/BI tool → Chief Data Officer, VP Data, Head of Analytics
- Legal/compliance/security tool → General Counsel, CISO, Chief Compliance Officer
NEVER put CTO or VP Engineering as the primary buyer unless the product is explicitly a developer or infrastructure tool.

Return JSON with exactly these fields:
{
  "buyer_personas": [{"title": "...", "department": "...", "seniority": "...", "why": "..."} for 2-3 personas],
  "job_titles": [6-10 exact job titles to target],
  "industries": [3-6 target industries],
  "company_sizes": [subset of "Startup", "SMB", "Mid Market", "Enterprise"],
  "company_types": [e.g. "B2B SaaS", "Agency", "Marketplace"],
  "regions": [2-5 countries or regions],
  "exclusions": [company kinds or attributes to exclude],
  "competitors": [known competitors to exclude],
  "keywords": [8-15 search keywords],
  "buying_signals": [5-8 observable buying signals, short phrases]
}`, profileBrief(profile), answers)

			if err := s.completeJSON(ctx, system, user, &icp); err != nil {
				return nil, err
			}

			s.stage(jobID, "save", "Saving ICP…", 85)
			icpJSON, _ := json.Marshal(icp)
			err = s.store.SetCampaignICP(ctx, req.CampaignID, icpJSON,
				icp.Industries, icp.CompanySizes, icp.Regions, icp.JobTitles, icp.BuyingSignals)
			if err != nil {
				return nil, err
			}
			return icp, nil
		})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to start job: %v", err)
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]string{"job_id": jobID})
}

// loadCampaignContext loads the campaign row and its business profile, and
// renders the campaign answers (goal, tone, pains, strategy so far) as prompt
// context.
func (s *server) loadCampaignContext(ctx context.Context, campaignID string) (*business.BusinessProfile, string, error) {
	cfg, profileID, err := s.store.GetCampaignConfig(ctx, campaignID)
	if err != nil {
		return nil, "", err
	}
	if profileID == "" {
		return nil, "", fmt.Errorf("campaign %s has no business profile", campaignID)
	}
	profile, err := s.store.GetBusinessProfile(ctx, profileID)
	if err != nil {
		return nil, "", err
	}

	var b strings.Builder
	fmt.Fprintf(&b, "Name: %s\nGoal: %s\n", cfg.Metadata.Name, cfg.Goal)
	if cfg.CommunicationStyle != "" {
		fmt.Fprintf(&b, "Tone: %s\n", cfg.CommunicationStyle)
	}
	if len(cfg.IdealCustomer.Industries) > 0 {
		fmt.Fprintf(&b, "Industries: %s\n", strings.Join(cfg.IdealCustomer.Industries, ", "))
	}
	if len(cfg.IdealCustomer.Countries) > 0 {
		fmt.Fprintf(&b, "Countries: %s\n", strings.Join(cfg.IdealCustomer.Countries, ", "))
	}
	if len(cfg.DecisionMakerRoles) > 0 {
		fmt.Fprintf(&b, "Decision maker roles: %s\n", strings.Join(cfg.DecisionMakerRoles, ", "))
	}
	if cfg.CustomInstructions != "" {
		fmt.Fprintf(&b, "Founder notes: %s\n", cfg.CustomInstructions)
	}
	return profile, b.String(), nil
}
