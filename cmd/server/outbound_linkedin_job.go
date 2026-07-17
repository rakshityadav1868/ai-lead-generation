package main

// LinkedIn send loops:
//
//   Invite window (every 24h per agent): re-rank, then send connection
//   invitations to the top 10 present at that moment - never more than
//   min(10, 11 − attempts in the trailing rolling 24h). The budget claim is a
//   serialized DB transaction, so nothing can leak past 11.
//
//   Accept watcher (scheduler sweep): probes sent invites' profiles; an
//   accepted invite is stamped with message_due_at = now + 5-10 min so the
//   first message never fires the instant someone accepts.
//
//   Message dispatcher (every minute): sends the USER-APPROVED outreach draft
//   for accepted invites whose humanized delay has elapsed, capped at 11
//   auto-messages per rolling 24h. No approved draft → hold and alert; a
//   draft the user has not approved is never sent.

import (
	"context"
	"encoding/json"
	"fmt"
	"math/rand"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/linkedin"
	"github.com/rakshityadav1868/ai-lead-generation/internal/outbound"
	"github.com/rakshityadav1868/ai-lead-generation/internal/store"
)

const (
	inviteWindowInterval = 24 * time.Hour
	// acceptRecheckAfter is the minimum gap between two probes of the same
	// pending invite - accept detection needs LinkedIn page loads, so it is
	// deliberately unhurried (an accept is then messaged 5-10 min later).
	acceptRecheckAfter   = 3 * time.Hour
	acceptChecksPerSweep = 10
)

// ── Invite window ───────────────────────────────────────────────────────────

