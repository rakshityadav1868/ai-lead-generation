// comment-proof re-fetches Apollo competitor post comments (limited) and
// prints which post URNs Saksham Singh / Abhishek Singh appear on.
// Non-aggressive: max 5 posts, 12s gap between comment fetches.
package main

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/provider/voyager"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/signalstore"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/watcher"
	"github.com/rakshityadav1868/ai-lead-generation/internal/store"
)

func main() {
	store.LoadDotEnv(".env")
	ctx := context.Background()
	st, err := store.OpenFromEnv(ctx)
	if err != nil || st == nil {
		fmt.Fprintln(os.Stderr, "db:", err)
		os.Exit(1)
	}
	defer st.Close()
	cookies, err := st.ListUserLinkedInCookies(ctx)
	if err != nil || len(cookies) == 0 {
		fmt.Fprintln(os.Stderr, "no onboarding li_at")
		os.Exit(1)
	}
	limits := voyager.DefaultAccountLimits()
	limits.MinGap = 12 * time.Second
	limits.MaxGap = 15 * time.Second
	acct := voyager.NewAccount("proof", cookies[0], limits)
	p := watcher.VoyagerPoller{Log: nil, MaxPosts: 5}

	job := signalstore.WatcherJob{
		ID:        "proof",
		JobKind:   signalstore.JobCompetitorPosts,
		TargetURL: "https://www.linkedin.com/company/apolloio/",
	}
	fmt.Println("Fetching Apollo posts + comments (max 5 posts, slow)…")
	findings, err := p.Poll(ctx, acct, job)
	if err != nil {
		fmt.Fprintln(os.Stderr, "poll:", err)
		os.Exit(1)
	}
	want := map[string]string{
		"singhsaksham":  "Saksham Singh",
		"gtmabhisingh":  "Abhishek Singh",
	}
	fmt.Printf("Total non-staff comment findings: %d\n\n", len(findings))
	found := map[string]bool{}
	for _, f := range findings {
		li := strings.ToLower(f.PersonLinkedInURL)
		for slug, name := range want {
			if strings.Contains(li, slug) || strings.EqualFold(f.PersonName, name) {
				found[slug] = true
				fmt.Println("══════════════════════════════════════")
				fmt.Println("Name:    ", f.PersonName)
				fmt.Println("Title:   ", f.PersonTitle)
				fmt.Println("Profile: ", f.PersonLinkedInURL)
				fmt.Println("POST:    ", f.SourceURL)
				fmt.Println("Comment: ", f.TextSnippet)
				fmt.Println("Signal:  competitor_engagement (Apollo)")
			}
		}
	}
	for slug, name := range want {
		if !found[slug] {
			fmt.Printf("\nNOT FOUND in this 5-post sample: %s (%s)\n", name, slug)
			fmt.Println("  (They may have been on older posts beyond MaxPosts=5; DB only had company URL before the source-url fix.)")
		}
	}
}
