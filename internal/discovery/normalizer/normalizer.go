package normalizer

import (
	"net/url"
	"strings"
)

// NormalizeURL cleans and canonicalizes LinkedIn company and post URLs.
func NormalizeURL(rawURL string) string {
	rawURL = strings.TrimSpace(rawURL)
	if rawURL == "" {
		return ""
	}

	u, err := url.Parse(rawURL)
	if err != nil {
		return rawURL // fallback to original if parsing fails
	}

	// Make host lowercase
	host := strings.ToLower(u.Host)
	if !strings.Contains(host, "linkedin.com") {
		return rawURL
	}

	// Normalize host to www.linkedin.com
	host = "www.linkedin.com"

	path := u.Path
	// Enforce leading slash and remove multiple slashes
	path = "/" + strings.Trim(path, "/")

	// If it's a company page URL
	if strings.HasPrefix(path, "/company/") {
		parts := strings.Split(path, "/")
		// parts[0] is "", parts[1] is "company", parts[2] is the company identifier
		if len(parts) >= 3 {
			companyID := parts[2]
			path = "/company/" + companyID
		}
	} else if strings.HasPrefix(path, "/posts/") {
		// e.g. /posts/clerk-dev_figma-migration-activity-874284729487192
		parts := strings.Split(path, "/")
		if len(parts) >= 3 {
			postID := parts[2]
			path = "/posts/" + postID
		}
	}

	// Construct clean URL (without query parameters or fragment)
	return "https://" + host + path
}