// handleInviteWindowRun triggers one invite window on demand.
// POST /v1/linkedin/invites/run-window {"user_id": "...", "campaign_id": "..."}
func (s *server) handleInviteWindowRun(w http.ResponseWriter, r *http.Request) {
	var req struct {
		UserID     string `json:"user_id"`
		CampaignID string `json:"campaign_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.CampaignID == "" {
		writeError(w, http.StatusBadRequest, "campaign_id is required")
		return
	}
	jobID, err := s.startInviteWindowJob(req.UserID, req.CampaignID, false)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to start job: %v", err)
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]string{"job_id": jobID})
}

// startInviteWindowJob queues one daily invite window run.
func (s *server) startInviteWindowJob(userID, campaignID string, dryRun bool) (string, error) {
	stages := []store.JobStage{
		{Key: "rank", Label: "Re-ranking the invite queue"},
		{Key: "budget", Label: "Checking the 11-per-24h budget"},
		{Key: "send", Label: "Sending invitations"},
	}
	return s.runJob(userID, campaignID, "linkedin_invite_window", stages, 2*time.Hour,
		func(ctx context.Context, jobID string) (any, error) {
			return s.runInviteWindow(ctx, jobID, userID, campaignID, dryRun)
		})
}

func (s *server) runInviteWindow(ctx context.Context, jobID, userID, campaignID string, dryRun bool) (any, error) {
	// Human schedule in THIS user's timezone (never a global Asia/Kolkata etc.).
	userTZ := s.userOutboundTimezone(ctx, userID)
	if !dryRun && !outbound.InWorkHours(time.Now(), userTZ) {
		next := outbound.NextWorkInstant(time.Now(), userTZ)
		s.stage(jobID, "send",
			fmt.Sprintf("Outside work hours (%s) - next window around %s.", userTZOrUTC(userTZ), next.Format(time.RFC3339)), 100)
		return map[string]any{
			"skipped": true, "reason": "outside_work_hours",
			"timezone": userTZOrUTC(userTZ),
			"next_at":  next.UTC().Format(time.RFC3339),
		}, nil
	}

	// "Top 10 present at this time": refresh scores + nominations first.
	s.stage(jobID, "rank", "Re-ranking leads for this window…", 10)
	if _, _, err := s.nominateAndDraft(ctx, campaignID, userID); err != nil {
		s.logger.Warn("invite window: nomination failed", "campaign", campaignID, "error", err)
	}

	if dryRun {
		peek, err := s.store.PeekQueuedInvites(ctx, campaignID, outbound.InviteWindowSize)
		if err != nil {
			return nil, err
		}
		names := make([]string, 0, len(peek))
		for _, p := range peek {
			names = append(names, p.Name)
		}
		s.stage(jobID, "send", fmt.Sprintf("Dry run - would send %d invitations.", len(peek)), 100)
		return map[string]any{"dry_run": true, "would_send": len(peek), "contacts": names}, nil
	}

	s.stage(jobID, "budget", "Checking the 11-per-24h budget…", 20)
	claimed, used, err := s.store.ClaimInviteBudget(ctx, userID, campaignID, outbound.InviteBudget)
	if err != nil {
		return nil, err
	}
	summary := map[string]any{
		"window_used_before": used, "claimed": len(claimed),
		"sent": 0, "skipped": 0, "failed": 0,
	}
	if len(claimed) == 0 {
		s.stage(jobID, "send", "No budget or no queued leads - nothing to send.", 100)
		return summary, nil
	}

	prov, acct, err := s.outboundProvider(ctx, userID, campaignID)
	if err != nil {
		// Budget slots are already claimed; release them as failed so the
		// ledger tells the truth (conservative: budget stays consumed).
		for _, c := range claimed {
			_ = s.store.FinalizeInvite(ctx, c.InviteID, "failed", "linkedin session: "+err.Error())
		}
		return nil, fmt.Errorf("open linkedin outbound: %w", err)
	}
	defer func() { _ = prov.Close() }()
	summary["provider"] = prov.Name()

	rng := rand.New(rand.NewSource(time.Now().UnixNano()))
	sent, skipped, failed := 0, 0, 0
	for i, c := range claimed {
		if ctx.Err() != nil {
			break
		}
		s.stage(jobID, "send",
			fmt.Sprintf("Inviting %s… (%d of %d, %d used in 24h)", nameOr(c.Name), i+1, len(claimed), used+i),
			min(25+(70*(i+1))/len(claimed), 98))

		outcome, sendErr := prov.SendInvite(ctx, acct, c.LinkedInURL, "", c.InviteID)
		switch outcome {
		case linkedin.InviteSent:
			sent++ // claim already stamped status=sent + sent_at
		case linkedin.InviteAlreadyConnected:
			skipped++
			_ = s.store.FinalizeInvite(ctx, c.InviteID, "skipped", "already connected or pending")
		default:
			failed++
			msg := "no connect button"
			if sendErr != nil {
				msg = sendErr.Error()
			}
			_ = s.store.FinalizeInvite(ctx, c.InviteID, "failed", msg)
			s.logger.Warn("invite window: send failed", "invite", c.InviteID, "url", c.LinkedInURL, "error", sendErr)
		}
		if i < len(claimed)-1 && outcome == linkedin.InviteSent {
			wait := outbound.HumanInviteGap(rng)
			if br := outbound.HumanBreakAfter(sent, rng); br > 0 {
				wait += br
				s.logger.Info("invite window: human micro-break", "extra", br.String(), "sent", sent)
			}
			select {
			case <-time.After(wait):
			case <-ctx.Done():
			}
		}
	}

	summary["sent"] = sent
	summary["skipped"] = skipped
	summary["failed"] = failed
	s.stage(jobID, "send", fmt.Sprintf("Window done - %d sent, %d skipped, %d failed.", sent, skipped, failed), 100)
	return summary, nil
}

// ── Accept watcher ──────────────────────────────────────────────────────────

// handleAcceptCheckRun triggers one accept-detection pass on demand.
// POST /v1/linkedin/accepts/check {"user_id": "...", "campaign_id": "..."}
func (s *server) handleAcceptCheckRun(w http.ResponseWriter, r *http.Request) {
	var req struct {
		UserID     string `json:"user_id"`
		CampaignID string `json:"campaign_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.CampaignID == "" {
		writeError(w, http.StatusBadRequest, "campaign_id is required")
		return
	}
	accepted, checked, err := s.checkAccepts(r.Context(), req.UserID, req.CampaignID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "%v", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]int{"checked": checked, "accepted": accepted})
}

