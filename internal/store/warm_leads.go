package store

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/signalstore"
)

// CountWarmLeads returns unique people with a LinkedIn /in/ URL (warm contacts).
// Empty campaignID counts across all campaigns.
func (s *Store) CountWarmLeads(ctx context.Context, campaignID string) (int, error) {
	var n int
	var err error
	if strings.TrimSpace(campaignID) == "" {
		err = s.pool.QueryRow(ctx, `
			select count(distinct lower(linkedin_url))::int from people
			where linkedin_url <> '' and linkedin_url like '%/in/%'`).Scan(&n)
	} else {
		err = s.pool.QueryRow(ctx, `
			select count(distinct lower(linkedin_url))::int from people
			where campaign_id = $1 and linkedin_url <> '' and linkedin_url like '%/in/%'`,
			campaignID).Scan(&n)
	}
	if err != nil {
		return 0, fmt.Errorf("store: count warm leads: %w", err)
	}
	return n, nil
}

// ListWarmLeadLinkedInURLs returns lowercased LinkedIn profile URLs already in
// people for this campaign (used to skip duplicate people-search results).
func (s *Store) ListWarmLeadLinkedInURLs(ctx context.Context, campaignID string) (map[string]struct{}, error) {
	rows, err := s.pool.Query(ctx, `
		select lower(linkedin_url) from people
		where campaign_id = $1 and linkedin_url <> '' and linkedin_url like '%/in/%'`,
		campaignID)
	if err != nil {
		return nil, fmt.Errorf("store: list warm lead urls: %w", err)
	}
	defer rows.Close()
	out := make(map[string]struct{})
	for rows.Next() {
		var u string
		if err := rows.Scan(&u); err != nil {
			return nil, fmt.Errorf("store: scan warm lead url: %w", err)
		}
		u = strings.TrimSpace(u)
		if u != "" {
			out[u] = struct{}{}
		}
	}
	return out, rows.Err()
}

// UpsertWarmLeadFromSignal promotes an ICP-matched intent signal into the
// people + companies tables so the Contact shows up in the Agent Contacts UI
// with an explicit signal label (which of the five intent signals found them).
//
// isNew is true only when this LinkedIn profile was not already a warm contact
// for the campaign (batch lead targets count unique people only).
//
// Each warm lead gets its own stub company (graph_node_id) so the dashboard's
// "best contact per company" rule still surfaces every lead.
func (s *Store) UpsertWarmLeadFromSignal(ctx context.Context, sig signalstore.Signal) (personID string, isNew bool, err error) {
	if !sig.ICPMatch {
		return "", false, nil
	}
	name := strings.TrimSpace(sig.PersonName)
	if name == "" {
		return "", false, nil
	}
	li := strings.TrimSpace(sig.PersonLinkedInURL)
	// Final gate: never write UI labels as contacts ("Available Positions", etc.).
	if !signalstore.IsPlausibleWarmLead(name, sig.PersonTitle, li, "") {
		return "", false, nil
	}

	// Unique by LinkedIn URL within campaign (preferred), else by person_key stub.
	if li != "" {
		var existed bool
		if qerr := s.pool.QueryRow(ctx, `
			select exists(
				select 1 from people
				where campaign_id = $1 and linkedin_url = $2 and linkedin_url <> ''
			)`, sig.CampaignID, li).Scan(&existed); qerr != nil {
			return "", false, fmt.Errorf("store: warm lead exists check: %w", qerr)
		}
		isNew = !existed
	}

	personKey := li
	if personKey == "" {
		personKey = "warm_" + sanitizeKey(name)
	} else {
		personKey = sanitizeKey(personKey)
	}
	if li == "" {
		var existed bool
		if qerr := s.pool.QueryRow(ctx, `
			select exists(
				select 1 from people where campaign_id = $1 and person_key = $2
			)`, sig.CampaignID, personKey).Scan(&existed); qerr != nil {
			return "", false, fmt.Errorf("store: warm lead key check: %w", qerr)
		}
		isNew = !existed
	}

	// Stub company — prefer company on the finding; else "Prospect".
	coName := strings.TrimSpace(sig.CompanyName)
	if coName == "" {
		coName = extractEmployerFromTitle(sig.PersonTitle)
	}
	if coName == "" {
		coName = "Warm lead"
	}
	nodeID := "warm_" + personKey
	var companyID string
	err = s.pool.QueryRow(ctx, `
		insert into companies (
			campaign_id, graph_node_id, source_key, name, linkedin_url, status, confidence
		) values ($1, $2, $3, $4, $5, 'qualified', 80)
		on conflict (campaign_id, graph_node_id) do update set
			name = excluded.name,
			status = 'qualified'
		returning id`,
		sig.CampaignID, nodeID, nodeID, coName, "",
	).Scan(&companyID)
	if err != nil {
		return "", false, fmt.Errorf("store: warm lead company: %w", err)
	}

	// Proof must be a clickable HTTP(S) link — never a bare keyword like "VP Sales".
	// Prefer post/activity SourceURL; fall back to the person's LinkedIn profile.
	proofURL := httpProofURL(sig.SourceURL)
	if proofURL == "" {
		proofURL = httpProofURL(li)
	}
	proofKind := proofLinkKind(proofURL, sig.SignalKind)

	signalLabel := signalstore.SignalLabel(sig.SignalKind)
	snip := strings.TrimSpace(sig.TextSnippet)
	// Short human "why" for Contacts UI (not the proof URL itself).
	why := whyFound(sig.SignalKind, snip, sig.PersonTitle)
	// reason_discovered: why + proof link for audit/export.
	reason := why
	if proofURL != "" {
		reason = why + " | proof: " + proofURL
	}

	// signals jsonb: UI reads kind/label/url/why — url is always the clickable proof.
	entry := map[string]string{
		"kind":  sig.SignalKind,
		"label": signalLabel,
		"url":   proofURL,
		"why":   why,
		"proof": proofKind, // "post" | "profile" | ""
	}
	if snip != "" {
		entry["snippet"] = truncateRunes(snip, 160)
	}
	sigPayload := []map[string]string{
		// Mapped kind for older UI helpers (job_change / post / hiring / funding).
		{
			"kind":  mapPeopleSignalKind(sig.SignalKind),
			"label": signalLabel,
			"url":   proofURL,
			"why":   why,
			"proof": proofKind,
		},
		entry,
	}
	sigJSON, _ := json.Marshal(sigPayload)

	err = s.pool.QueryRow(ctx, `
		insert into people (
			campaign_id, company_id, person_key, name, title, headline,
			linkedin_url, confidence, confidence_reasons, reason_discovered,
			is_best_contact, status, sources, signals
		) values (
			$1, $2, $3, $4, $5, $6,
			$7, $8, $9, $10,
			true, 'qualified', $11, $12::jsonb
		)
		on conflict (company_id, person_key) do update set
			name              = excluded.name,
			title             = excluded.title,
			headline          = excluded.headline,
			linkedin_url      = excluded.linkedin_url,
			confidence        = excluded.confidence,
			reason_discovered = excluded.reason_discovered,
			is_best_contact   = true,
			status            = 'qualified',
			sources           = excluded.sources,
			signals           = excluded.signals
		returning id`,
		sig.CampaignID, companyID, personKey, name, sig.PersonTitle, sig.PersonTitle,
		li, 85, []string{why}, reason,
		[]string{"voyager", "intent_signal", sig.SignalKind}, string(sigJSON),
	).Scan(&personID)
	if err != nil {
		return "", false, fmt.Errorf("store: warm lead person: %w", err)
	}

	// LinkedIn contact method for the Contacts UI.
	if li != "" {
		_, _ = s.pool.Exec(ctx, `
			insert into person_contacts (person_id, type, value, status, confidence, sources)
			values ($1, 'linkedin', $2, 'verified', 90, $3)
			on conflict (person_id, type, value) do nothing`,
			personID, li, []string{"voyager"},
		)
	}
	return personID, isNew, nil
}

