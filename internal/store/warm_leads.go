package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/rakshityadav1868/ai-lead-generation/internal/clay"
	"github.com/rakshityadav1868/ai-lead-generation/internal/companyclass"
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
	return s.listWarmLeadLinkedInURLs(ctx, `
		select lower(linkedin_url) from people
		where campaign_id = $1 and linkedin_url <> '' and linkedin_url like '%/in/%'`, campaignID)
}

// ListWarmLeadLinkedInURLsForUser returns LinkedIn URLs already in *any* campaign
// owned by the same user — cross-campaign dedupe (Adam Buerger must not reappear
// in every new product campaign for the same workspace).
func (s *Store) ListWarmLeadLinkedInURLsForUser(ctx context.Context, campaignID string) (map[string]struct{}, error) {
	return s.listWarmLeadLinkedInURLs(ctx, `
		select lower(p.linkedin_url)
		from people p
		join campaigns c on c.id = p.campaign_id
		where p.linkedin_url <> '' and p.linkedin_url like '%/in/%'
		  and c.user_id = (
		    select user_id from campaigns where id = $1::uuid
		  )
		  and c.user_id is not null`, campaignID)
}

func (s *Store) listWarmLeadLinkedInURLs(ctx context.Context, query string, campaignID string) (map[string]struct{}, error) {
	rows, err := s.pool.Query(ctx, query, campaignID)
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
	// Canonical /in/ URL only — drop broken / empty / company-page links.
	li := clay.NormalizeLinkedInProfileURL(sig.PersonLinkedInURL)
	if li == "" {
		return "", false, nil
	}
	// Final gate: never write UI labels as contacts ("Available Positions", etc.).
	if !signalstore.IsPlausibleWarmLead(name, sig.PersonTitle, li, "") {
		return "", false, nil
	}

	// Stable person_key across vanity renames (femi-i-XXX vs oluwafemi-…-XXX).
	idKey := clay.LinkedInIdentityKey(li)
	personKey := idKey
	if personKey == "" {
		personKey = sanitizeKey(li)
	}

	// Unique by identity key or exact LinkedIn URL within campaign.
	var existingID string
	qerr := s.pool.QueryRow(ctx, `
		select id::text from people
		where campaign_id = $1 and (
			person_key = $2
			or (linkedin_url <> '' and linkedin_url = $3)
		)
		limit 1`, sig.CampaignID, personKey, li).Scan(&existingID)
	if qerr == nil && existingID != "" {
		// Already have this person — prefer longer/canonical vanity URL.
		_, _ = s.pool.Exec(ctx, `
			update people set
				linkedin_url = case
					when length($2) > length(coalesce(linkedin_url, '')) then $2
					else linkedin_url
				end,
				person_key = $5,
				title = coalesce(nullif($3, ''), title),
				name = coalesce(nullif($4, ''), name)
			where id = $1::uuid`, existingID, li, strings.TrimSpace(sig.PersonTitle), name, personKey)
		return existingID, false, nil
	}
	if qerr != nil && !errors.Is(qerr, pgx.ErrNoRows) {
		return "", false, fmt.Errorf("store: warm lead exists check: %w", qerr)
	}
	isNew = true

	// Real employer only - never invent "Warm lead" stubs for self-employed people.
	coName := strings.TrimSpace(sig.CompanyName)
	if coName == "" || signalstore.IsFakeEmployer(coName) {
		coName = signalstore.ResolveEmployer(sig.PersonTitle, sig.CompanyName)
	}
	if coName == "" || signalstore.IsFakeEmployer(coName) {
		// Final gate: do not write contacts without a real company.
		return "", false, nil
	}
	nodeID := "warm_" + personKey
	// Global classification key (plat:/dom:/name:) — join to company_classification.
	classID := companyclass.ResolveID(sig.CompanyLinkedInURL, sig.CompanyDomain, coName)
	coLI := strings.TrimSpace(sig.CompanyLinkedInURL)
	coDomain := companyclass.NormalizeDomain(sig.CompanyDomain)
	var companyID string
	coAbout := strings.TrimSpace(sig.CompanyDescription)
	coInd := strings.TrimSpace(sig.CompanyIndustry)
	err = s.pool.QueryRow(ctx, `
		insert into companies (
			campaign_id, graph_node_id, source_key, name, website, linkedin_url,
			description, about, industry, class_company_id, status, confidence
		) values ($1, $2, $3, $4, $5, $6, $7, $7, $8, $9, 'qualified', 80)
		on conflict (campaign_id, graph_node_id) do update set
			name             = excluded.name,
			website          = case when excluded.website <> '' then excluded.website else companies.website end,
			linkedin_url     = case when excluded.linkedin_url <> '' then excluded.linkedin_url else companies.linkedin_url end,
			description      = case when excluded.description <> '' then excluded.description else companies.description end,
			about            = case when excluded.about <> '' then excluded.about else companies.about end,
			industry         = case when excluded.industry <> '' then excluded.industry else companies.industry end,
			class_company_id = case when excluded.class_company_id <> '' then excluded.class_company_id else companies.class_company_id end,
			status           = 'qualified'
		returning id`,
		sig.CampaignID, nodeID, nodeID, coName, coDomain, coLI, coAbout, coInd, classID,
	).Scan(&companyID)
	if err != nil {
		return "", false, fmt.Errorf("store: warm lead company: %w", err)
	}

	// Proof must be a clickable HTTP(S) link - never a bare keyword like "VP Sales".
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

	// signals jsonb: UI reads kind/label/url/why - url is always the clickable proof.
	// Profile photo: Clay field if present, else free unavatar from LinkedIn slug.
	photo := strings.TrimSpace(sig.PhotoURL)
	if photo == "" {
		photo = photoURLFromLinkedInProfile(li)
	}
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
	if photo != "" {
		entry["photo"] = photo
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
	if photo != "" {
		sigPayload[0]["photo"] = photo
	}
	sigJSON, _ := json.Marshal(sigPayload)

	sources := warmLeadSources(sig)
	// A real scored verdict (the Unipile engine's LLM fit score) always beats
	// the keyword heuristic; ScoreWarmLead is only the fallback when no
	// external score was supplied.
	score := ScoreWarmLead(sig.SignalKind, sig.PersonTitle, sig.CompanyName, snip, proofURL)
	reasons := []string{why}
	if sig.FitScore > 0 {
		score = sig.FitScore
		if len(sig.ScoreReasons) > 0 {
			reasons = sig.ScoreReasons
		}
	}
	err = s.pool.QueryRow(ctx, `
		insert into people (
			campaign_id, company_id, person_key, name, title, headline,
			linkedin_url, photo_url, confidence, confidence_reasons, reason_discovered,
			is_best_contact, status, sources, signals
		) values (
			$1, $2, $3, $4, $5, $6,
			$7, $8, $9, $10, $11,
			true, 'qualified', $12, $13::jsonb
		)
		on conflict (company_id, person_key) do update set
			name              = excluded.name,
			title             = excluded.title,
			headline          = excluded.headline,
			linkedin_url      = excluded.linkedin_url,
			photo_url         = case
				when excluded.photo_url <> '' then excluded.photo_url
				else people.photo_url
			end,
			confidence        = excluded.confidence,
			-- Refreshed alongside confidence: stale reasons next to a new score
			-- read as a contradiction in the Contacts UI.
			confidence_reasons = excluded.confidence_reasons,
			reason_discovered = excluded.reason_discovered,
			is_best_contact   = true,
			status            = 'qualified',
			sources           = excluded.sources,
			signals           = excluded.signals
		returning id`,
		sig.CampaignID, companyID, personKey, name, sig.PersonTitle, sig.PersonTitle,
		li, photo, score, reasons, reason,
		sources, string(sigJSON),
	).Scan(&personID)
	if err != nil {
		return "", false, fmt.Errorf("store: warm lead person: %w", err)
	}

	// Contact methods for the Contacts UI (LinkedIn + optional email from Clay).
	for _, c := range WarmLeadContactRows(li, strings.TrimSpace(sig.Email), sources) {
		_, _ = s.pool.Exec(ctx, `
			insert into person_contacts (person_id, type, value, status, confidence, sources)
			values ($1, $2, $3, $4, $5, $6)
			on conflict (person_id, type, value) do nothing`,
			personID, c.Type, c.Value, c.Status, c.Confidence, c.Sources,
		)
	}
	return personID, isNew, nil
}

// WarmLeadContactRow is one person_contacts insert (testable without DB).
type WarmLeadContactRow struct {
	Type       string
	Value      string
	Status     string
	Confidence int
	Sources    []string
}

// WarmLeadContactRows builds linkedin/email contact rows for warm leads.
// Email may be empty (pending enrichment); LinkedIn alone is still valid.
func WarmLeadContactRows(linkedinURL, email string, sources []string) []WarmLeadContactRow {
	if len(sources) == 0 {
		sources = []string{"intent_signal"}
	}
	var out []WarmLeadContactRow
	if li := strings.TrimSpace(linkedinURL); li != "" {
		out = append(out, WarmLeadContactRow{
			Type: "linkedin", Value: li, Status: "verified", Confidence: 90, Sources: sources,
		})
	}
	if em := strings.TrimSpace(email); em != "" {
		out = append(out, WarmLeadContactRow{
			Type: "email", Value: em, Status: "enriched", Confidence: 80, Sources: sources,
		})
	}
	return out
}

func warmLeadSources(sig signalstore.Signal) []string {
	base := []string{"intent_signal", sig.SignalKind}
	hasClay := false
	for _, t := range sig.SourceTags {
		t = strings.TrimSpace(t)
		if t == "" {
			continue
		}
		base = append(base, t)
		if strings.EqualFold(t, "clay") {
			hasClay = true
		}
	}
	if !hasClay && strings.TrimSpace(sig.Email) != "" {
		// Clay-enriched emails often arrive without explicit tags.
		base = append(base, "clay")
		hasClay = true
	}
	if !hasClay {
		base = append([]string{"voyager"}, base...)
	} else {
		// Prefer clay label first when present.
		base = append([]string{"clay"}, base...)
	}
	// Dedup while preserving order.
	seen := map[string]bool{}
	var out []string
	for _, s := range base {
		k := strings.ToLower(s)
		if seen[k] {
			continue
		}
		seen[k] = true
		out = append(out, s)
	}
	return out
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
	case signalstore.KindICPMatch:
		return "icp_match"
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
// Competitor engagers: only the short "Just engaged…" line - post URL is proof.
// Job-change: strategic window + ICP title.
func whyFound(kind, snippet, title string) string {
	k := strings.ToLower(strings.TrimSpace(kind))
	if k == signalstore.KindCompetitorEngagement {
		return signalstore.SignalLabel(signalstore.KindCompetitorEngagement)
	}
	if k == signalstore.KindJobChange {
		base := signalstore.SignalLabel(signalstore.KindJobChange)
		if t := strings.TrimSpace(title); t != "" {
			return base + " · ICP title: " + truncateRunes(t, 70)
		}
		return base
	}
	if k == signalstore.KindICPMatch {
		base := signalstore.SignalLabel(signalstore.KindICPMatch)
		if snip := strings.TrimSpace(snippet); snip != "" && !strings.EqualFold(snip, strings.TrimSpace(title)) {
			return base + " - " + truncateRunes(snip, 100)
		}
		if t := strings.TrimSpace(title); t != "" {
			return base + " · " + truncateRunes(t, 70)
		}
		return base
	}
	if k == signalstore.KindHiring {
		base := "Hiring for ICP title"
		if snip := strings.TrimSpace(snippet); snip != "" && !strings.EqualFold(snip, strings.TrimSpace(title)) {
			return base + " - " + truncateRunes(snip, 100)
		}
		if t := strings.TrimSpace(title); t != "" {
			return base + " · " + truncateRunes(t, 70)
		}
		return base
	}
	if k == signalstore.KindICPMatch {
		base := "Matches your ICP"
		if t := strings.TrimSpace(title); t != "" {
			return base + " · ICP title: " + truncateRunes(t, 70)
		}
		return base
	}
	if k == signalstore.KindPainPost {
		// Short why: they posted a problem we can solve (post URL is proof).
		base := signalstore.SignalLabel(signalstore.KindPainPost)
		if snip := strings.TrimSpace(snippet); snip != "" && !strings.EqualFold(snip, strings.TrimSpace(title)) {
			return base + " - " + truncateRunes(snip, 90)
		}
		return base
	}
	base := signalstore.SignalLabel(kind)
	snip := strings.TrimSpace(snippet)
	// Drop useless snippets that just echo the job title.
	if snip != "" && !strings.EqualFold(snip, strings.TrimSpace(title)) {
		return base + " - " + truncateRunes(snip, 100)
	}
	if t := strings.TrimSpace(title); t != "" {
		return base + " · title matches ICP (" + truncateRunes(t, 60) + ")"
	}
	return base
}

// WarmLeadConfidence is a thin kind-only base score (legacy callers / tests).
// Prefer ScoreWarmLead for real UI fire scores.
func WarmLeadConfidence(kind string) int {
	return ScoreWarmLead(kind, "", "", "", "")
}

// ScoreWarmLead computes a 0–100 fit score used as Contacts fire score.
// Varies by signal quality + title seniority + proof + ICP-ish title language
// so not every lead is 3🔥.
//
// Rough bands for the UI:
//
//	3 fires  ≥ 80  hot (strong job-change / hiring + senior ICP title)
//	2 fires  55–79 warm (solid fit, weaker trigger or mid-level title)
//	1 fire   < 55  cool (ICP-only / weak title)
func ScoreWarmLead(kind, title, company, snippet, proofURL string) int {
	kind = strings.ToLower(strings.TrimSpace(kind))
	title = strings.TrimSpace(title)
	company = strings.TrimSpace(company)
	snippet = strings.TrimSpace(snippet)
	proofURL = strings.TrimSpace(proofURL)
	lowTitle := strings.ToLower(title)
	lowSnip := strings.ToLower(snippet)
	lowProof := strings.ToLower(proofURL)

	// Base by buying-signal strength (intentionally spread across fire bands).
	score := 50
	switch kind {
	case signalstore.KindJobChange:
		score = 68 // recent seat change = real intent baseline
	case signalstore.KindHiring:
		score = 58 // company hiring for ICP role
	case signalstore.KindICPMatch:
		score = 42 // fit only, no timed trigger
	case signalstore.KindFunding:
		score = 55
	case signalstore.KindCompetitorEngagement, signalstore.KindPainPost:
		score = 52
	default:
		score = 40
	}

	// Seniority / decision-maker weight (ICP buyers). Big gap junior → exec.
	switch {
	case containsAnyFold(lowTitle, "chief revenue", "chief sales") ||
		strings.Contains(lowTitle, " cro") || strings.HasPrefix(lowTitle, "cro ") ||
		strings.Contains(lowTitle, "(cro)") || strings.HasSuffix(lowTitle, " cro") ||
		lowTitle == "cro" || strings.Contains(lowTitle, " cso") || lowTitle == "cso":
		score += 20
	case containsAnyFold(lowTitle, "vp ", "vice president", "svp", "evp"):
		score += 16
	case containsAnyFold(lowTitle, "head of sales", "head of revenue", "head of growth"):
		score += 14
	case containsAnyFold(lowTitle, "director"):
		score += 12
	case containsAnyFold(lowTitle, "sales manager", "revenue manager", "regional sales"):
		score += 6
	case containsAnyFold(lowTitle, "account executive", "enterprise sales", "strategic sales"):
		score += 4
	case containsAnyFold(lowTitle, "sdr", "bdr", "sales development", "sales operations", "sales ops"):
		score -= 2 // junior / enablement — useful but not 3🔥 alone
	case containsAnyFold(lowTitle, "business development"):
		score += 2
	case containsAnyFold(lowTitle, "sales", "revenue", "commercial"):
		score += 3
	default:
		if title != "" {
			score += 0
		} else {
			score -= 10
		}
	}

	// ICP-ish function words (don't double-count junior sales).
	if containsAnyFold(lowTitle, "sales", "revenue", "gtm", "go-to-market", "commercial", "partnerships") &&
		!containsAnyFold(lowTitle, "sdr", "bdr", "sales development", "sales operations", "sales ops") {
		score += 3
	}

	// Signal-specific quality.
	switch kind {
	case signalstore.KindJobChange:
		if containsAnyFold(lowSnip, "role since", "job change", "within", "current role") {
			score += 5
		}
		if containsAnyFold(lowTitle, "interim", "acting", "temp") {
			score -= 5
		}
		// Junior job-change stays warm (2🔥), not hot.
		if containsAnyFold(lowTitle, "sdr", "bdr", "sales development", "specialist", "coordinator", "associate") {
			if score > 76 {
				score = 76
			}
		}
	case signalstore.KindHiring:
		// Real job/post proof is much stronger than a bare profile.
		if isJobOrPostProof(lowProof) {
			score += 16
		} else if strings.HasPrefix(lowProof, "http") {
			score += 3 // profile-only
		}
		if containsAnyFold(lowSnip, "hiring:", "open \"", "open role", "hiring for") {
			score += 3
		}
	case signalstore.KindICPMatch:
		// Cap ICP-only so it never hits 3 fires (no timed buying trigger).
		if score > 70 {
			score = 70
		}
	}

	// Company present = slightly better (real employer).
	if company != "" && !signalstore.IsFakeEmployer(company) {
		score += 2
	} else {
		score -= 5
	}

	// Soft spread so identical bands aren't completely flat (stable, name-based).
	// ±2 points max.
	if title != "" {
		h := 0
		for _, r := range lowTitle {
			h = (h*31 + int(r)) % 5
		}
		score += h - 2
	}

	if score > 98 {
		score = 98
	}
	if score < 28 {
		score = 28
	}
	return score
}

func isJobOrPostProof(u string) bool {
	if u == "" || !strings.HasPrefix(u, "http") {
		return false
	}
	return strings.Contains(u, "/jobs/") ||
		strings.Contains(u, "job") ||
		strings.Contains(u, "/feed/update/") ||
		strings.Contains(u, "activity:") ||
		strings.Contains(u, "/posts/") ||
		strings.Contains(u, "careers")
}

func containsAnyFold(s string, parts ...string) bool {
	for _, p := range parts {
		if p != "" && strings.Contains(s, p) {
			return true
		}
	}
	return false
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

// photoURLFromLinkedInProfile builds a public avatar URL from LinkedIn /in/{slug}.
// UI cascades: this URL → ui-avatars monogram → initials (unavatar often 429s).
func photoURLFromLinkedInProfile(linkedinURL string) string {
	u := strings.TrimSpace(linkedinURL)
	if u == "" {
		return ""
	}
	u = strings.TrimSuffix(u, "/")
	low := strings.ToLower(u)
	i := strings.Index(low, "linkedin.com/in/")
	if i < 0 {
		return ""
	}
	rest := u[i+len("linkedin.com/in/"):]
	if j := strings.IndexAny(rest, "?#"); j >= 0 {
		rest = rest[:j]
	}
	rest = strings.Trim(rest, "/")
	if j := strings.Index(rest, "/"); j >= 0 {
		rest = rest[:j]
	}
	rest = strings.TrimSpace(rest)
	if rest == "" || strings.Contains(rest, " ") {
		return ""
	}
	// No fallback=false — that forces 404 when the resolver is blocked.
	return "https://unavatar.io/linkedin/" + rest
}