// checkAccepts probes up to acceptChecksPerSweep pending invites for the
// campaign. Detected accepts are stamped with the 5-10 minute message delay.
func (s *server) checkAccepts(ctx context.Context, userID, campaignID string) (accepted, checked int, err error) {
	invites, err := s.store.SentInvitesToCheck(ctx, campaignID, acceptChecksPerSweep, acceptRecheckAfter)
	if err != nil || len(invites) == 0 {
		return 0, 0, err
	}

	prov, acct, err := s.outboundProvider(ctx, userID, campaignID)
	if err != nil {
		return 0, 0, fmt.Errorf("open linkedin outbound: %w", err)
	}
	defer func() { _ = prov.Close() }()

	for _, inv := range invites {
		if ctx.Err() != nil {
			break
		}
		status, cerr := prov.CheckConnection(ctx, acct, inv.LinkedInURL)
		checked++
		switch status {
		case linkedin.Connected:
			ok, merr := s.store.MarkInviteAccepted(ctx, inv.InviteID)
			if merr != nil {
				s.logger.Warn("accept watcher: mark accepted failed", "invite", inv.InviteID, "error", merr)
				continue
			}
			if ok {
				accepted++
				s.logger.Info("accept watcher: invitation accepted - message scheduled in 5-10 min",
					"invite", inv.InviteID, "url", inv.LinkedInURL, "provider", prov.Name())
			}
		default:
			if cerr != nil {
				s.logger.Warn("accept watcher: probe failed", "invite", inv.InviteID, "error", cerr)
			}
			_ = s.store.TouchAcceptCheck(ctx, inv.InviteID)
		}
		// Gentle pacing between profile loads / Unipile profile GETs.
		select {
		case <-time.After(15 * time.Second):
		case <-ctx.Done():
		}
	}
	return accepted, checked, nil
}

// ── Message dispatcher ──────────────────────────────────────────────────────

// dispatchDueMessages sends first messages for accepted invites whose 5-10
// minute delay has elapsed. Approved-only, exactly-once, ≤11 per rolling 24h.
// Runs on a single goroutine (the 1-minute ticker), so the rolling-cap check
// plus the ClaimDraftForInvite anchor is race-free within this process.
func (s *server) dispatchDueMessages(ctx context.Context) {
	due, err := s.store.DueAcceptedMessages(ctx, 20)
	if err != nil {
		s.logger.Warn("message dispatcher: query failed", "error", err)
		return
	}
	if len(due) == 0 {
		return
	}

	// One outbound provider per user per sweep (Unipile is stateless HTTP;
	// browser path holds one chromedp session).
	providers := map[string]linkedin.Provider{}
	accounts := map[string]linkedin.Account{}
	defer func() {
		for _, p := range providers {
			if p != nil {
				_ = p.Close()
			}
		}
	}()

	for _, m := range due {
		if ctx.Err() != nil {
			return
		}

		// No approved draft yet: hold and make sure there IS a pending draft
		// waiting for the user. Never generate-and-send around approval.
		if m.DraftID == "" {
			s.ensurePendingDraft(ctx, m)
			continue
		}
		if m.DryRun {
			s.logger.Info("message dispatcher: DRY RUN - would send approved draft",
				"invite", m.InviteID, "person", m.PersonName)
			continue
		}

		usedMsgs, err := s.store.RollingAutoMessageCount(ctx, m.UserID)
		if err != nil {
			s.logger.Warn("message dispatcher: rolling count failed", "error", err)
			continue
		}
		if outbound.MessageBudget(usedMsgs) <= 0 {
			s.logger.Info("message dispatcher: rolling 24h message cap reached - holding",
				"user", m.UserID, "used", usedMsgs)
			continue // due rows stay due; retried when the window frees
		}

		// Exactly-once anchor: only one dispatch can ever claim this invite.
		claimed, err := s.store.ClaimDraftForInvite(ctx, m.DraftID, m.InviteID)
		if err != nil || !claimed {
			continue
		}

		prov, ok := providers[m.UserID]
		acct := accounts[m.UserID]
		if !ok {
			var perr error
			prov, acct, perr = s.outboundProvider(ctx, m.UserID, m.CampaignID)
			if perr != nil {
				s.logger.Warn("message dispatcher: outbound provider failed", "user", m.UserID, "error", perr)
				_ = s.store.MarkAutoMessageFailed(ctx, m.DraftID, "linkedin session: "+perr.Error())
				continue
			}
			providers[m.UserID] = prov
			accounts[m.UserID] = acct
		}

		outcome, serr := prov.SendMessage(ctx, acct, m.LinkedInURL, m.LinkedInMessage, m.InviteID)
		if outcome == linkedin.MessageSent {
			if err := s.store.MarkAutoMessageSent(ctx, m.DraftID); err != nil {
				s.logger.Warn("message dispatcher: mark sent failed", "draft", m.DraftID, "error", err)
			}
			s.logger.Info("message dispatcher: first message sent",
				"invite", m.InviteID, "person", m.PersonName, "provider", prov.Name())
		} else {
			msg := string(outcome)
			if serr != nil {
				msg = serr.Error()
			}
			_ = s.store.MarkAutoMessageFailed(ctx, m.DraftID, msg)
			s.logger.Warn("message dispatcher: send failed - held for manual retry",
				"invite", m.InviteID, "error", msg)
		}

		// Human-like gap between consecutive first DMs.
		select {
		case <-time.After(outbound.HumanMessageGap(rand.New(rand.NewSource(time.Now().UnixNano())))):
		case <-ctx.Done():
		}
	}
}

