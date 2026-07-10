CREATE TABLE IF NOT EXISTS crawl_sessions (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    root_url        TEXT        NOT NULL,
    profile         TEXT        NOT NULL DEFAULT 'business_understanding',
    started_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    completed_at    TIMESTAMPTZ,
    status          TEXT        NOT NULL DEFAULT 'running',
    -- status values: running | completed | failed
    config          JSONB       NOT NULL DEFAULT '{}',
    stats           JSONB,
    link_graph      JSONB,
    manifest        JSONB
);

CREATE INDEX IF NOT EXISTS idx_crawl_sessions_root_url ON crawl_sessions(root_url);
CREATE INDEX IF NOT EXISTS idx_crawl_sessions_status   ON crawl_sessions(status);
CREATE INDEX IF NOT EXISTS idx_crawl_sessions_started  ON crawl_sessions(started_at DESC);
CREATE TABLE IF NOT EXISTS crawl_pages (
    id                 UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    session_id         UUID        NOT NULL REFERENCES crawl_sessions(id) ON DELETE CASCADE,
    url                TEXT        NOT NULL,
    page_type          TEXT        NOT NULL DEFAULT 'unknown',
    status_code        INT,
    crawl_depth        INT         NOT NULL DEFAULT 0,
    crawl_timestamp    TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    -- Three content representations (all stored; modules choose which to read)
    raw_html           TEXT,
    cleaned_html       TEXT,
    markdown_content   TEXT,

    -- Structured extraction
    metadata           JSONB,
    headings           JSONB,
    internal_links     JSONB,
    external_links     TEXT[],
    navigation_labels  TEXT[],
    button_texts       TEXT[],

    -- Quality and importance (deterministic metrics)
    quality_metrics    JSONB,
    importance_score   JSONB,

    -- Error information
    error_type         TEXT,
    error_message      TEXT,

    UNIQUE(session_id, url)
);

CREATE INDEX IF NOT EXISTS idx_crawl_pages_session_id   ON crawl_pages(session_id);
CREATE INDEX IF NOT EXISTS idx_crawl_pages_url           ON crawl_pages(url);
CREATE INDEX IF NOT EXISTS idx_crawl_pages_page_type     ON crawl_pages(page_type);
CREATE INDEX IF NOT EXISTS idx_crawl_pages_importance    ON crawl_pages(((importance_score->>'score')::int) DESC NULLS LAST);
CREATE INDEX IF NOT EXISTS idx_crawl_pages_timestamp     ON crawl_pages(crawl_timestamp DESC);
