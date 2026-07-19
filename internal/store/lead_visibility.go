package store

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/companyclass"
)

// LeadVisibilityState values for lead_visibility.state.
const (
	VisVisible    = "visible"
	VisAutoHidden = "auto_hidden"
	VisHidden     = "hidden"
	VisUnhidden   = "unhidden"
)

// LeadVisibility is one person row's hide/unhide state.
type LeadVisibility struct {
	PersonID string
	State    string
	Reason   string
	Rule     string
	Source   string
}

// GetCampaignClassificationICP returns the stored buyer-side filter + enabled flag.
// Empty filter + enabled=true still uses DefaultScoutFilter for auto-hide.
// Also loads campaigns.product_category for user-relative competitor/partner.
//
// Resilience: never hard-fail the visibility/competitor path on a missing optional
// column or a transient id-binding miss. Discovery already proved the campaign
// exists via GetCampaignConfig; a no-rows here used to skip competitor tagging
// entirely ("competitors_rejected=0 is unreliable").
func (s *Store) GetCampaignClassificationICP(ctx context.Context, campaignID string) (companyclass.ICPFilter, bool, error) {
	campaignID = strings.TrimSpace(campaignID)
	if campaignID == "" {
		return companyclass.DefaultScoutFilter(), true, nil
	}

	icp, enabled, ok := s.tryLoadClassificationICP(ctx, campaignID)
	if ok {
		return icp, enabled, nil
	}

	// Missing classification_* columns (migrations not applied on this DB)?
	// Best-effort ensure + one retry.
	if err := s.EnsureCampaignClassificationColumns(ctx); err == nil {
		if icp, enabled, ok = s.tryLoadClassificationICP(ctx, campaignID); ok {
			return icp, enabled, nil
		}
	}

	// Fallback: build filter from core campaign row (same id binding as GetCampaignConfig).
	// Soft-succeed so ApplyClassificationVisibility still tags competitors.
	return s.classificationICPFromCampaignFallback(ctx, campaignID)
}

// tryLoadClassificationICP attempts the primary lookup. ok=false means retry/fallback.
func (s *Store) tryLoadClassificationICP(ctx context.Context, campaignID string) (companyclass.ICPFilter, bool, bool) {
	var raw []byte
	var enabled bool
	var productCat string
	var industries []string
	// Match GetCampaignConfig binding style (id = $1, not $1::uuid) — same campaigns
	// row must resolve for discovery and for visibility.
	err := s.pool.QueryRow(ctx, `
		select coalesce(classification_icp, '{}'::jsonb),
		       coalesce(classification_filter_enabled, true),
		       coalesce(product_category, ''),
		       coalesce(industries, '{}')
		from campaigns where id = $1`, campaignID).Scan(&raw, &enabled, &productCat, &industries)
	if err != nil {
		return companyclass.ICPFilter{}, true, false
	}
	return finalizeClassificationICP(raw, enabled, productCat, industries), enabled, true
}

func finalizeClassificationICP(raw []byte, enabled bool, productCat string, industries []string) companyclass.ICPFilter {
	icp, err := companyclass.ICPFilterFromJSON(raw)
	if err != nil || companyclass.ICPFilterIsEmpty(icp) {
		// Empty / corrupt stored filter → DefaultScoutFilter when filtering is on.
		if enabled {
			icp = companyclass.DefaultScoutFilter()
		} else {
			icp = companyclass.ICPFilter{}
		}
	}
	icp.UserProductCategory = companyclass.NormalizeProductCategory(productCat)
	if icp.UserProductCategory == companyclass.CatOther {
		// Normalize maps empty → other; treat empty as unset.
		if strings.TrimSpace(productCat) == "" {
			icp.UserProductCategory = ""
		}
	}
	if len(icp.UserBuyerIndustries) == 0 && len(industries) > 0 {
		icp.UserBuyerIndustries = mapCampaignIndustries(industries)
	}
	return icp
}

