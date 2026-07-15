package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/linkedin/browser"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/linkedin/invite"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/linkedin/session"
	"github.com/rakshityadav1868/ai-lead-generation/internal/store"
)

type inviteRequest struct {
	UserID     string `json:"user_id"`
	CampaignID string `json:"campaign_id"`
}

// inviteInterval is the mandatory pause between two invitations. LinkedIn bans
// accounts that fire connection requests in rapid bursts, so sends are spaced.
// Overridable via LINKEDIN_INVITE_INTERVAL_SECONDS for testing.
func inviteInterval() time.Duration {
	if v := strings.TrimSpace(os.Getenv("LINKEDIN_INVITE_INTERVAL_SECONDS")); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n >= 0 {
			return time.Duration(n) * time.Second
		}
	}
	return 30 * time.Second
}

// handleLinkedInInviteRun sends LinkedIn connection invitations to the campaign's
// UI-visible qualified contacts, respecting the rolling-7-day weekly cap.
func (s *server) handleLinkedInInviteRun(w http.ResponseWriter, r *http.Request) {
	var req inviteRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.CampaignID == "" {
		writeError(w, http.StatusBadRequest, "campaign_id is required")
		return
	}
	jobID, err := s.startLinkedInInviteJob(req.UserID, req.CampaignID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to start job: %v", err)
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]string{"job_id": jobID})
}

// startLinkedInInviteJob queues the invitation run and returns its job id. It is
// shared by the HTTP endpoint and by the full-discovery completion trigger.
func (s *server) startLinkedInInviteJob(userID, campaignID string) (string, error) {
	stages := []store.JobStage{
		{Key: "prepare", Label: "Checking weekly invite budget"},
		{Key: "session", Label: "Opening LinkedIn session"},
		{Key: "send", Label: "Sending invitations"},
	}
	return s.runJob(userID, campaignID, "linkedin_invite", stages, 2*time.Hour,
		func(ctx context.Context, jobID string) (any, error) {
			return s.runLinkedInInvites(ctx, jobID, userID, campaignID)
		})
}

func (s *server) runLinkedInInvites(ctx context.Context, jobID, userID, campaignID string) (any, error) {
	s.stage(jobID, "prepare", "Checking weekly invite budget…", 5)

	limit, err := s.store.GetInviteLimit(ctx, campaignID)
	if err != nil {
		return nil, err
	}
	used, err := s.store.WeeklyInviteCount(ctx, campaignID)
	if err != nil {
		return nil, err
	}
	remaining := limit - used
	summary := map[string]any{
		"limit": limit, "used_before": used, "sent": 0, "failed": 0, "skipped": 0,
	}
	if remaining <= 0 {
		s.stage(jobID, "send", "Weekly invitation limit reached — nothing to send.", 100)
		summary["message"] = "weekly limit reached"
		return summary, nil
	}

	contacts, err := s.store.ContactsForInvite(ctx, campaignID)
	if err != nil {
		return nil, err
	}
	if len(contacts) == 0 {
		s.stage(jobID, "send", "No new contacts to invite.", 100)
		return summary, nil
	}
	if len(contacts) > remaining {
		contacts = contacts[:remaining]
	}

	sender := invite.NewSender(s.logger)

	// In mock mode we skip the real browser entirely — the sender never touches it.
	var b browser.Browser
	if !strings.EqualFold(os.Getenv("MOCK_LINKEDIN"), "true") {
		s.stage(jobID, "session", "Opening LinkedIn session (user cookie)…", 12)
		// Outreach always uses the end-user / onboarding cookie — never BACKUP heavy pool.
		b, err = s.openInviteSession(ctx, userID, campaignID)
		if err != nil {
			return nil, fmt.Errorf("open linkedin session: %w", err)
		}
		defer b.Close()
	}

	interval := inviteInterval()
	sent, failed, skipped := 0, 0, 0
	for i, c := range contacts {
		if ctx.Err() != nil {
			break
		}
		s.stage(jobID, "send",
			fmt.Sprintf("Inviting %s… (%d of %d, %d sent this week)", contactLabel(c), i+1, len(contacts), used+sent),
			min(15+(80*(i+1))/len(contacts), 98))

		outcome, sendErr := sender.SendInvite(ctx, b, c.LinkedInURL)
		switch outcome {
		case invite.Sent:
			sent++
			_ = s.store.RecordInvite(ctx, campaignID, userID, c.PersonID, c.LinkedInURL, "sent", "")
		case invite.AlreadyConnected:
			skipped++
			_ = s.store.RecordInvite(ctx, campaignID, userID, c.PersonID, c.LinkedInURL, "skipped", "already connected or pending")
		default:
			failed++
			msg := "no connect button"
			if sendErr != nil {
				msg = sendErr.Error()
			}
			_ = s.store.RecordInvite(ctx, campaignID, userID, c.PersonID, c.LinkedInURL, "failed", msg)
			s.logger.Warn("invite send failed", "person", c.PersonID, "url", c.LinkedInURL, "outcome", outcome, "error", sendErr)
		}

		// Pace sends to stay under LinkedIn's burst thresholds — but not after the
		// last one, and abort the wait promptly if the job is cancelled.
		if i < len(contacts)-1 && outcome == invite.Sent {
			select {
			case <-time.After(interval):
			case <-ctx.Done():
			}
		}
	}

	summary["sent"] = sent
	summary["failed"] = failed
	summary["skipped"] = skipped
	s.stage(jobID, "send", fmt.Sprintf("Done — %d invitations sent, %d skipped, %d failed.", sent, skipped, failed), 100)
	return summary, nil
}

