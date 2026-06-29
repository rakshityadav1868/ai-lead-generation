package storage

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/rakshityadav1868/ai-lead-generation/internal/crawler/types"
)

// PostgresStore implements Store using pgx and a connection pool.
type PostgresStore struct {
	pool *pgxpool.Pool
}

// NewPostgresStore creates a new PostgresStore connected to the given DSN.
// The connection pool is configured with sensible defaults.
func NewPostgresStore(ctx context.Context, dsn string) (*PostgresStore, error) {
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return nil, fmt.Errorf("storage: parse dsn: %w", err)
	}
	cfg.MaxConns = 10
	cfg.MinConns = 1
	cfg.MaxConnLifetime = 30 * time.Minute
	cfg.MaxConnIdleTime = 5 * time.Minute

	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("storage: connect: %w", err)
	}

	if err := pool.Ping(ctx); err != nil {
		return nil, fmt.Errorf("storage: ping: %w", err)
	}

	return &PostgresStore{pool: pool}, nil
}

// Close releases all connections in the pool.
func (s *PostgresStore) Close() {
	s.pool.Close()
}

// SaveSession inserts a new crawl session and returns the generated session ID.
func (s *PostgresStore) SaveSession(ctx context.Context, session *types.CrawlSession) (string, error) {
	configJSON, err := json.Marshal(struct{}{}) // config is internal; store minimal marker
	if err != nil {
		return "", fmt.Errorf("storage: marshal config: %w", err)
	}

	var sessionID string
	err = s.pool.QueryRow(ctx, `
		INSERT INTO crawl_sessions (root_url, profile, started_at, status, config)
		VALUES ($1, $2, $3, 'running', $4)
		RETURNING id
	`, session.StartURL, session.Profile, session.StartedAt, configJSON).Scan(&sessionID)
	if err != nil {
		return "", fmt.Errorf("storage: save session: %w", err)
	}
	return sessionID, nil
}

// UpdateSession updates the session's status, completion time, stats, link graph, and manifest.
func (s *PostgresStore) UpdateSession(ctx context.Context, sessionID string, session *types.CrawlSession) error {
	statsJSON, err := json.Marshal(session.Stats)
	if err != nil {
		return fmt.Errorf("storage: marshal stats: %w", err)
	}
	graphJSON, err := json.Marshal(session.LinkGraph)
	if err != nil {
		return fmt.Errorf("storage: marshal link graph: %w", err)
	}
	manifestJSON, err := json.Marshal(session.Manifest)
	if err != nil {
		return fmt.Errorf("storage: marshal manifest: %w", err)
	}

	status := "completed"
	if session.Stats.PagesFailed > 0 && session.Stats.PagesVisited == 0 {
		status = "failed"
	}

	_, err = s.pool.Exec(ctx, `
		UPDATE crawl_sessions
		SET completed_at = $1, status = $2, stats = $3, link_graph = $4, manifest = $5
		WHERE id = $6
	`, session.CompletedAt, status, statsJSON, graphJSON, manifestJSON, sessionID)
	if err != nil {
		return fmt.Errorf("storage: update session: %w", err)
	}
	return nil
}

