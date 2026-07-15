// Local-agent API: LinkedIn Voyager runs on the USER machine only.
//
// The cloud server never receives or stores li_at. It only:
//   - hands out watcher_jobs (what to search)
//   - accepts findings (who was found) and writes signals/contacts
//
// Auth: Authorization: Bearer <LOCAL_AGENT_TOKEN> (shared secret for MVP;
// multi-tenant tokens can replace this later).
package main

import (
	"encoding/json"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/signalstore"
)

func (s *server) localAgentTokenOK(r *http.Request) bool {
	want := strings.TrimSpace(os.Getenv("LOCAL_AGENT_TOKEN"))
	if want == "" {
		// Dev fallback: same process machine only — refuse empty in production-ish.
		want = strings.TrimSpace(os.Getenv("LOCAL_AGENT_SECRET"))
	}
	if want == "" {
		return false
	}
	auth := strings.TrimSpace(r.Header.Get("Authorization"))
	if strings.HasPrefix(strings.ToLower(auth), "bearer ") {
		got := strings.TrimSpace(auth[7:])
		return got != "" && got == want
	}
	// Also accept X-Local-Agent-Token for simple clients.
	got := strings.TrimSpace(r.Header.Get("X-Local-Agent-Token"))
	return got != "" && got == want
}

// GET /v1/local-agent/jobs?campaign_id=&limit=
// Claims due watcher jobs for the user's campaign (no cookie involved).
func (s *server) handleLocalAgentClaimJobs(w http.ResponseWriter, r *http.Request) {
	if !s.localAgentTokenOK(r) {
		writeError(w, http.StatusUnauthorized, "invalid or missing LOCAL_AGENT_TOKEN — cookie must stay on user machine; token authorizes job claim only")
		return
	}
	campaignID := strings.TrimSpace(r.URL.Query().Get("campaign_id"))
	if campaignID == "" {
		writeError(w, http.StatusBadRequest, "campaign_id required")
		return
	}
	limit := 2
	if v := strings.TrimSpace(r.URL.Query().Get("limit")); v != "" {
		if n, err := parsePositiveInt(v, 2); err == nil {
			limit = n
		}
	}
	if limit > 5 {
		limit = 5
	}
	stale := 90 * time.Second
	jobs, err := s.store.ClaimWatcherJobs(r.Context(), limit, stale, campaignID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "claim jobs: %v", err)
		return
	}
	// Strip nothing sensitive — jobs never contain li_at.
	writeJSON(w, http.StatusOK, map[string]any{
		"jobs":  jobs,
		"model": "local-agent: LinkedIn HTTP must run on user device only",
	})
}

