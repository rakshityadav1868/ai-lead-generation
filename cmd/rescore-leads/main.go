// Command rescore-leads re-evaluates linkedin_signals against current ICP titles
// and promotes ICP buyers to contacts. No LinkedIn HTTP — offline only.
package main

import (
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/signalstore"
	"github.com/rakshityadav1868/ai-lead-generation/internal/store"
)

func main() {
	store.LoadDotEnv(".env")
	ctx := context.Background()
	st, err := store.OpenFromEnv(ctx)
	if err != nil || st == nil {
		fmt.Fprintln(os.Stderr, "database required:", err)
		os.Exit(1)
	}
	defer st.Close()

	// Prefer titles from watcher_jobs payload; fall back to default sales buyers.
	icp := signalstore.ICPCriteria{Titles: signalstore.DefaultSalesBuyerTitles()}
	var raw []byte
	if err := st.Pool().QueryRow(ctx, `
		select payload->'icp_titles' from watcher_jobs
		where payload ? 'icp_titles' limit 1`).Scan(&raw); err == nil && len(raw) > 2 {
		// payload is jsonb array — decode via simple trim
		s := strings.Trim(string(raw), "[]")
		if s != "" {
			var titles []string
			for _, p := range strings.Split(s, ",") {
				p = strings.Trim(p, ` "`)
				if p != "" {
					titles = append(titles, p)
				}
			}
			if len(titles) > 0 {
				icp.Titles = titles
			}
		}
	}

	rows, err := st.Pool().Query(ctx, `
		select id, campaign_id, signal_kind, coalesce(person_linkedin_url,''), coalesce(person_name,''),
		       coalesce(person_title,''), coalesce(company_domain,''), coalesce(company_name,''),
		       coalesce(source_url,''), coalesce(text_snippet,''), icp_match, observed_at, created_at
		from linkedin_signals order by observed_at desc`)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	defer rows.Close()

	var matched, promoted, rejected int
	for rows.Next() {
		var sig signalstore.Signal
		if err := rows.Scan(
			&sig.ID, &sig.CampaignID, &sig.SignalKind, &sig.PersonLinkedInURL, &sig.PersonName,
			&sig.PersonTitle, &sig.CompanyDomain, &sig.CompanyName,
			&sig.SourceURL, &sig.TextSnippet, &sig.ICPMatch, &sig.ObservedAt, &sig.CreatedAt,
		); err != nil {
			fmt.Fprintln(os.Stderr, "scan", err)
			os.Exit(1)
		}
		comp := ""
		if sig.SignalKind == signalstore.KindCompetitorEngagement {
			comp = "https://www.linkedin.com/company/apolloio/"
		}
		// Hiring/funding without special content still need kind rules in EvaluateBuyer.
		// For hiring, empty snippet is fine. For funding/job_change, content heuristics apply.
		ev := signalstore.EvaluateBuyer(
			sig.SignalKind, sig.PersonName, sig.PersonTitle, sig.CompanyName,
			sig.PersonLinkedInURL, "", sig.TextSnippet, comp, icp,
		)
		_, _ = st.Pool().Exec(ctx, `update linkedin_signals set icp_match = $1 where id = $2`, ev.Match, sig.ID)
		if !ev.Match {
			rejected++
			continue
		}
		matched++
		sig.ICPMatch = true
		if !signalstore.ShouldPromoteToContacts(sig.SignalKind) {
			continue
		}
		_, isNew, err := st.UpsertWarmLeadFromSignal(ctx, sig)
		if err != nil {
			fmt.Fprintln(os.Stderr, "promote", sig.PersonName, err)
			continue
		}
		if !isNew {
			continue // already in contacts — do not re-count
		}
		promoted++
		fmt.Printf("BUYER\t%-22s\t%-28s\t%s\t%s\n",
			sig.SignalKind, trunc(sig.PersonName, 28), trunc(sig.PersonTitle, 48), sig.PersonLinkedInURL)
		fmt.Printf("       reason: %s\n", ev.Reason)
	}
	fmt.Printf("\nDONE matched=%d promoted_to_contacts=%d rejected=%d icp_titles=%d\n",
		matched, promoted, rejected, len(icp.Titles))
}

func trunc(s string, n int) string {
	s = strings.TrimSpace(s)
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}
