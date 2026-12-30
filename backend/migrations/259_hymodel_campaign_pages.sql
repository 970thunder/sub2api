-- Scheduled information pages have no relationship to reward or billing tables.
CREATE TABLE IF NOT EXISTS hy_campaign_pages (
    id uuid PRIMARY KEY,
    title varchar(64) NOT NULL CHECK (btrim(title) <> ''),
    summary varchar(160) NOT NULL CHECK (btrim(summary) <> ''),
    body varchar(3000) NOT NULL CHECK (btrim(body) <> ''),
    theme text NOT NULL CHECK (theme IN ('ocean','sunset','iris')),
    target text NOT NULL CHECK (target IN ('','/keys','/usage','/redeem','/purchase','/coupons')),
    opens timestamptz NOT NULL,
    closes timestamptz NOT NULL CHECK (closes > opens),
    state text NOT NULL DEFAULT 'draft' CHECK (state IN ('draft','published','paused','archived')),
    revision integer NOT NULL DEFAULT 1,
    updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE IF NOT EXISTS hy_campaign_page_audit (
    page_id uuid NOT NULL REFERENCES hy_campaign_pages(id),
    revision integer NOT NULL,
    actor bigint NOT NULL,
    action text NOT NULL,
    reason varchar(240) NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (page_id, revision)
);
