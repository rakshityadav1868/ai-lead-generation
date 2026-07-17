// Package processor implements a six-stage evidence ranking pipeline.
// It is entirely deterministic - no LLM calls - so it is fast and zero-cost.
//
// Pipeline:
//  1. Normalize URLs        (strip tracking params, lowercase)
//  2. Deduplicate by URL    (exact normalised URL match)
//  3. Near-duplicate removal (Jaccard similarity on word shingles > 0.8)
//  4. Score evidence        (authority + relevance + freshness + richness)
//  5. Cluster by topic      (dominant keyword sets → cluster ID)
//  6. Return Evidence Set   (top-N picking at least one per cluster)
package processor

import (
	"fmt"
	"math"
	"net/url"
	"sort"
	"strings"
	"time"
	"unicode"

	"github.com/rakshityadav1868/ai-lead-generation/internal/market/evidence"
)

// ────────────────────────────────────────────────────────────────────────────
// Public API
// ────────────────────────────────────────────────────────────────────────────

// Process runs the full six-stage pipeline and returns at most topN evidence
// items, diversified across topic clusters.
// signals are keyword strings from the Business Graph (product names,
// competitor names, industry terms, etc.) used for relevance scoring.
// queries are the research queries whose goals are used for topical relevance.
func Process(pages []evidence.Evidence, signals []string, queries []string, topN int) []evidence.Evidence {
	if len(pages) == 0 {
		return nil
	}
	if topN <= 0 {
		topN = len(pages)
	}

	lowerSignals := lowerAll(signals)
	lowerQueries := lowerAll(queries)

	// Stage 1: Normalize URLs.
	for i := range pages {
		pages[i].URL = normalizeURL(pages[i].URL)
	}

	// Stage 2: Deduplicate by normalised URL.
	pages = deduplicateByURL(pages)

	// Stage 3: Near-duplicate removal (Jaccard on word shingles).
	pages = removeNearDuplicates(pages, 0.80)

	// Stage 4: Score each page.
	scored := make([]scoredEvidence, 0, len(pages))
	for i := range pages {
		s := scoreEvidence(&pages[i], lowerSignals, lowerQueries)
		// Write scores back to the Evidence struct so downstream modules can use them.
		pages[i].Relevance = s.relevance
		pages[i].Confidence = s.total
		scored = append(scored, s)
	}

	// Stage 5: Cluster by topic.
	assignClusters(pages, lowerSignals)

	// Stage 6: Sort + return top-N with cluster diversity.
	return selectTopN(pages, scored, topN)
}

// ExtractSignals returns deduplicated, lowercased node values from the graph
// for use as scoring signals.
func ExtractSignals(nodeValues []string) []string {
	seen := make(map[string]struct{}, len(nodeValues))
	out := make([]string, 0, len(nodeValues))
	for _, v := range nodeValues {
		lower := strings.ToLower(strings.TrimSpace(v))
		if lower == "" {
			continue
		}
		if _, ok := seen[lower]; ok {
			continue
		}
		seen[lower] = struct{}{}
		out = append(out, lower)
	}
	return out
}

// ────────────────────────────────────────────────────────────────────────────
// Stage 2: URL deduplication
// ────────────────────────────────────────────────────────────────────────────

func deduplicateByURL(pages []evidence.Evidence) []evidence.Evidence {
	seen := make(map[string]struct{}, len(pages))
	out := make([]evidence.Evidence, 0, len(pages))
	for _, p := range pages {
		if _, ok := seen[p.URL]; ok {
			continue
		}
		seen[p.URL] = struct{}{}
		out = append(out, p)
	}
	return out
}

// ────────────────────────────────────────────────────────────────────────────
// Stage 3: Near-duplicate removal via Jaccard on 3-shingles
// ────────────────────────────────────────────────────────────────────────────

// removeNearDuplicates removes pages whose content is highly similar to an
// already-accepted page. We use Jaccard similarity on word 3-shingles.
// threshold=0.80 means 80%+ overlap → considered a near-duplicate.
func removeNearDuplicates(pages []evidence.Evidence, threshold float64) []evidence.Evidence {
	if len(pages) <= 1 {
		return pages
	}

	shingleSets := make([]map[string]struct{}, len(pages))
	for i, p := range pages {
		shingleSets[i] = buildShingleSet(p.Markdown, 3)
	}

	kept := make([]bool, len(pages))
	kept[0] = true

	for i := 1; i < len(pages); i++ {
		isDuplicate := false
		for j := 0; j < i; j++ {
			if !kept[j] {
				continue
			}
			sim := jaccardSimilarity(shingleSets[i], shingleSets[j])
			if sim >= threshold {
				isDuplicate = true
				break
			}
		}
		kept[i] = !isDuplicate
	}

	out := make([]evidence.Evidence, 0, len(pages))
	for i, p := range pages {
		if kept[i] {
			out = append(out, p)
		}
	}
	return out
}

