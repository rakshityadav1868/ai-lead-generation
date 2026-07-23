package unipile

import (
	"context"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/provider"
)

// Default per-query collection limits for the capability adapter. The full
// Omentir-parity limits live in the discovery engine (PR 5); these are the
// modest defaults the capability orchestrator uses when it routes an ICP through
// Unipile.
const (
	defaultPerTitleQuery   = 25
	defaultPerKeywordQuery = 40
	defaultPostsPerURL     = 5
	defaultEngagersPerPost = 25
	defaultPostsPerKeyword = 4
)

// Provider adapts the Unipile client to the capability-based provider.Provider
// interface so the existing orchestrator can route SearchPeople / EnrichPerson /
// FindLinkedInSignals through Unipile with no caller changes. It is the LinkedIn
// data source; every LinkedIn call is scoped to one connected account_id.
type Provider struct {
	client *Client

	// accountID, when set (UNIPILE_ACCOUNT_ID), pins the account and skips the
	// GET /accounts lookup. Otherwise the first connected LinkedIn account is
	// resolved once and memoized.
	accountID  string
	once       sync.Once
	resolvedID string
	resolveErr error
}

// ProviderOption configures the adapter.
type ProviderOption func(*Provider)

// WithAccountID pins the LinkedIn account_id (UNIPILE_ACCOUNT_ID), skipping
// account resolution.
func WithAccountID(id string) ProviderOption {
	return func(p *Provider) { p.accountID = strings.TrimSpace(id) }
}

// NewProvider builds the capability adapter around a client.
func NewProvider(c *Client, opts ...ProviderOption) *Provider {
	p := &Provider{client: c}
	for _, o := range opts {
		o(p)
	}
	return p
}

// Name is the provenance identifier.
func (p *Provider) Name() string { return "unipile" }

// Capabilities: Unipile is the LinkedIn layer — it searches people, enriches a
// known profile, and pulls live post engagement signals.
func (p *Provider) Capabilities() []provider.Capability {
	return []provider.Capability{
		provider.SearchPeople,
		provider.EnrichPerson,
		provider.FindLinkedInSignals,
	}
}

// Fetch dispatches by capability.
func (p *Provider) Fetch(ctx context.Context, req provider.FetchRequest) (provider.FetchResult, error) {
	if !p.client.Configured() {
		return provider.FetchResult{}, ErrNotConfigured
	}
	accountID, err := p.account(ctx)
	if err != nil {
		return provider.FetchResult{}, err
	}
	switch req.Capability {
	case provider.SearchPeople:
		return p.searchPeople(ctx, accountID, req.ICP)
	case provider.EnrichPerson:
		return p.enrichPeople(ctx, accountID, req.ICP)
	case provider.FindLinkedInSignals:
		return p.findSignals(ctx, accountID, req.ICP)
	default:
		return provider.FetchResult{}, provider.ErrUnsupported
	}
}

// account resolves (and memoizes) the LinkedIn account_id.
func (p *Provider) account(ctx context.Context) (string, error) {
	if p.accountID != "" {
		return p.accountID, nil
	}
	p.once.Do(func() {
		p.resolvedID, p.resolveErr = p.client.LinkedInAccountID(ctx)
	})
	return p.resolvedID, p.resolveErr
}

// searchPeople runs a people search per title and per keyword, scoped to the
// ICP's locations, and returns deduped people up to MaxPeople.
func (p *Provider) searchPeople(ctx context.Context, accountID string, icp provider.ICP) (provider.FetchResult, error) {
	locIDs, _ := p.client.ResolveLocationIDs(ctx, accountID, icp.Locations, 1)

	limit := icp.MaxPeople
	if limit <= 0 {
		limit = 100
	}
	seen := make(map[string]struct{})
	var people []provider.Person

	run := func(keywords string, perQuery int) {
		if len(people) >= limit {
			return
		}
		profs, err := p.client.SearchPeople(ctx, PeopleSearchParams{
			AccountID:   accountID,
			Keywords:    keywords,
			LocationIDs: locIDs,
			Limit:       perQuery,
			MaxResults:  perQuery,
			MaxPages:    5,
		})
		if err != nil {
			return
		}
		for _, pr := range profs {
			if pr.IsAnonymized() {
				continue
			}
			key := pr.DedupeKey()
			if _, dup := seen[key]; dup {
				continue
			}
			seen[key] = struct{}{}
			people = append(people, toPerson(pr))
			if len(people) >= limit {
				return
			}
		}
	}

	for _, title := range icp.Titles {
		if t := strings.TrimSpace(title); t != "" {
			run(t, defaultPerTitleQuery)
		}
	}
	for _, kw := range icp.Keywords {
		if k := strings.TrimSpace(kw); k != "" {
			run(k, defaultPerKeywordQuery)
		}
	}
	return provider.FetchResult{People: people}, nil
}