// classificationICPFromCampaignFallback builds a usable ICP filter when the
// primary classification_icp query fails (no rows / missing columns). Uses the
// same campaign load path as discovery so competitor tagging still applies.
func (s *Store) classificationICPFromCampaignFallback(ctx context.Context, campaignID string) (companyclass.ICPFilter, bool, error) {
	// Prove campaign exists via the proven GetCampaignConfig path.
	cfg, _, err := s.GetCampaignConfig(ctx, campaignID)
	if err != nil {
		// Campaign truly missing — soft-default so visibility does not abort the job.
		// Callers log when Apply returns with defaults after a failed primary load.
		return companyclass.DefaultScoutFilter(), true, nil
	}

	enabled := true
	productCat := ""
	// product_category may exist even when classification_icp does not.
	_ = s.pool.QueryRow(ctx, `
		select coalesce(product_category, '') from campaigns where id = $1`,
		campaignID).Scan(&productCat)
	// If column missing or empty, try icp jsonb / qualification_preferences.
	if strings.TrimSpace(productCat) == "" {
		productCat = s.productCategoryFromCampaignJSON(ctx, campaignID)
	}

	icp := companyclass.DefaultScoutFilter()
	icp.UserProductCategory = companyclass.NormalizeProductCategory(productCat)
	if icp.UserProductCategory == companyclass.CatOther && strings.TrimSpace(productCat) == "" {
		icp.UserProductCategory = ""
	}
	if cfg != nil {
		icp.UserBuyerIndustries = mapCampaignIndustries(cfg.IdealCustomer.Industries)
	}
	return icp, enabled, nil
}

// productCategoryFromCampaignJSON reads product_category from icp or
// qualification_preferences when the dedicated column is empty.
func (s *Store) productCategoryFromCampaignJSON(ctx context.Context, campaignID string) string {
	var icpRaw, prefsRaw []byte
	err := s.pool.QueryRow(ctx, `
		select coalesce(icp, '{}'::jsonb),
		       coalesce(qualification_preferences, '{}'::jsonb)
		from campaigns where id = $1`, campaignID).Scan(&icpRaw, &prefsRaw)
	if err != nil {
		return ""
	}
	for _, raw := range [][]byte{icpRaw, prefsRaw} {
		if cat := extractProductCategoryJSON(raw); cat != "" {
			return cat
		}
	}
	return ""
}

func extractProductCategoryJSON(raw []byte) string {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 || string(raw) == "{}" || string(raw) == "null" {
		return ""
	}
	// Double-encoded jsonb string (historical bug).
	if raw[0] == '"' {
		var s string
		if err := json.Unmarshal(raw, &s); err == nil {
			raw = []byte(s)
		}
	}
	var draft struct {
		ProductCategory string `json:"product_category"`
	}
	if err := json.Unmarshal(raw, &draft); err != nil {
		return ""
	}
	return strings.TrimSpace(draft.ProductCategory)
}

// EnsureCampaignClassificationColumns applies the classification filter columns
// when migrations were not run on this database (common on shared Supabase).
func (s *Store) EnsureCampaignClassificationColumns(ctx context.Context) error {
	if s == nil || s.pool == nil {
		return fmt.Errorf("store: nil pool")
	}
	_, err := s.pool.Exec(ctx, `
		alter table campaigns
		  add column if not exists classification_icp jsonb not null default '{}'::jsonb;
		alter table campaigns
		  add column if not exists classification_filter_enabled boolean not null default true;
		alter table campaigns
		  add column if not exists product_category text not null default ''`)
	if err != nil {
		return fmt.Errorf("store: ensure classification columns: %w", err)
	}
	return nil
}

func mapCampaignIndustries(labels []string) []string {
	// For relation matrix: map Clay ICP industries that describe *who we sell to*
	// as software GTM buyers. Do NOT map bare "Financial Services" → finance_banking
	// (that made every bank software co a Partner for lead-gen users).
	var out []string
	seen := map[string]bool{}
	for _, lab := range labels {
		low := strings.ToLower(strings.TrimSpace(lab))
		var v string
		switch {
		case strings.Contains(low, "software") || strings.Contains(low, "saas") ||
			strings.Contains(low, "it service") || strings.Contains(low, "technology"):
			v = "software_tech"
		case strings.Contains(low, "professional service") || strings.Contains(low, "agency"):
			v = "agencies_services"
		case strings.Contains(low, "smb") || strings.Contains(low, "mid market") ||
			strings.Contains(low, "enterprise"):
			v = "enterprise"
		default:
			continue
		}
		if !seen[v] {
			seen[v] = true
			out = append(out, v)
		}
	}
	return out
}

