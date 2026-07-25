package main

// The 8h recurring discovery batch - Unipile people search.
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

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/signalstore"
	"github.com/rakshityadav1868/ai-lead-generation/internal/outbound"
	"github.com/rakshityadav1868/ai-lead-generation/internal/store"
)

// allowJobChangeOverfill lets job_change fill past its cap when other slots
// are dry. Off unless opted in.
func allowJobChangeOverfill() bool {
	return strings.EqualFold(os.Getenv("OUTBOUND_ALLOW_JOBCHANGE_OVERFILL"), "true")
}

// handleDiscoveryRunMixed starts one discovery batch on demand.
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

// startMixedDiscoveryJob queues one ≥35-lead discovery batch.
func (s *server) startMixedDiscoveryJob(userID, campaignID string) (string, error) {
	stages := []store.JobStage{
		{Key: "plan", Label: "Planning LinkedIn people search"},
		{Key: "discovery", Label: "Finding people whose job needs your product"},
		{Key: "ingest", Label: "Adding new contacts (keeping existing)"},
		{Key: "nominate", Label: "Ranking top 10 & preparing drafts"},
	}
	return s.runJob(userID, campaignID, "discovery_mixed", stages, 30*time.Minute,
		func(ctx context.Context, jobID string) (any, error) {
			return s.runMixedDiscoveryBatch(ctx, jobID, userID, campaignID)
		})
}

func (s *server) runMixedDiscoveryBatch(ctx context.Context, jobID, userID, campaignID string) (any, error) {
	runIndex, err := s.store.CountDiscoveryBatches(ctx, campaignID)
	if err != nil {
		s.logger.Warn("discovery: count batches failed", "error", err)
		runIndex = 0
	}

	// Unipile discovery produces ICP matches only — it searches for people
	// whose job needs the product, not for job-change or hiring events. The
	// old job_change/hiring slot rotation therefore no longer applies; the
	// batch ledger keeps a single ICP-match slot so cadence bookkeeping,
	// nomination, and the agent stats all continue to work unchanged.
	s.stage(jobID, "plan", "Planning LinkedIn people search…", 5)
	batchID, err := s.store.CreateDiscoveryBatch(ctx, campaignID,
		map[string]int{signalstore.KindICPMatch: outbound.BatchTarget})
	if err != nil {
		return nil, err
	}

	var batchErrs []string

	s.stage(jobID, "discovery", "Finding people whose job needs your product…", 20)
	res, derr := s.runUnipileDiscovery(ctx, userID, campaignID, true)
	if derr != nil {
		batchErrs = append(batchErrs, "discovery: "+derr.Error())
		s.logger.Warn("unipile discovery failed", "campaign", campaignID, "error", derr)
	}
	total := res.Ingested
	// Classify + visibility (competitor / partner flags) on every batch, not
	// just launch: a failed lookup here otherwise leaves competitors untagged.
	if len(res.saved) > 0 {
		s.shadowClassifyCompaniesForCampaign(ctx, campaignID, res.saved)
	}

	s.stage(jobID, "ingest", "Writing new contacts (existing leads kept)…", 50)
	actuals := map[string]int{signalstore.KindICPMatch: total}

	status := outbound.BatchStatus(total)
	if err := s.store.FinishDiscoveryBatch(ctx, batchID, status, actuals, total,
		strings.Join(firstN(batchErrs, 3), " ; ")); err != nil {
		s.logger.Warn("mixed batch: finish ledger failed", "batch", batchID, "error", err)
	}

	s.stage(jobID, "nominate", "Ranking top 10 & preparing drafts…", 80)
	nominated, drafted, err := s.nominateAndDraft(ctx, campaignID, userID)
	if err != nil {
		s.logger.Warn("mixed batch: nomination failed", "campaign", campaignID, "error", err)
	}

	summary := map[string]any{
		"batch_id":      batchID,
		"status":        status,
		"source":        "unipile",
		"run_index":     runIndex,
		"slot_actuals":  actuals,
		"leads_created": total,
		"nominated":     nominated,
		"drafts_ready":  drafted,
		// Funnel counters: a run that finds nobody must say where candidates died.
		"unipile": res,
	}
	if len(batchErrs) > 0 {
		summary["errors"] = firstN(batchErrs, 5)
	}
	s.stage(jobID, "nominate",
		fmt.Sprintf("Done — %d new leads (%s), top %d queued.", total, status, nominated), 100)
	return summary, nil
}

// fetchJobChangeLeads kept for any legacy callers that only want the job_change slot.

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
