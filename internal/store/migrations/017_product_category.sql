-- 017_product_category.sql
-- Global product_category (what the company sells) + user product category
-- for user-relative competitor/partner detection. Corrections for learning.

ALTER TABLE company_classification
    ADD COLUMN IF NOT EXISTS product_category TEXT NOT NULL DEFAULT 'other',
    ADD COLUMN IF NOT EXISTS product_category_confidence DOUBLE PRECISION NOT NULL DEFAULT 0;

CREATE INDEX IF NOT EXISTS company_classification_product_cat_idx
    ON company_classification (product_category);

-- User declares their product once (campaign-scoped; agent = campaign).
ALTER TABLE campaigns
    ADD COLUMN IF NOT EXISTS product_category TEXT NOT NULL DEFAULT '';

-- User corrections: "this is / is not a competitor" relative to this user.
CREATE TABLE IF NOT EXISTS product_category_corrections (
    id               UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id          UUID REFERENCES users(id) ON DELETE SET NULL,
    campaign_id      UUID NOT NULL REFERENCES campaigns(id) ON DELETE CASCADE,
    person_id        UUID REFERENCES people(id) ON DELETE SET NULL,
    class_company_id TEXT NOT NULL,
    -- What the system said vs what the user says.
    system_category  TEXT NOT NULL DEFAULT '',
    system_relation  TEXT NOT NULL DEFAULT '', -- competitor | partner | adjacent | normal
    user_label       TEXT NOT NULL,            -- competitor | not_competitor | partner
    created_at       TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS product_category_corrections_company_idx
    ON product_category_corrections (class_company_id, user_label);

CREATE INDEX IF NOT EXISTS product_category_corrections_campaign_idx
    ON product_category_corrections (campaign_id, created_at DESC);
