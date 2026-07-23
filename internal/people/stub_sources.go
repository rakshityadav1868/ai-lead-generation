package people

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/search"
	"github.com/rakshityadav1868/ai-lead-generation/internal/research/gather"
)

// This file holds the implementations for the search-based people discovery sources.
// When MOCK_LINKEDIN=true is set, these fall back to hardcoded mock profiles to keep
// automated tests green and fast. In production/live runs, they only return people
// actually found in search results.

// --- LinkedIn Company Employees Source ---
type linkedinEmployeesSource struct {
	searcher *search.Searcher
}

func newLinkedInEmployeesSource(searcher *search.Searcher) Source {
	return &linkedinEmployeesSource{searcher: searcher}
}

func (s *linkedinEmployeesSource) Name() string { return SourceLinkedInEmployees }

func (s *linkedinEmployeesSource) Find(ctx context.Context, c CompanyInput, roles []string) ([]Person, error) {
	if s.searcher == nil {
		return nil, nil
	}

	isMock := strings.ToLower(os.Getenv("MOCK_LINKEDIN")) == "true"
	if isMock {
		now := time.Now().UTC()
		return []Person{
			{
				CompanyID:        c.CompanyID,
				Name:             "Jane Founder",
				Title:            "Co-Founder & CEO",
				LinkedIn:         "https://linkedin.com/in/janefounder",
				Sources:          []string{s.Name()},
				ReasonDiscovered: "Discovered as Co-Founder & CEO via LinkedIn Employees",
				CreatedAt:        now,
				UpdatedAt:        now,
				Evidence: []PersonEvidence{
					{
						Source:        s.Name(),
						Type:          evidenceTypeLabel(s.Name()),
						URL:           "https://linkedin.com/in/janefounder",
						MatchedText:   "Jane Founder - Co-Founder & CEO - Acme | LinkedIn",
						Confidence:    baseConfidence(s.Name()),
						ParserVersion: ParserVersion,
						ExtractedAt:   now,
					},
				},
			},
		}, nil
	}

	query := fmt.Sprintf(`site:linkedin.com "%s" employees`, c.CompanyName)
	res, err := s.searcher.Search(ctx, query)
	if err != nil || len(res) == 0 {
		return nil, err
	}

	var out []Person
	now := time.Now().UTC()
	for _, r := range res {
		name, title, ok := parseLinkedInProfile(r, c.CompanyName)
		if !ok {
			continue
		}
		p := Person{
			CompanyID:        c.CompanyID,
			Name:             name,
			Title:            title,
			LinkedIn:         r.URL,
			Sources:          []string{s.Name()},
			ReasonDiscovered: fmt.Sprintf("Discovered as %s via LinkedIn Employees", title),
			CreatedAt:        now,
			UpdatedAt:        now,
			Evidence: []PersonEvidence{
				{
					Source:        s.Name(),
					Type:          evidenceTypeLabel(s.Name()),
					URL:           r.URL,
					MatchedText:   r.Title + " - " + r.Snippet,
					Confidence:    baseConfidence(s.Name()),
					ParserVersion: ParserVersion,
					ExtractedAt:   now,
				},
			},
		}
		out = append(out, p)
	}
	return out, nil
}

// --- LinkedIn Search Source ---
type linkedinSearchSource struct {
	searcher *search.Searcher
}

func newLinkedInSearchSource(searcher *search.Searcher) Source {
	return &linkedinSearchSource{searcher: searcher}
}

func (s *linkedinSearchSource) Name() string { return SourceLinkedInSearch }

