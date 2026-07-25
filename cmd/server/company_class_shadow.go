package main

import (
	"context"

	"github.com/rakshityadav1868/ai-lead-generation/internal/business/llm"
	"github.com/rakshityadav1868/ai-lead-generation/internal/companyclass"
	"github.com/rakshityadav1868/ai-lead-generation/internal/leads"
)

// classifyProvider returns the dedicated deepseek-v4-flash client for company
// classification. Does not use the server-wide Gemini/other provider.
func (s *server) classifyProvider() (llm.Provider, string) {
	if s != nil && s.classProvider != nil {
		return s.classProvider, s.classModel
	}
	return companyclass.NewClassifyProvider()
}

// shadowClassifyCompanies classifies companies (global store) then applies
// campaign visibility (Phase 3 hide-with-reason). Failures are logged only.
func (s *server) shadowClassifyCompanies(ctx context.Context, leads []leads.PersonLead) {
	s.shadowClassifyCompaniesForCampaign(ctx, "", leads)
}

// shadowClassifyCompaniesForCampaign is the full path when campaign_id is known
// so visibility can be applied after classify.
func (s *server) shadowClassifyCompaniesForCampaign(ctx context.Context, campaignID string, leads []leads.PersonLead) {
	if s == nil || s.store == nil {
		return
	}
	if !companyclass.ShadowEnabled() {
		return
	}
	inputs := companyclass.InputsFromPersonLeads(leads)
	if len(inputs) == 0 {
		return
	}
	provider, model := s.classifyProvider()
	if provider == nil {
		if s.logger != nil {
			s.logger.Warn("companyclass shadow skipped: no classify provider")
		}
		return
	}
	if s.logger != nil {
		s.logger.Info("companyclass classify start",
			"companies", len(inputs),
			"model", model,
			"cheap_model", companyclass.IsCheapClassifyModel(model),
		)
	}
	stats, err := companyclass.RunShadow(ctx, s.store, provider, inputs, s.logger)
	if err != nil {
		if s.logger != nil {
			s.logger.Warn("companyclass classify failed", "err", err, "model", model)
		}
		return
	}
	if s.logger != nil {
		s.logger.Info("companyclass classify done",
			"seen", stats.Seen, "cache_hits", stats.CacheHits,
			"classified", stats.Classified, "failed", stats.Failed, "model", model)
	}

	// Phase 3: apply Match → lead_visibility (hidden with reason, never deleted).
	// Competitor/partner flags also written here (flag only — never hide competitors).
	if campaignID != "" {
		hidden, surfaced, verr := s.store.ApplyClassificationVisibility(ctx, campaignID)
		if verr != nil {
			if s.logger != nil {
				s.logger.Warn("companyclass visibility apply failed",
					"campaign_id", campaignID, "err", verr)
			}
			// Do not return early forever — one retry after ensuring columns.
			if rerr := s.store.EnsureCampaignClassificationColumns(ctx); rerr == nil {
				hidden, surfaced, verr = s.store.ApplyClassificationVisibility(ctx, campaignID)
			}
			if verr != nil {
				if s.logger != nil {
					s.logger.Warn("companyclass visibility apply failed after retry",
						"campaign_id", campaignID, "err", verr)
				}
				return
			}
		}
		// Phase 4: relax ICP dimensions that users repeatedly unhide.
		if learned, lerr := s.store.LearnFromOverrides(ctx, campaignID, 3); lerr != nil {
			if s.logger != nil {
				s.logger.Warn("companyclass learn overrides failed", "err", lerr)
			}
		} else if learned && s.logger != nil {
			s.logger.Info("companyclass ICP filter relaxed from unhide overrides")
		}
		if s.logger != nil {
			s.logger.Info("companyclass visibility applied",
				"campaign_id", campaignID,
				"hidden", hidden, "surfaced", surfaced)
		}
	}
}
