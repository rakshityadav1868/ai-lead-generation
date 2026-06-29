package types

// ErrorType categorizes the kind of failure that occurred during a crawl.
type ErrorType string

const (
	// ErrTypeTimeout is returned when the HTTP request exceeds the configured timeout.
	ErrTypeTimeout ErrorType = "timeout"
	// ErrTypeHTTP is returned for non-2xx HTTP responses that are not retried.
	ErrTypeHTTP ErrorType = "http_error"
	// ErrTypeParse is returned when goquery fails to parse the response body.
	ErrTypeParse ErrorType = "parse_error"
	// ErrTypeConversion is returned when Markdown conversion fails.
	ErrTypeConversion ErrorType = "conversion_error"
	// ErrTypeBodyTooLarge is returned when the response body exceeds MaxBodySize.
	ErrTypeBodyTooLarge ErrorType = "body_too_large"
	// ErrTypeBlocked is returned when the URL matches a blocked pattern.
	ErrTypeBlocked ErrorType = "blocked"
	// ErrTypeExternal is returned when the URL points to a different domain.
	ErrTypeExternal ErrorType = "external_domain"
	// ErrTypeNetwork is returned for network-level errors (DNS, connection refused).
	ErrTypeNetwork ErrorType = "network_error"
	// ErrTypeMaxRetries is returned when all retry attempts are exhausted.
	ErrTypeMaxRetries ErrorType = "max_retries_exceeded"
)

// CrawlError records the failure details for a single page crawl attempt.
// It is embedded in CrawlResult and is nil on success.
type CrawlError struct {
	Type    ErrorType `json:"type"`
	Message string    `json:"message"`
	// Code is the HTTP status code, if applicable. 0 for non-HTTP errors.
	Code int `json:"code,omitempty"`
}

func (e *CrawlError) Error() string {
	if e == nil {
		return ""
	}
	return string(e.Type) + ": " + e.Message
}
