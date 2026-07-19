package store

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/companyclass"
)

// GetClassifications returns stored classifications for the given company IDs.
// Missing IDs are simply absent from the map.
func (s *Store) GetClassifications(ctx context.Context, companyIDs []string) (map[string]companyclass.Classification, error) {
	out := make(map[string]companyclass.Classification)
	if s == nil || s.pool == nil || len(companyIDs) == 0 {
		return out, nil
	}
	// Deduplicate for the query.
	seen := map[string]bool{}
	ids := make([]string, 0, len(companyIDs))
	for _, id := range companyIDs {
		id = strings.TrimSpace(id)
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		ids = append(ids, id)
	}
	if len(ids) == 0 {
		return out, nil
	}

	rows, err := s.pool.Query(ctx, `
		select company_id, sells_to_type, sells_to_industry, coalesce(sells_to_industry_other, ''),
		       buyer_market_size, buyer_org_size, sales_motion,
		       is_software, builds_own_data_tooling,
		       coalesce(product_category, 'other'), coalesce(product_category_confidence, 0),
		       confidence, reason,
		       model_version, classified_at
		from company_classification
		where company_id = any($1)`, ids)
	if err != nil {
		return nil, fmt.Errorf("store: get classifications: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var c companyclass.Classification
		var industries []string
		var classifiedAt time.Time
		if err := rows.Scan(
			&c.CompanyID, &c.SellsToType, &industries, &c.SellsToIndustryOther,
			&c.BuyerMarketSize, &c.BuyerOrgSize, &c.SalesMotion,
			&c.IsSoftware, &c.BuildsOwnDataTooling,
			&c.ProductCategory, &c.ProductCategoryConfidence,
			&c.Confidence, &c.Reason,
			&c.ModelVersion, &classifiedAt,
		); err != nil {
			return nil, fmt.Errorf("store: scan classification: %w", err)
		}
		c.SellsToIndustry = industries
		c.ClassifiedAt = classifiedAt
		out[c.CompanyID] = c
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: get classifications rows: %w", err)
	}
	return out, nil
}

// GetClassification returns one classification or (zero, false, nil) when missing.
func (s *Store) GetClassification(ctx context.Context, companyID string) (companyclass.Classification, bool, error) {
	m, err := s.GetClassifications(ctx, []string{companyID})
	if err != nil {
		return companyclass.Classification{}, false, err
	}
	c, ok := m[companyID]
	return c, ok, nil
}

// GetCompanyRegistryAbouts returns permanently stored About text (raw_description)
// for the given company_ids. Missing / empty rows are omitted.
// Used so repeat companies never re-scrape homepage About.
func (s *Store) GetCompanyRegistryAbouts(ctx context.Context, companyIDs []string) (map[string]string, error) {
	out := make(map[string]string)
	if s == nil || s.pool == nil || len(companyIDs) == 0 {
		return out, nil
	}
	seen := map[string]bool{}
	ids := make([]string, 0, len(companyIDs))
	for _, id := range companyIDs {
		id = strings.TrimSpace(id)
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		ids = append(ids, id)
	}
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := s.pool.Query(ctx, `
		select company_id, raw_description
		from company_registry
		where company_id = any($1)
		  and coalesce(raw_description, '') <> ''`, ids)
	if err != nil {
		return nil, fmt.Errorf("store: get company registry abouts: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var id, about string
		if err := rows.Scan(&id, &about); err != nil {
			return nil, fmt.Errorf("store: scan registry about: %w", err)
		}
		about = strings.TrimSpace(about)
		if companyclass.HasUsableAbout(about) {
			out[id] = about
		}
	}
	return out, rows.Err()
}

// SaveCompanyAbout permanently stores successful About text on company_registry
// (and process cache). Safe to call for every successful enrich.
func (s *Store) SaveCompanyAbout(ctx context.Context, companyID, name, domain, about string) error {
	companyID = strings.TrimSpace(companyID)
	about = strings.TrimSpace(about)
	if companyID == "" || !companyclass.HasUsableAbout(about) {
		return nil
	}
	companyclass.StoreCachedAbout(companyID, about)
	if s == nil || s.pool == nil {
		return nil
	}
	if name == "" {
		name = companyID
	}
	var domainPtr *string
	if d := strings.TrimSpace(domain); d != "" {
		domainPtr = &d
	}
	_, err := s.pool.Exec(ctx, `
		insert into company_registry (
			company_id, name, domain, source_url, raw_description,
			created_at, updated_at
		) values ($1, $2, $3, '', $4, now(), now())
		on conflict (company_id) do update set
			name = case when excluded.name <> '' then excluded.name else company_registry.name end,
			domain = coalesce(excluded.domain, company_registry.domain),
			raw_description = case
				when length(excluded.raw_description) > length(coalesce(company_registry.raw_description, ''))
				then excluded.raw_description
				when coalesce(company_registry.raw_description, '') = ''
				then excluded.raw_description
				else company_registry.raw_description
			end,
			updated_at = now()`,
		companyID, name, domainPtr, about,
	)
	if err != nil {
		return fmt.Errorf("store: save company about %s: %w", companyID, err)
	}
	return nil
}

// UpsertCompanyRegistry inserts or updates the global company identity row.
func (s *Store) UpsertCompanyRegistry(ctx context.Context, in companyclass.Input) error {
	if s == nil || s.pool == nil {
		return fmt.Errorf("store: nil pool")
	}
	id := strings.TrimSpace(in.CompanyID)
	if id == "" {
		return fmt.Errorf("store: company registry requires company_id")
	}
	name := strings.TrimSpace(in.Name)
	if name == "" {
		name = id
	}
	var domain *string
	if d := strings.TrimSpace(in.Domain); d != "" {
		domain = &d
	}
	var emp *string
	if e := strings.TrimSpace(in.EmployeeBand); e != "" {
		emp = &e
	}
	var hq *string
	if h := strings.TrimSpace(in.HQRegion); h != "" {
		hq = &h
	}

	_, err := s.pool.Exec(ctx, `
		insert into company_registry (
			company_id, name, domain, source_url, raw_description,
			employee_band, hq_region, created_at, updated_at
		) values ($1, $2, $3, $4, $5, $6, $7, now(), now())
		on conflict (company_id) do update set
			name            = case when excluded.name <> '' then excluded.name else company_registry.name end,
			domain          = coalesce(excluded.domain, company_registry.domain),
			source_url      = case when excluded.source_url <> '' then excluded.source_url else company_registry.source_url end,
			raw_description = case when excluded.raw_description <> '' then excluded.raw_description else company_registry.raw_description end,
			employee_band   = coalesce(excluded.employee_band, company_registry.employee_band),
			hq_region       = coalesce(excluded.hq_region, company_registry.hq_region),
			updated_at      = now()`,
		id, name, domain, strings.TrimSpace(in.SourceURL), strings.TrimSpace(in.Description),
		emp, hq,
	)
	if err != nil {
		return fmt.Errorf("store: upsert company registry %s: %w", id, err)
	}
	return nil
}

// UpsertCompanyClassification stores a buyer-side classification permanently.
// Registry row must exist (call UpsertCompanyRegistry first) — FK enforced.
func (s *Store) UpsertCompanyClassification(ctx context.Context, c companyclass.Classification) error {
	if s == nil || s.pool == nil {
		return fmt.Errorf("store: nil pool")
	}
	id := strings.TrimSpace(c.CompanyID)
	if id == "" {
		return fmt.Errorf("store: classification requires company_id")
	}
	c = companyclass.Sanitize(c)
	classifiedAt := c.ClassifiedAt
	if classifiedAt.IsZero() {
		classifiedAt = time.Now().UTC()
	}
	var other *string
	if o := strings.TrimSpace(c.SellsToIndustryOther); o != "" {
		other = &o
	}
	inds := c.SellsToIndustry
	if inds == nil {
		inds = []string{}
	}

	_, err := s.pool.Exec(ctx, `
		insert into company_classification (
			company_id, sells_to_type, sells_to_industry, sells_to_industry_other,
			buyer_market_size, buyer_org_size, sales_motion,
			is_software, builds_own_data_tooling,
			product_category, product_category_confidence,
			confidence, reason,
			model_version, classified_at
		) values ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15)
		on conflict (company_id) do update set
			sells_to_type               = excluded.sells_to_type,
			sells_to_industry           = excluded.sells_to_industry,
			sells_to_industry_other     = excluded.sells_to_industry_other,
			buyer_market_size           = excluded.buyer_market_size,
			buyer_org_size              = excluded.buyer_org_size,
			sales_motion                = excluded.sales_motion,
			is_software                 = excluded.is_software,
			builds_own_data_tooling     = excluded.builds_own_data_tooling,
			product_category            = excluded.product_category,
			product_category_confidence = excluded.product_category_confidence,
			confidence                  = excluded.confidence,
			reason                      = excluded.reason,
			model_version               = excluded.model_version,
			classified_at               = excluded.classified_at`,
		id, c.SellsToType, inds, other,
		c.BuyerMarketSize, c.BuyerOrgSize, c.SalesMotion,
		c.IsSoftware, c.BuildsOwnDataTooling,
		c.ProductCategory, c.ProductCategoryConfidence,
		c.Confidence, c.Reason,
		c.ModelVersion, classifiedAt,
	)
	if err != nil {
		// If FK missing, create a minimal registry stub then retry once.
		if isFKViolation(err) {
			_ = s.UpsertCompanyRegistry(ctx, companyclass.Input{CompanyID: id, Name: id})
			_, err = s.pool.Exec(ctx, `
				insert into company_classification (
					company_id, sells_to_type, sells_to_industry, sells_to_industry_other,
					buyer_market_size, buyer_org_size, sales_motion,
					is_software, builds_own_data_tooling,
					product_category, product_category_confidence,
					confidence, reason,
					model_version, classified_at
				) values ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15)
				on conflict (company_id) do update set
					sells_to_type               = excluded.sells_to_type,
					sells_to_industry           = excluded.sells_to_industry,
					sells_to_industry_other     = excluded.sells_to_industry_other,
					buyer_market_size           = excluded.buyer_market_size,
					buyer_org_size              = excluded.buyer_org_size,
					sales_motion                = excluded.sales_motion,
					is_software                 = excluded.is_software,
					builds_own_data_tooling     = excluded.builds_own_data_tooling,
					product_category            = excluded.product_category,
					product_category_confidence = excluded.product_category_confidence,
					confidence                  = excluded.confidence,
					reason                      = excluded.reason,
					model_version               = excluded.model_version,
					classified_at               = excluded.classified_at`,
				id, c.SellsToType, inds, other,
				c.BuyerMarketSize, c.BuyerOrgSize, c.SalesMotion,
				c.IsSoftware, c.BuildsOwnDataTooling,
				c.ProductCategory, c.ProductCategoryConfidence,
				c.Confidence, c.Reason,
				c.ModelVersion, classifiedAt,
			)
		}
		if err != nil {
			return fmt.Errorf("store: upsert classification %s: %w", id, err)
		}
	}
	return nil
}

// ListStaleClassifications returns company_ids older than before (for batch refresh jobs).
func (s *Store) ListStaleClassifications(ctx context.Context, before time.Time, limit int) ([]string, error) {
	if limit <= 0 {
		limit = 100
	}
	rows, err := s.pool.Query(ctx, `
		select company_id from company_classification
		where classified_at < $1
		order by classified_at asc
		limit $2`, before, limit)
	if err != nil {
		return nil, fmt.Errorf("store: list stale classifications: %w", err)
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

func isFKViolation(err error) bool {
	if err == nil {
		return false
	}
	// pgx wraps; string match is enough for stub-retry path.
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "foreign key") || strings.Contains(msg, "company_registry")
}

// Ensure companyclass.Registry is implemented by *Store at compile time.
var _ companyclass.Registry = (*Store)(nil)
