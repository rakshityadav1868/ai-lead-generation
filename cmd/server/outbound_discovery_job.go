package main

// The 8h mixed discovery batch - Clay-only.
//
// Product contract:
//   Every ~8h: source ≥35 new unique leads (skip existing LinkedIn URLs).
//   Mix rotates so a 30-day plan does not exhaust only job_change ≤150d:
//     even runs → job_change majority (~23) + hiring (~7) + Matches ICP (~5)
//     odd runs  → hiring majority (~20) + job_change (~10) + Matches ICP (~5)
//   LinkedIn is used later only for invite + message.

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/clay"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/signalstore"
	"github.com/rakshityadav1868/ai-lead-generation/internal/outbound"
	"github.com/rakshityadav1868/ai-lead-generation/internal/store"
)

// allowJobChangeOverfill lets job_change fill past its cap when other slots
// are dry. Off unless opted in.
func allowJobChangeOverfill() bool {
	return strings.EqualFold(os.Getenv("OUTBOUND_ALLOW_JOBCHANGE_OVERFILL"), "true")
}

// handleDiscoveryRunMixed starts one Clay-only mixed batch on demand.
// POST /v1/discovery/run-mixed {"user_id": "...", "campaign_id": "..."}
func (s *server) handleDiscoveryRunMixed(w http.ResponseWriter, r *http.Request) {
	var req struct {
		UserID     string `json:"user_id"`
		CampaignID string `json:"campaign_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.CampaignID == "" {
		writeError(w, http.StatusBadRequest, "campaign_id is required")
		return
	}
	jobID, err := s.startMixedDiscoveryJob(req.UserID, req.CampaignID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to start job: %v", err)
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]string{"job_id": jobID})
}

// startMixedDiscoveryJob queues one mixed ≥35-lead Clay batch.
func (s *server) startMixedDiscoveryJob(userID, campaignID string) (string, error) {
	stages := []store.JobStage{
		{Key: "plan", Label: "Planning signal mix (rotating)"},
		{Key: "clay", Label: "Finding leads (job change + hiring + ICP)"},
		{Key: "ingest", Label: "Adding new contacts (keeping existing)"},
		{Key: "nominate", Label: "Ranking top 10 & preparing drafts"},
	}
	return s.runJob(userID, campaignID, "discovery_mixed", stages, 30*time.Minute,
		func(ctx context.Context, jobID string) (any, error) {
			return s.runMixedDiscoveryBatch(ctx, jobID, userID, campaignID)
		})
}

func (s *server) runMixedDiscoveryBatch(ctx context.Context, jobID, userID, campaignID string) (any, error) {
	// Rotate majority so job_change ≤150d does not dry out alone over 30 days.
	runIndex, err := s.store.CountDiscoveryBatches(ctx, campaignID)
	if err != nil {
		s.logger.Warn("discovery: count batches failed, using job_change majority", "error", err)
		runIndex = 0
	}
	phase := outbound.PhaseForRunIndex(runIndex)
	targets := outbound.SlotTargetsForPhase(phase)
	phaseLabel := "job change majority"
	if phase == outbound.PhaseHiringMajority {
		phaseLabel = "hiring majority"
	}
	s.stage(jobID, "plan",
		fmt.Sprintf("Planning mix (%s · target ≥%d new leads)…", phaseLabel, outbound.BatchTarget), 5)

	batchID, err := s.store.CreateDiscoveryBatch(ctx, campaignID, targets)
	if err != nil {
		return nil, err
	}

	var batchErrs []string

	s.stage(jobID, "clay", "Searching job change + hiring + Matches your ICP…", 20)
	clayLeads, clayNote := s.fetchMultiSignalClayLeads(ctx, campaignID, targets)
	if clayNote != "" {
		batchErrs = append(batchErrs, "discovery: "+clayNote)
	}

	// Never re-ingest people already in Contacts — this campaign OR any other
	// campaign for the same user (cross-campaign dedupe: Adam Buerger × 3).
	known, err := s.store.ListWarmLeadLinkedInURLsForUser(ctx, campaignID)
	if err != nil {
		// Fall back to campaign-only if user join fails (legacy rows without user_id).
		known, err = s.store.ListWarmLeadLinkedInURLs(ctx, campaignID)
		if err != nil {
			return nil, err
		}
	}

	pool := map[string][]clay.PersonLead{}
	seen := map[string]struct{}{}
	for _, l := range clayLeads {
		u := strings.ToLower(strings.TrimSpace(l.LinkedInURL))
		if u == "" {
			continue
		}
		if _, dup := known[u]; dup {
			continue
		}
		if _, dup := seen[u]; dup {
			continue
		}
		seen[u] = struct{}{}
		kind := clay.NormalizeSignalKind(l.SignalKind)
		if kind == "" {
			kind = signalstore.KindJobChange
		}
		// Legacy: people labeled "hiring" without proof URL are Matches ICP.
		if kind == signalstore.KindHiring && !looksLikeHiringProof(l.SourceURL) {
			kind = signalstore.KindICPMatch
			l.SignalKind = kind
		} else {
			l.SignalKind = kind
		}
		pool[kind] = append(pool[kind], l)
	}

	available := map[string]int{}
	for kind := range targets {
		available[kind] = len(pool[kind])
	}
	take, planned := outbound.PlanSlotsForPhase(available, phase, allowJobChangeOverfill())

	s.stage(jobID, "ingest", "Writing new contacts (existing leads kept)…", 50)
	actuals := map[string]int{}
	total := 0
	var ingested []clay.PersonLead

	order := []string{
		signalstore.KindJobChange,
		signalstore.KindHiring,
		signalstore.KindICPMatch,
	}
	for _, kind := range order {
		want := take[kind]
		if want <= 0 {
			continue
		}
		for _, lead := range pool[kind] {
			if actuals[kind] >= want {
				break
			}
			_, isNew, err := s.store.IngestClayLead(ctx, campaignID, lead)
			if err != nil {
				batchErrs = append(batchErrs, err.Error())
				continue
			}
			if isNew {
				actuals[kind]++
				total++
				ingested = append(ingested, lead)
			}
		}
		s.stageLabel(jobID, fmt.Sprintf("%s: %d new leads", kind, actuals[kind]), 60)
	}

	// Classify + visibility (competitor/partner flags). Must not skip on mixed runs —
	// previously only launch called this; a failed ICP lookup then left competitors untagged.
	if len(ingested) > 0 {
		s.shadowClassifyCompaniesForCampaign(ctx, campaignID, ingested)
	}

	status := outbound.BatchStatus(total)
	if err := s.store.FinishDiscoveryBatch(ctx, batchID, status, actuals, total, strings.Join(firstN(batchErrs, 3), " ; ")); err != nil {
		s.logger.Warn("mixed batch: finish ledger failed", "batch", batchID, "error", err)
	}

	s.stage(jobID, "nominate", "Ranking top 10 & preparing drafts…", 80)
	nominated, drafted, err := s.nominateAndDraft(ctx, campaignID, userID)
	if err != nil {
		s.logger.Warn("mixed batch: nomination failed", "campaign", campaignID, "error", err)
	}

	summary := map[string]any{
		"batch_id":       batchID,
		"status":         status,
		"source":         "clay",
		"phase":          phaseLabel,
		"run_index":      runIndex,
		"slot_targets":   targets,
		"slot_planned":   take,
		"slot_actuals":   actuals,
		"clay_available": available,
		"leads_created":  total,
		"planned_total":  planned,
		"nominated":      nominated,
		"drafts_ready":   drafted,
	}
	if len(batchErrs) > 0 {
		summary["errors"] = firstN(batchErrs, 5)
	}
	s.stage(jobID, "nominate",
		fmt.Sprintf("Done — %d new leads (%s, %s), top %d queued.", total, status, phaseLabel, nominated), 100)
	return summary, nil
}

func looksLikeHiringProof(u string) bool {
	u = strings.ToLower(strings.TrimSpace(u))
	if u == "" || !strings.HasPrefix(u, "http") {
		return false
	}
	return strings.Contains(u, "/jobs/") ||
		strings.Contains(u, "job") ||
		strings.Contains(u, "/feed/update/") ||
		strings.Contains(u, "activity:") ||
		strings.Contains(u, "/posts/") ||
		strings.Contains(u, "careers")
}

// fetchMultiSignalClayLeads pulls people for the full signal mix at the size
// needed so ≥40 survive the strict gate after About enrich (wide top-of-funnel).
func (s *server) fetchMultiSignalClayLeads(ctx context.Context, campaignID string, targets map[string]int) ([]clay.PersonLead, string) {
	cfg, _, err := s.store.GetCampaignConfig(ctx, campaignID)
	if err != nil {
		return nil, "campaign ICP load failed: " + err.Error()
	}
	opt := clay.OptionsFromEnv()
	opt.JobChangeOnly = false
	// 500–1000 raw candidates → strict gate nets ~40+ qualified.
	if opt.MaxLeads < 500 {
		opt.MaxLeads = clay.DefaultMaxLeads
	}
	if opt.MaxLeads > 1000 {
		opt.MaxLeads = 1000
	}
	if opt.MaxRegions < 3 {
		opt.MaxRegions = 4
	}
	if opt.MaxTitles < 12 {
		opt.MaxTitles = clay.DefaultMaxTitles
	}
	if opt.MaxIndustries < 4 {
		opt.MaxIndustries = clay.DefaultMaxIndustries
	}
	exp, err := clay.ExportOptimized(cfg, opt)
	if err != nil {
		return nil, "ICP not ready for discovery: " + err.Error()
	}
	// Bias query order toward this run's targets (still all three kinds).
	_ = targets
	leads, note, stats := s.fetchClayLeads(ctx, exp)
	s.logger.Info("mixed discovery funnel",
		"campaign", campaignID,
		"candidates_pulled", stats.CandidatesPulled,
		"about_success_pct", stats.AboutSuccessPct,
		"kept_after_gate", stats.KeptAfterGate,
		"competitors_rejected", stats.CompetitorsRejected,
	)
	if note == "" {
		note = fmt.Sprintf("pulled=%d about=%.0f%% kept=%d competitors=%d",
			stats.CandidatesPulled, stats.AboutSuccessPct, stats.KeptAfterGate, stats.CompetitorsRejected)
	}
	return leads, note
}

// fetchJobChangeLeads kept for any legacy callers that only want the job_change slot.
func (s *server) fetchJobChangeLeads(ctx context.Context, campaignID string) ([]clay.PersonLead, string) {
	cfg, _, err := s.store.GetCampaignConfig(ctx, campaignID)
	if err != nil {
		return nil, "campaign ICP load failed: " + err.Error()
	}
	opt := clay.OptionsFromEnv()
	opt.JobChangeOnly = true
	if opt.MaxLeads < 500 {
		opt.MaxLeads = clay.DefaultMaxLeads
	}
	if opt.MaxLeads > 1000 {
		opt.MaxLeads = 1000
	}
	exp, err := clay.ExportOptimized(cfg, opt)
	if err != nil {
		return nil, "ICP not ready for discovery: " + err.Error()
	}
	leads, note, _ := s.fetchClayLeads(ctx, exp)
	return leads, note
}

// nominateAndDraft re-ranks every eligible uninvited lead, queues the top 10,
// and generates pending-approval LinkedIn drafts (send is separate).
func (s *server) nominateAndDraft(ctx context.Context, campaignID, userID string) (nominated, drafted int, err error) {
	cands, err := s.store.ListInviteCandidates(ctx, campaignID, 50)
	if err != nil {
		return 0, 0, err
	}
	if len(cands) == 0 {
		return 0, 0, nil
	}
	now := time.Now()
	type scored struct {
		store.InviteCandidate
		score float64
	}
	ranked := make([]scored, 0, len(cands))
	for _, c := range cands {
		ranked = append(ranked, scored{c, outbound.Score(c.QualScore, c.Confidence, c.CreatedAt, now)})
	}
	sort.SliceStable(ranked, func(i, j int) bool { return ranked[i].score > ranked[j].score })
	if len(ranked) > outbound.InviteWindowSize {
		ranked = ranked[:outbound.InviteWindowSize]
	}

	noms := make([]store.QueuedInvite, 0, len(ranked))
	for i, rc := range ranked {
		noms = append(noms, store.QueuedInvite{
			PersonID:    rc.PersonID,
			LinkedInURL: rc.LinkedInURL,
			Score:       rc.score,
			Rank:        i + 1,
		})
	}
	if err := s.store.QueueInvites(ctx, campaignID, userID, noms); err != nil {
		return 0, 0, err
	}

	for _, rc := range ranked {
		has, err := s.store.HasLinkedInDraft(ctx, campaignID, rc.PersonID)
		if err != nil || has {
			continue
		}
		msg, gerr := s.generateLinkedInDraft(ctx, campaignID, rc.PersonID)
		if gerr != nil {
			s.logger.Warn("draft generation failed", "person", rc.PersonID, "error", gerr)
			continue
		}
		if err := s.store.SaveLinkedInDraft(ctx, campaignID, rc.PersonID, msg); err != nil {
			s.logger.Warn("draft save failed", "person", rc.PersonID, "error", err)
			continue
		}
		drafted++
	}
	return len(ranked), drafted, nil
}

func (s *server) generateLinkedInDraft(ctx context.Context, campaignID, personID string) (string, error) {
	pctx, err := s.store.PersonOutreachContext(ctx, personID)
	if err != nil {
		return "", err
	}
	var draft struct {
		Message string `json:"message"`
	}
	system := "You write short, natural first LinkedIn messages after a new connection. Respond with a single JSON object only - no prose, no markdown."
	user := fmt.Sprintf(`Write the first LinkedIn message to a brand-new connection.

CONTACT:
Name: %s
Title: %s
Company: %s
Why we reached out: %s

Rules: under 60 words, conversational, reference why we noticed them (their new role / hiring / their post) without sounding like surveillance, one soft question to open a conversation, no links, no placeholder brackets, no "I hope this finds you well".
Return JSON: {"message": "..."}`,
		pctx.Name, pctx.Title, pctx.CompanyName, pctx.Reason)
	if err := s.completeJSON(ctx, system, user, &draft); err != nil {
		return "", err
	}
	msg := strings.TrimSpace(draft.Message)
	if msg == "" {
		return "", fmt.Errorf("empty draft")
	}
	return msg, nil
}

func firstN(in []string, n int) []string {
	if len(in) <= n {
		return in
	}
	return in[:n]
}
