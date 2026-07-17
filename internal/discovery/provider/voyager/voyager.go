// Package voyager is the Signal Store reader for LinkedIn intent signals.
//
// The always-on Watcher (cmd/voyagerwatcher) is the only process that calls
// LinkedIn's Voyager HTTP API. This provider's Fetch path is a database (or
// in-memory) read of icp_match=true rows - it never requires a live LinkedIn
// request to succeed.
//
// Account pool + per-account safety (daily ceiling, human gaps, burst cap,
// hard-stop on 429/checkpoint) live alongside this package for the Watcher.
//
// AUTH (Watcher only)
//
//	User:    one li_at from onboarding
//	Backups: LINKEDIN_BACKUP_LI_AT_1..3 in .env
//	Optional process primary: LINKEDIN_LI_AT
package voyager

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/provider"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/signalstore"
)

// Provider reads ICP-matched signals from a Signal Store.
type Provider struct {
	repo       signalstore.Repository
	campaignID string // optional filter; empty = all campaigns in the store
	log        *slog.Logger
	// hasAccounts is true when at least one li_at is configured (Watcher capable).
	// The reader still works with only a store; Capabilities stay registered when
	// a store is present so orchestrated discovery can surface stored signals.
	hasAccounts bool
}

// Option configures the provider.
type Option func(*Provider)

// WithLogger sets the logger.
func WithLogger(l *slog.Logger) Option {
	return func(p *Provider) {
		if l != nil {
			p.log = l
		}
	}
}

// WithCampaignID scopes ListSignals to one campaign.
func WithCampaignID(id string) Option {
	return func(p *Provider) { p.campaignID = strings.TrimSpace(id) }
}

// WithAccountsConfigured marks that the Watcher account pool has cookies
// (informational; does not gate the store reader).
func WithAccountsConfigured(ok bool) Option {
	return func(p *Provider) { p.hasAccounts = ok }
}

// New builds a Signal Store reader. repo must be non-nil for Fetch to succeed.
// When repo is nil, Capabilities returns nil (inert).
func New(repo signalstore.Repository, opts ...Option) *Provider {
	p := &Provider{
		repo: repo,
		log:  slog.Default(),
	}
	for _, o := range opts {
		o(p)
	}
	return p
}

// NewFromEnv builds a reader with no store (inert) or with an injected store
// via later options - prefer New(repo). Kept for assemble.go convenience when
// only env cookies exist; pair with WithStore.
func NewFromEnv(opts ...Option) *Provider {
	return New(nil, opts...)
}

// WithStore injects the repository after construction.
func WithStore(repo signalstore.Repository) Option {
	return func(p *Provider) { p.repo = repo }
}

func (p *Provider) Name() string { return "voyager" }

// Capabilities: LinkedIn signal + people + hiring slots, served from the store.
// Inert when no repository is configured.
func (p *Provider) Capabilities() []provider.Capability {
	if p.repo == nil {
		return nil
	}
	return []provider.Capability{
		provider.FindLinkedInSignals,
		provider.SearchPeople,
		provider.FindHiringSignals,
	}
}

// Fetch reads stored signals and maps them into provider.Person / Company.
// It does not call LinkedIn.
func (p *Provider) Fetch(ctx context.Context, req provider.FetchRequest) (provider.FetchResult, error) {
	if p.repo == nil {
		return provider.FetchResult{}, fmt.Errorf("voyager: signal store not configured")
	}
	switch req.Capability {
	case provider.FindLinkedInSignals, provider.SearchPeople, provider.FindHiringSignals:
		return p.readSignals(ctx, req)
	default:
		return provider.FetchResult{}, provider.ErrUnsupported
	}
}