// enrichPeople retrieves full profiles for known person URLs/handles.
func (p *Provider) enrichPeople(ctx context.Context, accountID string, icp provider.ICP) (provider.FetchResult, error) {
	seen := make(map[string]struct{})
	var people []provider.Person
	identifiers := append([]string{}, icp.PersonHandles...)
	for _, u := range icp.PersonURLs {
		if id := identifierFromURL(u); id != "" {
			identifiers = append(identifiers, id)
		}
	}
	for _, id := range identifiers {
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		prof, err := p.client.EnrichProfile(ctx, accountID, id)
		if err != nil || prof.IsAnonymized() {
			continue
		}
		people = append(people, toPerson(prof))
	}
	return provider.FetchResult{People: people}, nil
}

// findSignals mines live post engagement: competitor/founder company posts →
// commenters + reactors, and pain-point keyword posts → their engagers. Each
// person carries a SignalPost tying them back to the source.
func (p *Provider) findSignals(ctx context.Context, accountID string, icp provider.ICP) (provider.FetchResult, error) {
	seen := make(map[string]struct{})
	var people []provider.Person

	add := func(pr Profile, text string) {
		if pr.IsAnonymized() {
			return
		}
		key := pr.DedupeKey()
		if _, dup := seen[key]; dup {
			return
		}
		seen[key] = struct{}{}
		person := toPerson(pr)
		person.Signals = append(person.Signals, provider.Signal{
			Kind:       provider.SignalPost,
			Text:       text,
			Source:     "unipile",
			ObservedAt: time.Now().UTC(),
		})
		people = append(people, person)
	}

	// Competitor / founder company pages → recent posts → engagers.
	for _, rawURL := range icp.CompetitorURLs {
		id := identifierFromURL(rawURL)
		if id == "" {
			continue
		}
		isCompany := strings.Contains(strings.ToLower(rawURL), "/company/")
		posts, err := p.client.ListProfilePosts(ctx, accountID, id, isCompany, defaultPostsPerURL)
		if err != nil {
			continue
		}
		for _, post := range posts {
			comments, _ := p.client.PostComments(ctx, accountID, post.ID, defaultEngagersPerPost)
			for _, e := range comments {
				add(e, "Engaged with a competitor/founder post")
			}
			reactions, _ := p.client.PostReactions(ctx, accountID, post.ID, defaultEngagersPerPost)
			for _, e := range reactions {
				add(e, "Reacted to a competitor/founder post")
			}
		}
	}

	// Pain-point keyword posts → their engagers.
	for _, kw := range icp.Keywords {
		kw = strings.TrimSpace(kw)
		if kw == "" {
			continue
		}
		posts, err := p.client.SearchPosts(ctx, PostSearchParams{AccountID: accountID, Keywords: kw, Limit: defaultPostsPerKeyword})
		if err != nil {
			continue
		}
		for _, post := range posts {
			comments, _ := p.client.PostComments(ctx, accountID, post.ID, defaultEngagersPerPost)
			for _, e := range comments {
				add(e, "Commented on a pain-point post: "+kw)
			}
		}
	}
	return provider.FetchResult{People: people}, nil
}

// toPerson maps a Unipile Profile into the provider-neutral Person model.
func toPerson(pr Profile) provider.Person {
	return provider.Person{
		LinkedInURL: pr.LinkedInURL,
		FullName:    pr.Name,
		Title:       pr.Headline,
		Headline:    pr.Headline,
		CompanyName: pr.Company,
		Location:    pr.Location,
	}
}

// IdentifierFromURL is the exported form of identifierFromURL for callers outside
// this package (e.g. the discovery engine) that need the same slug extraction.
func IdentifierFromURL(raw string) string { return identifierFromURL(raw) }

// identifierFromURL extracts the LinkedIn identifier (vanity slug) from a profile
// or company URL, or returns a bare slug/provider_id unchanged. Handles
// linkedin.com/in/<slug> and linkedin.com/company/<slug>.
func identifierFromURL(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	// Already a provider_id (ACo…/ACw…/AE…) — pass through.
	if strings.HasPrefix(s, "ACo") || strings.HasPrefix(s, "ACw") || strings.HasPrefix(s, "AE") {
		return s
	}
	lower := strings.ToLower(s)
	for _, marker := range []string{"linkedin.com/in/", "linkedin.com/company/", "linkedin.com/school/"} {
		if i := strings.Index(lower, marker); i >= 0 {
			rest := s[i+len(marker):]
			rest = strings.SplitN(rest, "?", 2)[0]
			rest = strings.SplitN(rest, "#", 2)[0]
			rest = strings.Trim(rest, "/")
			if slash := strings.Index(rest, "/"); slash >= 0 {
				rest = rest[:slash]
			}
			if dec, err := url.PathUnescape(rest); err == nil {
				return dec
			}
			return rest
		}
	}
	// Bare slug (no scheme, no spaces).
	s = strings.Trim(s, "/")
	if !strings.Contains(s, "/") && !strings.Contains(s, " ") {
		return s
	}
	return ""
}
