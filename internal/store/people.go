package store

// Photo helpers for LinkedIn avatars (no user LinkedIn cookie required).

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/rakshityadav1868/ai-lead-generation/internal/people"
)

// SavePeopleResult persists every discovered person, their contact methods and
// their evidence. Each person belongs to one company: the company is resolved
// by the discovery join key (source_key / LinkedIn URL / website) and a stub
// company row is created when discovery has not stored it yet, so people are
// never dropped. Returns the number of people persisted.
func (s *Store) SavePeopleResult(ctx context.Context, campaignID string, res *people.PeopleResult) (int, error) {
	if res == nil {
		return 0, nil
	}
	count := 0
	for _, cp := range res.Companies {
		if len(cp.People) == 0 {
			continue
		}
		companyID, err := s.resolveCompany(ctx, campaignID, cp)
		if err != nil {
			return count, err
		}
		for i := range cp.People {
			if err := s.upsertPerson(ctx, campaignID, companyID, &cp.People[i]); err != nil {
				return count, err
			}
			count++
		}
	}
	return count, nil
}

// resolveCompany finds the discovery company row for a people-results entry,
// creating a minimal row when missing.
func (s *Store) resolveCompany(ctx context.Context, campaignID string, cp people.CompanyPeople) (string, error) {
	var id string
	err := s.pool.QueryRow(ctx, `
		select id from companies
		where campaign_id = $1
		  and (source_key = $2
		       or (linkedin_url <> '' and linkedin_url = $2)
		       or (website <> '' and $3 <> '' and website = $3))
		order by created_at asc
		limit 1`,
		campaignID, cp.CompanyID, cp.Website,
	).Scan(&id)
	if err == nil {
		return id, nil
	}
	if !isNoRows(err) {
		return "", fmt.Errorf("store: resolve company %s: %w", cp.CompanyID, err)
	}

	nodeID := "people_" + sanitizeKey(cp.CompanyID)
	name := cp.CompanyName
	if name == "" {
		name = cp.CompanyID
	}
	err = s.pool.QueryRow(ctx, `
		insert into companies (campaign_id, graph_node_id, source_key, name, website, linkedin_url)
		values ($1, $2, $3, $4, $5, $6)
		on conflict (campaign_id, graph_node_id) do update set
			name    = excluded.name,
			website = excluded.website
		returning id`,
		campaignID, nodeID, cp.CompanyID, name, cp.Website, linkedInFromKey(cp.CompanyID),
	).Scan(&id)
	if err != nil {
		return "", fmt.Errorf("store: create stub company %s: %w", cp.CompanyID, err)
	}
	return id, nil
}

func (s *Store) upsertPerson(ctx context.Context, campaignID, companyID string, p *people.Person) error {
	personKey := p.ID
	if personKey == "" {
		personKey = sanitizeKey(p.Name)
	}

	var (
		email, github, twitter, website string
		linkedin                        = p.LinkedIn
	)
	for _, c := range p.Contacts {
		if c.Status == people.ContactUnavailable || c.Value == "" {
			continue
		}
		switch c.Type {
		case people.ContactEmail:
			if email == "" {
				email = c.Value
			}
		case people.ContactGitHub:
			if github == "" {
				github = c.Value
			}
		case people.ContactTwitter:
			if twitter == "" {
				twitter = c.Value
			}
		case people.ContactPersonalWebsite:
			if website == "" {
				website = c.Value
			}
		case people.ContactLinkedIn:
			if linkedin == "" {
				linkedin = c.Value
			}
		}
	}
	if website == "" {
		website = p.Website
	}

	var role, headline, location string
	var enrichment any
	if p.Enrichment != nil {
		role = p.Enrichment.Role
		headline = p.Enrichment.Headline
		location = p.Enrichment.Location
		enBytes, _ := json.Marshal(p.Enrichment)
		enrichment = string(enBytes)
	}
	signalsBytes, _ := json.Marshal(p.Signals)
	signals := string(signalsBytes)
	if signals == "null" {
		signals = "[]"
	}

	var reasons []string
	if p.ConfidenceBreakdown != nil {
		reasons = p.ConfidenceBreakdown.Reasons
	}

	var personID string
	err := s.pool.QueryRow(ctx, `
		insert into people (
			campaign_id, company_id, person_key, name, title, role, headline,
			location, linkedin_url, email, github, twitter, website,
			confidence, confidence_reasons, reason_discovered, sources, signals, enrichment
		) values (
			$1, $2, $3, $4, $5, $6, $7,
			$8, $9, $10, $11, $12, $13,
			$14, $15, $16, $17, $18, $19
		)
		on conflict (company_id, person_key) do update set
			name               = excluded.name,
			title              = excluded.title,
			role               = excluded.role,
			headline           = excluded.headline,
			location           = excluded.location,
			linkedin_url       = excluded.linkedin_url,
			email              = excluded.email,
			github             = excluded.github,
			twitter            = excluded.twitter,
			website            = excluded.website,
			confidence         = excluded.confidence,
			confidence_reasons = excluded.confidence_reasons,
			reason_discovered  = excluded.reason_discovered,
			sources            = excluded.sources,
			signals            = excluded.signals,
			enrichment         = excluded.enrichment
		returning id`,
		campaignID, companyID, personKey, p.Name, p.Title, role, headline,
		location, linkedin, email, github, twitter, website,
		p.Confidence, textArray(reasons), p.ReasonDiscovered, textArray(p.Sources), signals, enrichment,
	).Scan(&personID)
	if err != nil {
		return fmt.Errorf("store: upsert person %s: %w", p.Name, err)
	}

	// Contact methods and evidence are replaced wholesale - the engine output
	// is already the deduplicated, authoritative set for this person.
	if _, err := s.pool.Exec(ctx,
		`delete from person_contacts where person_id = $1`, personID); err != nil {
		return fmt.Errorf("store: clear person contacts: %w", err)
	}
	for _, c := range p.Contacts {
		if c.Value == "" {
			continue
		}
		if _, err := s.pool.Exec(ctx, `
			insert into person_contacts (person_id, type, value, status, confidence, sources)
			values ($1, $2, $3, $4, $5, $6)
			on conflict (person_id, type, value) do nothing`,
			personID, string(c.Type), c.Value, string(c.Status), c.Confidence, textArray(c.Sources),
		); err != nil {
			return fmt.Errorf("store: insert person contact: %w", err)
		}
	}

	if _, err := s.pool.Exec(ctx,
		`delete from person_evidence where person_id = $1`, personID); err != nil {
		return fmt.Errorf("store: clear person evidence: %w", err)
	}
	for _, ev := range p.Evidence {
		if _, err := s.pool.Exec(ctx, `
			insert into person_evidence (
				person_id, source, evidence_type, url, matched_text,
				confidence, parser_version, extracted_at
			) values ($1, $2, $3, $4, $5, $6, $7, $8)`,
			personID, ev.Source, ev.Type, ev.URL, ev.MatchedText,
			ev.Confidence, ev.ParserVersion, ev.ExtractedAt,
		); err != nil {
			return fmt.Errorf("store: insert person evidence: %w", err)
		}
	}
	return nil
}

