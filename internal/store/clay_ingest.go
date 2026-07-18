package store

import (
	"context"
	"fmt"
	"strings"

	"github.com/rakshityadav1868/ai-lead-generation/internal/clay"
)

// IngestClayLead promotes a Clay-shaped person lead into the same warm-lead /
// contacts path as Voyager signals (people + person_contacts linkedin/email).
// Photos: Clay field if present, else free unavatar.io/linkedin/{slug}.
func (s *Store) IngestClayLead(ctx context.Context, campaignID string, lead clay.PersonLead) (personID string, isNew bool, err error) {
	campaignID = strings.TrimSpace(campaignID)
	if campaignID == "" {
		return "", false, fmt.Errorf("store: clay ingest requires campaign_id")
	}
	if strings.TrimSpace(lead.Name) == "" {
		return "", false, fmt.Errorf("store: clay lead name is required")
	}
	// Ensure photo_url is set before warm-lead write (unavatar when missing).
	if strings.TrimSpace(lead.PhotoURL) == "" && strings.TrimSpace(lead.LinkedInURL) != "" {
		lead.PhotoURL = clay.PhotoURLFromLinkedInForTest(lead.LinkedInURL, nil)
	}
	sig := clay.ToSignal(campaignID, lead)
	// Best-effort Agent feed row (same table as LinkedIn watcher).
	if _, ierr := s.InsertLinkedInSignal(ctx, sig); ierr != nil {
		// Non-fatal: warm lead path still runs.
		_ = ierr
	}
	return s.UpsertWarmLeadFromSignal(ctx, sig)
}

// IngestClayLeads sorts by priority (job_change → hiring / Matches your ICP) then ingests.
// Dedupes by LinkedIn identity key within the batch so vanity renames of the same
// person (femi-i-XXX vs oluwafemi-…-XXX) only write once.
func (s *Store) IngestClayLeads(ctx context.Context, campaignID string, leads []clay.PersonLead) (ingested int, errs []error) {
	sorted := clay.SortPersonLeads(leads)
	seenID := map[string]bool{}
	for _, lead := range sorted {
		// Normalize + drop invalid LinkedIn before DB write.
		lead.LinkedInURL = clay.NormalizeLinkedInProfileURL(lead.LinkedInURL)
		if lead.LinkedInURL == "" {
			continue
		}
		key := clay.LinkedInIdentityKey(lead.LinkedInURL)
		if key == "" {
			key = strings.ToLower(lead.LinkedInURL)
		}
		if seenID[key] {
			continue
		}
		seenID[key] = true
		_, isNew, err := s.IngestClayLead(ctx, campaignID, lead)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		if isNew {
			ingested++
		}
	}
	return ingested, errs
}

// ClayLeadContactPreview returns the contact rows that would be written for a lead
// (pure helper for tests - no DB).
func ClayLeadContactPreview(lead clay.PersonLead) []WarmLeadContactRow {
	sig := clay.ToSignal("preview", lead)
	return WarmLeadContactRows(sig.PersonLinkedInURL, sig.Email, warmLeadSources(sig))
}
