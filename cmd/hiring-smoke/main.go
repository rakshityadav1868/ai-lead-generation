// Command hiring-smoke verifies the LinkedIn-Jobs (hiring intent) provider
// against live Apify credentials: it dumps the RAW dataset fields the actor
// returns (so we can confirm the field names the mapper reads) and the mapped
// Company output. Temporary diagnostic — safe to delete.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"sort"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/provider"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/provider/hiring"
	"github.com/rakshityadav1868/ai-lead-generation/internal/store"
)

func main() {
	store.LoadDotEnv(".env")

	token := os.Getenv("APIFY_TOKEN")
	if token == "" {
		fmt.Println("❌ APIFY_TOKEN not set")
		os.Exit(1)
	}
	actor := os.Getenv("APIFY_JOBS_ACTOR")
	if actor == "" {
		actor = "bebity~linkedin-jobs-scraper"
	}
	fmt.Printf("🔎 Jobs actor: %s\n", actor)

	// --- 1) RAW: hit the actor directly and print the first row's keys/values ---
	// Build a LinkedIn jobs search URL (what curious_coder actor expects)
	searchURL := "https://www.linkedin.com/jobs/search/?keywords=SDR+OR+BDR+OR+%22Account+Executive%22&location=United+States&f_JT=F&f_TPR=r2592000"
	input := map[string]any{"urls": []string{searchURL}, "maxItems": 5}
	body, _ := json.Marshal(input)
	url := fmt.Sprintf("https://api.apify.com/v2/acts/%s/run-sync-get-dataset-items?token=%s", actor, token)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	resp, err := (&http.Client{Timeout: 4 * time.Minute}).Do(req)
	if err != nil {
		fmt.Printf("❌ raw call failed: %v\n", err)
		os.Exit(1)
	}
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
	resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		fmt.Printf("❌ apify status %d: %s\n", resp.StatusCode, string(raw[:min(len(raw), 500)]))
		os.Exit(1)
	}
	var items []map[string]any
	if err := json.Unmarshal(raw, &items); err != nil {
		fmt.Printf("❌ decode: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("✅ raw rows: %d\n", len(items))
	if len(items) > 0 {
		keys := make([]string, 0, len(items[0]))
		for k := range items[0] {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		fmt.Println("\n── First row fields ──")
		for _, k := range keys {
			v := fmt.Sprintf("%v", items[0][k])
			if len(v) > 80 {
				v = v[:80] + "…"
			}
			fmt.Printf("  %-24s %s\n", k, v)
		}
	}

	// --- 2) MAPPED: run the provider and print canonical companies + signals ---
	fmt.Println("\n── Mapped provider output ──")
	h := hiring.New(token, hiring.WithActor(os.Getenv("APIFY_JOBS_ACTOR")))
	pctx, pcancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer pcancel()
	res, err := h.Fetch(pctx, provider.FetchRequest{
		Capability: provider.FindHiringSignals,
		ICP:        provider.ICP{Locations: []string{"United States"}, MaxCompanies: 5},
	})
	if err != nil {
		fmt.Printf("❌ provider fetch failed: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("✅ mapped %d companies (est cost $%.4f)\n", len(res.Companies), res.Cost)
	for i, c := range res.Companies {
		fmt.Printf("%d. %s  [%s]\n", i+1, dash(c.Name), dash(c.LinkedInURL))
		for _, s := range c.Signals {
			fmt.Printf("     • %s\n", s.Text)
		}
	}
}

func dash(s string) string {
	if s == "" {
		return "—"
	}
	return s
}