func (s *linkedinSearchSource) Find(ctx context.Context, c CompanyInput, roles []string) ([]Person, error) {
	if s.searcher == nil {
		return nil, nil
	}

	isMock := strings.ToLower(os.Getenv("MOCK_LINKEDIN")) == "true"
	if isMock {
		now := time.Now().UTC()
		return []Person{
			{
				CompanyID:        c.CompanyID,
				Name:             "John Smith",
				Title:            "CTO",
				LinkedIn:         "https://linkedin.com/in/johncto",
				Sources:          []string{s.Name()},
				ReasonDiscovered: "Discovered as CTO via LinkedIn Search",
				CreatedAt:        now,
				UpdatedAt:        now,
				Evidence: []PersonEvidence{
					{
						Source:        s.Name(),
						Type:          evidenceTypeLabel(s.Name()),
						URL:           "https://linkedin.com/in/johncto",
						MatchedText:   "John Smith - CTO - Acme | LinkedIn",
						Confidence:    baseConfidence(s.Name()),
						ParserVersion: ParserVersion,
						ExtractedAt:   now,
					},
				},
			},
		}, nil
	}

	query := fmt.Sprintf(`site:linkedin.com/in/ "%s"`, c.CompanyName)
	res, err := s.searcher.Search(ctx, query)
	if err != nil || len(res) == 0 {
		return nil, err
	}

	var out []Person
	now := time.Now().UTC()
	for _, r := range res {
		name, title, ok := parseLinkedInProfile(r, c.CompanyName)
		if !ok {
			continue
		}
		p := Person{
			CompanyID:        c.CompanyID,
			Name:             name,
			Title:            title,
			LinkedIn:         r.URL,
			Sources:          []string{s.Name()},
			ReasonDiscovered: fmt.Sprintf("Discovered as %s via LinkedIn Search", title),
			CreatedAt:        now,
			UpdatedAt:        now,
			Evidence: []PersonEvidence{
				{
					Source:        s.Name(),
					Type:          evidenceTypeLabel(s.Name()),
					URL:           r.URL,
					MatchedText:   r.Title + " - " + r.Snippet,
					Confidence:    baseConfidence(s.Name()),
					ParserVersion: ParserVersion,
					ExtractedAt:   now,
				},
			},
		}
		out = append(out, p)
	}
	return out, nil
}

// --- GitHub Organization Source ---
type githubSource struct {
	searcher *search.Searcher
	fetcher  gather.Fetcher
}

func newGitHubSource(searcher *search.Searcher, fetcher gather.Fetcher) Source {
	return &githubSource{searcher: searcher, fetcher: fetcher}
}

func (s *githubSource) Name() string { return SourceGitHub }

func (s *githubSource) Find(ctx context.Context, c CompanyInput, roles []string) ([]Person, error) {
	if s.searcher == nil {
		return nil, nil
	}

	isMock := strings.ToLower(os.Getenv("MOCK_LINKEDIN")) == "true"
	if isMock {
		now := time.Now().UTC()
		return []Person{
			{
				CompanyID:        c.CompanyID,
				Name:             "Carol Github",
				Title:            "Staff Engineer",
				Sources:          []string{s.Name()},
				ReasonDiscovered: "Discovered as Staff Engineer via GitHub",
				CreatedAt:        now,
				UpdatedAt:        now,
				Evidence: []PersonEvidence{
					{
						Source:        s.Name(),
						Type:          evidenceTypeLabel(s.Name()),
						URL:           "https://github.com/carolgit",
						MatchedText:   "Carol Github, Staff Engineer @ Acme",
						Confidence:    baseConfidence(s.Name()),
						ParserVersion: ParserVersion,
						ExtractedAt:   now,
					},
				},
			},
		}, nil
	}

	if s.fetcher == nil {
		return nil, nil
	}

	query := fmt.Sprintf(`site:github.com "%s"`, c.CompanyName)
	res, err := s.searcher.Search(ctx, query)
	if err != nil || len(res) == 0 {
		return nil, err
	}

	var out []Person
	now := time.Now().UTC()
	for i, r := range res {
		if i >= 3 { // limit fetches to avoid rate limits
			break
		}
		page, err := s.fetcher.Fetch(ctx, r.URL)
		if err != nil {
			continue
		}
		for _, sp := range extractPeopleFromPage(page, roles, c.CompanyName) {
			p := Person{
				CompanyID:        c.CompanyID,
				Name:             sp.Name,
				Title:            sp.Title,
				Sources:          []string{s.Name()},
				ReasonDiscovered: fmt.Sprintf("Discovered as %s via GitHub", sp.Title),
				CreatedAt:        now,
				UpdatedAt:        now,
				Evidence: []PersonEvidence{
					{
						Source:        s.Name(),
						Type:          evidenceTypeLabel(s.Name()),
						URL:           r.URL,
						MatchedText:   sp.Matched,
						Confidence:    baseConfidence(s.Name()),
						ParserVersion: ParserVersion,
						ExtractedAt:   now,
					},
				},
			}
			out = append(out, p)
		}
	}
	return out, nil
}

// --- Blog Author Source ---
type blogAuthorSource struct {
	searcher *search.Searcher
	fetcher  gather.Fetcher
}

func newBlogAuthorSource(searcher *search.Searcher, fetcher gather.Fetcher) Source {
	return &blogAuthorSource{searcher: searcher, fetcher: fetcher}
}

func (s *blogAuthorSource) Name() string { return SourceBlog }

