package people

import (
	"context"
	"net/url"
	"strings"

	"github.com/rakshityadav1868/ai-lead-generation/internal/research/gather"
)

// peoplePathKeywords mark website paths likely to name people.
var peoplePathKeywords = []string{
	"team", "about", "leadership", "people", "founders", "management",
	"company", "who-we-are", "our-team",
}

// teamPaths are probed first by the team-page source (higher-signal than a
// generic homepage crawl).
var teamPaths = []string{
	"/team", "/our-team", "/leadership", "/about/team", "/company/team",
	"/people", "/founders", "/management",
}

// aboutPaths back the website source's broader crawl.
var aboutPaths = []string{
	"/about", "/about-us", "/company", "/who-we-are",
}

// httpSource is the shared HTTP page-scraping Source used by both the team-page
// and website sources. It differs only in name and which paths it prioritises —
// it never touches a browser, so it is immune to LinkedIn cooldowns.
type httpSource struct {
	name     string
	fetcher  gather.Fetcher
	maxPages int
	// paths are the well-known relative paths probed for this source, in order.
	paths []string
	// followHomeLinks, when true, also crawls people-looking links found on the
	// homepage (the website source does this; the team-page source does not).
	followHomeLinks bool
}

func (s *httpSource) Name() string { return s.name }

func (s *httpSource) Find(ctx context.Context, c CompanyInput, roles []string) ([]Person, error) {
	if strings.TrimSpace(c.Website) == "" {
		return nil, nil
	}
	pages := s.gather(ctx, c.Website)
	var out []Person
	seen := make(map[string]bool)
	for _, page := range pages {
		for _, sp := range extractPeopleFromPage(page, roles) {
			key := strings.ToLower(sp.Name)
			if seen[key] {
				continue
			}
			seen[key] = true
			out = append(out, Person{
				CompanyID: c.CompanyID,
				Name:      sp.Name,
				Title:     sp.Title,
				Website:   page.URL,
				Sources:   []string{s.name},
			})
		}
	}
	return out, nil
}

// gather fetches the candidate pages for this source: the source's well-known
// paths, plus (for the website source) people-looking homepage links.
func (s *httpSource) gather(ctx context.Context, website string) []*gather.FetchedPage {
	if s.fetcher == nil {
		return nil
	}
	var pages []*gather.FetchedPage
	seen := make(map[string]bool)

	add := func(page *gather.FetchedPage) {
		if page == nil || strings.TrimSpace(page.Markdown) == "" {
			return
		}
		if key := normURL(page.URL); key == "" || seen[key] {
			return
		} else {
			seen[key] = true
		}
		pages = append(pages, page)
	}

	var candidates []string
	if s.followHomeLinks {
		if home, err := s.fetcher.Fetch(ctx, website); err == nil && home != nil {
			add(home)
			for _, link := range home.Links {
				if isPeoplePath(link) {
					candidates = append(candidates, link)
				}
			}
		}
	}
	for _, p := range s.paths {
		if joined := joinURLPath(website, p); joined != "" {
			candidates = append(candidates, joined)
		}
	}

	for _, cand := range candidates {
		if len(pages) >= s.maxPages {
			break
		}
		if key := normURL(cand); key == "" || seen[key] {
			continue
		}
		page, err := s.fetcher.Fetch(ctx, cand)
		if err != nil {
			continue
		}
		add(page)
	}
	return pages
}

// newTeamPageSource probes the well-known team/leadership paths.
func newTeamPageSource(fetcher gather.Fetcher, maxPages int) Source {
	return &httpSource{
		name:            SourceTeamPage,
		fetcher:         fetcher,
		maxPages:        maxPages,
		paths:           teamPaths,
		followHomeLinks: false,
	}
}

// newWebsiteSource crawls the homepage plus about/company pages and any
// people-looking links it discovers.
func newWebsiteSource(fetcher gather.Fetcher, maxPages int) Source {
	return &httpSource{
		name:            SourceWebsite,
		fetcher:         fetcher,
		maxPages:        maxPages,
		paths:           aboutPaths,
		followHomeLinks: true,
	}
}

func isPeoplePath(link string) bool {
	u, err := url.Parse(link)
	if err != nil {
		return false
	}
	path := strings.ToLower(strings.Trim(u.Path, "/"))
	if path == "" {
		return false
	}
	for _, kw := range peoplePathKeywords {
		if strings.Contains(path, kw) {
			return true
		}
	}
	return false
}

func joinURLPath(website, p string) string {
	w := strings.TrimSpace(website)
	if w == "" {
		return ""
	}
	if !strings.HasPrefix(w, "http://") && !strings.HasPrefix(w, "https://") {
		w = "https://" + w
	}
	u, err := url.Parse(w)
	if err != nil {
		return ""
	}
	u.Path = strings.TrimSuffix(u.Path, "/") + p
	u.RawQuery = ""
	u.Fragment = ""
	return u.String()
}

func normURL(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return strings.ToLower(strings.TrimSpace(raw))
	}
	u.Fragment = ""
	u.RawQuery = ""
	host := strings.TrimPrefix(strings.ToLower(u.Host), "www.")
	path := strings.TrimSuffix(u.Path, "/")
	return host + path
}
