package store

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/rakshityadav1868/ai-lead-generation/internal/business"
)

// UpsertBusinessProfile persists the Business Engine output, keyed by
// website_url, and returns the row's UUID. Re-analyzing the same website
// updates the existing record.
func (s *Store) UpsertBusinessProfile(ctx context.Context, p *business.BusinessProfile) (string, error) {
	rawBytes, err := json.Marshal(p)
	if err != nil {
		return "", fmt.Errorf("store: marshal business profile: %w", err)
	}
	raw := string(rawBytes)

	productsBytes, _ := json.Marshal(p.Products)
	products := string(productsBytes)
	if products == "null" {
		products = "[]"
	}
	featuresBytes, _ := json.Marshal(p.Features)
	features := string(featuresBytes)
	if features == "null" {
		features = "[]"
	}
	pricingBytes, _ := json.Marshal(p.Pricing)
	pricing := string(pricingBytes)
	if pricing == "null" {
		pricing = "[]"
	}
	customersBytes, _ := json.Marshal(p.TargetCustomers)
	customers := string(customersBytes)
	if customers == "null" {
		customers = "[]"
	}
	personasBytes, _ := json.Marshal(p.BuyerPersonas)
	personas := string(personasBytes)
	if personas == "null" {
		personas = "[]"
	}
	var businessModel any
	if p.BusinessModel != nil {
		bmBytes, _ := json.Marshal(p.BusinessModel)
		businessModel = string(bmBytes)
	}

	var id string
	err = s.pool.QueryRow(ctx, `
		insert into business_profiles (
			user_id, name, tagline, description, website_url,
			products, features, pricing, business_model,
			target_customers, buyer_personas,
			target_industries, target_company_sizes,
			pain_points, use_cases, keywords, raw
		) values (
			null, $1, $2, $3, $4,
			$5, $6, $7, $8,
			$9, $10,
			$11, $12,
			$13, $14, $15, $16
		)
		on conflict (user_id, website_url) do update set
			name                 = excluded.name,
			tagline              = excluded.tagline,
			description          = excluded.description,
			products             = excluded.products,
			features             = excluded.features,
			pricing              = excluded.pricing,
			business_model       = excluded.business_model,
			target_customers     = excluded.target_customers,
			buyer_personas       = excluded.buyer_personas,
			target_industries    = excluded.target_industries,
			target_company_sizes = excluded.target_company_sizes,
			pain_points          = excluded.pain_points,
			use_cases            = excluded.use_cases,
			keywords             = excluded.keywords,
			raw                  = excluded.raw
		returning id`,
		p.Name, p.Tagline, p.Description, p.WebsiteURL,
		products, features, pricing, businessModel,
		customers, personas,
		textArray(p.TargetIndustries), textArray(p.TargetCompanySizes),
		textArray(p.PainPoints), textArray(p.UseCases), textArray(p.Keywords),
		raw,
	).Scan(&id)
	if err != nil {
		return "", fmt.Errorf("store: upsert business profile: %w", err)
	}
	return id, nil
}

// LatestBusinessProfileID returns the most recently updated business profile's
// UUID, or "" when none exists.
func (s *Store) LatestBusinessProfileID(ctx context.Context) (string, error) {
	var id string
	err := s.pool.QueryRow(ctx,
		`select id from business_profiles order by updated_at desc limit 1`,
	).Scan(&id)
	if err != nil {
		if isNoRows(err) {
			return "", nil
		}
		return "", fmt.Errorf("store: latest business profile: %w", err)
	}
	return id, nil
}
