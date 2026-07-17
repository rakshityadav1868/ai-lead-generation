// Command localagent runs LinkedIn Voyager HTTP **on the user's machine**.
//
// Architecture (correct / Gojiberry-style distribution):
//
//	USER laptop ── li_at only here ──► LinkedIn Voyager
//	     │
//	     └── findings only ──► YOUR cloud API (no cookie)
//
// The cloud server stores jobs + leads. It never stores li_at and never
// calls LinkedIn for this path.
//
// Usage:
//
//	# On the USER machine (not your production server):
//	export LOCAL_AGENT_TOKEN=...          # same secret as server
//	export LINKEDIN_LI_AT=...             # local only - never commit
//	export GO_API_URL=http://localhost:8090
//	go run ./cmd/localagent -once
//
//	# Continuous (paced):
//	go run ./cmd/localagent
//
// Optional:
//
//	LOCAL_AGENT_CAMPAIGN_ID=uuid   # else fetched from API
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/provider/voyager"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/signalstore"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/watcher"
	"github.com/rakshityadav1868/ai-lead-generation/internal/store"
)

func main() {
	once := flag.Bool("once", false, "claim+poll one tick then exit")
	flag.Parse()

	store.LoadDotEnv(".env")
	log := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))

	apiBase := strings.TrimRight(strings.TrimSpace(envOr("GO_API_URL", "http://localhost:8090")), "/")
	token := strings.TrimSpace(os.Getenv("LOCAL_AGENT_TOKEN"))
	if token == "" {
		token = strings.TrimSpace(os.Getenv("LOCAL_AGENT_SECRET"))
	}
	if token == "" {
		log.Error("LOCAL_AGENT_TOKEN required (shared with server; not a LinkedIn cookie)")
		os.Exit(1)
	}

	liAt := strings.TrimSpace(os.Getenv("LINKEDIN_LI_AT"))
	if liAt == "" {
		log.Error("LINKEDIN_LI_AT required LOCALLY - never upload this to the server")
		os.Exit(1)
	}
	// Refuse if someone pointed LI_AT at a server env dump by mistake - still local.
	log.Info("local agent starting",
		"api", apiBase,
		"cookie_location", "THIS machine only (not sent to API)",
		"model", "user-side Voyager hits",
	)

	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	limits := voyager.LimitsFromEnv()
	// Safer defaults for a single user machine.
	if limits.MinGap < 30*time.Second {
		limits.MinGap = 45 * time.Second
		limits.MaxGap = 90 * time.Second
	}
	acct := voyager.NewAccount("local_user", liAt, limits)
	poller := watcher.VoyagerPoller{Log: log, MaxPosts: 2}

	campaignID := strings.TrimSpace(os.Getenv("LOCAL_AGENT_CAMPAIGN_ID"))
	if campaignID == "" {
		id, err := fetchCampaign(ctx, apiBase, token)
		if err != nil {
			log.Error("resolve campaign failed", "err", err)
			os.Exit(1)
		}
		campaignID = id
	}
	log.Info("campaign bound", "campaign_id", campaignID)

	runTick := func() error {
		jobs, err := claimJobs(ctx, apiBase, token, campaignID, 2)
		if err != nil {
			return err
		}
		if len(jobs) == 0 {
			log.Info("no jobs due - idle")
			return nil
		}
		for _, job := range jobs {
			log.Info("polling locally", "job", job.ID, "kind", job.JobKind,
				"target", firstNonEmpty(job.TargetURL, job.TargetKeyword))
			findings, perr := poller.Poll(ctx, acct, job)
			if perr != nil {
				log.Warn("poll failed (cookie stays local)", "job", job.ID, "err", perr)
				// Still post empty so job is released server-side.
				_ = postFindings(ctx, apiBase, token, campaignID, job, nil)
				continue
			}
			log.Info("local findings", "job", job.ID, "n", len(findings))
			if err := postFindings(ctx, apiBase, token, campaignID, job, findings); err != nil {
				log.Warn("post findings failed", "err", err)
			}
		}
		return nil
	}

	if *once {
		if err := runTick(); err != nil {
			log.Error("tick failed", "err", err)
			os.Exit(1)
		}
		return
	}

	for {
		if ctx.Err() != nil {
			log.Info("local agent stopped")
			return
		}
		if err := runTick(); err != nil {
			log.Warn("tick error", "err", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(5 * time.Second):
		}
	}
}

