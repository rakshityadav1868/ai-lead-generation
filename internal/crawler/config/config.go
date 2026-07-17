package config

import (
	"fmt"
	"time"
)

// CrawlConfig is the full runtime configuration for a single crawl job.
// It combines a CrawlProfile with HTTP-level settings that apply regardless
// of the profile in use.
type CrawlConfig struct {
	// StartURL is the root URL to begin crawling from.
	StartURL string

	// Profile defines crawl priorities, page limits, and importance weights.
	// Defaults to ProfileBusinessUnderstanding if not set.
	Profile CrawlProfile

	// HTTP settings
	RequestTimeout time.Duration
	CrawlDelay     time.Duration
	MaxConcurrency int
	UserAgent      string
	MaxBodySize    int64
	// RespectRobotsTxt controls whether robots.txt Disallow rules are honoured.
	RespectRobotsTxt bool

	// Blocked path prefixes. URLs whose path starts with any of these are skipped.
	BlockedPathPrefixes []string
	// BlockedExtensions. URLs ending with any of these file extensions are skipped.
	BlockedExtensions []string
	// BlockedQueryParams. URLs containing any of these query parameter keys are
	// considered non-canonical and skipped (e.g., tracking parameters).
	BlockedQueryParams []string

	// Representation toggles. All three default to true.
	// Set to false to reduce storage usage for specific use cases.
	StoreRawHTML     bool
	StoreCleanedHTML bool
	StoreMarkdown    bool

	// Authentication credentials for crawling gated/private pages
	AuthHeaders map[string]string `json:"auth_headers,omitempty"`
	AuthCookies map[string]string `json:"auth_cookies,omitempty"`
}

// Validate returns an error if the configuration is invalid.
func (c *CrawlConfig) Validate() error {
	if c.StartURL == "" {
		return fmt.Errorf("crawler config: StartURL is required")
	}
	if c.Profile.MaxPages <= 0 {
		return fmt.Errorf("crawler config: Profile.MaxPages must be positive")
	}
	if c.Profile.MaxDepth <= 0 {
		return fmt.Errorf("crawler config: Profile.MaxDepth must be positive")
	}
	if c.MaxConcurrency <= 0 {
		return fmt.Errorf("crawler config: MaxConcurrency must be positive")
	}
	if c.RequestTimeout <= 0 {
		return fmt.Errorf("crawler config: RequestTimeout must be positive")
	}
	if c.MaxBodySize <= 0 {
		return fmt.Errorf("crawler config: MaxBodySize must be positive")
	}
	return nil
}

// WithDefaults returns a copy of the config with any zero-value fields
// populated from the package defaults. The Profile is left unchanged if set.
func (c CrawlConfig) WithDefaults() CrawlConfig {
	if c.Profile.Name == "" {
		c.Profile = ProfileBusinessUnderstanding
	}
	if c.RequestTimeout == 0 {
		c.RequestTimeout = DefaultRequestTimeout
	}
	if c.CrawlDelay == 0 {
		c.CrawlDelay = DefaultCrawlDelay
	}
	if c.MaxConcurrency == 0 {
		c.MaxConcurrency = DefaultMaxConcurrency
	}
	if c.UserAgent == "" {
		c.UserAgent = DefaultUserAgent
	}
	if c.MaxBodySize == 0 {
		c.MaxBodySize = DefaultMaxBodySize
	}
	if len(c.BlockedPathPrefixes) == 0 {
		c.BlockedPathPrefixes = DefaultBlockedPathPrefixes
	}
	if len(c.BlockedExtensions) == 0 {
		c.BlockedExtensions = DefaultBlockedExtensions
	}
	if len(c.BlockedQueryParams) == 0 {
		c.BlockedQueryParams = DefaultBlockedQueryParams
	}
	// Representation defaults - all on unless explicitly disabled.
	// We can't distinguish "not set" from "false" for bools, so we
	// rely on the caller to set these if they want to disable storage.
	// By convention, a zero-value CrawlConfig has all storage enabled.
	if !c.StoreRawHTML && !c.StoreCleanedHTML && !c.StoreMarkdown {
		c.StoreRawHTML = true
		c.StoreCleanedHTML = true
		c.StoreMarkdown = true
	}
	if c.RespectRobotsTxt == false {
		// Apply the default; the caller must explicitly set this to override.
		c.RespectRobotsTxt = DefaultRespectRobotsTxt
	}
	return c
}