// openInviteSession launches a browser with exactly ONE user onboarding li_at.
// Heavy discovery uses BACKUP_1..3 — invites must be the real end-user account only.
func (s *server) openInviteSession(ctx context.Context, userID, campaignID string) (browser.Browser, error) {
	token := ""
	// 1) This user's single onboarding cookie (preferred).
	if s.store != nil && strings.TrimSpace(userID) != "" {
		if t, err := s.store.UserLinkedInCookie(ctx, userID); err == nil && t != "" {
			token = t
		}
	}
	// 2) Campaign owner's one cookie.
	if token == "" && s.store != nil && strings.TrimSpace(campaignID) != "" {
		if t, err := s.store.CampaignOwnerLinkedInCookie(ctx, campaignID); err == nil && t != "" {
			token = t
		}
	}
	// 3) Primary single onboarding account in DB (never multiple).
	if token == "" && s.store != nil {
		if t, err := s.store.PrimaryUserLinkedInCookie(ctx); err == nil && t != "" {
			token = t
		}
	}
	// 4) Explicit user env only — never BACKUP/SYSTEM.
	if token == "" {
		token = strings.TrimSpace(os.Getenv("LINKEDIN_USER_LI_AT"))
	}
	if token == "" {
		token = strings.TrimSpace(os.Getenv("LINKEDIN_LI_AT"))
	}
	if token == "" {
		return nil, fmt.Errorf("no user LinkedIn cookie for outreach — connect one account in onboarding (or set LINKEDIN_USER_LI_AT); backups are for discovery only")
	}

	chromeProfile := s.chromeProfile
	if chromeProfile == "" {
		if home, err := os.UserHomeDir(); err == nil {
			chromeProfile = filepath.Join(home, ".ai-lead-generation", "chrome-profile")
		}
	}

	b, err := s.launchBrowser(chromeProfile)
	if err != nil {
		return nil, err
	}
	sm := session.NewSessionManager(chromeProfile, false)
	if err := sm.ValidateWithToken(b, token); err != nil {
		b.Close()
		return nil, fmt.Errorf("linkedin session invalid: %w", err)
	}
	return b, nil
}

// launchBrowser starts the LinkedIn browser used for outreach (connection
// invites). It is the ONLY remaining browser entry point — discovery no longer
// uses a browser at all. The engine (chromedp default, Firefox opt-in) and the
// li_at cookie come from server config / env, exactly as before.
func (s *server) launchBrowser(chromeProfile string) (browser.Browser, error) {
	switch strings.ToLower(strings.TrimSpace(s.browserEngine)) {
	case "firefox":
		return browser.NewFirefoxBrowser(s.headless, os.Getenv("LINKEDIN_LI_AT"), s.firefoxProfile)
	default:
		return browser.NewChromedpBrowser(s.headless, chromeProfile)
	}
}

func contactLabel(c store.InviteContact) string {
	if strings.TrimSpace(c.Name) != "" {
		return c.Name
	}
	return "contact"
}