// buildShingleSet splits text into words and creates a set of n-word shingles.
func buildShingleSet(text string, n int) map[string]struct{} {
	words := tokenize(text)
	set := make(map[string]struct{}, max(0, len(words)-n+1))
	for i := 0; i <= len(words)-n; i++ {
		shingle := strings.Join(words[i:i+n], " ")
		set[shingle] = struct{}{}
	}
	return set
}

// jaccardSimilarity returns |A∩B| / |A∪B| for two string sets.
func jaccardSimilarity(a, b map[string]struct{}) float64 {
	if len(a) == 0 && len(b) == 0 {
		return 1.0
	}
	intersection := 0
	for k := range a {
		if _, ok := b[k]; ok {
			intersection++
		}
	}
	union := len(a) + len(b) - intersection
	if union == 0 {
		return 0
	}
	return float64(intersection) / float64(union)
}

// ────────────────────────────────────────────────────────────────────────────
// Stage 4: Scoring
// ────────────────────────────────────────────────────────────────────────────

type scoredEvidence struct {
	index     int
	authority float64 // [0, 1]
	relevance float64 // [0, 1]
	freshness float64 // [0, 1]
	richness  float64 // [0, 1]
	total     float64 // weighted composite [0, 1]
}

// Weight constants - must sum to 1.0.
const (
	wAuthority = 0.30
	wRelevance = 0.40
	wFreshness = 0.10
	wRichness  = 0.20
)

func scoreEvidence(p *evidence.Evidence, signals, queries []string) scoredEvidence {
	se := scoredEvidence{index: 0}

	// Authority - from the evidence package's lookup table.
	se.authority = evidence.AuthorityScore(p.Domain)

	// Relevance - keyword overlap between page content and signals+queries.
	body := strings.ToLower(p.Markdown + " " + p.Title + " " + p.Snippet)
	se.relevance = scoreRelevance(body, signals, queries)

	// Freshness - prefer pages retrieved more recently (all are "now" in practice,
	// but we also reward pages whose content mentions recent years).
	se.freshness = scoreFreshness(p)

	// Content richness - penalise very short or very long pages.
	se.richness = scoreRichness(p.Markdown)

	se.total = wAuthority*se.authority +
		wRelevance*se.relevance +
		wFreshness*se.freshness +
		wRichness*se.richness

	// Clamp to [0, 1].
	if se.total > 1.0 {
		se.total = 1.0
	}

	return se
}

// scoreRelevance computes a normalised keyword overlap score in [0, 1].
// It combines signal hits and query hits, giving more weight to multi-word signals.
func scoreRelevance(body string, signals, queries []string) float64 {
	if len(signals)+len(queries) == 0 {
		return 0.5
	}

	hits := 0.0
	maxHits := 0.0

	for _, s := range signals {
		if s == "" {
			continue
		}
		maxHits += 1.0
		if strings.Contains(body, s) {
			// Multi-word signals count more.
			wordCount := float64(len(strings.Fields(s)))
			hits += math.Sqrt(wordCount)
		}
	}
	for _, q := range queries {
		if q == "" {
			continue
		}
		maxHits += 0.5
		if strings.Contains(body, q) {
			hits += 0.5
		}
	}

	if maxHits == 0 {
		return 0.5
	}
	score := hits / maxHits
	if score > 1.0 {
		score = 1.0
	}
	return score
}

// scoreFreshness rewards pages that appear recent.
// Since we can't reliably parse page dates, we use two proxies:
//  1. Pages retrieved very recently (RetrievedAt within last hour → bonus).
//  2. Content contains the current or previous year.
func scoreFreshness(p *evidence.Evidence) float64 {
	score := 0.5 // baseline

	// Recent retrieval bonus.
	if time.Since(p.RetrievedAt) < time.Hour {
		score += 0.1
	}

	// Year freshness in content.
	currentYear := time.Now().Year()
	content := p.Markdown + " " + p.Snippet
	for _, yr := range []int{currentYear, currentYear - 1} {
		if strings.Contains(content, fmt.Sprintf("%d", yr)) {
			score += 0.15
			break
		}
	}
	_ = fmt.Sprintf // ensure fmt is used (also used above)

	if score > 1.0 {
		score = 1.0
	}
	return score
}

// scoreRichness rewards pages with substantial, well-structured content.
func scoreRichness(md string) float64 {
	if len(md) == 0 {
		return 0.0
	}

	score := 0.0

	// Length score: ideal range is 1 000-6 000 chars.
	length := float64(len(md))
	switch {
	case length < 200:
		score += 0.1
	case length < 1000:
		score += 0.3
	case length < 6000:
		score += 0.7
	default:
		score += 0.5 // very long pages often have noise
	}

	// Structural richness: headings, lists, code blocks.
	lines := strings.Split(md, "\n")
	headings, lists, codeBlocks := 0, 0, 0
	for _, line := range lines {
		t := strings.TrimSpace(line)
		if strings.HasPrefix(t, "#") {
			headings++
		}
		if strings.HasPrefix(t, "- ") || strings.HasPrefix(t, "* ") || strings.HasPrefix(t, "1.") {
			lists++
		}
		if strings.HasPrefix(t, "```") {
			codeBlocks++
		}
	}

	structureBonus := 0.0
	if headings > 0 {
		structureBonus += 0.1
	}
	if lists > 2 {
		structureBonus += 0.1
	}
	if codeBlocks > 0 {
		structureBonus += 0.05
	}

	score = (score + structureBonus) / 1.0
	if score > 1.0 {
		score = 1.0
	}
	return score
}