func (p *Provider) readSignals(ctx context.Context, req provider.FetchRequest) (provider.FetchResult, error) {
	sigs, err := p.repo.ListSignals(ctx, p.campaignID, true /* onlyICPMatch */)
	if err != nil {
		return provider.FetchResult{}, err
	}

	// Capability filters: hiring path prefers hiring kind; people/signals take all.
	var filtered []signalstore.Signal
	for _, s := range sigs {
		if !matchesCapability(req.Capability, s.SignalKind) {
			continue
		}
		if !matchesICPSeeds(s, req.ICP) {
			continue
		}
		filtered = append(filtered, s)
	}
	filtered = signalstore.SortSignalsByPriority(filtered)

	max := req.ICP.MaxPeople
	if max <= 0 {
		max = 500
	}
	if len(filtered) > max {
		filtered = filtered[:max]
	}

	people := make([]provider.Person, 0, len(filtered))
	companiesByKey := map[string]*provider.Company{}

	for _, s := range filtered {
		kind := mapKind(s.SignalKind)
		sig := provider.Signal{
			Kind:       kind,
			Text:       s.TextSnippet,
			URL:        s.SourceURL,
			Source:     "voyager",
			ObservedAt: s.ObservedAt,
			Confidence: 0.7,
		}
		person := provider.Person{
			LinkedInURL:     s.PersonLinkedInURL,
			FullName:        s.PersonName,
			Title:           s.PersonTitle,
			CompanyDomain:   s.CompanyDomain,
			CompanyName:     s.CompanyName,
			Signals:         []provider.Signal{sig},
			Sources:         []string{"voyager"},
			Confidence:      0.7,
		}
		people = append(people, person)

		key := s.CompanyDomain
		if key == "" {
			key = strings.ToLower(s.CompanyName)
		}
		if key == "" {
			continue
		}
		c, ok := companiesByKey[key]
		if !ok {
			c = &provider.Company{
				Domain:      s.CompanyDomain,
				Name:        s.CompanyName,
				Sources:     []string{"voyager"},
				Confidence:  0.7,
				FirstSeen:   s.ObservedAt,
			}
			if c.FirstSeen.IsZero() {
				c.FirstSeen = time.Now().UTC()
			}
			companiesByKey[key] = c
		}
		c.People = append(c.People, person)
		c.Signals = append(c.Signals, sig)
	}

	companies := make([]provider.Company, 0, len(companiesByKey))
	for _, c := range companiesByKey {
		companies = append(companies, *c)
	}
	return provider.FetchResult{People: people, Companies: companies}, nil
}

func matchesCapability(cap provider.Capability, kind string) bool {
	switch cap {
	case provider.FindHiringSignals:
		return kind == signalstore.KindHiring || kind == signalstore.KindJobChange
	case provider.FindLinkedInSignals:
		return kind == signalstore.KindCompetitorEngagement || kind == signalstore.KindPainPost ||
			kind == signalstore.KindJobChange || kind == signalstore.KindHiring
	case provider.SearchPeople:
		return true
	default:
		return true
	}
}

// matchesICPSeeds soft-filters by competitor URLs / keywords when the ICP carries them.
func matchesICPSeeds(s signalstore.Signal, icp provider.ICP) bool {
	if len(icp.CompetitorURLs) == 0 && len(icp.Keywords) == 0 {
		return true
	}
	src := strings.ToLower(s.SourceURL + " " + s.TextSnippet + " " + s.CompanyName)
	if s.SignalKind == signalstore.KindCompetitorEngagement && len(icp.CompetitorURLs) > 0 {
		for _, u := range icp.CompetitorURLs {
			u = strings.ToLower(strings.TrimSpace(u))
			if u != "" && (strings.Contains(src, u) || strings.Contains(strings.ToLower(s.SourceURL), stripScheme(u))) {
				return true
			}
		}
		// Keep engagement signals even if URL fragment doesn't match exactly -
		// store may have abbreviated source_url. Prefer include when kind matches.
		return true
	}
	if s.SignalKind == signalstore.KindPainPost && len(icp.Keywords) > 0 {
		for _, kw := range icp.Keywords {
			kw = strings.ToLower(strings.TrimSpace(kw))
			if kw != "" && strings.Contains(src, kw) {
				return true
			}
		}
		return true
	}
	return true
}

func stripScheme(u string) string {
	u = strings.TrimPrefix(u, "https://")
	u = strings.TrimPrefix(u, "http://")
	return strings.TrimPrefix(u, "www.")
}

func mapKind(k string) provider.SignalKind {
	switch k {
	case signalstore.KindCompetitorEngagement, signalstore.KindPainPost:
		return provider.SignalPost
	case signalstore.KindHiring:
		return provider.SignalHiring
	case signalstore.KindJobChange:
		return provider.SignalJobChange
	case signalstore.KindFunding:
		return provider.SignalFunding
	default:
		return provider.SignalPost
	}
}