// SavePage upserts a single CrawlResult into crawl_pages.
func (s *PostgresStore) SavePage(ctx context.Context, sessionID string, result *types.CrawlResult) error {
	metadataJSON, _ := json.Marshal(result.Metadata)
	headingsJSON, _ := json.Marshal(result.Headings)
	internalLinksJSON, _ := json.Marshal(result.InternalLinks)
	qualityJSON, _ := json.Marshal(result.QualityMetrics)
	importanceJSON, _ := json.Marshal(result.ImportanceScore)

	var errType, errMsg *string
	if result.Error != nil {
		t := string(result.Error.Type)
		m := result.Error.Message
		errType = &t
		errMsg = &m
	}

	rawHTML := (*string)(nil)
	cleanedHTML := (*string)(nil)
	markdownContent := (*string)(nil)
	if result.RawHTML != "" {
		rawHTML = &result.RawHTML
	}
	if result.CleanedHTML != "" {
		cleanedHTML = &result.CleanedHTML
	}
	if result.Markdown != "" {
		markdownContent = &result.Markdown
	}

	_, err := s.pool.Exec(ctx, `
		INSERT INTO crawl_pages (
			session_id, url, page_type, status_code, crawl_depth, crawl_timestamp,
			raw_html, cleaned_html, markdown_content,
			metadata, headings, internal_links, external_links,
			navigation_labels, button_texts,
			quality_metrics, importance_score,
			error_type, error_message
		) VALUES (
			$1, $2, $3, $4, $5, $6,
			$7, $8, $9,
			$10, $11, $12, $13,
			$14, $15,
			$16, $17,
			$18, $19
		)
		ON CONFLICT (session_id, url) DO UPDATE SET
			page_type        = EXCLUDED.page_type,
			status_code      = EXCLUDED.status_code,
			raw_html         = EXCLUDED.raw_html,
			cleaned_html     = EXCLUDED.cleaned_html,
			markdown_content = EXCLUDED.markdown_content,
			metadata         = EXCLUDED.metadata,
			headings         = EXCLUDED.headings,
			internal_links   = EXCLUDED.internal_links,
			external_links   = EXCLUDED.external_links,
			quality_metrics  = EXCLUDED.quality_metrics,
			importance_score = EXCLUDED.importance_score,
			error_type       = EXCLUDED.error_type,
			error_message    = EXCLUDED.error_message
	`,
		sessionID, result.URL, string(result.PageType), result.StatusCode,
		result.CrawlDepth, result.CrawlTimestamp,
		rawHTML, cleanedHTML, markdownContent,
		metadataJSON, headingsJSON, internalLinksJSON, result.ExternalLinks,
		result.NavigationLabels, result.ButtonTexts,
		qualityJSON, importanceJSON,
		errType, errMsg,
	)
	if err != nil {
		return fmt.Errorf("storage: save page %s: %w", result.URL, err)
	}
	return nil
}

// GetSession retrieves a session and its associated pages.
func (s *PostgresStore) GetSession(ctx context.Context, sessionID string) (*types.CrawlSession, error) {
	var session types.CrawlSession
	var statsJSON, graphJSON, manifestJSON []byte

	err := s.pool.QueryRow(ctx, `
		SELECT id, root_url, profile, started_at, completed_at, stats, link_graph, manifest
		FROM crawl_sessions WHERE id = $1
	`, sessionID).Scan(
		&session.SessionID, &session.StartURL, &session.Profile,
		&session.StartedAt, &session.CompletedAt,
		&statsJSON, &graphJSON, &manifestJSON,
	)
	if err == pgx.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("storage: get session: %w", err)
	}

	if statsJSON != nil {
		_ = json.Unmarshal(statsJSON, &session.Stats)
	}
	if graphJSON != nil {
		_ = json.Unmarshal(graphJSON, &session.LinkGraph)
	}
	if manifestJSON != nil {
		_ = json.Unmarshal(manifestJSON, &session.Manifest)
	}

	return &session, nil
}

// GetPageByURL retrieves a specific page from a session.
func (s *PostgresStore) GetPageByURL(ctx context.Context, sessionID, pageURL string) (*types.CrawlResult, error) {
	return s.scanPage(ctx, `
		SELECT url, page_type, status_code, crawl_depth, crawl_timestamp,
		       raw_html, cleaned_html, markdown_content,
		       metadata, headings, internal_links, external_links,
		       navigation_labels, button_texts, quality_metrics, importance_score,
		       error_type, error_message
		FROM crawl_pages
		WHERE session_id = $1 AND url = $2
	`, sessionID, pageURL)
}