// mapPeopleSignalKind maps store signal kinds onto the labels helper.ts understands
// (job_change, post, hiring, funding) plus keeps explicit kinds.
func mapPeopleSignalKind(kind string) string {
	switch kind {
	case signalstore.KindCompetitorEngagement, signalstore.KindPainPost:
		return "post"
	case signalstore.KindHiring:
		return "hiring"
	case signalstore.KindJobChange:
		return "job_change"
	case signalstore.KindFunding:
		return "funding"
	default:
		return kind
	}
}

// httpProofURL returns the URL only if it is a real http(s) link (proof for UI).
// Keywords like "VP Sales" or bare search terms are rejected.
func httpProofURL(raw string) string {
	u := strings.TrimSpace(raw)
	if u == "" {
		return ""
	}
	low := strings.ToLower(u)
	if strings.HasPrefix(low, "https://") || strings.HasPrefix(low, "http://") {
		return u
	}
	// Protocol-relative LinkedIn paths sometimes appear.
	if strings.HasPrefix(low, "linkedin.com/") || strings.HasPrefix(low, "www.linkedin.com/") {
		return "https://" + strings.TrimPrefix(u, "//")
	}
	return ""
}

// proofLinkKind labels the proof for UI: post feed update vs person profile.
func proofLinkKind(proofURL, signalKind string) string {
	if proofURL == "" {
		return ""
	}
	low := strings.ToLower(proofURL)
	if strings.Contains(low, "/feed/update/") || strings.Contains(low, "activity:") ||
		strings.Contains(low, "ugcpost:") || strings.Contains(low, "/posts/") {
		return "post"
	}
	if strings.Contains(low, "/in/") {
		return "profile"
	}
	switch strings.ToLower(strings.TrimSpace(signalKind)) {
	case signalstore.KindCompetitorEngagement, signalstore.KindPainPost:
		return "post"
	default:
		return "link"
	}
}

// whyFound is a short human reason for the Contacts "Why" column (no raw URL).
func whyFound(kind, snippet, title string) string {
	base := signalstore.SignalLabel(kind)
	snip := strings.TrimSpace(snippet)
	// Drop useless snippets that just echo the job title.
	if snip != "" && !strings.EqualFold(snip, strings.TrimSpace(title)) {
		return base + " — " + truncateRunes(snip, 100)
	}
	if t := strings.TrimSpace(title); t != "" {
		return base + " · title matches ICP (" + truncateRunes(t, 60) + ")"
	}
	return base
}

func extractEmployerFromTitle(title string) string {
	// "VP Sales at Acme" → Acme
	low := title
	idx := strings.LastIndex(strings.ToLower(low), " at ")
	if idx < 0 {
		return ""
	}
	return strings.TrimSpace(title[idx+4:])
}

func truncateRunes(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "…"
}
