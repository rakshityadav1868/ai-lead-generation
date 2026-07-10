package store

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/qualification"
)

// QualifiedLead pairs a qualification result with the company identity it was
// scored for. The identity comes from the merged LeadInput (the JSON artifact
// alone does not carry it), so the database row always has a real company FK.
type QualifiedLead struct {
	Company qualification.CompanySummary
	Result  *qualification.LeadResult
}

// SaveQualifiedLeads persists qualification decisions, links each to its
// company and best contact, and rolls the decision back onto the company row
// (status + qualification_status). Upserts on (campaign_id, company_id).
func (s *Store) SaveQualifiedLeads(ctx context.Context, campaignID string, leads []QualifiedLead) (int, error) {
	count := 0
	for _, lead := range leads {
		if lead.Result == nil {
			continue
		}
		if err := s.saveQualifiedLead(ctx, campaignID, lead); err != nil {
			return count, err
		}
		count++
	}
	return count, nil
}

func (s *Store) saveQualifiedLead(ctx context.Context, campaignID string, lead QualifiedLead) error {
	companyID, err := s.resolveQualifiedCompany(ctx, campaignID, lead.Company)
	if err != nil {
		return err
	}

	res := lead.Result
	decision := ""
	confidence := 0
	qualificationScore := 0
	var buyingSignals, negativeSignals, matched, failed, missing []string
	reasoning := res.Reasoning
	needsReview := false
	if res.Company != nil {
		decision = string(res.Company.Decision)
		confidence = res.Company.Confidence
		qualificationScore = res.Company.QualificationScore
		buyingSignals = res.Company.BuyingSignals
		negativeSignals = res.Company.NegativeSignals
		matched = res.Company.MatchedDimensions
		failed = res.Company.FailedDimensions
		missing = res.Company.MissingDimensions
		needsReview = res.Company.NeedsHumanReview
		if reasoning == "" {
			reasoning = res.Company.Reasoning
		}
	}

	var riskFactors, missingInfo []string
	var explanation any
	if res.Explanation != nil {
		riskFactors = res.Explanation.RiskFactors
		missingInfo = res.Explanation.MissingInformation
		exBytes, _ := json.Marshal(res.Explanation)
		explanation = string(exBytes)
	}

	var bestContactID any
	if res.BestContact != nil && res.BestContact.Name != "" {
		if id := s.findPersonByName(ctx, companyID, res.BestContact.Name); id != "" {
			bestContactID = id
			if _, err := s.pool.Exec(ctx, `
				update people set is_best_contact = (id = $1)
				where company_id = $2`, id, companyID); err != nil {
				return fmt.Errorf("store: mark best contact: %w", err)
			}
		}
	}

	rawBytes, _ := json.Marshal(res)
	raw := string(rawBytes)

	_, err = s.pool.Exec(ctx, `
		insert into qualifications (
			campaign_id, company_id, best_contact_id, decision, confidence,
			company_score, people_score, overall_score, qualification_score,
			decision_maker_quality, buying_signals, negative_signals,
			matched_dimensions, failed_dimensions, missing_dimensions,
			risk_factors, missing_information,
			reasoning, outreach_context, ai_summary, explanation,
			needs_human_review, decided_at, raw
		) values (
			$1, $2, $3, $4, $5,
			$6, $7, $8, $9,
			$10, $11, $12,
			$13, $14, $15,
			$16, $17,
			$18, $19, $20, $21,
			$22, now(), $23
		)
		on conflict (campaign_id, company_id) do update set
			best_contact_id        = excluded.best_contact_id,
			decision               = excluded.decision,
			confidence             = excluded.confidence,
			company_score          = excluded.company_score,
			people_score           = excluded.people_score,
			overall_score          = excluded.overall_score,
			qualification_score    = excluded.qualification_score,
			decision_maker_quality = excluded.decision_maker_quality,
			buying_signals         = excluded.buying_signals,
			negative_signals       = excluded.negative_signals,
			matched_dimensions     = excluded.matched_dimensions,
			failed_dimensions      = excluded.failed_dimensions,
			missing_dimensions     = excluded.missing_dimensions,
			risk_factors           = excluded.risk_factors,
			missing_information    = excluded.missing_information,
			reasoning              = excluded.reasoning,
			outreach_context       = excluded.outreach_context,
			ai_summary             = excluded.ai_summary,
			explanation            = excluded.explanation,
			needs_human_review     = excluded.needs_human_review,
			decided_at             = excluded.decided_at,
			raw                    = excluded.raw`,
		campaignID, companyID, bestContactID, decision, confidence,
		res.CompanyScore, res.PeopleScore, res.OverallScore, qualificationScore,
		res.DecisionMakerQuality, textArray(buyingSignals), textArray(negativeSignals),
		textArray(matched), textArray(failed), textArray(missing),
		textArray(riskFactors), textArray(missingInfo),
		reasoning, res.OutreachContext, res.AISummary, explanation,
		needsReview, raw,
	)
	if err != nil {
		return fmt.Errorf("store: upsert qualification for company %s: %w", companyID, err)
	}

	status, qualStatus := statusFromDecision(decision)
	if _, err := s.pool.Exec(ctx, `
		update companies set status = $1, qualification_status = $2 where id = $3`,
		status, qualStatus, companyID); err != nil {
		return fmt.Errorf("store: update company qualification status: %w", err)
	}
	return nil
}