// SetCampaignProductCategory stores the user's product category (onboarding).
func (s *Store) SetCampaignProductCategory(ctx context.Context, campaignID, category string) error {
	cat := companyclass.NormalizeProductCategory(category)
	if strings.TrimSpace(category) == "" {
		cat = ""
	}
	_, err := s.pool.Exec(ctx, `
		update campaigns set product_category = $2, updated_at = now()
		where id = $1::uuid`, campaignID, cat)
	if err != nil {
		return fmt.Errorf("store: set product category: %w", err)
	}
	return nil
}

// RecordProductCategoryCorrection stores a user correction for competitor/partner.
// When 3+ distinct users mark the same class_company_id as competitor with the
// same category, we raise product_category_confidence (learning signal).
func (s *Store) RecordProductCategoryCorrection(
	ctx context.Context,
	userID, campaignID, personID, classCompanyID, systemCategory, systemRelation, userLabel string,
) error {
	userLabel = strings.ToLower(strings.TrimSpace(userLabel))
	if userLabel != "competitor" && userLabel != "not_competitor" && userLabel != "partner" {
		return fmt.Errorf("store: invalid correction label %q", userLabel)
	}
	var uid any
	if strings.TrimSpace(userID) != "" {
		uid = userID
	}
	var pid any
	if strings.TrimSpace(personID) != "" {
		pid = personID
	}
	_, err := s.pool.Exec(ctx, `
		insert into product_category_corrections (
			user_id, campaign_id, person_id, class_company_id,
			system_category, system_relation, user_label, created_at
		) values ($1, $2::uuid, $3, $4, $5, $6, $7, now())`,
		uid, campaignID, pid, classCompanyID, systemCategory, systemRelation, userLabel,
	)
	if err != nil {
		return fmt.Errorf("store: record product category correction: %w", err)
	}
	// Learn: 3+ users say competitor → ensure category matches user's if we know it.
	if userLabel == "competitor" && classCompanyID != "" {
		var n int
		_ = s.pool.QueryRow(ctx, `
			select count(distinct user_id)::int from product_category_corrections
			where class_company_id = $1 and user_label = 'competitor'`, classCompanyID).Scan(&n)
		if n >= 3 {
			// Bump category confidence — do not invent category from corrections alone.
			_, _ = s.pool.Exec(ctx, `
				update company_classification
				set product_category_confidence = greatest(product_category_confidence, 0.85)
				where company_id = $1 and product_category <> '' and product_category <> 'other'`,
				classCompanyID)
		}
	}
	if userLabel == "not_competitor" && classCompanyID != "" {
		var n int
		_ = s.pool.QueryRow(ctx, `
			select count(distinct user_id)::int from product_category_corrections
			where class_company_id = $1 and user_label = 'not_competitor'`, classCompanyID).Scan(&n)
		if n >= 3 {
			// Soften over-confident competitor-prone category.
			_, _ = s.pool.Exec(ctx, `
				update company_classification
				set product_category_confidence = least(product_category_confidence, 0.45)
				where company_id = $1`, classCompanyID)
		}
	}
	return nil
}

// SetCampaignClassificationICP persists buyer-side filter and enabled flag.
func (s *Store) SetCampaignClassificationICP(ctx context.Context, campaignID string, icp companyclass.ICPFilter, enabled bool) error {
	b, err := json.Marshal(icp)
	if err != nil {
		return err
	}
	_, err = s.pool.Exec(ctx, `
		update campaigns set
			classification_icp = $2::jsonb,
			classification_filter_enabled = $3,
			updated_at = now()
		where id = $1::uuid`, campaignID, string(b), enabled)
	if err != nil {
		return fmt.Errorf("store: set classification icp: %w", err)
	}
	return nil
}

