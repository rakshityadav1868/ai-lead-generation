package storage

import (
	"context"

	"github.com/rakshityadav1868/ai-lead-generation/internal/crawler/types"
)

// Store is the interface for persisting crawl data to PostgreSQL.
// All methods accept a context so they respect cancellation and deadlines.
type Store interface {
	// SaveSession creates a new crawl session record and returns its generated UUID.
	SaveSession(ctx context.Context, session *types.CrawlSession) (string, error)

	// UpdateSession updates the status, completion time, stats, link graph,
	// and manifest of an existing session identified by sessionID.
	UpdateSession(ctx context.Context, sessionID string, session *types.CrawlSession) error

	// SavePage upserts a single CrawlResult for the given session.
	// Uses ON CONFLICT(session_id, url) DO UPDATE to handle duplicates gracefully.
	SavePage(ctx context.Context, sessionID string, result *types.CrawlResult) error

	// GetSession retrieves a crawl session by ID. Returns nil if not found.
	GetSession(ctx context.Context, sessionID string) (*types.CrawlSession, error)

	// GetPageByURL retrieves the crawl result for a specific URL within a session.
	GetPageByURL(ctx context.Context, sessionID, pageURL string) (*types.CrawlResult, error)

	// GetPagesByType retrieves all pages of a given type within a session,
	// ordered by importance score descending.
	GetPagesByType(ctx context.Context, sessionID string, pageType types.PageType) ([]types.CrawlResult, error)

	// ListSessionsByURL lists all crawl sessions for a given root URL,
	// ordered by start time descending.
	ListSessionsByURL(ctx context.Context, rootURL string) ([]types.CrawlSession, error)

	// Close releases the database connection pool.
	Close()
}
