package watcher

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/provider/voyager"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/signalstore"
)

// VoyagerPoller performs real Voyager HTTP GETs for claimed jobs.
// Parsing is best-effort: when the response shape drifts, we still surface
// partial people from JSON string heuristics so the write path stays live.
// Inject Transport for tests (httptest).
type VoyagerPoller struct {
	Log       *slog.Logger
	Transport http.RoundTripper // optional; production nil = default transport
}

// Poll runs one Voyager request for the job using the account's li_at.
// account must be non-nil for a real request; returns error if missing.
func (p VoyagerPoller) Poll(ctx context.Context, account *voyager.Account, job signalstore.WatcherJob) ([]Finding, error) {
	if account == nil || strings.TrimSpace(account.LiAt) == "" {
		return nil, fmt.Errorf("voyager poller: account required")
	}
	client := voyager.NewHTTPClient(account, p.Transport)
	path := pathForJob(job)
	status, loc, body, err := client.GetJSON(ctx, path)
	if err != nil {
		if p.Log != nil {
			p.Log.Warn("voyager poll error", "job", job.ID, "status", status, "loc", loc, "err", err)
		}
		return nil, err
	}
	findings := parseFindings(body, job)
	if p.Log != nil {
		p.Log.Info("voyager poll ok", "job", job.ID, "status", status, "findings", len(findings))
	}
	return findings, nil
}

func pathForJob(job signalstore.WatcherJob) string {
	switch job.JobKind {
	case signalstore.JobCompetitorPosts:
		return voyager.CompanyUpdatesPath(job.TargetURL)
	case signalstore.JobPainKeywords:
		return voyager.SearchPostsPath(job.TargetKeyword)
	case signalstore.JobHiring:
		kw := job.TargetKeyword
		if kw == "" && len(job.ICPTitles) > 0 {
			kw = job.ICPTitles[0]
		}
		return voyager.JobSearchPath(kw)
	case signalstore.JobJobChange:
		// Network / identity feed proxy — best-effort path for job-change signals.
		return "/voyager/api/feed/updatesV2?count=10&q=chronFeed"
	default:
		return voyager.SearchPostsPath(job.TargetKeyword)
	}
}

// parseFindings extracts person-like objects from Voyager JSON (best-effort).
func parseFindings(body []byte, job signalstore.WatcherJob) []Finding {
	kind := kindForJob(job)
	now := time.Now().UTC()
	var root any
	if err := json.Unmarshal(body, &root); err != nil {
		return nil
	}
	var out []Finding
	walkJSON(root, func(m map[string]any) {
		// Common Voyager shapes: publicIdentifier + firstName/lastName, or
		// title + navigationUrl on mini profiles.
		name := strField(m, "firstName")
		if last := strField(m, "lastName"); last != "" {
			if name != "" {
				name += " " + last
			} else {
				name = last
			}
		}
		if name == "" {
			name = strField(m, "name")
		}
		if name == "" {
			name = strField(m, "title") // sometimes used for org only — skip if no url
		}
		pub := strField(m, "publicIdentifier")
		profileURL := strField(m, "navigationUrl")
		if profileURL == "" && pub != "" {
			profileURL = "https://www.linkedin.com/in/" + pub
		}
		if !strings.Contains(profileURL, "/in/") && pub == "" {
			return
		}
		if profileURL == "" {
			return
		}
		title := strField(m, "occupation")
		if title == "" {
			title = strField(m, "headline")
		}
		if title == "" {
			// Avoid using org "title" as person title when we already used it for name.
			if strField(m, "firstName") != "" || pub != "" {
				title = strField(m, "title")
			}
		}
		company := strField(m, "companyName")
		out = append(out, Finding{
			SignalKind:        kind,
			PersonLinkedInURL: profileURL,
			PersonName:        name,
			PersonTitle:       title,
			CompanyName:       company,
			SourceURL:         firstNonEmpty(job.TargetURL, job.TargetKeyword),
			TextSnippet:       truncate(strField(m, "commentary"), 280),
			ObservedAt:        now,
		})
	})
	// Dedupe by person URL within this response.
	seen := map[string]struct{}{}
	deduped := out[:0]
	for _, f := range out {
		k := strings.ToLower(f.PersonLinkedInURL)
		if _, ok := seen[k]; ok {
			continue
		}
		seen[k] = struct{}{}
		deduped = append(deduped, f)
	}
	return deduped
}

func walkJSON(v any, fn func(map[string]any)) {
	switch t := v.(type) {
	case map[string]any:
		fn(t)
		for _, child := range t {
			walkJSON(child, fn)
		}
	case []any:
		for _, child := range t {
			walkJSON(child, fn)
		}
	}
}

func strField(m map[string]any, key string) string {
	v, ok := m[key]
	if !ok || v == nil {
		return ""
	}
	switch s := v.(type) {
	case string:
		return strings.TrimSpace(s)
	default:
		return ""
	}
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}