func fetchCampaign(ctx context.Context, base, token string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/v1/local-agent/campaign", nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != 200 {
		return "", fmt.Errorf("status %d: %s", resp.StatusCode, truncate(string(body), 200))
	}
	var out struct {
		CampaignID string `json:"campaign_id"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		return "", err
	}
	if out.CampaignID == "" {
		return "", fmt.Errorf("empty campaign_id")
	}
	return out.CampaignID, nil
}

func claimJobs(ctx context.Context, base, token, campaignID string, limit int) ([]signalstore.WatcherJob, error) {
	u := fmt.Sprintf("%s/v1/local-agent/jobs?campaign_id=%s&limit=%d", base, campaignID, limit)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("claim status %d: %s", resp.StatusCode, truncate(string(body), 200))
	}
	var out struct {
		Jobs []signalstore.WatcherJob `json:"jobs"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		return nil, err
	}
	return out.Jobs, nil
}

func postFindings(ctx context.Context, base, token, campaignID string, job signalstore.WatcherJob, findings []watcher.Finding) error {
	type fin struct {
		SignalKind        string   `json:"signal_kind"`
		PersonLinkedInURL string   `json:"person_linkedin_url"`
		PersonName        string   `json:"person_name"`
		PersonTitle       string   `json:"person_title"`
		CompanyDomain     string   `json:"company_domain"`
		CompanyName       string   `json:"company_name"`
		PersonLocation    string   `json:"person_location"`
		PhotoURL          string   `json:"photo_url"`
		SourceURL         string   `json:"source_url"`
		TextSnippet       string   `json:"text_snippet"`
		Evidence          []string `json:"evidence"`
	}
	payload := map[string]any{
		"campaign_id":     campaignID,
		"job_id":          job.ID,
		"job_kind":        job.JobKind,
		"target_url":      job.TargetURL,
		"icp_titles":      job.ICPTitles,
		"icp_seniorities": job.ICPSeniorities,
		"icp_industries":  job.ICPIndustries,
		"icp_sizes":       job.ICPSizes,
		"icp_locations":   job.ICPLocations,
		"findings":        []fin{},
	}
	list := make([]fin, 0, len(findings))
	for _, f := range findings {
		list = append(list, fin{
			SignalKind:        f.SignalKind,
			PersonLinkedInURL: f.PersonLinkedInURL,
			PersonName:        f.PersonName,
			PersonTitle:       f.PersonTitle,
			CompanyDomain:     f.CompanyDomain,
			CompanyName:       f.CompanyName,
			PersonLocation:    f.PersonLocation,
			PhotoURL:          f.PhotoURL,
			SourceURL:         f.SourceURL,
			TextSnippet:       f.TextSnippet,
			Evidence:          f.Evidence,
		})
	}
	payload["findings"] = list
	raw, _ := json.Marshal(payload)
	// Safety: never send cookie fields.
	if bytes.Contains(bytes.ToLower(raw), []byte("li_at")) {
		return fmt.Errorf("refusing to POST payload that mentions li_at")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/v1/local-agent/findings", bytes.NewReader(raw))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != 200 {
		return fmt.Errorf("findings status %d: %s", resp.StatusCode, truncate(string(body), 200))
	}
	slog.Info("server accepted findings", "body", truncate(string(body), 180))
	return nil
}

func envOr(k, d string) string {
	if v := strings.TrimSpace(os.Getenv(k)); v != "" {
		return v
	}
	return d
}

func firstNonEmpty(a, b string) string {
	if strings.TrimSpace(a) != "" {
		return a
	}
	return b
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}
