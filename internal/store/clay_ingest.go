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
func (s *Store) IngestClayLeads(ctx context.Context, campaignID string, leads []clay.PersonLead) (ingested int, errs []error) {
	sorted := clay.SortPersonLeads(leads)
	for _, lead := range sorted {
		_, _, err := s.IngestClayLead(ctx, campaignID, lead)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		ingested++
	}
	return ingested, errs
}

// ClayLeadContactPreview returns the contact rows that would be written for a lead
// (pure helper for tests - no DB).
func ClayLeadContactPreview(lead clay.PersonLead) []WarmLeadContactRow {
	sig := clay.ToSignal("preview", lead)
	return WarmLeadContactRows(sig.PersonLinkedInURL, sig.Email, warmLeadSources(sig))
}
