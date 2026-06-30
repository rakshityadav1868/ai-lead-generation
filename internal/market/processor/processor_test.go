package processor_test

import (
	"strings"
	"testing"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/market/evidence"
	"github.com/rakshityadav1868/ai-lead-generation/internal/market/processor"
)

func makeEvidence(url, title, markdown string) evidence.Evidence {
	return evidence.Evidence{
		URL:         url,
		Domain:      evidence.ExtractDomain(url),
		Title:       title,
		Markdown:    markdown,
		Snippet:     "search snippet",
		SourceType:  evidence.InferSourceType(url),
		RetrievedAt: time.Now(),
	}
}

func TestProcess_Empty(t *testing.T) {
	result := processor.Process(nil, nil, nil, 10)
	if result != nil {
		t.Error("expected nil for empty input")
	}
}

func TestProcess_DeduplicateByURL(t *testing.T) {
	pages := []evidence.Evidence{
		makeEvidence("https://example.com/page", "Page A", "content about AI agents"),
		makeEvidence("https://example.com/page", "Page A dup", "content about AI agents duplicate"),
		makeEvidence("https://other.com/page", "Page B", "content about startups"),
	}
	result := processor.Process(pages, []string{"ai", "agents"}, nil, 10)
	if len(result) > 2 {
		t.Errorf("expected deduplication, got %d results", len(result))
	}
	// Verify no two results have the same URL.
	seen := map[string]bool{}
	for _, p := range result {
		if seen[p.URL] {
			t.Errorf("duplicate URL in result: %s", p.URL)
		}
		seen[p.URL] = true
	}
}

func TestProcess_NearDuplicateRemoval(t *testing.T) {
	// Two pages with identical content should collapse to one regardless of URL.
	// We repeat a long paragraph to ensure enough shingles are generated.
	identicalContent := strings.Repeat("the quick brown fox jumps over the lazy dog ", 60)
	pages := []evidence.Evidence{
		makeEvidence("https://site1.com/a", "Site 1", identicalContent),
		makeEvidence("https://site2.com/b", "Site 2", identicalContent), // truly identical → near-dup
		makeEvidence("https://site3.com/c", "Site 3", "completely different content about machine learning pipelines and neural networks"),
	}
	result := processor.Process(pages, []string{"fox", "lazy"}, nil, 10)

	// Near-duplicate pair should collapse to 1, unique page kept → expect 2 total.
	if len(result) > 2 {
		t.Errorf("expected near-dedup to remove identical content, got %d results", len(result))
	}
}

func TestProcess_TopN(t *testing.T) {
	pages := make([]evidence.Evidence, 8)
	for i := range pages {
		pages[i] = makeEvidence(
			strings.Replace("https://site{i}.com", "{i}", string(rune('0'+i)), 1),
			"Page",
			"content about AI engineering and machine learning",
		)
	}
	result := processor.Process(pages, []string{"ai", "machine learning"}, nil, 3)
	if len(result) > 3 {
		t.Errorf("expected at most 3 results, got %d", len(result))
	}
}

func TestProcess_AuthorityScoresHigherThanBlog(t *testing.T) {
	// Content must be sufficiently different (<80% Jaccard) to survive near-dup removal.
	// Both mention the signals "ai agents" so relevance is roughly equal.
	// The authority score gap (TechCrunch 0.80 vs Substack 0.58) should decide the winner.
	blogContent := "This substack post explores how ai agents work in enterprise software. " +
		"The author thinks ai agents will transform customer support and legal research workflows. " +
		"Many startups are now building ai agents for workflow automation purposes. " +
		"The future of ai agents is bright according to this blog author."

	techcrunchContent := "TechCrunch reports on the latest round of ai agents funding news. " +
		"Several companies building ai agents have raised over fifty million dollars recently. " +
		"Investors believe ai agents represent the next major platform shift in software. " +
		"Enterprise buyers are evaluating ai agents for legal compliance and procurement."

	pages := []evidence.Evidence{
		makeEvidence("https://myblog.substack.com/post", "Random Blog Post", blogContent),
		makeEvidence("https://techcrunch.com/2024/story", "TechCrunch News", techcrunchContent),
	}
	result := processor.Process(pages, []string{"ai agents"}, nil, 2)
	if len(result) != 2 {
		t.Fatalf("expected 2 results (both distinct URLs and content), got %d", len(result))
	}
	// TechCrunch (authority=0.80) must outrank substack (authority=0.58).
	if result[0].Domain == "myblog.substack.com" {
		t.Errorf("expected techcrunch.com to rank #1, got %s (tc=%.3f sub=%.3f)",
			result[0].Domain, result[1].Confidence, result[0].Confidence)
	}
}

func TestProcess_URLNormalization(t *testing.T) {
	// Two URLs that are the same after stripping utm_ params should deduplicate.
	pages := []evidence.Evidence{
		makeEvidence("https://example.com/page?utm_source=twitter&utm_campaign=promo", "Page A", "unique content here"),
		makeEvidence("https://example.com/page?utm_source=linkedin", "Page A from LinkedIn", "unique content here"),
		makeEvidence("https://other.com/page", "Page B", "completely different"),
	}
	result := processor.Process(pages, []string{"content"}, nil, 10)
	// After URL normalization, both example.com URLs become the same → dedup to 1 + 1 = 2.
	if len(result) > 2 {
		t.Errorf("expected URL normalization to collapse tracking-param URLs, got %d", len(result))
	}
}

func TestExtractSignals_Deduplicated(t *testing.T) {
	signals := processor.ExtractSignals([]string{"AI", "ai", "LangChain", "langchain", "", "AI"})
	seen := map[string]bool{}
	for _, s := range signals {
		if seen[s] {
			t.Errorf("duplicate signal in output: %q", s)
		}
		seen[s] = true
	}
	if len(signals) == 0 {
		t.Error("expected non-empty signals")
	}
}
