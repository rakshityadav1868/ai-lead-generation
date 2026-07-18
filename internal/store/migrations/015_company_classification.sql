-- 015_company_classification.sql
-- Global, user-agnostic company classification store (see Spec: Company Classification Layer).
-- Classification is computed once per company and reused for every user's ICP match.

-- Resolved company identity (global — not campaign-scoped).
CREATE TABLE IF NOT EXISTS company_registry (
    company_id      TEXT PRIMARY KEY,              -- resolved stable id
    name            TEXT NOT NULL DEFAULT '',
    domain          TEXT,
    source_url      TEXT NOT NULL DEFAULT '',
    raw_description TEXT NOT NULL DEFAULT '',
    employee_band   TEXT,                          -- 1_10 | 11_50 | 51_200 | 201_1000 | 1000_plus
    hq_region       TEXT,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS company_registry_domain_idx
    ON company_registry (lower(domain))
    WHERE domain IS NOT NULL AND domain <> '';

CREATE INDEX IF NOT EXISTS company_registry_name_idx
    ON company_registry (lower(name));

-- Buyer-side classification (who they sell TO).
CREATE TABLE IF NOT EXISTS company_classification (
    company_id               TEXT PRIMARY KEY
        REFERENCES company_registry(company_id) ON DELETE CASCADE,
    sells_to_type            TEXT NOT NULL DEFAULT 'unknown',
    sells_to_industry        TEXT[] NOT NULL DEFAULT '{}',
    sells_to_industry_other  TEXT,
    buyer_market_size        TEXT NOT NULL DEFAULT 'unknown',
    buyer_org_size           TEXT NOT NULL DEFAULT 'unknown',
    sales_motion             TEXT NOT NULL DEFAULT 'unknown',
    is_software              BOOLEAN NOT NULL DEFAULT false,
    builds_own_data_tooling  BOOLEAN NOT NULL DEFAULT false,
    confidence               DOUBLE PRECISION NOT NULL DEFAULT 0,
    reason                   TEXT NOT NULL DEFAULT '',
    model_version            TEXT NOT NULL DEFAULT '',
    classified_at            TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS company_classification_stale_idx
    ON company_classification (classified_at);

CREATE INDEX IF NOT EXISTS company_classification_type_idx
    ON company_classification (sells_to_type);

CREATE INDEX IF NOT EXISTS company_classification_industry_idx
    ON company_classification USING GIN (sells_to_industry);
