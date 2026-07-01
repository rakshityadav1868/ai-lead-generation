package entity

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"strings"

	"github.com/rakshityadav1868/ai-lead-generation/internal/business/llm"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/classifier"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/providers"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/search"
)

type EntityMention struct {
	Company             string                 `json:"company"`
	SourceURL           string                 `json:"source_url"`
	PageType            classifier.PageType    `json:"page_type"`
	Snippet             string                 `json:"snippet"`
	Title               string                 `json:"title"`
	Provider            string                 `json:"provider"`
	MentionContext      string                 `json:"mention_context"`
	MentionType         string                 `json:"mention_type"` // e.g. "Primary", "Comparison", "Contextual"
	MentionConfidence   int                    `json:"mention_confidence"`
	QueryString         string                 `json:"query_string"`
	Author              string                 `json:"author,omitempty"`
	PostDate            string                 `json:"post_date,omitempty"`
	ReactionCount       int                    `json:"reaction_count,omitempty"`
	CommentCount        int                    `json:"comment_count,omitempty"`
	CompanyLinkedInURL  string                 `json:"company_linkedin_url,omitempty"`
	ReferencedCompanies []string               `json:"referenced_companies,omitempty"`
	DiscoverySource     string                 `json:"discovery_source,omitempty"`
	Signals             []providers.SignalInfo `json:"signals,omitempty"`
	PublisherCompany    string                 `json:"publisher_company,omitempty"`
	MentionedCompanies  []string               `json:"mentioned_companies,omitempty"`
}

type Extractor struct {
	provider llm.Provider
}

func New(provider llm.Provider) *Extractor {
	return &Extractor{provider: provider}
}

// Extract extracts organization mentions from a search result using a deterministic pipeline, falling back to LLM.
func (e *Extractor) Extract(ctx context.Context, res search.Result, pageType classifier.PageType, queryString string, provider string, intentType string) []EntityMention {
	// Issue 2: Reject personal profile URLs immediately
	lowerURL := strings.ToLower(res.URL)
	if strings.Contains(lowerURL, "linkedin.com/in/") || strings.Contains(lowerURL, "linkedin.com/pub/") {
		return nil
	}

	if pageType == classifier.LinkedInPost {
		return e.extractLinkedInPost(ctx, res, queryString, provider, intentType)
	}

	// 1. Known Provider Parsing (Crunchbase, YC, LinkedIn, Product Hunt, GitHub Org, Company Homepage)
	mentions := e.extractDeterministic(res, pageType, queryString, provider)
	if len(mentions) > 0 {
		for i := range mentions {
			mentions[i].PublisherCompany = mentions[i].Company
		}
		return mentions
	}

	// 2. Canonical Domain & og:site_name (from host/title)
	mentions = e.extractCanonicalDomain(res, pageType, queryString, provider)
	if len(mentions) > 0 {
		for i := range mentions {
			mentions[i].PublisherCompany = mentions[i].Company
		}
		return mentions
	}

	// 3. Deterministic NER (checks for corporate designations)
	mentions = e.extractNER(res, pageType, queryString, provider)
	if len(mentions) > 0 {
		for i := range mentions {
			mentions[i].PublisherCompany = mentions[i].Company
		}
		return mentions
	}

	// 4. Fallback to LLM as absolute last resort (only if zero companies found)
	mentions = e.extractLLM(ctx, res, pageType, queryString, provider)
	for i := range mentions {
		mentions[i].PublisherCompany = mentions[i].Company
	}
	return mentions
}

