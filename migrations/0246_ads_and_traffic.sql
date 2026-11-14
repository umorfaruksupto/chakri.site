-- Ads shown on job pages, and first-party traffic counters for the admin console.
-- Additive: three new tables, nothing existing is touched. Reverse:
-- deploy/rollback/0246_ads_and_traffic.down.sql (kept out of migrations/ on purpose; see
-- the header of 0135's down file).
--
-- ads: text-only by design. An image would have to load from an advertiser's host, and the
-- site's img-src policy is a deliberate allowlist (it is the layer under the assistant's
-- markdown sanitizer), so widening it for ads would weaken a security control. Every field
-- is plain text rendered as text; target_url is https-only and is never rendered into an
-- href by the browser (clicks go through GET /api/v1/ads/:id/click, which redirects).
CREATE TABLE ads (
    id          bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    name        text NOT NULL CHECK (btrim(name) <> '' AND char_length(name) <= 120),
    placement   text NOT NULL
                    CHECK (placement IN ('job_detail_top', 'job_detail_sidebar', 'job_detail_bottom')),
    status      text NOT NULL DEFAULT 'draft'
                    CHECK (status IN ('draft', 'active', 'paused', 'archived')),
    sponsor     text NOT NULL CHECK (btrim(sponsor) <> '' AND char_length(sponsor) <= 60),
    headline    text NOT NULL CHECK (btrim(headline) <> '' AND char_length(headline) <= 90),
    body        text NOT NULL DEFAULT '' CHECK (char_length(body) <= 240),
    cta_label   text NOT NULL DEFAULT 'Learn more'
                    CHECK (btrim(cta_label) <> '' AND char_length(cta_label) <= 30),
    target_url  text NOT NULL CHECK (target_url ~ '^https://[^[:space:]]+$' AND char_length(target_url) <= 2000),
    -- Empty array = every job. Matched against jobs.category / jobs.countries.
    categories  text[] NOT NULL DEFAULT '{}',
    countries   text[] NOT NULL DEFAULT '{}',
    -- squawk-ignore prefer-bigint-over-int -- a 1-100 rotation weight
    weight      integer NOT NULL DEFAULT 1 CHECK (weight BETWEEN 1 AND 100),
    starts_at   timestamptz,
    ends_at     timestamptz,
    created_by  bigint REFERENCES public.users(id) ON DELETE SET NULL,
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT ads_window_order CHECK (starts_at IS NULL OR ends_at IS NULL OR ends_at > starts_at)
);

-- The serving query reads only live ads of one placement.
CREATE INDEX ads_active_placement_idx ON ads (placement) WHERE status = 'active';
CREATE INDEX ads_created_by_idx ON ads (created_by);

-- One row per (ad, day, kind, visitor): hits counts repeats, the row count is the unique
-- visitors. Bounded by visitors x days, not by traffic. visitor is a truncated HMAC of
-- day|ip|user-agent keyed with STATS_SALT, so it rotates daily and holds no address.
CREATE TABLE ad_events_daily (
    ad_id   bigint NOT NULL REFERENCES ads(id) ON DELETE CASCADE,
    day     date   NOT NULL,
    kind    text   NOT NULL CHECK (kind IN ('impression', 'click')),
    visitor bytea  NOT NULL,
    -- squawk-ignore prefer-bigint-over-int -- repeats by one visitor in one day
    hits    integer NOT NULL DEFAULT 1,
    PRIMARY KEY (ad_id, day, kind, visitor)
);
CREATE INDEX ad_events_daily_day_idx ON ad_events_daily (day);

-- Site traffic. job_id is 0 for events not about one job ('visit'); no FK, so a deleted
-- or pruned job does not drag its history with it.
CREATE TABLE traffic_events_daily (
    day     date   NOT NULL,
    kind    text   NOT NULL CHECK (kind IN ('visit', 'apply_click')),
    job_id  bigint NOT NULL DEFAULT 0,
    visitor bytea  NOT NULL,
    -- squawk-ignore prefer-bigint-over-int -- repeats by one visitor in one day
    hits    integer NOT NULL DEFAULT 1,
    PRIMARY KEY (day, kind, job_id, visitor)
);

COMMENT ON TABLE ads IS
    'Admin-managed text ads shown on job pages. Text only; https target; served through the click redirect.';
COMMENT ON TABLE ad_events_daily IS
    'Per-ad impressions and clicks, one row per daily-rotating visitor hash. Prune by day.';
COMMENT ON TABLE traffic_events_daily IS
    'First-party daily unique visitors and apply-link clicks. Prune by day.';
