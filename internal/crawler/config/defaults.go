package config

import "time"

// HTTP defaults
const (
	DefaultRequestTimeout    = 15 * time.Second
	DefaultCrawlDelay        = 500 * time.Millisecond
	DefaultMaxConcurrency    = 3
	DefaultMaxBodySize       = 10 * 1024 * 1024 // 10 MB
	DefaultUserAgent         = "AILeadGenBot/1.0 (+https://github.com/rakshityadav1868/ai-lead-generation)"
	DefaultRespectRobotsTxt  = true

	// Retry settings
	MaxRetryAttempts     = 3
	RetryBaseDelay       = 500 * time.Millisecond
)

// DefaultBlockedPathPrefixes contains URL path prefixes that are always skipped,
// regardless of profile. These paths represent authentication walls, transactional
// flows, or user-specific content that would produce no useful business information.
var DefaultBlockedPathPrefixes = []string{
	"/login",
	"/signin",
	"/sign-in",
	"/signup",
	"/sign-up",
	"/register",
	"/checkout",
	"/cart",
	"/order",
	"/orders",
	"/account",
	"/dashboard",
	"/profile",
	"/settings",
	"/preferences",
	"/search",
	"/results",
	"/admin",
	"/wp-admin",
	"/cdn-cgi",
	"/wp-login",
	"/wp-json",
	"/.well-known",
}

// DefaultBlockedExtensions contains file extensions that are always skipped.
// These are binary assets, media files, and code bundles that contain no
// extractable business-relevant text.
var DefaultBlockedExtensions = []string{
	// Images
	".jpg", ".jpeg", ".png", ".gif", ".webp", ".svg", ".ico", ".bmp", ".tiff",
	// Video and audio
	".mp4", ".mp3", ".avi", ".mov", ".webm", ".ogg", ".wav",
	// Archives and executables
	".zip", ".tar", ".gz", ".bz2", ".rar", ".exe", ".dmg", ".pkg",
	// Code bundles and stylesheets
	".js", ".css", ".map",
	// Fonts
	".woff", ".woff2", ".ttf", ".eot", ".otf",
	// Documents (deferred for MVP - Playwright + PDF parsing is a future milestone)
	".pdf",
	// Data files unlikely to contain page content
	".json", ".xml", ".csv",
}

// DefaultBlockedQueryParams contains query parameter keys whose presence
// in a URL marks it as non-canonical. URLs with these params are normalized
// by stripping the params before deduplication, preventing the same page from
// being crawled multiple times under different tracking contexts.
var DefaultBlockedQueryParams = []string{
	// UTM tracking
	"utm_source", "utm_medium", "utm_campaign", "utm_term", "utm_content",
	// Ad platforms
	"gclid", "fbclid", "msclkid", "dclid", "twclid",
	// Email and referral tracking
	"ref", "referrer", "source", "mc_cid", "mc_eid",
	// Session and variant tracking (not useful for content dedup)
	"sessionid", "sid", "ab_test", "variant",
	// Common pagination that can create near-infinite loops
	// Note: "page" is NOT blocked globally - it may be needed for /blog?page=2
}