func (e *Extractor) extractDeterministic(res search.Result, pageType classifier.PageType, queryString string, provider string) []EntityMention {
	u, err := url.Parse(res.URL)
	if err != nil || u.Host == "" {
		return nil
	}
	host := strings.ToLower(u.Host)
	path := strings.ToLower(u.Path)

	// Crunchbase
	if strings.Contains(host, "crunchbase.com") {
		if strings.Contains(path, "/organization/") || strings.Contains(path, "/org/") {
			slug := extractSlug(res.URL, "/organization/", "/org/")
			if slug != "" {
				name := providers.CleanNameFromSlug(slug)
				return []EntityMention{{
					Company:           name,
					SourceURL:         res.URL,
					PageType:          pageType,
					Snippet:           res.Snippet,
					Title:             res.Title,
					Provider:          provider,
					MentionContext:    res.Snippet,
					MentionType:       "Primary",
					MentionConfidence: 100,
					QueryString:       queryString,
				}}
			}
		}
	}

	// Y Combinator
	if strings.Contains(host, "ycombinator.com") {
		if strings.Contains(path, "/companies/") {
			slug := extractSlug(res.URL, "/companies/", "")
			if slug != "" {
				name := providers.CleanNameFromSlug(slug)
				return []EntityMention{{
					Company:           name,
					SourceURL:         res.URL,
					PageType:          pageType,
					Snippet:           res.Snippet,
					Title:             res.Title,
					Provider:          provider,
					MentionContext:    res.Snippet,
					MentionType:       "Primary",
					MentionConfidence: 100,
					QueryString:       queryString,
				}}
			}
		}
	}

	// LinkedIn
	if strings.Contains(host, "linkedin.com") {
		if strings.Contains(path, "/company/") {
			slug := extractSlug(res.URL, "/company/", "")
			if slug != "" {
				name := providers.CleanNameFromSlug(slug)
				return []EntityMention{{
					Company:           name,
					SourceURL:         res.URL,
					PageType:          pageType,
					Snippet:           res.Snippet,
					Title:             res.Title,
					Provider:          provider,
					MentionContext:    res.Snippet,
					MentionType:       "Primary",
					MentionConfidence: 100,
					QueryString:       queryString,
				}}
			}
		}
	}

	// Product Hunt
	if strings.Contains(host, "producthunt.com") {
		if strings.Contains(path, "/products/") || strings.Contains(path, "/posts/") {
			slug := extractSlug(res.URL, "/products/", "/posts/")
			if slug != "" {
				name := providers.CleanNameFromSlug(slug)
				return []EntityMention{{
					Company:           name,
					SourceURL:         res.URL,
					PageType:          pageType,
					Snippet:           res.Snippet,
					Title:             res.Title,
					Provider:          provider,
					MentionContext:    res.Snippet,
					MentionType:       "Primary",
					MentionConfidence: 100,
					QueryString:       queryString,
				}}
			}
		}
	}

	// GitHub Organization
	if strings.Contains(host, "github.com") {
		parts := strings.Split(strings.Trim(path, "/"), "/")
		if len(parts) > 0 && parts[0] != "" {
			name := providers.CleanNameFromSlug(parts[0])
			blocked := map[string]bool{
				"features": true, "pricing": true, "search": true, "trending": true,
				"explore": true, "marketplace": true, "login": true, "join": true,
				"about": true, "security": true, "customer-stories": true,
			}
			if !blocked[strings.ToLower(name)] {
				return []EntityMention{{
					Company:           name,
					SourceURL:         res.URL,
					PageType:          pageType,
					Snippet:           res.Snippet,
					Title:             res.Title,
					Provider:          provider,
					MentionContext:    res.Snippet,
					MentionType:       "Primary",
					MentionConfidence: 90,
					QueryString:       queryString,
				}}
			}
		}
	}

	// Company Homepage
	if pageType == classifier.CompanyHomepage {
		name := providers.CleanNameFromDomain(u.Host)
		if name != "" {
			return []EntityMention{{
				Company:           name,
				SourceURL:         res.URL,
				PageType:          pageType,
				Snippet:           res.Snippet,
				Title:             res.Title,
				Provider:          provider,
				MentionContext:    res.Snippet,
				MentionType:       "Primary",
				MentionConfidence: 95,
				QueryString:       queryString,
			}}
		}
	}

	return nil
}

func (e *Extractor) extractCanonicalDomain(res search.Result, pageType classifier.PageType, queryString string, provider string) []EntityMention {
	u, err := url.Parse(res.URL)
	if err != nil || u.Host == "" {
		return nil
	}
	host := strings.ToLower(u.Host)
	if strings.Contains(host, "crunchbase.com") || strings.Contains(host, "linkedin.com") || strings.Contains(host, "ycombinator.com") || strings.Contains(host, "producthunt.com") || strings.Contains(host, "github.com") || strings.Contains(host, "reddit.com") || strings.Contains(host, "twitter.com") || strings.Contains(host, "x.com") || strings.Contains(host, "youtube.com") || strings.Contains(host, "dev.to") || strings.Contains(host, "medium.com") || strings.Contains(host, "substack.com") {
		return nil
	}

	name := providers.CleanNameFromDomain(u.Host)
	if name != "" {
		return []EntityMention{{
			Company:           name,
			SourceURL:         res.URL,
			PageType:          pageType,
			Snippet:           res.Snippet,
			Title:             res.Title,
			Provider:          provider,
			MentionContext:    res.Snippet,
			MentionType:       "Primary",
			MentionConfidence: 85,
			QueryString:       queryString,
		}}
	}
	return nil
}