// ApplyClassificationVisibility re-evaluates Match for all campaign people with
// a class_company_id and writes auto_hidden / clears stale auto_hidden.
// Also stamps competitor/partner flag reasons (never deletes; never hides competitors
// — flag only) so UI badges still apply when clay gate CompetitorURLs are empty.
// Respects user unhidden/hidden overrides. Phase 3 filter path.
func (s *Store) ApplyClassificationVisibility(ctx context.Context, campaignID string) (hidden int, surfaced int, err error) {
	campaignID = strings.TrimSpace(campaignID)
	if campaignID == "" {
		return 0, 0, nil
	}
	icp, enabled, err := s.GetCampaignClassificationICP(ctx, campaignID)
	if err != nil {
		// Soft degrade: still run with defaults so competitor relation flags apply.
		icp = companyclass.DefaultScoutFilter()
		enabled = true
		err = nil
	}
	// Best-effort: fill class_company_id on stubs that only have name/domain.
	_, _ = s.pool.Exec(ctx, `
		update companies set class_company_id = case
			when linkedin_url is not null and linkedin_url ilike '%linkedin.com/company/%' then
				'plat:' || lower(split_part(regexp_replace(linkedin_url, '.*/company/', ''), '/', 1))
			when website is not null and website <> '' then
				'dom:' || lower(regexp_replace(regexp_replace(website, '^https?://(www\.)?', ''), '/.*$', ''))
			when name is not null and name <> '' then
				'name:' || lower(trim(both from regexp_replace(name, '[^a-zA-Z0-9]+', ' ', 'g')))
			else class_company_id
		end
		where campaign_id = $1::uuid
		  and (class_company_id is null or class_company_id = '')`, campaignID)

	if !enabled {
		// Filtering off: clear system auto_hidden only (keep user overrides).
		_, _ = s.pool.Exec(ctx, `
			delete from lead_visibility
			where campaign_id = $1::uuid and state = $2 and source = 'system'`,
			campaignID, VisAutoHidden)
		return 0, 0, nil
	}

	rows, err := s.pool.Query(ctx, `
		select p.id::text, coalesce(c.class_company_id, ''),
		       coalesce(lv.state, ''), coalesce(lv.source, '')
		from people p
		join companies c on c.id = p.company_id
		left join lead_visibility lv on lv.person_id = p.id and lv.campaign_id = p.campaign_id
		where p.campaign_id = $1::uuid
		  and coalesce(p.status, '') <> 'removed'
		  and c.class_company_id is not null and c.class_company_id <> ''`,
		campaignID)
	if err != nil {
		return 0, 0, fmt.Errorf("store: list people for visibility: %w", err)
	}
	defer rows.Close()

	type row struct {
		personID, classID, visState, visSource string
	}
	var list []row
	classIDs := map[string]bool{}
	for rows.Next() {
		var r row
		if err := rows.Scan(&r.personID, &r.classID, &r.visState, &r.visSource); err != nil {
			return 0, 0, err
		}
		list = append(list, r)
		classIDs[r.classID] = true
	}
	if err := rows.Err(); err != nil {
		return 0, 0, err
	}
	if len(list) == 0 {
		return 0, 0, nil
	}

	ids := make([]string, 0, len(classIDs))
	for id := range classIDs {
		ids = append(ids, id)
	}
	classes, err := s.GetClassifications(ctx, ids)
	if err != nil {
		return 0, 0, err
	}

	for _, r := range list {
		// User overrides win.
		if r.visState == VisUnhidden || r.visState == VisHidden {
			if r.visState == VisUnhidden {
				surfaced++
			} else {
				hidden++
			}
			continue
		}
		cl, ok := classes[r.classID]
		if !ok || cl.CompanyID == "" {
			// Unclassified: surface + do not auto-hide (permissive).
			if r.visState == VisAutoHidden {
				_ = s.upsertLeadVisibility(ctx, campaignID, r.personID, VisVisible, "", "", "system")
			}
			surfaced++
			continue
		}
		m := companyclass.Match(cl, icp)
		if !m.Surface {
			if err := s.upsertLeadVisibility(ctx, campaignID, r.personID, VisAutoHidden, m.Reason, m.Rule, "system"); err != nil {
				return hidden, surfaced, err
			}
			hidden++
			continue
		}
		// Surface: clear auto_hidden; keep flag rules (competitor/partner) on the row
		// so UI badges work even when clay CompetitorURLs list is empty.
		reason, rule := m.Reason, m.Rule
		if m.Relation == companyclass.RelationCompetitor {
			reason = companyclass.RelationLabel(m.Relation)
			rule = "competitor"
		} else if m.Relation == companyclass.RelationPartner {
			reason = companyclass.RelationLabel(m.Relation)
			rule = "partner"
		}
		if r.visState == VisAutoHidden || rule == "competitor" || rule == "partner" || r.visState == "" {
			_ = s.upsertLeadVisibility(ctx, campaignID, r.personID, VisVisible, reason, rule, "system")
		}
		surfaced++
	}
	return hidden, surfaced, nil
}

