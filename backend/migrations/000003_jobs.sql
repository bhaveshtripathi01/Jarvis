-- +goose Up
CREATE TABLE job_sources (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    provider text NOT NULL CHECK (provider IN ('greenhouse','lever','lever-eu','ashby','manual')),
    board text NOT NULL,
    company text NOT NULL,
    enabled boolean NOT NULL DEFAULT true,
    interval_minutes integer NOT NULL DEFAULT 30 CHECK (interval_minutes BETWEEN 15 AND 10080),
    next_sync_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (provider, board)
);
INSERT INTO job_sources(provider, board, company, enabled) VALUES ('manual','local','Manual imports',false);
CREATE TABLE job_sync_runs (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    source_id uuid NOT NULL REFERENCES job_sources ON DELETE CASCADE,
    status text NOT NULL DEFAULT 'queued' CHECK (status IN ('queued','running','succeeded','failed')),
    attempts integer NOT NULL DEFAULT 0,
    available_at timestamptz NOT NULL DEFAULT now(),
    lease_until timestamptz,
    job_count integer,
    error_code text,
    created_at timestamptz NOT NULL DEFAULT now(),
    finished_at timestamptz
);
CREATE UNIQUE INDEX job_sync_one_active ON job_sync_runs(source_id) WHERE status IN ('queued','running');
CREATE INDEX job_sync_ready ON job_sync_runs(available_at) WHERE status IN ('queued','running');
CREATE INDEX job_sync_history ON job_sync_runs(source_id,created_at DESC);

CREATE TABLE jobs (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    first_seen_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE job_listings (
    source_id uuid NOT NULL REFERENCES job_sources,
    source_key text NOT NULL,
    job_id uuid NOT NULL REFERENCES jobs,
    company text NOT NULL,
    title text NOT NULL,
    location text NOT NULL,
    workplace text NOT NULL DEFAULT '',
    description text NOT NULL,
    source_url text NOT NULL,
    apply_url text NOT NULL,
    canonical_url text NOT NULL,
    fingerprint text NOT NULL,
    posted_at timestamptz,
    updated_at timestamptz,
    expires_at timestamptz,
    first_seen_at timestamptz NOT NULL DEFAULT now(),
    last_checked_at timestamptz NOT NULL DEFAULT now(),
    last_seen_at timestamptz NOT NULL DEFAULT now(),
    missing_count integer NOT NULL DEFAULT 0,
    closed_at timestamptz,
    skills jsonb NOT NULL CHECK(jsonb_typeof(skills) = 'array'),
    search tsvector GENERATED ALWAYS AS (to_tsvector('simple', company || ' ' || title || ' ' || location || ' ' || description)) STORED,
    PRIMARY KEY (source_id,source_key)
);
CREATE INDEX job_listings_search ON job_listings USING gin(search);
CREATE INDEX job_listings_job ON job_listings(job_id);
CREATE INDEX job_listings_canonical ON job_listings(canonical_url);
CREATE INDEX job_listings_fingerprint ON job_listings(fingerprint) WHERE fingerprint <> '';

-- +goose Down
DROP TABLE job_listings;
DROP TABLE jobs;
DROP TABLE job_sync_runs;
DROP TABLE job_sources;
