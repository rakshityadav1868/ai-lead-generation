package store

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/rakshityadav1868/ai-lead-generation/internal/graph"
)

// SaveDiscoveryGraph persists every candidate company in the Discovery
// knowledge graph — companies, their evidence, their buying signals — plus the
// graph-level metadata. Companies UPSERT on (campaign_id, graph_node_id) so
// incremental discovery runs refresh existing rows. Returns the number of
// companies persisted.
func (s *Store) SaveDiscoveryGraph(ctx context.Context, campaignID string, g *graph.KnowledgeGraph) (int, error) {
	if g == nil {
		return 0, nil
	}

	if err := s.saveGraphMetadata(ctx, campaignID, g); err != nil {
		return 0, err
	}

	count := 0
	for _, node := range g.Nodes {
		if node == nil || node.Type != graph.NodeTypeCandidateCompany {
			continue
		}
		if err := s.upsertCompanyNode(ctx, campaignID, g, node); err != nil {
			return count, err
		}
		count++
	}
	return count, nil
}

func (s *Store) saveGraphMetadata(ctx context.Context, campaignID string, g *graph.KnowledgeGraph) error {
	metaBytes, _ := json.Marshal(g.Metadata)
	meta := string(metaBytes)
	if meta == "null" {
		meta = "{}"
	}
	_, err := s.pool.Exec(ctx, `
		insert into discovery_graphs (
			campaign_id, root_url, website_url, graph_version, crawler_version,
			engine_version, model_name, prompt_version, language,
			node_count, relationship_count, metadata
		) values ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)
		on conflict (campaign_id) do update set
			root_url           = excluded.root_url,
			website_url        = excluded.website_url,
			graph_version      = excluded.graph_version,
			crawler_version    = excluded.crawler_version,
			engine_version     = excluded.engine_version,
			model_name         = excluded.model_name,
			prompt_version     = excluded.prompt_version,
			language           = excluded.language,
			node_count         = excluded.node_count,
			relationship_count = excluded.relationship_count,
			metadata           = excluded.metadata`,
		campaignID, g.Metadata.RootURL, g.Metadata.WebsiteURL, g.Metadata.GraphVersion,
		g.Metadata.CrawlerVersion, g.Metadata.EngineVersion, g.Metadata.ModelName,
		g.Metadata.PromptVersion, g.Metadata.Language,
		len(g.Nodes), len(g.Relationships), meta,
	)
	if err != nil {
		return fmt.Errorf("store: upsert discovery graph metadata: %w", err)
	}
	return nil
}

func (s *Store) upsertCompanyNode(ctx context.Context, campaignID string, g *graph.KnowledgeGraph, node *graph.Node) error {
	p := node.Properties
	name := node.CanonicalName
	if name == "" {
		name = prop(p, "name")
	}
	if name == "" {
		name = node.Value
	}

	description := prop(p, "description")
	if description == "" {
		description = prop(p, "about")
	}

	propsBytes, _ := json.Marshal(p)
	props := string(propsBytes)
	if props == "null" {
		props = "{}"
	}

	var companyID string
	err := s.pool.QueryRow(ctx, `
		insert into companies (
			campaign_id, graph_node_id, source_key, name, website, linkedin_url,
			description, about, industry, employee_count, headquarters, country,
			founded, company_type, business_model, specialities, technologies,
			products, services, confidence, source_count, properties, discovered_at
		) values (
			$1, $2, $3, $4, $5, $6,
			$7, $8, $9, $10, $11, $12,
			$13, $14, $15, $16, $17,
			$18, $19, $20, $21, $22, $23
		)
		on conflict (campaign_id, graph_node_id) do update set
			source_key     = excluded.source_key,
			name           = excluded.name,
			website        = excluded.website,
			linkedin_url   = excluded.linkedin_url,
			description    = excluded.description,
			about          = excluded.about,
			industry       = excluded.industry,
			employee_count = excluded.employee_count,
			headquarters   = excluded.headquarters,
			country        = excluded.country,
			founded        = excluded.founded,
			company_type   = excluded.company_type,
			business_model = excluded.business_model,
			specialities   = excluded.specialities,
			technologies   = excluded.technologies,
			products       = excluded.products,
			services       = excluded.services,
			confidence     = excluded.confidence,
			source_count   = excluded.source_count,
			properties     = excluded.properties
		returning id`,
		campaignID, node.ID, node.Value, name, prop(p, "website"), prop(p, "linkedin_url"),
		description, prop(p, "about"), prop(p, "industry"), prop(p, "employee_count"),
		prop(p, "headquarters"), countryFromHeadquarters(prop(p, "headquarters")),
		prop(p, "founded"), prop(p, "company_type"), prop(p, "business_model"),
		prop(p, "specialities"), splitList(prop(p, "technologies")),
		prop(p, "products"), prop(p, "services"), node.Confidence, node.SourceCount,
		props, node.CreatedAt,
	).Scan(&companyID)
	if err != nil {
		return fmt.Errorf("store: upsert company %s: %w", node.ID, err)
	}

	if err := s.replaceCompanySignals(ctx, companyID, node); err != nil {
		return err
	}
	return s.saveCompanyEvidence(ctx, companyID, g, node)
}