// sanitizeKey turns an arbitrary identifier (often a URL) into a stable key.
func sanitizeKey(v string) string {
	v = strings.TrimSpace(strings.ToLower(v))
	v = strings.TrimPrefix(v, "https://")
	v = strings.TrimPrefix(v, "http://")
	v = strings.TrimPrefix(v, "www.")
	replacer := strings.NewReplacer("/", "_", " ", "_", ":", "_", "?", "_", "&", "_", "=", "_")
	return strings.Trim(replacer.Replace(v), "_")
}

// linkedInFromKey returns the key itself when it is a LinkedIn company URL.
func linkedInFromKey(key string) string {
	if strings.Contains(key, "linkedin.com/") {
		return key
	}
	return ""
}

// PersonPhotoNeed is a row that should get a real LinkedIn headshot.
type PersonPhotoNeed struct {
	ID          string
	Name        string
	LinkedInURL string
	PhotoURL    string
}

// ListPeopleNeedingPhotos returns people with LinkedIn URLs but no real CDN photo.
func (s *Store) ListPeopleNeedingPhotos(ctx context.Context, campaignID string, limit int) ([]PersonPhotoNeed, error) {
	if limit <= 0 {
		limit = 50
	}
	rows, err := s.pool.Query(ctx, `
		select id, coalesce(name,''), coalesce(linkedin_url,''), coalesce(photo_url,'')
		from people
		where campaign_id = $1
		  and linkedin_url ilike '%/in/%'
		  and (
		    photo_url is null or btrim(photo_url) = ''
		    or photo_url ilike '%unavatar.io%'
		    or photo_url ilike '%ui-avatars.com%'
		  )
		order by created_at desc
		limit $2`, campaignID, limit)
	if err != nil {
		return nil, fmt.Errorf("store: list people needing photos: %w", err)
	}
	defer rows.Close()
	var out []PersonPhotoNeed
	for rows.Next() {
		var p PersonPhotoNeed
		if err := rows.Scan(&p.ID, &p.Name, &p.LinkedInURL, &p.PhotoURL); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// UpdatePersonPhotoURL sets people.photo_url (real media.licdn.com preferred).
func (s *Store) UpdatePersonPhotoURL(ctx context.Context, personID, photoURL string) error {
	photoURL = strings.TrimSpace(photoURL)
	if personID == "" || photoURL == "" {
		return fmt.Errorf("store: person id and photo url required")
	}
	_, err := s.pool.Exec(ctx, `
		update people set photo_url = $2 where id = $1`, personID, photoURL)
	if err != nil {
		return fmt.Errorf("store: update photo: %w", err)
	}
	return nil
}

// FindPersonIDByLinkedIn returns the person id for a campaign + LinkedIn URL
// (used when Clay webhooks push photos without person_id).
func (s *Store) FindPersonIDByLinkedIn(ctx context.Context, campaignID, linkedinURL string) (string, error) {
	campaignID = strings.TrimSpace(campaignID)
	linkedinURL = strings.TrimSpace(linkedinURL)
	if campaignID == "" || linkedinURL == "" {
		return "", fmt.Errorf("store: campaign_id and linkedin_url required")
	}
	// Normalize trailing slash variants.
	variants := []string{linkedinURL, strings.TrimRight(linkedinURL, "/")}
	if !strings.HasSuffix(linkedinURL, "/") {
		variants = append(variants, linkedinURL+"/")
	}
	var id string
	err := s.pool.QueryRow(ctx, `
		select id from people
		where campaign_id = $1
		  and (
		    linkedin_url = $2
		    or linkedin_url = $3
		    or lower(linkedin_url) = lower($2)
		    or lower(rtrim(linkedin_url, '/')) = lower(rtrim($2, '/'))
		  )
		limit 1`, campaignID, variants[0], variants[1]).Scan(&id)
	if err != nil {
		return "", err
	}
	return id, nil
}
