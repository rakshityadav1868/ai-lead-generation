package linkedin

import (
	"fmt"
	"log/slog"

	"github.com/rakshityadav1868/ai-lead-generation/internal/linkedin/unipile"
)

// NewPlatformProvider builds mock or a shared Unipile client (no per-user account yet).
// Browser (chromedp) is only used when Unipile is not configured on the platform.
func NewPlatformProvider(logger *slog.Logger) (Provider, ConfigFromEnv, error) {
	cfg := LoadConfig()
	if cfg.Mock {
		LogProviderSelection(logger, "mock")
		return NewMock(logger), cfg, nil
	}
	if cfg.PlatformUnipile {
		client := unipile.NewClient(cfg.DSN, cfg.APIKey)
		// Account ref filled per request from DB; fallback env for single-tenant.
		p := NewUnipile(client, cfg.FallbackAccountID, logger)
		LogProviderSelection(logger, "unipile (platform keys; user connects LinkedIn in Agent Settings)")
		return p, cfg, nil
	}
	LogProviderSelection(logger, "browser (fallback - set UNIPILE_API_KEY + UNIPILE_DSN)")
	return nil, cfg, nil
}

// NewFromEnv is the legacy entry used at boot logging.
func NewFromEnv(logger *slog.Logger) (Provider, Account, error) {
	p, cfg, err := NewPlatformProvider(logger)
	if err != nil {
		return nil, Account{}, err
	}
	return p, Account{ProviderRef: cfg.FallbackAccountID}, nil
}

// RequireAPIProvider returns mock or Unipile only.
func RequireAPIProvider(logger *slog.Logger) (Provider, Account, error) {
	p, acct, err := NewFromEnv(logger)
	if err != nil {
		return nil, acct, err
	}
	if p == nil {
		return nil, acct, fmt.Errorf("linkedin: set UNIPILE_API_KEY + UNIPILE_DSN on the server (platform side)")
	}
	return p, acct, nil
}

// NewUnipileClient exposes the HTTP client for Hosted Auth link generation.
func NewUnipileClient() (*unipile.Client, error) {
	cfg := LoadConfig()
	if !cfg.PlatformUnipile {
		return nil, fmt.Errorf("unipile not configured (UNIPILE_API_KEY + UNIPILE_DSN)")
	}
	return unipile.NewClient(cfg.DSN, cfg.APIKey), nil
}
