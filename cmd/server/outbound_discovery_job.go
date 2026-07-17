package main

// The 14h mixed discovery batch - Clay-only.
//
// Product contract (no Voyager, no crawler, no Watcher for discovery):
//   Every ~14h: source ~50 leads from Clay across two signal kinds only
//   (job_change ≤150d / hiring = Matches your ICP).
//   LinkedIn is used later only for invite + message, never for discovery reads.
//
// Clay paths (any of): Public API people search, CLAY_FIND_URL webhook,
// CLAY_LEADS_FILE JSON - rows must carry signal_kind when multi-signal.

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

// allowJobChangeOverfill lets job_change fill past its cap when other Clay
// slots are dry. Off unless opted in - keeps the mix honest.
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

// startMixedDiscoveryJob queues one mixed ~50-lead Clay batch.
func (s *server) startMixedDiscoveryJob(userID, campaignID string) (string, error) {
	stages := []store.JobStage{
		{Key: "plan", Label: "Planning Clay signal mix"},
		{Key: "clay", Label: "Fetching leads from Clay (all signals)"},
		{Key: "ingest", Label: "Ingesting contacts by signal"},
		{Key: "nominate", Label: "Ranking top 10 & preparing drafts"},
	}
	return s.runJob(userID, campaignID, "discovery_mixed", stages, 30*time.Minute,
		func(ctx context.Context, jobID string) (any, error) {
			return s.runMixedDiscoveryBatch(ctx, jobID, userID, campaignID)
		})
}

func (s *server) runMixedDiscoveryBatch(ctx context.Context, jobID, userID, campaignID string) (any, error) {
	targets := outbound.SlotTargets()
	s.stage(jobID, "plan",
		"Planning Clay mix (job change ≤150d / Matches your ICP)…", 5)

	batchID, err := s.store.CreateDiscoveryBatch(ctx, campaignID, targets)
	if err != nil {
		return nil, err
	}

	var batchErrs []string

	// ── Clay-only: one multi-signal pull (no Watcher / Voyager / crawler) ──
	s.stage(jobID, "clay", "Clay: searching people across intent signals…", 20)
	clayLeads, clayNote := s.fetchMultiSignalClayLeads(ctx, campaignID)
	if clayNote != "" {
		batchErrs = append(batchErrs, "clay: "+clayNote)
	}

	known, err := s.store.ListWarmLeadLinkedInURLs(ctx, campaignID)
	if err != nil {
		return nil, err
	}

	// Bucket by signal kind (normalize aliases).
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
		l.SignalKind = kind
		pool[kind] = append(pool[kind], l)
	}

	available := map[string]int{}
	for kind := range targets {
		available[kind] = len(pool[kind])
	}
	// Also count unexpected kinds that Clay returned (won't take unless in targets).
	take, planned := outbound.PlanSlots(available, allowJobChangeOverfill())

	s.stage(jobID, "ingest", "Writing Clay contacts into the workspace…", 50)
	actuals := map[string]int{}
	total := 0

	// Ingest in product priority order (two signals only).
	order := []string{
		signalstore.KindJobChange,
		signalstore.KindHiring, // Matches your ICP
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
			}
		}
		s.stageLabel(jobID, fmt.Sprintf("%s: %d new leads (Clay)", kind, actuals[kind]), 60)
	}

	status := outbound.BatchStatus(total)
	if err := s.store.FinishDiscoveryBatch(ctx, batchID, status, actuals, total, strings.Join(firstN(batchErrs, 3), " ; ")); err != nil {
		s.logger.Warn("mixed batch: finish ledger failed", "batch", batchID, "error", err)
	}

	s.stage(jobID, "nominate", "Ranking top 10 & preparing drafts for your approval…", 80)
	nominated, drafted, err := s.nominateAndDraft(ctx, campaignID, userID)
	if err != nil {
		s.logger.Warn("mixed batch: nomination failed", "campaign", campaignID, "error", err)
	}

	summary := map[string]any{
		"batch_id":      batchID,
		"status":        status,
		"source":        "clay",
		"slot_targets":  targets,
		"slot_planned":  take,
		"slot_actuals":  actuals,
		"clay_available": available,
		"leads_created": total,
		"planned_total": planned,
		"nominated":     nominated,
		"drafts_ready":  drafted,
	}
	if len(batchErrs) > 0 {
		summary["errors"] = firstN(batchErrs, 5)
	}
	s.stage(jobID, "nominate",
		fmt.Sprintf("Done - %d new Clay leads (%s), top %d queued for invites.", total, status, nominated), 100)
	return summary, nil
}

// fetchMultiSignalClayLeads pulls people from Clay for the full signal mix.
// Discovery never touches LinkedIn / Voyager / crawlers here.
func (s *server) fetchMultiSignalClayLeads(ctx context.Context, campaignID string) ([]clay.PersonLead, string) {
	cfg, _, err := s.store.GetCampaignConfig(ctx, campaignID)
	if err != nil {
		return nil, "campaign ICP load failed: " + err.Error()
	}
	opt := clay.OptionsFromEnv()
	// Two-signal product mode - target ~40–50 leads (job_change + Matches your ICP).
	opt.JobChangeOnly = false
	if opt.MaxLeads < 40 {
		opt.MaxLeads = 50
	}
	if opt.MaxLeads > 50 {
		opt.MaxLeads = 50
	}
	if opt.MaxRegions < 3 {
		opt.MaxRegions = 3
	}
	if opt.MaxTitles < 10 {
		opt.MaxTitles = 10
	}
	if opt.MaxIndustries < 4 {
		opt.MaxIndustries = 4
	}
	exp, err := clay.ExportOptimized(cfg, opt)
	if err != nil {
		return nil, "ICP not ready for Clay: " + err.Error()
	}
	return s.fetchClayLeads(ctx, exp)
}

// fetchJobChangeLeads kept for any legacy callers that only want the job_change slot.
func (s *server) fetchJobChangeLeads(ctx context.Context, campaignID string) ([]clay.PersonLead, string) {
	cfg, _, err := s.store.GetCampaignConfig(ctx, campaignID)
	if err != nil {
		return nil, "campaign ICP load failed: " + err.Error()
	}
	opt := clay.OptionsFromEnv()
	opt.JobChangeOnly = true
	if opt.MaxLeads <= 0 || opt.MaxLeads > 50 {
		opt.MaxLeads = 50
	}
	exp, err := clay.ExportOptimized(cfg, opt)
	if err != nil {
		return nil, "ICP not ready for Clay: " + err.Error()
	}
	return s.fetchClayLeads(ctx, exp)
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
		ranked = append(ranked, scored{c, outbound.Score(c.Confidence, c.CreatedAt, now)})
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
