package store

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/rakshityadav1868/ai-lead-generation/internal/campaign"
)

// UpsertCampaign persists a CampaignConfig and returns the campaign UUID. The
// engine's campaign_id (already a UUID) is used as the primary key so every
// stage can resolve the same campaign. businessProfileID may be empty.
func (s *Store) UpsertCampaign(ctx context.Context, cfg *campaign.CampaignConfig, businessProfileID string) (string, error) {
	id := cfg.CampaignID
	if !isUUID(id) {
		id = newUUID()
	}

	signals := make([]string, 0, len(cfg.BuyingSignals))
	for _, s := range cfg.BuyingSignals {
		signals = append(signals, string(s))
	}
	sizes := make([]string, 0, len(cfg.IdealCustomer.CompanySizes))
	for _, cs := range cfg.IdealCustomer.CompanySizes {
		sizes = append(sizes, string(cs))
	}
	filtersBytes, _ := json.Marshal(cfg.SearchFilters)
	filters := string(filtersBytes)
	if filters == "null" {
		filters = "{}"
	}
	exclusionsBytes, _ := json.Marshal(cfg.Exclusions)
	exclusions := string(exclusionsBytes)
	if exclusions == "null" {
		exclusions = "{}"
	}

	var profileID any
	if businessProfileID != "" {
		profileID = businessProfileID
	}

	name := cfg.Metadata.Name
	if name == "" {
		name = "Untitled Campaign"
	}

	_, err := s.pool.Exec(ctx, `
		insert into campaigns (
			id, business_profile_id, name, goal,
			industries, countries, company_sizes,
			decision_maker_roles, buying_signals,
			search_filters, exclusions,
			communication_style, reference_companies, custom_instructions
		) values ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14)
		on conflict (id) do update set
			business_profile_id  = coalesce(excluded.business_profile_id, campaigns.business_profile_id),
			name                 = excluded.name,
			goal                 = excluded.goal,
			industries           = excluded.industries,
			countries            = excluded.countries,
			company_sizes        = excluded.company_sizes,
			decision_maker_roles = excluded.decision_maker_roles,
			buying_signals       = excluded.buying_signals,
			search_filters       = excluded.search_filters,
			exclusions           = excluded.exclusions,
			communication_style  = excluded.communication_style,
			reference_companies  = excluded.reference_companies,
			custom_instructions  = excluded.custom_instructions`,
		id, profileID, name, string(cfg.Goal),
		textArray(cfg.IdealCustomer.Industries), textArray(cfg.IdealCustomer.Countries), sizes,
		textArray(cfg.DecisionMakerRoles), signals,
		filters, exclusions,
		string(cfg.CommunicationStyle), textArray(cfg.ReferenceCompanies), cfg.CustomInstructions,
	)
	if err != nil {
		return "", fmt.Errorf("store: upsert campaign: %w", err)
	}
	return id, nil
}

// EnsureCampaignFromFile loads campaign-config.json from path, upserts it, and
// returns the campaign UUID. This is how downstream engines (discovery,
// people, qualification, outreach) resolve the campaign they belong to.
func (s *Store) EnsureCampaignFromFile(ctx context.Context, path string) (string, error) {
	cfg, err := campaign.LoadFromFile(path)
	if err != nil {
		return "", fmt.Errorf("store: load campaign config %s: %w", path, err)
	}
	profileID, err := s.LatestBusinessProfileID(ctx)
	if err != nil {
		return "", err
	}
	return s.UpsertCampaign(ctx, cfg, profileID)
}