func (s *Store) resolveQualifiedCompany(ctx context.Context, campaignID string, c qualification.CompanySummary) (string, error) {
	var id string
	err := s.pool.QueryRow(ctx, `
		select id from companies
		where campaign_id = $1
		  and ((linkedin_url <> '' and linkedin_url = $2)
		       or (source_key <> '' and source_key = $2)
		       or (website <> '' and $3 <> '' and website = $3)
		       or lower(name) = lower($4))
		order by created_at asc
		limit 1`,
		campaignID, c.LinkedInURL, c.Website, c.Name,
	).Scan(&id)
	if err == nil {
		return id, nil
	}
	if !isNoRows(err) {
		return "", fmt.Errorf("store: resolve qualified company %q: %w", c.Name, err)
	}

	key := firstNonEmpty(c.LinkedInURL, c.Website, c.Name)
	err = s.pool.QueryRow(ctx, `
		insert into companies (
			campaign_id, graph_node_id, source_key, name, website, linkedin_url,
			description, about, industry, employee_count, headquarters
		) values ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
		on conflict (campaign_id, graph_node_id) do update set name = excluded.name
		returning id`,
		campaignID, "qualified_"+sanitizeKey(key), key, c.Name, c.Website, c.LinkedInURL,
		c.Description, c.About, c.Industry, c.Employees, c.Location,
	).Scan(&id)
	if err != nil {
		return "", fmt.Errorf("store: create stub company for lead %q: %w", c.Name, err)
	}
	return id, nil
}

// findPersonByName does a tolerant name match within a company.
func (s *Store) findPersonByName(ctx context.Context, companyID, name string) string {
	var id string
	err := s.pool.QueryRow(ctx, `
		select id from people
		where company_id = $1
		  and (lower(name) = lower($2)
		       or lower(name) like lower($2) || '%'
		       or lower($2) like lower(name) || '%')
		order by confidence desc nulls last
		limit 1`,
		companyID, strings.TrimSpace(name),
	).Scan(&id)
	if err != nil {
		return ""
	}
	return id
}

// statusFromDecision maps an AI decision to the company pipeline statuses.
func statusFromDecision(decision string) (status, qualificationStatus string) {
	switch strings.ToUpper(decision) {
	case "QUALIFIED":
		return "qualified", "qualified"
	case "HOT_LEAD":
		return "qualified", "hot_lead"
	case "DISQUALIFIED", "REJECTED":
		return "not_a_fit", "disqualified"
	case "NEEDS_REVIEW", "NEEDS_HUMAN_REVIEW":
		return "reviewing", "needs_review"
	default:
		return "reviewing", strings.ToLower(strings.TrimSpace(decision))
	}
}
