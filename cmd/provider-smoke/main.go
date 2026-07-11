// Command provider-smoke is a one-shot check that the provider layer is wired
// correctly against live credentials. It loads .env, runs a small HarvestAPI
// people search, and prints the normalized results — so you can confirm your
// APIFY_TOKEN works and the field mapping is correct WITHOUT booting the whole
// server + database.
//
// Usage (from the ai-lead-generation directory):
//
//	go run ./cmd/provider-smoke                          # default query
//	go run ./cmd/provider-smoke "Head of Growth" 5       # custom title + count
package main

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/provider"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/provider/harvest"
	"github.com/rakshityadav1868/ai-lead-generation/internal/store"
)

func main() {
	store.LoadDotEnv(".env") // same loader the server uses

	token := os.Getenv("APIFY_TOKEN")
	if token == "" {
		fmt.Println("❌ APIFY_TOKEN not set (put it in .env or export it).")
		os.Exit(1)
	}

	title := "Marketing Manager"
	max := 5
	if len(os.Args) > 1 {
		title = os.Args[1]
	}
	if len(os.Args) > 2 {
		if n, err := strconv.Atoi(os.Args[2]); err == nil && n > 0 {
			max = n
		}
	}

	icp := provider.ICP{
		Titles:    []string{title},
		Keywords:  []string{"growth"},
		MaxPeople: max,
	}

	fmt.Printf("🔎 HarvestAPI people search: title=%q max=%d …\n", title, max)
	h := harvest.New(token,
		harvest.WithSearchActor(os.Getenv("APIFY_PROFILE_SEARCH_ACTOR")),
		harvest.WithScraperActor(os.Getenv("APIFY_PROFILE_SCRAPER_ACTOR")),
	)

	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Minute)
	defer cancel()

	res, err := h.Fetch(ctx, provider.FetchRequest{Capability: provider.SearchPeople, ICP: icp})
	if err != nil {
		fmt.Printf("❌ fetch failed: %v\n", err)
		os.Exit(1)
	}

	fmt.Printf("✅ got %d people (est cost $%.4f)\n\n", len(res.People), res.Cost)
	for i, p := range res.People {
		fmt.Printf("%d. %s\n   title:    %s\n   company:  %s\n   linkedin: %s\n   location: %s\n\n",
			i+1, dash(p.FullName), dash(p.Title), dash(p.CompanyName), dash(p.LinkedInURL), dash(p.Location))
	}
	if len(res.People) == 0 {
		fmt.Println("⚠️  Zero people returned. Likely the actor needs a first manual run to register,")
		fmt.Println("    or a field key changed. Check the Apify run logs (console.apify.com → Runs).")
	}
}

func dash(s string) string {
	if s == "" {
		return "—"
	}
	return s
}