// replaceCompanySignals stores the buying signals attributed to a company.
func (s *Store) replaceCompanySignals(ctx context.Context, companyID string, node *graph.Node) error {
	signals := splitList(prop(node.Properties, "buying_signals"))
	generic := splitList(prop(node.Properties, "signals"))

	if _, err := s.pool.Exec(ctx,
		`delete from company_buying_signals where company_id = $1`, companyID); err != nil {
		return fmt.Errorf("store: clear company signals: %w", err)
	}

	insert := func(label, source string) error {
		if label == "" {
			return nil
		}
		_, err := s.pool.Exec(ctx, `
			insert into company_buying_signals (company_id, label, source)
			values ($1, $2, $3)
			on conflict (company_id, label) do nothing`,
			companyID, label, source)
		return err
	}
	for _, sig := range signals {
		if err := insert(sig, "buying_signal"); err != nil {
			return fmt.Errorf("store: insert buying signal: %w", err)
		}
	}
	for _, sig := range generic {
		if err := insert(sig, "signal"); err != nil {
			return fmt.Errorf("store: insert signal: %w", err)
		}
	}
	return nil
}

// saveCompanyEvidence persists both first-class evidence nodes (via
// EvidenceIDs) and inline legacy evidence entries.
func (s *Store) saveCompanyEvidence(ctx context.Context, companyID string, g *graph.KnowledgeGraph, node *graph.Node) error {
	upsert := func(key, pageURL, pageType, snippet, heading string, confidence int, raw string) error {
		_, err := s.pool.Exec(ctx, `
			insert into company_evidence (
				company_id, evidence_key, page_url, page_type, snippet,
				nearest_heading, confidence, raw
			) values ($1, $2, $3, $4, $5, $6, $7, $8)
			on conflict (company_id, evidence_key) do update set
				page_url        = excluded.page_url,
				page_type       = excluded.page_type,
				snippet         = excluded.snippet,
				nearest_heading = excluded.nearest_heading,
				confidence      = excluded.confidence,
				raw             = excluded.raw`,
			companyID, key, pageURL, pageType, snippet, heading, confidence, raw)
		if err != nil {
			return fmt.Errorf("store: upsert company evidence %s: %w", key, err)
		}
		return nil
	}

	for _, eid := range node.EvidenceIDs {
		ev, ok := g.Nodes[eid]
		if !ok || ev == nil {
			continue
		}
		rawBytes, _ := json.Marshal(ev)
		raw := string(rawBytes)
		p := ev.Properties
		if err := upsert(eid, prop(p, "page_url"), prop(p, "page_type"),
			firstNonEmpty(prop(p, "snippet"), ev.Value), prop(p, "nearest_heading"),
			ev.Confidence, raw); err != nil {
			return err
		}
	}

	for i, ev := range node.Evidence {
		rawBytes, _ := json.Marshal(ev)
		raw := string(rawBytes)
		key := fmt.Sprintf("%s#inline-%d", node.ID, i)
		if err := upsert(key, ev.PageURL, ev.PageType, ev.Snippet,
			ev.NearestHeading, ev.Confidence, raw); err != nil {
			return err
		}
	}
	return nil
}

// prop reads a property value, tolerating a nil map.
func prop(p map[string]string, key string) string {
	if p == nil {
		return ""
	}
	return strings.TrimSpace(p[key])
}

// splitList splits a "; " or ", " joined property string into trimmed items.
func splitList(v string) []string {
	if v == "" {
		return []string{}
	}
	sep := ";"
	if !strings.Contains(v, ";") {
		sep = ","
	}
	parts := strings.Split(v, sep)
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		if t := strings.TrimSpace(part); t != "" {
			out = append(out, t)
		}
	}
	return out
}

// countryFromHeadquarters best-effort extracts the trailing location segment
// ("San Francisco, California, United States" → "United States").
func countryFromHeadquarters(hq string) string {
	if hq == "" {
		return ""
	}
	parts := strings.Split(hq, ",")
	return strings.TrimSpace(parts[len(parts)-1])
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}