// GetPagesByType retrieves all pages of a given type, ordered by importance.
func (s *PostgresStore) GetPagesByType(ctx context.Context, sessionID string, pageType types.PageType) ([]types.CrawlResult, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT url, page_type, status_code, crawl_depth, crawl_timestamp,
		       raw_html, cleaned_html, markdown_content,
		       metadata, headings, internal_links, external_links,
		       navigation_labels, button_texts, quality_metrics, importance_score,
		       error_type, error_message
		FROM crawl_pages
		WHERE session_id = $1 AND page_type = $2
		ORDER BY (importance_score->>'score')::int DESC NULLS LAST
	`, sessionID, string(pageType))
	if err != nil {
		return nil, fmt.Errorf("storage: get pages by type: %w", err)
	}
	defer rows.Close()
	return s.scanPageRows(rows)
}

// ListSessionsByURL lists sessions for a given root URL, newest first.
func (s *PostgresStore) ListSessionsByURL(ctx context.Context, rootURL string) ([]types.CrawlSession, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, root_url, profile, started_at, completed_at
		FROM crawl_sessions
		WHERE root_url = $1
		ORDER BY started_at DESC
	`, rootURL)
	if err != nil {
		return nil, fmt.Errorf("storage: list sessions: %w", err)
	}
	defer rows.Close()

	var sessions []types.CrawlSession
	for rows.Next() {
		var sess types.CrawlSession
		if err := rows.Scan(&sess.SessionID, &sess.StartURL, &sess.Profile,
			&sess.StartedAt, &sess.CompletedAt); err != nil {
			return nil, err
		}
		sessions = append(sessions, sess)
	}
	return sessions, rows.Err()
}

// scanPage executes a query expected to return a single page row.
func (s *PostgresStore) scanPage(ctx context.Context, query string, args ...any) (*types.CrawlResult, error) {
	rows, err := s.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	results, err := s.scanPageRows(rows)
	if err != nil {
		return nil, err
	}
	if len(results) == 0 {
		return nil, nil
	}
	return &results[0], nil
}

// scanPageRows scans multiple page rows into CrawlResult structs.
func (s *PostgresStore) scanPageRows(rows pgx.Rows) ([]types.CrawlResult, error) {
	var results []types.CrawlResult
	for rows.Next() {
		var r types.CrawlResult
		var pageType string
		var rawHTML, cleanedHTML, markdownContent, errType, errMsg *string
		var metaJSON, headJSON, linksJSON, qualJSON, impJSON []byte
		var extLinks, navLabels, btnTexts []string

		err := rows.Scan(
			&r.URL, &pageType, &r.StatusCode, &r.CrawlDepth, &r.CrawlTimestamp,
			&rawHTML, &cleanedHTML, &markdownContent,
			&metaJSON, &headJSON, &linksJSON, &extLinks,
			&navLabels, &btnTexts, &qualJSON, &impJSON,
			&errType, &errMsg,
		)
		if err != nil {
			return nil, err
		}

		r.PageType = types.PageType(pageType)
		if rawHTML != nil {
			r.RawHTML = *rawHTML
		}
		if cleanedHTML != nil {
			r.CleanedHTML = *cleanedHTML
		}
		if markdownContent != nil {
			r.Markdown = *markdownContent
		}
		r.ExternalLinks = extLinks
		r.NavigationLabels = navLabels
		r.ButtonTexts = btnTexts

		if metaJSON != nil {
			_ = json.Unmarshal(metaJSON, &r.Metadata)
		}
		if headJSON != nil {
			_ = json.Unmarshal(headJSON, &r.Headings)
		}
		if linksJSON != nil {
			_ = json.Unmarshal(linksJSON, &r.InternalLinks)
		}
		if qualJSON != nil {
			_ = json.Unmarshal(qualJSON, &r.QualityMetrics)
		}
		if impJSON != nil {
			_ = json.Unmarshal(impJSON, &r.ImportanceScore)
		}

		if errType != nil {
			r.Error = &types.CrawlError{
				Type:    types.ErrorType(*errType),
				Message: "",
			}
			if errMsg != nil {
				r.Error.Message = *errMsg
			}
		}

		results = append(results, r)
	}
	return results, rows.Err()
}
