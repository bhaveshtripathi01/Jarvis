-- +goose Up
CREATE TABLE screenshot_assets (
    id uuid PRIMARY KEY,
    sha256 text NOT NULL UNIQUE CHECK (sha256 ~ '^[a-f0-9]{64}$'),
    mime text NOT NULL CHECK (mime IN ('image/png','image/jpeg')),
    byte_count integer NOT NULL CHECK (byte_count BETWEEN 1 AND 10485760),
    width integer NOT NULL CHECK (width BETWEEN 1 AND 4096),
    height integer NOT NULL CHECK (height BETWEEN 1 AND 4096),
    created_at timestamptz NOT NULL DEFAULT now(),
    CHECK (width * height <= 8000000)
);
CREATE INDEX screenshot_assets_history ON screenshot_assets(created_at DESC,id DESC);

CREATE TABLE screenshot_runs (
    asset_id uuid NOT NULL REFERENCES screenshot_assets ON DELETE CASCADE,
    run integer NOT NULL CHECK (run > 0),
    state text NOT NULL CHECK (state IN ('queued','processing','extracted','failed','cancelled')),
    attempts integer NOT NULL DEFAULT 0 CHECK (attempts BETWEEN 0 AND 3),
    lease_token uuid,
    lease_until timestamptz,
    available_at timestamptz NOT NULL DEFAULT now(),
    finished_at timestamptz,
    error_code text NOT NULL DEFAULT '',
    CHECK ((state='processing') = (lease_token IS NOT NULL AND lease_until IS NOT NULL)),
    CHECK ((state IN ('extracted','failed','cancelled')) = (finished_at IS NOT NULL)),
    PRIMARY KEY(asset_id,run)
);
CREATE UNIQUE INDEX screenshot_one_active ON screenshot_runs(asset_id) WHERE state IN ('queued','processing');
CREATE INDEX screenshot_run_ready ON screenshot_runs(available_at,lease_until) WHERE state IN ('queued','processing');

CREATE TABLE screenshot_ocr (
    asset_id uuid PRIMARY KEY REFERENCES screenshot_assets ON DELETE CASCADE,
    run integer NOT NULL,
    raw_tsv text NOT NULL CHECK (octet_length(raw_tsv) <= 1048576),
    document jsonb NOT NULL CHECK (jsonb_typeof(document)='object'),
    FOREIGN KEY(asset_id,run) REFERENCES screenshot_runs(asset_id,run) ON DELETE CASCADE
);

CREATE TABLE screenshot_revisions (
    asset_id uuid NOT NULL REFERENCES screenshot_ocr ON DELETE CASCADE,
    opportunity integer NOT NULL CHECK (opportunity BETWEEN 1 AND 12),
    revision integer NOT NULL CHECK (revision BETWEEN 1 AND 100),
    origin text NOT NULL CHECK (origin IN ('ocr','user')),
    document jsonb NOT NULL CHECK (jsonb_typeof(document)='object'),
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY(asset_id,opportunity,revision)
);
CREATE TABLE screenshot_reviews (
    asset_id uuid NOT NULL,
    opportunity integer NOT NULL,
    revision integer NOT NULL,
    confirmed_at timestamptz NOT NULL DEFAULT now(),
    job_id uuid REFERENCES jobs ON DELETE SET NULL,
    imported_at timestamptz,
    PRIMARY KEY(asset_id,opportunity,revision),
    FOREIGN KEY(asset_id,opportunity,revision) REFERENCES screenshot_revisions ON DELETE CASCADE,
    CHECK (job_id IS NULL OR imported_at IS NOT NULL)
);
CREATE TABLE screenshot_file_cleanup (
    id uuid PRIMARY KEY,
    created_at timestamptz NOT NULL DEFAULT now()
);
-- +goose Down
DROP TABLE screenshot_file_cleanup, screenshot_reviews, screenshot_revisions, screenshot_ocr, screenshot_runs, screenshot_assets;