func (e *Extractor) extractNER(res search.Result, pageType classifier.PageType, queryString string, provider string) []EntityMention {
	title := res.Title
	rx := regexp.MustCompile(`\b([A-Z][a-zA-Z0-9-]{2,20}(?:\s+[A-Z][a-zA-Z0-9-]{1,20})*)\s+(Inc|LLC|Corp|Co|Ltd|Technologies|Software|Group|Systems|Labs|Solutions|Platform)\b`)
	matches := rx.FindStringSubmatch(title)
	if len(matches) > 2 {
		name := strings.TrimSpace(matches[1] + " " + matches[2])
		return []EntityMention{{
			Company:           name,
			SourceURL:         res.URL,
			PageType:          pageType,
			Snippet:           res.Snippet,
			Title:             res.Title,
			Provider:          provider,
			MentionContext:    res.Snippet,
			MentionType:       "Contextual",
			MentionConfidence: 80,
			QueryString:       queryString,
		}}
	}
	return nil
}

func (e *Extractor) extractLLM(ctx context.Context, res search.Result, pageType classifier.PageType, queryString string, provider string) []EntityMention {
	if e.provider == nil {
		return nil
	}

	systemPrompt := `You are a B2B SaaS organization extractor.
Given a page URL, Title, and Snippet, identify the publisher company/organization (the organization that owns/hosts the page or is the primary candidate company) and any other mentioned companies (e.g. clients, competitors, partners).

Rules:
- Do NOT extract authors, people names, or generic terms as companies.
- Publisher Company must be a real commercial organization (not a person name, blog, or news site).
- Output the result as a valid JSON object matching this schema exactly:
{
  "publisher_company": "Acme Corp",
  "mentioned_companies": ["Canva", "Adobe"]
}
- Respond ONLY with the JSON object. Do not wrap in markdown or add explanations.`

	userPrompt := fmt.Sprintf("URL: %s\nTitle: %s\nSnippet: %s", res.URL, res.Title, res.Snippet)

	resp, err := e.provider.Complete(ctx, llm.CompletionRequest{
		SystemPrompt: systemPrompt,
		UserPrompt:   userPrompt,
		MaxTokens:    250,
		Temperature:  0.1,
	})
	if err != nil {
		return nil
	}

	type generalLLMResp struct {
		PublisherCompany   string   `json:"publisher_company"`
		MentionedCompanies []string `json:"mentioned_companies"`
	}

	content := strings.TrimSpace(resp.Content)
	content = strings.TrimPrefix(content, "```json")
	content = strings.TrimPrefix(content, "```")
	content = strings.TrimSuffix(content, "```")
	content = strings.TrimSpace(content)

	var val generalLLMResp
	if err := json.Unmarshal([]byte(content), &val); err != nil {
		return nil
	}

	if val.PublisherCompany == "" {
		return nil
	}

	mentionType := "Contextual"
	if strings.Contains(strings.ToLower(res.Title), strings.ToLower(val.PublisherCompany)) {
		mentionType = "Primary"
	}

	return []EntityMention{{
		Company:             val.PublisherCompany,
		SourceURL:           res.URL,
		PageType:            pageType,
		Snippet:             res.Snippet,
		Title:               res.Title,
		Provider:            provider,
		MentionContext:      res.Snippet,
		MentionType:         mentionType,
		MentionConfidence:   75,
		QueryString:         queryString,
		PublisherCompany:    val.PublisherCompany,
		MentionedCompanies:  val.MentionedCompanies,
		ReferencedCompanies: val.MentionedCompanies,
	}}
}

func extractSlug(urlStr, prefix1, prefix2 string) string {
	lowerURL := strings.ToLower(urlStr)
	start := -1
	if prefix1 != "" {
		start = strings.Index(lowerURL, prefix1)
		if start >= 0 {
			start += len(prefix1)
		}
	}
	if start < 0 && prefix2 != "" {
		start = strings.Index(lowerURL, prefix2)
		if start >= 0 {
			start += len(prefix2)
		}
	}
	if start < 0 {
		return ""
	}

	slug := urlStr[start:]
	if idx := strings.Index(slug, "/"); idx >= 0 {
		slug = slug[:idx]
	}
	if idx := strings.Index(slug, "?"); idx >= 0 {
		slug = slug[:idx]
	}
	return slug
}

