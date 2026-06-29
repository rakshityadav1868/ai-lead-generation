package discovery

import (
	"strings"
)

// pathBlockList is the set of blocked path prefixes, normalised to lowercase.
// Populated from config at Discoverer construction time.

// isBlockedPath returns true if the URL path starts with any blocked prefix.
func isBlockedPath(path string, blocked []string) bool {
	p := strings.ToLower(path)
	for _, prefix := range blocked {
		if strings.HasPrefix(p, prefix) {
			return true
		}
	}
	return false
}

// isBlockedExtension returns true if the URL path ends with any blocked extension.
func isBlockedExtension(path string, blocked []string) bool {
	p := strings.ToLower(path)
	// Strip query string before checking extension
	if idx := strings.Index(p, "?"); idx >= 0 {
		p = p[:idx]
	}
	for _, ext := range blocked {
		if strings.HasSuffix(p, ext) {
			return true
		}
	}
	return false
}

// isInfinitePaginationRisk returns true for URL patterns that are likely to
// generate near-infinite pages (calendars, infinite scroll parameters, etc.).
func isInfinitePaginationRisk(rawURL string) bool {
	lower := strings.ToLower(rawURL)
	suspects := []string{
		"/calendar",
		"/event/",
		"/events/",
		"?date=",
		"?month=",
		"?year=",
		"?start=",
		"?offset=",
		"/tag/",
		"/tags/",
		"/category/",
		"/author/",
	}
	for _, s := range suspects {
		if strings.Contains(lower, s) {
			return true
		}
	}
	return false
}

// IsUtilityPath returns true if the URL path points to a utility page (login, signup, etc.)
func IsUtilityPath(path string) bool {
	p := strings.ToLower(path)
	if idx := strings.Index(p, "?"); idx != -1 {
		p = p[:idx]
	}
	p = strings.Trim(p, "/")
	parts := strings.Split(p, "/")
	for _, part := range parts {
		switch part {
		case "login", "signup", "register", "signin", "sign-up", "sign-in",
			"dashboard", "settings", "account", "logout", "signout",
			"forgot-password", "forgotpassword", "reset-password", "resetpassword",
			"verify-email", "verifyemail":
			return true
		}
	}
	return false
}

// IsUtilityLabel returns true if the link anchor label indicates a utility page
func IsUtilityLabel(label string) bool {
	l := strings.ToLower(strings.TrimSpace(label))
	switch l {
	case "login", "sign up", "signup", "sign in", "signin", "logout", "sign out", "signout",
		"dashboard", "settings", "account", "forgot password", "reset password", "verify email":
		return true
	}
	return false
}
