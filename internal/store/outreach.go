package store

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/outreach"
)

// SaveOutreachResult persists generated outreach drafts, linking each to its
// campaign, company, person, and qualification. Upserts on
// (campaign_id, draft_key) so regenerating drafts refreshes rows without
// duplicating them. Returns the number of drafts persisted.
func (s *Store) SaveOutreachResult(ctx context.Context, campaignID string, res *outreach.Result) (int, error) {
	if res == nil {
		return 0, nil
	}
	count := 0
	for i := range res.Drafts {
		if err := s.upsertDraft(ctx, campaignID, &res.Drafts[i]); err != nil {
			return count, err
		}
		count++
	}
	return count, nil
}

func (s *Store) upsertDraft(ctx context.Context, campaignID string, d *outreach.Draft) error {
	var companyID any
	if id := s.lookupCompanyByKey(ctx, campaignID, d.CompanyID, d.CompanyName); id != "" {
		companyID = id
	}

	var personID, qualificationID any
	if companyID != nil {
		if id := s.lookupPerson(ctx, companyID.(string), d.ContactID, d.ContactName); id != "" {
			personID = id
		}
		var qid string
		if err := s.pool.QueryRow(ctx,
			`select id from qualifications where campaign_id = $1 and company_id = $2`,
			campaignID, companyID).Scan(&qid); err == nil {
			qualificationID = qid
		}
	}

	followUps, _ := json.Marshal(d.FollowUps)
	evidence, _ := json.Marshal(d.Evidence)
	raw, _ := json.Marshal(d)

	var reviewedAt any
	if !d.ReviewedAt.IsZero() {
		reviewedAt = d.ReviewedAt
	}
	var generatedAt any = d.GeneratedAt
	if d.GeneratedAt.IsZero() {
		generatedAt = time.Now()
	}

	_, err := s.pool.Exec(ctx, `
		insert into outreach_messages (
			campaign_id, qualification_id, company_id, person_id, draft_key,
			channel, subject, email_body, linkedin_message, follow_ups,
			personalization_notes, talking_points, evidence, draft,
			status, review_note, model, generated_at, approved_at
		) values (
			$1, $2, $3, $4, $5,
			'email', $6, $7, $8, $9,
			$10, $11, $12, $13,
			$14, $15, $16, $17, $18
		)
		on conflict (campaign_id, draft_key) where draft_key is not null do update set
			qualification_id      = excluded.qualification_id,
			company_id            = excluded.company_id,
			person_id             = excluded.person_id,
			subject               = excluded.subject,
			email_body            = excluded.email_body,
			linkedin_message      = excluded.linkedin_message,
			follow_ups            = excluded.follow_ups,
			personalization_notes = excluded.personalization_notes,
			talking_points        = excluded.talking_points,
			evidence              = excluded.evidence,
			draft                 = excluded.draft,
			status                = excluded.status,
			review_note           = excluded.review_note,
			model                 = excluded.model,
			generated_at          = excluded.generated_at,
			approved_at           = excluded.approved_at`,
		campaignID, qualificationID, companyID, personID, d.ID,
		d.ColdEmail.Subject, d.ColdEmail.Body, d.LinkedInMessage, followUps,
		textArray(d.PersonalizationNotes), textArray(d.TalkingPoints), evidence, raw,
		string(d.Status), d.ReviewNote, d.Model, generatedAt, reviewedAt,
	)
	if err != nil {
		return fmt.Errorf("store: upsert outreach draft %s: %w", d.ID, err)
	}
	return nil
}

func (s *Store) lookupCompanyByKey(ctx context.Context, campaignID, key, name string) string {
	var id string
	err := s.pool.QueryRow(ctx, `
		select id from companies
		where campaign_id = $1
		  and ((source_key <> '' and source_key = $2)
		       or (linkedin_url <> '' and linkedin_url = $2)
		       or (website <> '' and website = $2)
		       or graph_node_id = $2
		       or ($3 <> '' and lower(name) = lower($3)))
		order by created_at asc
		limit 1`,
		campaignID, key, name,
	).Scan(&id)
	if err != nil {
		return ""
	}
	return id
}

func (s *Store) lookupPerson(ctx context.Context, companyID, personKey, name string) string {
	var id string
	err := s.pool.QueryRow(ctx, `
		select id from people
		where company_id = $1 and (person_key = $2 or lower(name) = lower($3))
		order by confidence desc nulls last
		limit 1`,
		companyID, personKey, name,
	).Scan(&id)
	if err != nil {
		return ""
	}
	return id
}
