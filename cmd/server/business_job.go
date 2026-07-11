package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/business"
	"github.com/rakshityadav1868/ai-lead-generation/internal/crawler"
	crawlerconfig "github.com/rakshityadav1868/ai-lead-generation/internal/crawler/config"
	"github.com/rakshityadav1868/ai-lead-generation/internal/crawler/storage"
	"github.com/rakshityadav1868/ai-lead-generation/internal/store"
)

type analyzeRequest struct {
	UserID     string `json:"user_id"`
	Email      string `json:"email"`
	Name       string `json:"name"`
	WebsiteURL string `json:"website_url"`
}

// handleBusinessAnalyze starts the Step 1 job: crawl the website, run the
// Business Understanding engine, and persist the profile for the user.
func (s *server) handleBusinessAnalyze(w http.ResponseWriter, r *http.Request) {
	var req analyzeRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	req.WebsiteURL = normalizeURL(req.WebsiteURL)
	if req.UserID == "" || req.WebsiteURL == "" {
		writeError(w, http.StatusBadRequest, "user_id and website_url are required")
		return
	}

	if err := s.store.EnsureUser(r.Context(), req.UserID, req.Email, req.Name); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to ensure user: %v", err)
		return
	}

	stages := []store.JobStage{
		{Key: "crawl", Label: "Reading your website"},
		{Key: "extract", Label: "Understanding your business"},
		{Key: "save", Label: "Saving your business profile"},
	}
	jobID, err := s.runJob(req.UserID, "", "business_analysis", stages, 15*time.Minute,
		func(ctx context.Context, jobID string) (any, error) {
			return s.runBusinessAnalysis(ctx, jobID, req)
		})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to start job: %v", err)
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]string{"job_id": jobID})
}

func (s *server) runBusinessAnalysis(ctx context.Context, jobID string, req analyzeRequest) (any, error) {
	s.stage(jobID, "crawl", "Crawling "+req.WebsiteURL+"…", 5)

	var crawlStore storage.Store = storage.NewNoOpStore()
	if dbURL := os.Getenv("DATABASE_URL"); dbURL != "" {
		if ps, err := storage.NewPostgresStore(ctx, dbURL); err == nil {
			crawlStore = ps
			defer ps.Close()
		}
	}

	c := crawler.New(crawlStore, s.logger)
	session, err := c.Crawl(ctx, crawlerconfig.CrawlConfig{
		StartURL: req.WebsiteURL,
		Profile:  crawlerconfig.ProfileBusinessUnderstanding,
	})
	if err != nil {
		return nil, fmt.Errorf("could not crawl %s: %w", req.WebsiteURL, err)
	}

	s.stage(jobID, "extract",
		fmt.Sprintf("Analyzing %d pages with AI…", session.Stats.PagesVisited), 40)

	cfg := business.DefaultConfig(s.provider)
	engine := business.NewEngine(cfg)
	profile, err := engine.Analyze(ctx, session)
	if err != nil {
		return nil, fmt.Errorf("business analysis failed: %w", err)
	}

	s.stage(jobID, "save", "Saving your business profile…", 90)
	profileID, err := s.store.UpsertBusinessProfileOwned(ctx, req.UserID, profile)
	if err != nil {
		return nil, err
	}

	return map[string]any{
		"business_profile_id": profileID,
		"pages_crawled":       session.Stats.PagesVisited,
	}, nil
}

func normalizeURL(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	if !strings.HasPrefix(raw, "http://") && !strings.HasPrefix(raw, "https://") {
		raw = "https://" + raw
	}
	return strings.TrimRight(raw, "/")
}