type llmPostResponse struct {
	AuthorCompany       string                 `json:"author_company"`
	Author              string                 `json:"author"`
	Signals             []providers.SignalInfo `json:"signals"`
	ReferencedCompanies []string               `json:"referenced_companies"`
	PostDate            string                 `json:"post_date"`
	ReactionCount       int                    `json:"reaction_count"`
	CommentCount        int                    `json:"comment_count"`
	CompanyLinkedInURL  string                 `json:"company_linkedin_url"`
}

func (e *Extractor) extractLinkedInPost(ctx context.Context, res search.Result, queryString string, provider string, intentType string) []EntityMention {
	authorName := ""
	if idx := strings.Index(res.Title, " on LinkedIn"); idx >= 0 {
		authorName = strings.TrimSpace(res.Title[:idx])
	}
	if authorName == "" {
		if idx := strings.Index(res.Title, " | LinkedIn"); idx >= 0 {
			authorName = strings.TrimSpace(res.Title[:idx])
		}
	}
	if authorName == "" {
		authorName = "Unknown LinkedIn User"
	}

	companyName := ""
	companyURL := ""
	u, err := url.Parse(res.URL)
	if err == nil {
		pathParts := strings.Split(strings.Trim(u.Path, "/"), "/")
		if len(pathParts) > 1 && (pathParts[0] == "posts" || pathParts[0] == "feed" || pathParts[0] == "detail") {
			slug := ""
			for _, part := range pathParts {
				if strings.Contains(part, "-") || len(part) > 5 {
					slug = part
					break
				}
			}
			if idx := strings.Index(slug, "_"); idx >= 0 {
				slug = slug[:idx]
			}
			if slug != "" && slug != "posts" && slug != "feed" && slug != "update" {
				companyName = providers.CleanNameFromSlug(slug)
				companyURL = "https://www.linkedin.com/company/" + slug
			}
		}
	}

	if companyName == "" {
		companyName = authorName
	}

	reactions := 0
	comments := 0
	rxReactions := regexp.MustCompile(`\b(\d+)\s+(reactions|likes|likes/reactions)\b`)
	if match := rxReactions.FindStringSubmatch(res.Snippet); len(match) > 1 {
		fmt.Sscanf(match[1], "%d", &reactions)
	}
	rxComments := regexp.MustCompile(`\b(\d+)\s+comments\b`)
	if match := rxComments.FindStringSubmatch(res.Snippet); len(match) > 1 {
		fmt.Sscanf(match[1], "%d", &comments)
	}

	postDate := ""
	rxDate := regexp.MustCompile(`\b(Jan|Feb|Mar|Apr|May|Jun|Jul|Aug|Sep|Oct|Nov|Dec)\s+\d{1,2},\s+\d{4}\b`)
	if match := rxDate.FindString(res.Snippet); match != "" {
		postDate = match
	}
	if postDate == "" {
		rxAgo := regexp.MustCompile(`\b\d+\s+(days|weeks|months|hours|years)\s+ago\b`)
		if match := rxAgo.FindString(res.Snippet); match != "" {
			postDate = match
		}
	}

	var signals []providers.SignalInfo
	if intentType != "" {
		signals = append(signals, providers.SignalInfo{
			Type:        intentType,
			Description: res.Title,
			Date:        postDate,
		})
	} else {
		lowerSnippet := strings.ToLower(res.Snippet)
		if strings.Contains(lowerSnippet, "migrat") || strings.Contains(lowerSnippet, "replac") {
			signals = append(signals, providers.SignalInfo{
				Type:        "Migration",
				Description: "Post mentions migration/replacement",
				Date:        postDate,
			})
		} else if strings.Contains(lowerSnippet, "hiring") || strings.Contains(lowerSnippet, "job open") {
			signals = append(signals, providers.SignalInfo{
				Type:        "Hiring",
				Description: "Post mentions hiring",
				Date:        postDate,
			})
		}
	}

	referenced := []string{}
	techKeywords := []string{"Auth0", "Clerk", "Supabase", "Okta", "Keycloak", "Stripe", "WorkOS", "Firebase", "FusionAuth"}
	for _, tech := range techKeywords {
		if strings.Contains(strings.ToLower(res.Snippet), strings.ToLower(tech)) || strings.Contains(strings.ToLower(res.Title), strings.ToLower(tech)) {
			if strings.ToLower(tech) != strings.ToLower(companyName) {
				referenced = append(referenced, tech)
			}
		}
	}

	// Trigger LLM check to get accurate company/referenced extraction and full metadata
	if e.provider != nil {
		llmResult := e.extractLinkedInPostLLM(ctx, res, intentType)
		if llmResult != nil {
			if llmResult.AuthorCompany != "" {
				companyName = llmResult.AuthorCompany
			}
			if llmResult.Author != "" {
				authorName = llmResult.Author
			}
			if len(llmResult.Signals) > 0 {
				signals = llmResult.Signals
			}
			if len(llmResult.ReferencedCompanies) > 0 {
				referenced = llmResult.ReferencedCompanies
			}
			if llmResult.PostDate != "" {
				postDate = llmResult.PostDate
			}
			if llmResult.ReactionCount > 0 {
				reactions = llmResult.ReactionCount
			}
			if llmResult.CommentCount > 0 {
				comments = llmResult.CommentCount
			}
			if llmResult.CompanyLinkedInURL != "" {
				companyURL = llmResult.CompanyLinkedInURL
			}
		}
	}

	return []EntityMention{{
		Company:             companyName,
		SourceURL:           res.URL,
		PageType:            classifier.LinkedInPost,
		Snippet:             res.Snippet,
		Title:               res.Title,
		Provider:            provider,
		MentionContext:      res.Snippet,
		MentionType:         "Primary",
		MentionConfidence:   85,
		QueryString:         queryString,
		Author:              authorName,
		PostDate:            postDate,
		ReactionCount:       reactions,
		CommentCount:        comments,
		CompanyLinkedInURL:  companyURL,
		ReferencedCompanies: referenced,
		Signals:             signals,
		PublisherCompany:    companyName,
		MentionedCompanies:  referenced,
	}}
}