func (s *blogAuthorSource) Find(ctx context.Context, c CompanyInput, roles []string) ([]Person, error) {
	if s.searcher == nil {
		return nil, nil
	}

	isMock := strings.ToLower(os.Getenv("MOCK_LINKEDIN")) == "true"
	if isMock {
		now := time.Now().UTC()
		return []Person{
			{
				CompanyID:        c.CompanyID,
				Name:             "Bob Blog",
				Title:            "Payments Lead",
				Sources:          []string{s.Name()},
				ReasonDiscovered: "Discovered as Payments Lead via Blog",
				CreatedAt:        now,
				UpdatedAt:        now,
				Evidence: []PersonEvidence{
					{
						Source:        s.Name(),
						Type:          evidenceTypeLabel(s.Name()),
						URL:           "https://acme.com/blog/payments-architecture",
						MatchedText:   "Written by Bob Blog, Payments Lead",
						Confidence:    baseConfidence(s.Name()),
						ParserVersion: ParserVersion,
						ExtractedAt:   now,
					},
				},
			},
		}, nil
	}

	if s.fetcher == nil {
		return nil, nil
	}

	domain := emailDomain(c.Website)
	if domain == "" {
		return nil, nil
	}

	query := fmt.Sprintf(`site:%s blog OR engineering`, domain)
	res, err := s.searcher.Search(ctx, query)
	if err != nil || len(res) == 0 {
		return nil, err
	}

	var out []Person
	now := time.Now().UTC()
	for i, r := range res {
		if i >= 3 {
			break
		}
		page, err := s.fetcher.Fetch(ctx, r.URL)
		if err != nil {
			continue
		}
		for _, sp := range extractPeopleFromPage(page, roles, c.CompanyName) {
			p := Person{
				CompanyID:        c.CompanyID,
				Name:             sp.Name,
				Title:            sp.Title,
				Sources:          []string{s.Name()},
				ReasonDiscovered: fmt.Sprintf("Discovered as %s via Blog", sp.Title),
				CreatedAt:        now,
				UpdatedAt:        now,
				Evidence: []PersonEvidence{
					{
						Source:        s.Name(),
						Type:          evidenceTypeLabel(s.Name()),
						URL:           r.URL,
						MatchedText:   sp.Matched,
						Confidence:    baseConfidence(s.Name()),
						ParserVersion: ParserVersion,
						ExtractedAt:   now,
					},
				},
			}
			out = append(out, p)
		}
	}
	return out, nil
}

// --- Press Releases Source ---
type pressReleasesSource struct {
	searcher *search.Searcher
	fetcher  gather.Fetcher
}

func newPressReleasesSource(searcher *search.Searcher, fetcher gather.Fetcher) Source {
	return &pressReleasesSource{searcher: searcher, fetcher: fetcher}
}

func (s *pressReleasesSource) Name() string { return SourcePressReleases }

func (s *pressReleasesSource) Find(ctx context.Context, c CompanyInput, roles []string) ([]Person, error) {
	if s.searcher == nil {
		return nil, nil
	}

	isMock := strings.ToLower(os.Getenv("MOCK_LINKEDIN")) == "true"
	if isMock {
		now := time.Now().UTC()
		return []Person{
			{
				CompanyID:        c.CompanyID,
				Name:             "Peter Press",
				Title:            "VP Product",
				Sources:          []string{s.Name()},
				ReasonDiscovered: "Discovered as VP Product via Press Releases",
				CreatedAt:        now,
				UpdatedAt:        now,
				Evidence: []PersonEvidence{
					{
						Source:        s.Name(),
						Type:          evidenceTypeLabel(s.Name()),
						URL:           "https://acme.com/news/series-a",
						MatchedText:   "Peter Press, VP Product of Acme, commented...",
						Confidence:    baseConfidence(s.Name()),
						ParserVersion: ParserVersion,
						ExtractedAt:   now,
					},
				},
			},
		}, nil
	}

	if s.fetcher == nil {
		return nil, nil
	}

	domain := emailDomain(c.Website)
	if domain == "" {
		return nil, nil
	}

	query := fmt.Sprintf(`site:%s "press release" OR "newsroom"`, domain)
	res, err := s.searcher.Search(ctx, query)
	if err != nil || len(res) == 0 {
		return nil, err
	}

	var out []Person
	now := time.Now().UTC()
	for i, r := range res {
		if i >= 3 {
			break
		}
		page, err := s.fetcher.Fetch(ctx, r.URL)
		if err != nil {
			continue
		}
		for _, sp := range extractPeopleFromPage(page, roles, c.CompanyName) {
			p := Person{
				CompanyID:        c.CompanyID,
				Name:             sp.Name,
				Title:            sp.Title,
				Sources:          []string{s.Name()},
				ReasonDiscovered: fmt.Sprintf("Discovered as %s via Press Releases", sp.Title),
				CreatedAt:        now,
				UpdatedAt:        now,
				Evidence: []PersonEvidence{
					{
						Source:        s.Name(),
						Type:          evidenceTypeLabel(s.Name()),
						URL:           r.URL,
						MatchedText:   sp.Matched,
						Confidence:    baseConfidence(s.Name()),
						ParserVersion: ParserVersion,
						ExtractedAt:   now,
					},
				},
			}
			out = append(out, p)
		}
	}
	return out, nil
}

