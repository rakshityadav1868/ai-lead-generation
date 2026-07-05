package gather

import (
	"context"
	"strings"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/research"
)

// Budget bounds the network cost of researching one company. The planner and
// budget together guarantee every company costs the same bounded amount.
type Budget struct {
	MaxPages int // full-page fetches allowed
	used     int
}

// NewBudget creates a Budget.
func NewBudget(maxPages int) *Budget { return &Budget{MaxPages: maxPages} }

// Allow consumes one fetch slot; returns false when the budget is exhausted.
func (b *Budget) Allow() bool {
	if b.used >= b.MaxPages {
		return false
	}
	b.used++
	return true
}

// Used reports consumed fetch slots.
func (b *Budget) Used() int { return b.used }

// keyPagePatterns identify high-value website paths, in priority order.
var keyPagePatterns = []string{"pricing", "about", "customer", "case-stud", "careers", "jobs", "docs", "documentation", "product", "features", "blog"}

// Outcome is the result of executing a batch of tasks.
type Outcome struct {
	Evidence  []research.EvidenceRecord
	Executed  int
	CacheHits int
}

// Executor runs planned research tasks. It executes ONLY the given tasks —
// there is no discretionary searching.
type Executor struct {
	Fetcher         Fetcher
	Searcher        Searcher
	Cache           *EvidenceCache
	ResultsPerQuery int // search results considered per query
}

// Execute runs all tasks under the shared budget. seen deduplicates evidence
// URLs across reflection rounds; callers pass the same map each round.
func (e *Executor) Execute(
	ctx context.Context,
	d research.CompanyDossier,
	tasks []research.ResearchTask,
	budget *Budget,
	seen map[string]bool,
) Outcome {
	var out Outcome
	for _, task := range tasks {
		if ctx.Err() != nil {
			return out
		}
		out.Executed++
		switch task.Type {
		case research.TaskFetchWebsitePages:
			e.executeWebsiteTask(ctx, d, task, budget, seen, &out)
		default:
			e.executeSearchTask(ctx, d, task, budget, seen, &out)
		}
	}
	return out
}

func (e *Executor) executeWebsiteTask(
	ctx context.Context,
	d research.CompanyDossier,
	task research.ResearchTask,
	budget *Budget,
	seen map[string]bool,
	out *Outcome,
) {
	home := task.URL
	rec, hit := e.fetchOne(ctx, d, task.ID, home, budget, seen)
	if hit == cacheHit {
		out.CacheHits++
	}
	var homeLinks []string
	if rec != nil {
		out.Evidence = append(out.Evidence, rec.EvidenceRecord)
		homeLinks = rec.pageLinks
	}

	for _, link := range selectKeyPages(homeLinks) {
		if ctx.Err() != nil {
			return
		}
		pageRec, pageHit := e.fetchOne(ctx, d, task.ID, link, budget, seen)
		if pageHit == cacheHit {
			out.CacheHits++
		}
		if pageRec != nil {
			out.Evidence = append(out.Evidence, pageRec.EvidenceRecord)
		}
	}
}

func (e *Executor) executeSearchTask(
	ctx context.Context,
	d research.CompanyDossier,
	task research.ResearchTask,
	budget *Budget,
	seen map[string]bool,
	out *Outcome,
) {
	if e.Searcher == nil || task.Query == "" {
		return
	}
	results, err := e.Searcher.Search(task.Query)
	if err != nil {
		return // search degradation is handled by the coverage gate, not here
	}
	limit := e.ResultsPerQuery
	if limit <= 0 {
		limit = 3
	}
	for i, res := range results {
		if i >= limit || ctx.Err() != nil {
			break
		}
		if res.URL == "" || seen[res.URL] {
			continue
		}
		seen[res.URL] = true

		tier := TierFor(d.WebsiteDomain, res.URL)
		if tier == research.Tier1 && budget.Allow() {
			// Own-domain or LinkedIn hit — worth a full fetch.
			if page, fErr := e.Fetcher.Fetch(ctx, res.URL); fErr == nil {
				rec := NewEvidenceRecord(d.WebsiteDomain, task.ID, page.URL, page.Title, res.Snippet, page.Markdown,
					research.EvidenceRecord{RetrievedAt: time.Now().UTC()})
				e.putCache(d.ID, res.URL, rec)
				out.Evidence = append(out.Evidence, rec)
				continue
			}
		}
		// Snippet-only evidence (cheap; tier reflects the source quality).
		rec := NewEvidenceRecord(d.WebsiteDomain, task.ID, res.URL, res.Title, res.Snippet, "",
			research.EvidenceRecord{RetrievedAt: time.Now().UTC()})
		out.Evidence = append(out.Evidence, rec)
	}
}

type hitKind int

const (
	cacheMiss hitKind = iota
	cacheHit
)

// evidenceWithLinks lets the website executor reuse homepage links without
// exposing them on the public EvidenceRecord type.
type evidenceWithLinks struct {
	research.EvidenceRecord
	pageLinks []string
}

func (e *Executor) fetchOne(
	ctx context.Context,
	d research.CompanyDossier,
	taskID, pageURL string,
	budget *Budget,
	seen map[string]bool,
) (*evidenceWithLinks, hitKind) {
	if pageURL == "" || seen[pageURL] {
		return nil, cacheMiss
	}
	seen[pageURL] = true

	if e.Cache != nil {
		if rec, ok := e.Cache.Get(d.ID, pageURL); ok {
			return &evidenceWithLinks{EvidenceRecord: rec}, cacheHit
		}
	}
	if !budget.Allow() {
		return nil, cacheMiss
	}
	page, err := e.Fetcher.Fetch(ctx, pageURL)
	if err != nil {
		return nil, cacheMiss
	}
	rec := NewEvidenceRecord(d.WebsiteDomain, taskID, page.URL, page.Title, "", page.Markdown,
		research.EvidenceRecord{RetrievedAt: time.Now().UTC()})
	e.putCache(d.ID, pageURL, rec)
	return &evidenceWithLinks{EvidenceRecord: rec, pageLinks: page.Links}, cacheMiss
}

func (e *Executor) putCache(companyID, urlKey string, rec research.EvidenceRecord) {
	if e.Cache != nil {
		e.Cache.Put(companyID, urlKey, rec)
	}
}

// selectKeyPages picks high-value paths from homepage links, at most one per
// pattern, preserving pattern priority.
func selectKeyPages(links []string) []string {
	var selected []string
	taken := make(map[string]bool)
	for _, pattern := range keyPagePatterns {
		for _, link := range links {
			lower := strings.ToLower(link)
			if strings.Contains(lower, pattern) && !taken[link] {
				selected = append(selected, link)
				taken[link] = true
				break
			}
		}
	}
	return selected
}
