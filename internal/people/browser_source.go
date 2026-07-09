package people

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/linkedin/browser"
)

type linkedinBrowserSource struct {
	browser browser.Browser
	mu      sync.Mutex
}

func NewLinkedInBrowserSource(b browser.Browser) Source {
	return &linkedinBrowserSource{
		browser: b,
	}
}

func (s *linkedinBrowserSource) Name() string { return SourceLinkedInBrowser }

func (s *linkedinBrowserSource) Find(ctx context.Context, c CompanyInput, roles []string) ([]Person, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	companyURL := resolveLinkedInCompanyURL(c)
	if companyURL == "" {
		return nil, nil
	}

	if !strings.HasSuffix(companyURL, "/") {
		companyURL += "/"
	}
	peopleURL := companyURL + "people/"

	// Navigate to the company's people tab
	err := s.browser.Navigate(peopleURL)
	if err != nil {
		return nil, fmt.Errorf("linkedin browser source: failed to navigate: %w", err)
	}

	// Wait for the people tab contents to load
	time.Sleep(3 * time.Second)

	// Scroll a few times to load more cards
	for i := 0; i < 3; i++ {
		s.browser.Evaluate("window.scrollTo(0, document.body.scrollHeight)", nil)
		time.Sleep(1500 * time.Millisecond)
	}

	// Evaluate JavaScript in page context to scrape matching cards
	var crawled []struct {
		Name  string `json:"name"`
		Title string `json:"title"`
		URL   string `json:"url"`
	}

	jsQuery := `
		(function() {
			var cards = Array.from(document.querySelectorAll('.org-people-profile-card__profile-card-spacing, [class*="org-people-profile-card"], .org-people-profiles-module__profile-card'));
			return cards.map(function(el) {
				var nameEl = el.querySelector('.org-people-profile-card__profile-title, [class*="profile-card__name"], [class*="profile-title"], .lt-line-clamp');
				var titleEl = el.querySelector('.org-people-profile-card__profile-info-subtitle, [class*="profile-card__title"], [class*="profile-info-subtitle"], [class*="subtitle"]');
				var linkEl = el.querySelector('a[href*="/in/"]');
				return {
					name: nameEl ? nameEl.innerText.trim() : '',
					title: titleEl ? titleEl.innerText.trim() : '',
					url: linkEl ? linkEl.href : ''
				};
			}).filter(function(p) {
				return p.name && p.title;
			});
		})()
	`

	err = s.browser.Evaluate(jsQuery, &crawled)
	if err != nil {
		return nil, fmt.Errorf("linkedin browser source: evaluate scrape failed: %w", err)
	}

	var out []Person
	now := time.Now().UTC()
	for _, raw := range crawled {
		if !titleMatchesRoles(raw.Title, roles) {
			continue
		}

		p := Person{
			CompanyID:        c.CompanyID,
			Name:             raw.Name,
			Title:            raw.Title,
			LinkedIn:         raw.URL,
			Sources:          []string{s.Name()},
			ReasonDiscovered: fmt.Sprintf("Discovered as %s via LinkedIn Browser scraper", raw.Title),
			CreatedAt:        now,
			UpdatedAt:        now,
			Evidence: []PersonEvidence{
				{
					Source:        s.Name(),
					Type:          evidenceTypeLabel(s.Name()),
					URL:           peopleURL,
					MatchedText:   fmt.Sprintf("%s — %s at %s | LinkedIn", raw.Name, raw.Title, c.CompanyName),
					Confidence:    baseConfidence(s.Name()),
					ParserVersion: ParserVersion,
					ExtractedAt:   now,
				},
			},
		}
		out = append(out, p)
	}

	// Small delay to behave like a good crawler
	time.Sleep(3 * time.Second)

	return out, nil
}

func resolveLinkedInCompanyURL(c CompanyInput) string {
	url := c.LinkedInURL
	if url == "" {
		url = c.CompanyID
	}
	if !strings.Contains(url, "linkedin.com/company/") {
		return ""
	}
	return url
}

func titleMatchesRoles(title string, roles []string) bool {
	tLower := strings.ToLower(title)
	for _, r := range roles {
		rLower := strings.ToLower(r)
		if strings.Contains(tLower, rLower) || strings.Contains(rLower, tLower) {
			return true
		}
	}
	return false
}