// --- Conference Speakers Source ---
type conferenceSource struct {
	searcher *search.Searcher
	fetcher  gather.Fetcher
}

func newConferenceSource(searcher *search.Searcher, fetcher gather.Fetcher) Source {
	return &conferenceSource{searcher: searcher, fetcher: fetcher}
}

func (s *conferenceSource) Name() string { return SourceConference }

func (s *conferenceSource) Find(ctx context.Context, c CompanyInput, roles []string) ([]Person, error) {
	if s.searcher == nil {
		return nil, nil
	}

	isMock := strings.ToLower(os.Getenv("MOCK_LINKEDIN")) == "true"
	if isMock {
		now := time.Now().UTC()
		return []Person{
			{
				CompanyID:        c.CompanyID,
				Name:             "Sam Speaker",
				Title:            "Developer Relations",
				Sources:          []string{s.Name()},
				ReasonDiscovered: "Discovered as Developer Relations via Conference",
				CreatedAt:        now,
				UpdatedAt:        now,
				Evidence: []PersonEvidence{
					{
						Source:        s.Name(),
						Type:          evidenceTypeLabel(s.Name()),
						URL:           "https://kubecon.com/speakers",
						MatchedText:   "Sam Speaker, Developer Relations at Acme",
						Confidence:    baseConfidence(s.Name()),
						ParserVersion: ParserVersion,
						ExtractedAt:   now,
					},
				},
			},
		}, nil
	}

	if s.fetcher == nil {
		return nil, nil
	}

	query := fmt.Sprintf(`"%s" speaker OR conference`, c.CompanyName)
	res, err := s.searcher.Search(ctx, query)
	if err != nil || len(res) == 0 {
		return nil, err
	}

	var out []Person
	now := time.Now().UTC()
	for i, r := range res {
		if i >= 3 {
			break
		}
		page, err := s.fetcher.Fetch(ctx, r.URL)
		if err != nil {
			continue
		}
		for _, sp := range extractPeopleFromPage(page, roles, c.CompanyName) {
			p := Person{
				CompanyID:        c.CompanyID,
				Name:             sp.Name,
				Title:            sp.Title,
				Sources:          []string{s.Name()},
				ReasonDiscovered: fmt.Sprintf("Discovered as %s via Conference", sp.Title),
				CreatedAt:        now,
				UpdatedAt:        now,
				Evidence: []PersonEvidence{
					{
						Source:        s.Name(),
						Type:          evidenceTypeLabel(s.Name()),
						URL:           r.URL,
						MatchedText:   sp.Matched,
						Confidence:    baseConfidence(s.Name()),
						ParserVersion: ParserVersion,
						ExtractedAt:   now,
					},
				},
			}
			out = append(out, p)
		}
	}
	return out, nil
}

// parseLinkedInProfile extracts a person's name and title from search results.
func parseLinkedInProfile(r search.Result, companyName string) (name, title string, ok bool) {
	if !strings.Contains(r.URL, "linkedin.com/in/") {
		return "", "", false
	}
	
	t := r.Title
	for _, suffix := range []string{" | LinkedIn", " - LinkedIn", " | linkedin", " - linkedin"} {
		if idx := strings.Index(strings.ToLower(t), suffix); idx >= 0 {
			t = t[:idx]
		}
	}
	
	parts := strings.FieldsFunc(t, func(rn rune) bool {
		// LinkedIn titles separate name from role with a hyphen, an en dash, or a
		// pipe ("Jane Doe – VP Sales", "Jane Doe | Acme").
		return rn == '-' || rn == '–' || rn == '|'
	})
	if len(parts) == 0 {
		return "", "", false
	}
	
	name = strings.TrimSpace(parts[0])
	if len(parts) > 1 {
		title = strings.TrimSpace(parts[1])
	}
	
	if title == "" {
		if idx := strings.Index(t, ","); idx > 0 {
			name = strings.TrimSpace(t[:idx])
			title = strings.TrimSpace(t[idx+1:])
		}
	}
	
	name = strings.TrimSpace(name)
	title = normalizeTitle(title)
	
	if name == "" || !looksLikeName(name, companyName) {
		return "", "", false
	}
	return name, title, true
}