func (e *Extractor) extractLinkedInPostLLM(ctx context.Context, res search.Result, intentType string) *llmPostResponse {
	if e.provider == nil {
		return nil
	}

	systemPrompt := `You are a B2B GTM LinkedIn post analyzer.
Your task is to analyze a LinkedIn post search result (URL, Title, Snippet) and extract the author's company (the company posting or represented by the post), the author, any referenced companies (e.g. competitors, technologies), and specific GTM signals.

Intent Type Context: ` + intentType + `

Rules:
1. Extract the Author's Company (e.g. the company hiring, migrating, or expanding). This must be a real commercial organization (not a person name).
2. DO NOT extract mentioned competitors, technologies, or partners as the author's company. (E.g. if the post says "We migrated from Auth0 to Clerk", the author's company is the company that migrated, NOT Auth0 or Clerk. Auth0 and Clerk should be extracted as referenced companies/competitors).
3. Extract specific GTM signals with the schema:
   - type: "Hiring" | "Migration" | "Funding" | "Expansion" | "AI Launch" | "Security" | "Infrastructure" | "Developer Experience" | "Performance" | "Compliance" | "Pricing" | "Cost Reduction"
   - description: A brief description of the signal (e.g. "Migrating from Auth0", "Hiring Identity Engineers")
   - date: A rough date or month/year if mentioned in snippet (e.g. "June", "2026-07")
4. Output the result as a valid JSON object matching this schema exactly:
{
  "author_company": "Acme AI",
  "author": "John Doe",
  "signals": [
    {
      "type": "Migration",
      "description": "Migrated from Auth0",
      "date": "June"
    }
  ],
  "referenced_companies": ["Auth0", "Clerk"],
  "post_date": "June 15, 2026",
  "reaction_count": 10,
  "comment_count": 2,
  "company_linkedin_url": "https://www.linkedin.com/company/acme-ai"
}
5. Respond ONLY with valid JSON. Do not add markdown wrappers.`

	userPrompt := fmt.Sprintf("URL: %s\nTitle: %s\nSnippet: %s", res.URL, res.Title, res.Snippet)

	resp, err := e.provider.Complete(ctx, llm.CompletionRequest{
		SystemPrompt: systemPrompt,
		UserPrompt:   userPrompt,
		MaxTokens:    400,
		Temperature:  0.1,
	})
	if err != nil {
		return nil
	}

	content := strings.TrimSpace(resp.Content)
	content = strings.TrimPrefix(content, "```json")
	content = strings.TrimPrefix(content, "```")
	content = strings.TrimSuffix(content, "```")
	content = strings.TrimSpace(content)

	var result llmPostResponse
	if err := json.Unmarshal([]byte(content), &result); err != nil {
		return nil
	}
	return &result
}
