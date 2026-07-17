package main

import (
	"context"
	"encoding/json"
	"fmt"
	"math/rand"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/linkedin/browser"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/linkedin/session"
	"github.com/rakshityadav1868/ai-lead-generation/internal/linkedin"
	"github.com/rakshityadav1868/ai-lead-generation/internal/outbound"
	"github.com/rakshityadav1868/ai-lead-generation/internal/store"
)

type inviteRequest struct {
	UserID     string `json:"user_id"`
	CampaignID string `json:"campaign_id"`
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
	// The rolling 11-per-24h ceiling binds every send path, including this
	// manual one - the weekly cap alone would allow a 150-invite burst.
	if meter, merr := s.store.GetOutboundMeter(ctx, campaignID); merr == nil {
		if daily := outbound.InviteRolling24hCap - meter.InvitesUsed24h; daily < remaining {
			remaining = daily
		}
		summary["used_24h"] = meter.InvitesUsed24h
	}
	if remaining <= 0 {
		s.stage(jobID, "send", "Invitation limit reached (11/24h or weekly cap) - nothing to send.", 100)
		summary["message"] = "invite limit reached"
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

	s.stage(jobID, "session", "Opening LinkedIn outbound (Unipile or browser)…", 12)
	prov, acct, err := s.outboundProvider(ctx, userID, campaignID)
	if err != nil {
		return nil, fmt.Errorf("open linkedin outbound: %w", err)
	}
	defer func() { _ = prov.Close() }()
	summary["provider"] = prov.Name()

	rng := rand.New(rand.NewSource(time.Now().UnixNano()))
	sent, failed, skipped := 0, 0, 0
	for i, c := range contacts {
		if ctx.Err() != nil {
			break
		}
		s.stage(jobID, "send",
			fmt.Sprintf("Inviting %s… (%d of %d, %d sent this week)", contactLabel(c), i+1, len(contacts), used+sent),
			min(15+(80*(i+1))/len(contacts), 98))

		outcome, sendErr := prov.SendInvite(ctx, acct, c.LinkedInURL, "", c.PersonID)
		switch outcome {
		case linkedin.InviteSent:
			sent++
			_ = s.store.RecordInvite(ctx, campaignID, userID, c.PersonID, c.LinkedInURL, "sent", "")
		case linkedin.InviteAlreadyConnected:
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

		// Human-like gap (75-240s + occasional micro-break) - not a fixed 30s burst.
		if i < len(contacts)-1 && outcome == linkedin.InviteSent {
			wait := outbound.HumanInviteGap(rng)
			if br := outbound.HumanBreakAfter(sent, rng); br > 0 {
				wait += br
			}
			select {
			case <-time.After(wait):
			case <-ctx.Done():
			}
		}
	}

	summary["sent"] = sent
	summary["failed"] = failed
	summary["skipped"] = skipped
	s.stage(jobID, "send", fmt.Sprintf("Done - %d invitations sent, %d skipped, %d failed.", sent, skipped, failed), 100)
	return summary, nil
}

// openInviteSession launches a browser with exactly ONE user onboarding li_at.
// Heavy discovery uses BACKUP_1..3 - invites must be the real end-user account only.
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
	// 4) Explicit user env only - never BACKUP/SYSTEM.
	if token == "" {
		token = strings.TrimSpace(os.Getenv("LINKEDIN_USER_LI_AT"))
	}
	if token == "" {
		token = strings.TrimSpace(os.Getenv("LINKEDIN_LI_AT"))
	}
	if token == "" {
		return nil, fmt.Errorf("no user LinkedIn cookie for outreach - connect one account in onboarding (or set LINKEDIN_USER_LI_AT); backups are for discovery only")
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
// invites). It is the ONLY remaining browser entry point - discovery no longer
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
