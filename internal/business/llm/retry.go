package llm

import (
	"context"
	"fmt"
	"os"
	"time"
)

// RetryConfig controls the retry behaviour for LLM calls.
type RetryConfig struct {
	// MaxRetries is the maximum number of retry attempts (0 = no retries).
	MaxRetries int
	// RetryOnTimeout retries when the context deadline is exceeded.
	RetryOnTimeout bool
	// RetryOnMalformed retries when the response cannot be parsed.
	RetryOnMalformed bool
	// RetryOnEmpty retries when the response content is empty.
	RetryOnEmpty bool
	// BackoffBase is the initial backoff duration, doubled on each retry.
	BackoffBase time.Duration
}

// DefaultRetryConfig returns a sensible default retry configuration.
func DefaultRetryConfig() RetryConfig {
	return RetryConfig{
		MaxRetries:       2,
		RetryOnTimeout:   true,
		RetryOnMalformed: false,
		RetryOnEmpty:     true,
		BackoffBase:      500 * time.Millisecond,
	}
}

// retryProvider wraps a Provider with centralized retry logic.
type retryProvider struct {
	inner Provider
	cfg   RetryConfig
}

// WithRetry wraps any Provider with retry logic based on the given config.
// Retries are attempted only for configured failure modes; successful responses
// and unsupported-content errors are never retried.
func WithRetry(provider Provider, cfg RetryConfig) Provider {
	if cfg.MaxRetries <= 0 {
		return provider
	}
	return &retryProvider{inner: provider, cfg: cfg}
}

// Complete calls the inner provider with retry logic.
func (rp *retryProvider) Complete(ctx context.Context, req CompletionRequest) (*CompletionResponse, error) {
	var lastErr error
	for attempt := 0; attempt <= rp.cfg.MaxRetries; attempt++ {
		if attempt > 0 {
			// Rate-limit errors require a long wait (quota window is typically 60s).
			// Use a fixed 35s backoff so we clear the window without over-waiting.
			// All other transient errors use the normal doubling exponential backoff.
			var backoff time.Duration
			if lastErr != nil && isRateLimitError(lastErr) {
				backoff = 35 * time.Second
			} else {
				backoff = rp.cfg.BackoffBase * time.Duration(1<<(attempt-1))
			}
			if lastErr != nil {
				lastErrMsg := lastErr.Error()
				fmt.Fprintf(os.Stderr, "time=%s level=WARN msg=\"llm call failed: waiting %s before retry\" attempt=%d/%d error=%q\n",
					time.Now().Format("2006-01-02T15:04:05.000-07:00"), backoff, attempt, rp.cfg.MaxRetries, lastErrMsg)
			}
			select {
			case <-ctx.Done():
				return nil, fmt.Errorf("llm: retry cancelled: %w", ctx.Err())
			case <-time.After(backoff):
			}
		}

		resp, err := rp.inner.Complete(ctx, req)
		if err != nil {
			if rp.shouldRetry(err) {
				lastErr = err
				continue
			}
			return nil, err
		}

		// Check for empty response.
		if resp.Content == "" && rp.cfg.RetryOnEmpty {
			lastErr = fmt.Errorf("llm: empty response")
			continue
		}

		return resp, nil
	}

	return nil, fmt.Errorf("llm: all %d retries exhausted: %w", rp.cfg.MaxRetries, lastErr)
}

// shouldRetry determines whether the given error warrants a retry.
func (rp *retryProvider) shouldRetry(err error) bool {
	if err == nil {
		return false
	}
	errMsg := err.Error()

	// Timeout errors.
	if rp.cfg.RetryOnTimeout {
		if ctx_err_match(errMsg, "deadline exceeded") || ctx_err_match(errMsg, "timeout") {
			return true
		}
	}

	// Malformed output errors (from the parser layer).
	if rp.cfg.RetryOnMalformed {
		if ctx_err_match(errMsg, "malformed") || ctx_err_match(errMsg, "invalid JSON") || ctx_err_match(errMsg, "unmarshal") {
			return true
		}
	}

	// Rate limit / Quota exceeded errors — always retried with longer backoff.
	if isRateLimitError(err) {
		return true
	}

	return false
}

// isRateLimitError reports whether the error is a rate-limit or quota error.
func isRateLimitError(err error) bool {
	if err == nil {
		return false
	}
	errMsg := err.Error()
	return ctx_err_match(errMsg, "429") ||
		ctx_err_match(errMsg, "RESOURCE_EXHAUSTED") ||
		ctx_err_match(errMsg, "quota") ||
		ctx_err_match(errMsg, "rate_limit") ||
		ctx_err_match(errMsg, "rate limit")
}

func ctx_err_match(errMsg, substr string) bool {
	for i := 0; i <= len(errMsg)-len(substr); i++ {
		if errMsg[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}
