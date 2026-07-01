package classifier

import (
	"context"
	"net/url"
	"strings"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/search"
)

type PageType string

const (
	CompanyHomepage      PageType = "CompanyHomepage"
	CompanyProfile       PageType = "CompanyProfile"
	StartupDirectory     PageType = "StartupDirectory"
	FundingProfile       PageType = "FundingProfile"
	Blog                 PageType = "Blog"
	Documentation        PageType = "Documentation"
	Tutorial             PageType = "Tutorial"
	Comparison           PageType = "Comparison"
	News                 PageType = "News"
	GitHubRepository     PageType = "GitHubRepository"
	OSSProject           PageType = "OSSProject"
	RedditDiscussion     PageType = "RedditDiscussion"
	HackerNewsDiscussion PageType = "HackerNewsDiscussion"
	CommunityForum       PageType = "CommunityForum"
	Marketplace          PageType = "Marketplace"
	PersonalWebsite      PageType = "PersonalWebsite"
	University           PageType = "University"
	Government           PageType = "Government"
	LinkedInPost         PageType = "LinkedInPost"
	Unknown              PageType = "Unknown"
)

// Classifier handles classification of search results deterministically.
type Classifier struct{}

func New() *Classifier {
	return &Classifier{}
}

// Classify classifies a search result using deterministic heuristics only.
func (c *Classifier) Classify(ctx context.Context, res search.Result) PageType {
	u, err := url.Parse(res.URL)
	if err != nil {
		return Unknown
	}
	host := strings.ToLower(u.Host)
	path := strings.ToLower(u.Path)
	title := strings.ToLower(res.Title)
	snippet := strings.ToLower(res.Snippet)

	// 1. Social/Discussion platforms
	if strings.Contains(host, "linkedin.com") {
		if strings.Contains(path, "/posts/") || strings.Contains(path, "/feed/update/") || strings.Contains(path, "/detail/recent-activity/") {
			return LinkedInPost
		}
	}
	if strings.Contains(host, "reddit.com") {
		return RedditDiscussion
	}
	if strings.Contains(host, "news.ycombinator.com") {
		return HackerNewsDiscussion
	}
	if strings.Contains(host, "stackoverflow.com") || strings.Contains(host, "quora.com") || strings.Contains(host, "discord.com") {
		return CommunityForum
	}

	// 2. Universities & Government
	if strings.HasSuffix(host, ".edu") || strings.Contains(host, "edu.") {
		return University
	}
	if strings.HasSuffix(host, ".gov") || strings.HasSuffix(host, ".mil") || strings.Contains(host, "gov.") {
		return Government
	}

	// 3. GitHub
	if strings.Contains(host, "github.com") {
		parts := strings.Split(strings.Trim(path, "/"), "/")
		if len(parts) >= 2 {
			if strings.Contains(title, "library") || strings.Contains(snippet, "open source") || strings.Contains(snippet, "oss") || strings.Contains(title, "sdk") {
				return OSSProject
			}
			return GitHubRepository
		}
		return CompanyProfile // github org/user page
	}

	// 4. Crunchbase
	if strings.Contains(host, "crunchbase.com") {
		if strings.Contains(path, "/organization/") || strings.Contains(path, "/org/") {
			if strings.Contains(snippet, "funding") || strings.Contains(snippet, "raised") || strings.Contains(snippet, "invest") {
				return FundingProfile
			}
			return CompanyProfile
		}
		return StartupDirectory
	}

	// 5. Y Combinator
	if strings.Contains(host, "ycombinator.com") {
		if strings.Contains(path, "/companies/") || strings.Contains(path, "/companies") {
			if path == "/companies" || path == "/companies/" {
				return StartupDirectory
			}
			return CompanyProfile
		}
		return StartupDirectory
	}

	// 6. Product Hunt
	if strings.Contains(host, "producthunt.com") {
		if strings.Contains(path, "/products/") || strings.Contains(path, "/posts/") {
			return CompanyProfile
		}
		return Marketplace
	}

	// 7. General paths
	// Comparison
	if strings.Contains(path, "/compare") || strings.Contains(path, "/vs/") || strings.Contains(path, "-vs-") || strings.Contains(path, "/alternatives") || strings.Contains(title, " vs ") || strings.Contains(title, " alternative") || strings.Contains(title, " comparison") {
		return Comparison
	}
	// Blog
	if strings.Contains(path, "/blog") || strings.Contains(path, "/articles") || strings.Contains(path, "/posts/") || strings.Contains(host, "medium.com") || strings.Contains(host, "substack.com") {
		return Blog
	}
	// Tutorial
	if strings.Contains(path, "/tutorial") || strings.Contains(path, "/tutorials/") || strings.Contains(path, "/how-to/") || strings.Contains(path, "/learn/") {
		return Tutorial
	}
	// Docs
	if strings.Contains(path, "/docs") || strings.Contains(path, "/documentation") || strings.Contains(path, "/reference") || strings.Contains(path, "/api-reference") || strings.Contains(path, "/guide") || strings.Contains(path, "/guides") {
		return Documentation
	}
	// News
	if strings.Contains(path, "/news") || strings.Contains(path, "/press") || strings.Contains(host, "techcrunch.com") || strings.Contains(host, "venturebeat.com") || strings.Contains(host, "forbes.com") {
		return News
	}
	// Marketplace
	if strings.Contains(path, "/marketplace") || strings.Contains(path, "/appstore") || strings.Contains(path, "/integrations") || strings.Contains(host, "g2.com") || strings.Contains(host, "capterra.com") {
		return Marketplace
	}

	// 8. Company Homepage / Personal website
	if path == "" || path == "/" {
		if strings.Contains(title, "blog") || strings.Contains(title, "portfolio") || strings.Contains(title, "personal site") {
			return PersonalWebsite
		}
		return CompanyHomepage
	}

	return Unknown
}
