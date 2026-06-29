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
