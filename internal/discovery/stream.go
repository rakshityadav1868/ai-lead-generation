package discovery

import (
	"context"
	"fmt"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/linkedin/post"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/linkedin/types"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/merge"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/normalizer"
	"github.com/rakshityadav1868/ai-lead-generation/internal/graph"
	"github.com/rakshityadav1868/ai-lead-generation/internal/planner"
)

// Stream is the streaming counterpart of Run. Instead of crawling every planner
// query, collecting every page, and returning one big graph at the end, it walks
// the planner queries one at a time, runs the existing search -> collect ->
// parse -> merge stages per query, and emits DiscoveryBatch values downstream as
// soon as enough companies have accumulated (cfg.DiscoveryBatchSize, default 10).
//
// Discovery's only responsibilities are honoured here: execute planner queries,
// discover companies, carry provenance/evidence, and stream batches. It does NOT
// enrich, qualify, score, or discover contacts — those belong to the downstream
// consumer (internal/pipeline).
//
// The producer runs in its own goroutine so the consumer can process batch N
// while Discovery is still crawling batch N+1. batchCh is closed when discovery
// finishes (or ctx is cancelled); a non-nil error is delivered on errCh. Run is
// left untouched for callers that still want the monolithic, single-graph path.
func (e *Engine) Stream(ctx context.Context, plan *planner.LeadSearchPlan, marketGraph *graph.KnowledgeGraph, cfg PipelineConfig) (<-chan DiscoveryBatch, <-chan error) {
	batchCh := make(chan DiscoveryBatch)
	errCh := make(chan error, 1)

	go func() {
		defer close(batchCh)
		defer close(errCh)

		if plan == nil {
			errCh <- fmt.Errorf("discovery stream: input lead search plan is nil")
			return
		}

		// The batcher accumulates candidates and hands full batches to the
		// channel, honouring ctx cancellation on send.
		batcher := newStreamBatcher(cfg.batchSize(), func(batch DiscoveryBatch) bool {
			select {
			case batchCh <- batch:
				return true
			case <-ctx.Done():
				return false
			}
		})

		// append a discovered company + its provenance; emit when full.
		add := func(c merge.CandidateCompany, query string) bool {
			return batcher.add(DiscoveryCandidate{
				Company:       c,
				PlannerQuery:  query,
				BuyingSignals: plan.BuyingSignals,
				Evidence:      c.PostEvidences,
			})
		}

		for _, q := range plan.SearchQueries {
			if ctx.Err() != nil {
				break
			}

			qs := types.QueryStrategy{
				Query:           q.Query,
				Priority:        string(q.Priority),
				Category:        q.Category,
				Reason:          q.Intent,
				PlannerCategory: q.Category,
			}

			var companies []merge.CandidateCompany
			switch q.Source {
			case planner.SourceLinkedInCompany:
				companies = e.discoverCompanyQuery(ctx, qs)
			case planner.SourceLinkedInPosts:
				companies = e.discoverPostQuery(ctx, qs)
			default:
				// Unknown/web sources are not crawled by the LinkedIn engine.
				continue
			}

			for _, c := range companies {
				if !add(c, q.Query) {
					return // ctx cancelled mid-emit
				}
			}
		}

		// Flush whatever companies remain after the last query.
		batcher.flush()
	}()

	return batchCh, errCh
}

// streamBatcher groups DiscoveryCandidates into fixed-size batches and hands each
// completed batch to a sink. It isolates the batch-boundary logic from the
// browser-driven discovery so it can be unit-tested deterministically.
type streamBatcher struct {
	size int
	buf  []DiscoveryCandidate
	seq  int
	// sink receives a full (or final) batch and reports whether streaming should
	// continue (false means the context was cancelled mid-send).
	sink func(DiscoveryBatch) bool
}

func newStreamBatcher(size int, sink func(DiscoveryBatch) bool) *streamBatcher {
	if size <= 0 {
		size = DefaultDiscoveryBatchSize
	}
	return &streamBatcher{size: size, sink: sink}
}

// add appends one candidate, emitting a batch once size is reached. It returns
// false if the sink signalled cancellation.
func (b *streamBatcher) add(dc DiscoveryCandidate) bool {
	b.buf = append(b.buf, dc)
	if len(b.buf) >= b.size {
		return b.flush()
	}
	return true
}

// flush emits any buffered candidates as a final, possibly-undersized batch.
func (b *streamBatcher) flush() bool {
	if len(b.buf) == 0 {
		return true
	}
	b.seq++
	batch := DiscoveryBatch{
		BatchID:    fmt.Sprintf("batch-%d", b.seq),
		Candidates: b.buf,
	}
	b.buf = nil
	return b.sink(batch)
}