func (s *Store) upsertLeadVisibility(ctx context.Context, campaignID, personID, state, reason, rule, source string) error {
	_, err := s.pool.Exec(ctx, `
		insert into lead_visibility (campaign_id, person_id, state, reason, rule, source, created_at, updated_at)
		values ($1::uuid, $2::uuid, $3, $4, $5, $6, now(), now())
		on conflict (campaign_id, person_id) do update set
			state      = excluded.state,
			reason     = excluded.reason,
			rule       = excluded.rule,
			source     = excluded.source,
			updated_at = now()`,
		campaignID, personID, state, reason, rule, source,
	)
	if err != nil {
		return fmt.Errorf("store: upsert lead visibility: %w", err)
	}
	return nil
}

// UnhideLead marks a person as user-unhidden and records a Phase 4 override event.
func (s *Store) UnhideLead(ctx context.Context, userID, campaignID, personID string) error {
	var classID, reason, rule string
	_ = s.pool.QueryRow(ctx, `
		select coalesce(c.class_company_id, ''), coalesce(lv.reason, ''), coalesce(lv.rule, '')
		from people p
		join companies c on c.id = p.company_id
		left join lead_visibility lv on lv.person_id = p.id and lv.campaign_id = p.campaign_id
		where p.id = $1::uuid and p.campaign_id = $2::uuid`,
		personID, campaignID,
	).Scan(&classID, &reason, &rule)

	if err := s.upsertLeadVisibility(ctx, campaignID, personID, VisUnhidden, reason, rule, "user"); err != nil {
		return err
	}
	return s.recordOverride(ctx, userID, campaignID, personID, classID, rule, reason, "unhide")
}

// HideLead marks a person as user-hidden (manual reject).
func (s *Store) HideLead(ctx context.Context, userID, campaignID, personID, reason string) error {
	if strings.TrimSpace(reason) == "" {
		reason = "manually hidden by user"
	}
	var classID string
	_ = s.pool.QueryRow(ctx, `
		select coalesce(c.class_company_id, '') from people p
		join companies c on c.id = p.company_id
		where p.id = $1::uuid and p.campaign_id = $2::uuid`,
		personID, campaignID,
	).Scan(&classID)

	if err := s.upsertLeadVisibility(ctx, campaignID, personID, VisHidden, reason, "user_hide", "user"); err != nil {
		return err
	}
	return s.recordOverride(ctx, userID, campaignID, personID, classID, "user_hide", reason, "force_hide")
}

func (s *Store) recordOverride(ctx context.Context, userID, campaignID, personID, classID, rule, reason, action string) error {
	var classJSON []byte
	if classID != "" {
		if cl, ok, _ := s.GetClassification(ctx, classID); ok {
			classJSON, _ = json.Marshal(cl)
		}
	}
	var uid any
	if strings.TrimSpace(userID) != "" {
		uid = userID
	}
	_, err := s.pool.Exec(ctx, `
		insert into classification_override_events (
			user_id, campaign_id, person_id, class_company_id,
			match_rule, match_reason, action, classification, created_at
		) values ($1, $2::uuid, $3::uuid, $4, $5, $6, $7, $8::jsonb, now())`,
		uid, campaignID, personID, classID, rule, reason, action, nullableJSON(classJSON),
	)
	if err != nil {
		return fmt.Errorf("store: record override: %w", err)
	}
	return nil
}