// ensurePendingDraft generates a pending_approval draft for an accepted invite
// that has none, and surfaces the "waiting for your approval" state in logs.
// Idempotent: HasLinkedInDraft short-circuits repeat sweeps.
func (s *server) ensurePendingDraft(ctx context.Context, m store.DueMessage) {
	if m.PersonID == "" {
		return
	}
	has, err := s.store.HasLinkedInDraft(ctx, m.CampaignID, m.PersonID)
	if err != nil || has {
		if has {
			s.logger.Info("message dispatcher: accepted invite waiting for draft approval",
				"invite", m.InviteID, "person", m.PersonName)
		}
		return
	}
	msg, err := s.generateLinkedInDraft(ctx, m.CampaignID, m.PersonID)
	if err != nil {
		s.logger.Warn("message dispatcher: draft generation failed", "person", m.PersonID, "error", err)
		return
	}
	if err := s.store.SaveLinkedInDraft(ctx, m.CampaignID, m.PersonID, msg); err != nil {
		s.logger.Warn("message dispatcher: draft save failed", "person", m.PersonID, "error", err)
		return
	}
	s.logger.Info("message dispatcher: draft generated - approve it in Outreach to send",
		"invite", m.InviteID, "person", m.PersonName)
}

// userOutboundTimezone loads the IANA TZ saved when this user connected LinkedIn.
func (s *server) userOutboundTimezone(ctx context.Context, userID string) string {
	if s.store == nil || strings.TrimSpace(userID) == "" {
		return ""
	}
	loc, err := s.store.GetUserOutboundLocale(ctx, userID)
	if err != nil {
		return ""
	}
	return loc.Timezone
}

func userTZOrUTC(tz string) string {
	if strings.TrimSpace(tz) == "" {
		return "UTC"
	}
	return tz
}

// outboundProvider selects Unipile (platform keys + per-user LinkedIn account
// from Agent Settings Hosted Auth), mock, or legacy chromedp.
// Caller must Close() the returned provider.
func (s *server) outboundProvider(ctx context.Context, userID, campaignID string) (linkedin.Provider, linkedin.Account, error) {
	p, cfg, err := linkedin.NewPlatformProvider(s.logger)
	if err != nil {
		return nil, linkedin.Account{}, err
	}
	if cfg.Mock {
		return p, linkedin.Account{}, nil
	}
	if cfg.PlatformUnipile {
		// Per-user Unipile account_id from Hosted Auth (user never sees Unipile).
		acctID := ""
		if s.store != nil && strings.TrimSpace(userID) != "" {
			if id, e := s.store.UserUnipileAccountID(ctx, userID); e == nil {
				acctID = id
			}
		}
		if acctID == "" {
			acctID = cfg.FallbackAccountID
		}
		if acctID == "" {
			return nil, linkedin.Account{}, fmt.Errorf(
				"connect LinkedIn in Agent Settings first (platform uses Unipile behind the scenes - you never need a Unipile account)")
		}
		return p, linkedin.Account{ProviderRef: acctID}, nil
	}
	// Fallback: headless browser + li_at (legacy, only when Unipile not configured).
	b, err := s.openInviteSession(ctx, userID, campaignID)
	if err != nil {
		return nil, linkedin.Account{}, err
	}
	return linkedin.NewBrowserProvider(b, s.logger, true), linkedin.Account{}, nil
}

// mockLinkedIn reports whether every LinkedIn interaction is short-circuited
// (MOCK_LINKEDIN=true): invites, connection probes and DMs all report success
// without a browser, so the full loop is testable end-to-end.
func mockLinkedIn() bool {
	return strings.EqualFold(os.Getenv("MOCK_LINKEDIN"), "true")
}

func nameOr(name string) string {
	if name != "" {
		return name
	}
	return "contact"
}