// discoverCompanyQuery runs the company-search path for a single planner query:
// search -> global-dedup -> collect -> parse -> merge. It reuses the exact worker
// functions Run uses, just scoped to one query so results can stream.
func (e *Engine) discoverCompanyQuery(ctx context.Context, q types.QueryStrategy) []merge.CandidateCompany {
	urls, err := e.runSearchWorkers(ctx, []types.QueryStrategy{q}, types.SearchTypeCompany)
	if err != nil {
		e.logger.Error("stream: company search failed", "query", q.Query, "error", err)
		return nil
	}

	target := e.dedupNewURLs(urls)
	if len(target) == 0 {
		return nil
	}

	pages, err := e.runCollectionWorkers(ctx, target, &collectionStats{})
	if err != nil {
		e.logger.Error("stream: company collection failed", "query", q.Query, "error", err)
		return nil
	}

	parsed := e.runParserWorkers(pages, nil, &parserStats{})
	return merge.Merge(parsed)
}

// discoverPostQuery runs the post-search path for a single planner query:
// search posts -> collect posts -> resolve posts into company URLs (carrying post
// evidence) -> global-dedup -> collect -> parse -> merge. It mirrors the post
// resolution Run performs, scoped to one query.
func (e *Engine) discoverPostQuery(ctx context.Context, q types.QueryStrategy) []merge.CandidateCompany {
	postURLs, err := e.runSearchWorkers(ctx, []types.QueryStrategy{q}, types.SearchTypePost)
	if err != nil {
		e.logger.Error("stream: post search failed", "query", q.Query, "error", err)
		return nil
	}
	if len(postURLs) == 0 {
		return nil
	}

	postPages, err := e.runPostCollectionWorkers(ctx, postURLs)
	if err != nil {
		e.logger.Error("stream: post collection failed", "query", q.Query, "error", err)
	}

	resolved, pendingEvidences := e.resolvePostPages(ctx, postPages)
	target := e.dedupNewURLs(resolved)
	if len(target) == 0 {
		return nil
	}

	pages, err := e.runCollectionWorkers(ctx, target, &collectionStats{})
	if err != nil {
		e.logger.Error("stream: company collection failed (post path)", "query", q.Query, "error", err)
		return nil
	}

	parsed := e.runParserWorkers(pages, pendingEvidences, &parserStats{})
	return merge.Merge(parsed)
}

// dedupNewURLs normalizes candidate URLs and drops any already seen in this run
// (via the engine's global seen-set, which is shared with Run's dedup so a
// streaming run never re-collects a company it already produced).
func (e *Engine) dedupNewURLs(urls []types.DiscoveredURL) []types.DiscoveredURL {
	var out []types.DiscoveredURL
	for _, raw := range urls {
		norm := normalizer.NormalizeURL(raw.URL)
		if norm == "" {
			continue
		}
		if e.isGlobalDuplicate(norm) {
			continue
		}
		raw.URL = norm
		out = append(out, raw)
	}
	return out
}

// resolvePostPages turns collected post pages into candidate company URLs, along
// with the post evidence to attach once those companies are parsed. It mirrors
// the resolution block in Run.
func (e *Engine) resolvePostPages(ctx context.Context, postPages []types.RawPage) ([]types.DiscoveredURL, map[string][]types.PostEvidence) {
	var resolved []types.DiscoveredURL
	seen := make(map[string]bool)
	pending := make(map[string][]types.PostEvidence)

	addResolved := func(normURL string, page types.RawPage) {
		if seen[normURL] {
			return
		}
		seen[normURL] = true
		resolved = append(resolved, types.DiscoveredURL{
			URL:             normURL,
			Type:            "company",
			SourceQuery:     page.SourceQuery,
			ParentQuery:     page.ParentQuery,
			ExpansionType:   page.ExpansionType,
			PlannerCategory: page.PlannerCategory,
		})
	}

	for _, page := range postPages {
		res := post.Resolve(page.URL, page.HTML)
		if res == nil || res.RejectedReason != "" {
			continue
		}
		for _, candidate := range res.Candidates {
			if candidate.LinkedInURL != "" {
				normURL := normalizer.NormalizeURL(candidate.LinkedInURL)
				if normURL == "" {
					continue
				}
				pending[normURL] = append(pending[normURL], res.BuildPostEvidence(candidate))
				addResolved(normURL, page)
			} else if candidate.CompanyName != "" {
				pe := res.BuildPostEvidence(candidate)
				results, sErr := e.searchEngine.Search(ctx, candidate.CompanyName, types.SearchTypeCompany, 1, nil)
				if sErr != nil || len(results) == 0 {
					continue
				}
				resURL := normalizer.NormalizeURL(results[0].URL)
				if resURL == "" {
					continue
				}
				pending[resURL] = append(pending[resURL], pe)
				addResolved(resURL, page)
			}
		}
	}

	return resolved, pending
}