func nullableJSON(b []byte) any {
	if len(b) == 0 {
		return nil
	}
	return string(b)
}

// HideSummary aggregates auto-hidden + user-hidden reasons for UI banner.
type HideSummary struct {
	Total  int            `json:"total"`
	ByRule map[string]int `json:"by_rule"`
	// Human lines e.g. "8 sell to government"
	Lines []string `json:"lines"`
}

// GetHideSummary returns counts of hidden leads for a campaign.
func (s *Store) GetHideSummary(ctx context.Context, campaignID string) (HideSummary, error) {
	out := HideSummary{ByRule: map[string]int{}}
	rows, err := s.pool.Query(ctx, `
		select coalesce(nullif(rule, ''), 'unknown'), count(*)::int
		from lead_visibility
		where campaign_id = $1::uuid
		  and state in ('auto_hidden', 'hidden')
		group by 1
		order by 2 desc`, campaignID)
	if err != nil {
		return out, fmt.Errorf("store: hide summary: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var rule string
		var n int
		if err := rows.Scan(&rule, &n); err != nil {
			return out, err
		}
		out.ByRule[rule] = n
		out.Total += n
		out.Lines = append(out.Lines, fmt.Sprintf("%d  %s", n, humanRule(rule)))
	}
	return out, rows.Err()
}

func humanRule(rule string) string {
	switch rule {
	case "sells_to_type":
		return "sell to a type outside your ICP"
	case "sells_to_industry":
		return "sell outside your target verticals"
	case "buyer_market_size", "buyer_market_size_verify":
		return "small addressable market — likely named-account sales"
	case "sales_motion":
		return "buy via excluded sales motion"
	case "builds_own_data_tooling":
		return "operate their own data infrastructure"
	case "low_confidence":
		return "low confidence classification"
	case "user_hide":
		return "manually hidden"
	default:
		if rule == "" {
			return "filtered"
		}
		return rule
	}
}

// PersonClassificationMeta returns class_company_id + product category + relation
// context for a person (used by correction API).
func (s *Store) PersonClassificationMeta(ctx context.Context, campaignID, personID string) (classID, productCat, relation string, err error) {
	var sells []string
	err = s.pool.QueryRow(ctx, `
		select coalesce(c.class_company_id, ''),
		       coalesce(cc.product_category, ''),
		       coalesce(cc.sells_to_industry, '{}')
		from people p
		join companies c on c.id = p.company_id
		left join company_classification cc on cc.company_id = c.class_company_id
		where p.id = $1::uuid and p.campaign_id = $2::uuid`,
		personID, campaignID,
	).Scan(&classID, &productCat, &sells)
	if err != nil {
		return "", "", "", fmt.Errorf("store: person classification meta: %w", err)
	}
	icp, _, _ := s.GetCampaignClassificationICP(ctx, campaignID)
	cl := companyclass.Classification{
		ProductCategory: productCat,
		SellsToIndustry: sells,
	}
	relation = companyclass.RelationOf(cl, icp.UserProductCategory, icp.UserBuyerIndustries)
	return classID, productCat, relation, nil
}

// ClassificationInputsForCampaign builds classify inputs from campaign companies
// (name/domain/about/industry) so reclassify can run without a Clay batch.
func (s *Store) ClassificationInputsForCampaign(ctx context.Context, campaignID string) ([]companyclass.Input, error) {
	rows, err := s.pool.Query(ctx, `
		select distinct on (coalesce(nullif(c.class_company_id,''), c.id::text))
			coalesce(nullif(c.class_company_id,''), ''),
			coalesce(c.name, ''),
			coalesce(c.website, ''),
			coalesce(c.linkedin_url, ''),
			coalesce(
				nullif(c.about,''),
				nullif(c.description,''),
				nullif(cr.raw_description,''),
				''
			),
			coalesce(c.industry, ''),
			coalesce(c.employee_count, ''),
			coalesce(c.country, '')
		from companies c
		left join company_registry cr
		  on cr.company_id = nullif(c.class_company_id, '')
		where c.campaign_id = $1::uuid
		  and coalesce(c.status, '') <> 'not_a_fit'
		order by coalesce(nullif(c.class_company_id,''), c.id::text), c.updated_at desc nulls last`,
		campaignID)
	if err != nil {
		return nil, fmt.Errorf("store: classification inputs: %w", err)
	}
	defer rows.Close()
	var out []companyclass.Input
	for rows.Next() {
		var classID, name, website, li, about, industry, emp, country string
		if err := rows.Scan(&classID, &name, &website, &li, &about, &industry, &emp, &country); err != nil {
			return nil, err
		}
		if classID == "" {
			classID = companyclass.ResolveID(li, website, name)
		}
		if classID == "" {
			continue
		}
		band := companyclass.EmployeeBandFromLabel(emp)
		out = append(out, companyclass.Input{
			CompanyID:    classID,
			Name:         name,
			Domain:       companyclass.NormalizeDomain(website),
			SourceURL:    li,
			Description:  about,
			Industry:     industry,
			EmployeeBand: band,
			HQRegion:     country,
		})
	}
	return out, rows.Err()
}

// InvalidateDomainGuessClassifications deletes junk classifications so reclassify runs.
// Also clears rows missing product_category so category backfill can run.
func (s *Store) InvalidateDomainGuessClassifications(ctx context.Context, campaignID string) error {
	_, err := s.pool.Exec(ctx, `
		delete from company_classification cc
		using companies c
		where c.campaign_id = $1::uuid
		  and c.class_company_id = cc.company_id
		  and (
		    cc.confidence < 0.5
		    or cc.product_category is null
		    or cc.product_category = ''
		    or cc.product_category = 'other'
		    or coalesce(cc.product_category_confidence, 0) < 0.4
		    or cc.reason ilike '%domain%'
		    or cc.reason ilike '%likely b2b%'
		    or cc.reason ilike '%missing company about%'
		    or cc.reason ilike '%assume b2b%'
		    or cc.reason ilike '%name suggests%'
		  )`, campaignID)
	if err != nil {
		return fmt.Errorf("store: invalidate domain-guess classifications: %w", err)
	}
	return nil
}

// LearnFromOverrides relaxes campaign ICP filter when a rule is unhidden often.
// Threshold: >= minUnhides unhide events for the same rule in the last window.
// Returns true if the filter was modified.
func (s *Store) LearnFromOverrides(ctx context.Context, campaignID string, minUnhides int) (bool, error) {
	if minUnhides <= 0 {
		minUnhides = 3
	}
	since := time.Now().UTC().Add(-30 * 24 * time.Hour)
	rows, err := s.pool.Query(ctx, `
		select match_rule, count(*)::int
		from classification_override_events
		where campaign_id = $1::uuid
		  and action = 'unhide'
		  and created_at >= $2
		  and match_rule <> '' and match_rule <> 'user_hide'
		group by match_rule
		having count(*) >= $3`, campaignID, since, minUnhides)
	if err != nil {
		return false, fmt.Errorf("store: learn overrides: %w", err)
	}
	defer rows.Close()
	var hotRules []string
	for rows.Next() {
		var rule string
		var n int
		if err := rows.Scan(&rule, &n); err != nil {
			return false, err
		}
		hotRules = append(hotRules, rule)
	}
	if len(hotRules) == 0 {
		return false, nil
	}

	icp, enabled, err := s.GetCampaignClassificationICP(ctx, campaignID)
	if err != nil {
		return false, err
	}
	changed := false
	for _, rule := range hotRules {
		if companyclass.RelaxICPFilter(&icp, rule) {
			changed = true
		}
	}
	if !changed {
		return false, nil
	}
	if err := s.SetCampaignClassificationICP(ctx, campaignID, icp, enabled); err != nil {
		return false, err
	}
	// Re-apply visibility with relaxed filter.
	_, _, _ = s.ApplyClassificationVisibility(ctx, campaignID)
	return true, nil
}