// ────────────────────────────────────────────────────────────────────────────
// Stage 5: Topic clustering
// ────────────────────────────────────────────────────────────────────────────

const numClusters = 5

// assignClusters performs simple keyword-density based clustering.
// Each page is assigned to the cluster whose centroid keyword it matches most.
// If signals are too few, all pages get cluster 0.
func assignClusters(pages []evidence.Evidence, signals []string) {
	if len(signals) < numClusters || len(pages) == 0 {
		return
	}

	// Create numClusters "centroids" by splitting signals into groups.
	chunkSize := len(signals) / numClusters
	centroids := make([][]string, numClusters)
	for i := 0; i < numClusters; i++ {
		start := i * chunkSize
		end := start + chunkSize
		if i == numClusters-1 {
			end = len(signals)
		}
		centroids[i] = signals[start:end]
	}

	for i := range pages {
		body := strings.ToLower(pages[i].Markdown + " " + pages[i].Title)
		bestCluster := 0
		bestScore := -1.0
		for c, centroid := range centroids {
			score := 0.0
			for _, kw := range centroid {
				if strings.Contains(body, kw) {
					score++
				}
			}
			if score > bestScore {
				bestScore = score
				bestCluster = c
			}
		}
		pages[i].ClusterID = bestCluster
	}
}

// ────────────────────────────────────────────────────────────────────────────
// Stage 6: Top-N selection with cluster diversity
// ────────────────────────────────────────────────────────────────────────────

func selectTopN(pages []evidence.Evidence, scored []scoredEvidence, topN int) []evidence.Evidence {
	if topN >= len(pages) {
		// Return all, sorted by score.
		sort.Slice(pages, func(i, j int) bool {
			return pages[i].Confidence > pages[j].Confidence
		})
		return pages
	}

	// Sort pages by score descending.
	sorted := make([]evidence.Evidence, len(pages))
	copy(sorted, pages)
	sort.Slice(sorted, func(i, j int) bool {
		return sorted[i].Confidence > sorted[j].Confidence
	})

	// Greedy pick: take highest-scored page, track clusters seen.
	clusterCount := make(map[int]int)
	maxPerCluster := max(1, topN/numClusters)
	result := make([]evidence.Evidence, 0, topN)

	// First pass: pick top pages respecting cluster cap.
	for _, p := range sorted {
		if len(result) >= topN {
			break
		}
		if clusterCount[p.ClusterID] < maxPerCluster {
			result = append(result, p)
			clusterCount[p.ClusterID]++
		}
	}

	// Second pass: fill remaining slots with next-best regardless of cluster.
	if len(result) < topN {
		usedURLs := make(map[string]struct{}, len(result))
		for _, p := range result {
			usedURLs[p.URL] = struct{}{}
		}
		for _, p := range sorted {
			if len(result) >= topN {
				break
			}
			if _, used := usedURLs[p.URL]; !used {
				result = append(result, p)
				usedURLs[p.URL] = struct{}{}
			}
		}
	}

	return result
}

// ────────────────────────────────────────────────────────────────────────────
// Helpers
// ────────────────────────────────────────────────────────────────────────────

// tokenize splits text into lowercase words, removing punctuation.
func tokenize(text string) []string {
	var words []string
	var current strings.Builder
	for _, r := range strings.ToLower(text) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			current.WriteRune(r)
		} else {
			if current.Len() > 2 { // skip very short tokens
				words = append(words, current.String())
			}
			current.Reset()
		}
	}
	if current.Len() > 2 {
		words = append(words, current.String())
	}
	return words
}

func lowerAll(ss []string) []string {
	out := make([]string, len(ss))
	for i, s := range ss {
		out[i] = strings.ToLower(s)
	}
	return out
}

func normalizeURL(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil {
		return strings.ToLower(rawURL)
	}
	u.Scheme = strings.ToLower(u.Scheme)
	u.Host = strings.ToLower(u.Host)
	u.Fragment = ""
	q := u.Query()
	for key := range q {
		lower := strings.ToLower(key)
		if strings.HasPrefix(lower, "utm_") || lower == "fbclid" ||
			lower == "gclid" || lower == "ref" || lower == "source" {
			q.Del(key)
		}
	}
	if len(q) > 0 {
		u.RawQuery = q.Encode()
	} else {
		u.RawQuery = ""
	}
	return u.String()
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}