type localFindingIn struct {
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

type localFindingsBody struct {
	CampaignID string           `json:"campaign_id"`
	JobID      string           `json:"job_id"`
	JobKind    string           `json:"job_kind"`
	TargetURL  string           `json:"target_url"`
	// ICP from the claimed job (client echoes back so server can re-evaluate).
	ICPTitles      []string `json:"icp_titles"`
	ICPSeniorities []string `json:"icp_seniorities"`
	ICPIndustries  []string `json:"icp_industries"`
	ICPSizes       []string `json:"icp_sizes"`
	ICPLocations   []string `json:"icp_locations"`
	Findings       []localFindingIn `json:"findings"`
}

// POST /v1/local-agent/findings
// Accepts poll results from the user machine. Never accepts li_at.
func (s *server) handleLocalAgentFindings(w http.ResponseWriter, r *http.Request) {
	if !s.localAgentTokenOK(r) {
		writeError(w, http.StatusUnauthorized, "invalid or missing LOCAL_AGENT_TOKEN")
		return
	}
	var body localFindingsBody
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json: %v", err)
		return
	}
	// Hard reject any attempt to upload a cookie.
	if raw, _ := json.Marshal(body); strings.Contains(strings.ToLower(string(raw)), "li_at") {
		writeError(w, http.StatusBadRequest, "li_at must never be sent to the server")
		return
	}
	if strings.TrimSpace(body.CampaignID) == "" {
		writeError(w, http.StatusBadRequest, "campaign_id required")
		return
	}

	job := signalstore.WatcherJob{
		ID:             body.JobID,
		CampaignID:     body.CampaignID,
		JobKind:        body.JobKind,
		TargetURL:      body.TargetURL,
		ICPTitles:      body.ICPTitles,
		ICPSeniorities: body.ICPSeniorities,
		ICPIndustries:  body.ICPIndustries,
		ICPSizes:       body.ICPSizes,
		ICPLocations:   body.ICPLocations,
	}

	written := 0
	stored := 0
	for _, f := range body.Findings {
		kind := strings.TrimSpace(f.SignalKind)
		if kind == "" {
			kind = body.JobKind
		}
		icp := signalstore.ICPCriteria{
			Titles:      job.ICPTitles,
			Seniorities: job.ICPSeniorities,
			Industries:  job.ICPIndustries,
			Sizes:       job.ICPSizes,
			Locations:   job.ICPLocations,
		}
		if len(icp.Locations) == 0 {
			icp.Locations = []string{"United States", "United Kingdom", "Canada", "Australia"}
		}
		competitorTarget := ""
		if job.JobKind == signalstore.JobCompetitorPosts || kind == signalstore.KindCompetitorEngagement {
			competitorTarget = job.TargetURL
		}
		eval := signalstore.EvaluateBuyerWithSource(
			kind,
			f.PersonName, f.PersonTitle, f.CompanyName, f.PersonLinkedInURL, "",
			f.TextSnippet,
			f.SourceURL,
			competitorTarget,
			f.PersonLocation,
			icp,
			f.Evidence...,
		)
		sig := signalstore.Signal{
			CampaignID:        body.CampaignID,
			SignalKind:        kind,
			PersonLinkedInURL: f.PersonLinkedInURL,
			PersonName:        f.PersonName,
			PersonTitle:       f.PersonTitle,
			CompanyDomain:     f.CompanyDomain,
			CompanyName:       f.CompanyName,
			PhotoURL:          f.PhotoURL,
			SourceURL:         f.SourceURL,
			TextSnippet:       f.TextSnippet,
			ICPMatch:          eval.Match,
			ObservedAt:        time.Now().UTC(),
		}
		if _, err := s.store.InsertLinkedInSignal(r.Context(), sig); err != nil {
			s.logger.Warn("local-agent insert signal failed", "err", err)
			continue
		}
		stored++
		if eval.Promote {
			_, isNew, err := s.store.UpsertWarmLeadFromSignal(r.Context(), sig)
			if err != nil {
				s.logger.Warn("local-agent promote failed", "err", err)
				continue
			}
			if isNew {
				written++
			}
		}
	}

	// Release job claim so it can rotate (or stay stale-free).
	if body.JobID != "" {
		_ = s.store.ReleaseWatcherJob(r.Context(), body.JobID)
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"signals_stored": stored,
		"new_contacts":   written,
		"note":           "cookie never touched server",
	})
}

// GET /v1/local-agent/campaign
// Resolves the launched campaign for the single-tenant local agent.
func (s *server) handleLocalAgentCampaign(w http.ResponseWriter, r *http.Request) {
	if !s.localAgentTokenOK(r) {
		writeError(w, http.StatusUnauthorized, "invalid or missing LOCAL_AGENT_TOKEN")
		return
	}
	id, name, err := s.store.ActiveLaunchedCampaign(r.Context())
	if err != nil {
		writeError(w, http.StatusNotFound, "no launched campaign: %v", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"campaign_id": id,
		"agent_name":  name,
		"model":       "run cmd/localagent on YOUR machine with LINKEDIN_LI_AT local-only",
	})
}

func parsePositiveInt(s string, def int) (int, error) {
	var n int
	for _, c := range s {
		if c < '0' || c > '9' {
			return def, errBadInt
		}
		n = n*10 + int(c-'0')
	}
	if n <= 0 {
		return def, errBadInt
	}
	return n, nil
}

type badInt struct{}

func (badInt) Error() string { return "bad int" }

var errBadInt = badInt{}
