-- +goose Up
CREATE TABLE matching_preferences (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    document jsonb NOT NULL CHECK(jsonb_typeof(document)='object'),
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE matching_configs (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    algorithm text NOT NULL,
    weights jsonb NOT NULL CHECK(jsonb_typeof(weights)='array'),
    created_at timestamptz NOT NULL DEFAULT now()
);
INSERT INTO matching_preferences(document) VALUES ('{}');
INSERT INTO matching_configs(algorithm, weights) VALUES ('deterministic-v1','[35,15,20,15,5,10]');
CREATE TABLE matching_settings (
    singleton boolean PRIMARY KEY DEFAULT true CHECK(singleton),
    profile_version uuid REFERENCES resume_versions ON DELETE SET NULL,
    paused boolean NOT NULL DEFAULT false,
    preference_id bigint NOT NULL REFERENCES matching_preferences,
    config_id bigint NOT NULL REFERENCES matching_configs
);
INSERT INTO matching_settings(preference_id,config_id)
SELECT (SELECT min(id) FROM matching_preferences),(SELECT min(id) FROM matching_configs);

CREATE TABLE matching_job_revisions (
    id text PRIMARY KEY CHECK(id ~ '^[0-9a-f]{64}$'),
    document jsonb NOT NULL CHECK(jsonb_typeof(document)='object')
);
ALTER TABLE job_listings ADD COLUMN matching_revision text REFERENCES matching_job_revisions;

-- +goose StatementBegin
CREATE FUNCTION matching_track_listing() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE snapshot jsonb;
BEGIN
    IF TG_OP='UPDATE' THEN
        IF (NEW.company,NEW.title,NEW.location,NEW.workplace,NEW.description,NEW.source_url,NEW.apply_url)
            IS NOT DISTINCT FROM
           (OLD.company,OLD.title,OLD.location,OLD.workplace,OLD.description,OLD.source_url,OLD.apply_url)
            AND OLD.matching_revision IS NOT NULL THEN
            NEW.matching_revision := OLD.matching_revision;
            RETURN NEW;
        END IF;
    END IF;
    snapshot := jsonb_build_object('company',NEW.company,'title',NEW.title,'location',NEW.location,
        'workplace',NEW.workplace,'description',NEW.description,'url',NEW.source_url,'applyUrl',NEW.apply_url);
    NEW.matching_revision := encode(sha256(convert_to(snapshot::text,'UTF8')),'hex');
    INSERT INTO matching_job_revisions(id,document) VALUES(NEW.matching_revision,snapshot) ON CONFLICT DO NOTHING;
    RETURN NEW;
END;
$$;
-- +goose StatementEnd
CREATE TRIGGER matching_listing_revision BEFORE INSERT OR UPDATE OF company,title,location,workplace,description,source_url,apply_url
    ON job_listings FOR EACH ROW EXECUTE FUNCTION matching_track_listing();
UPDATE job_listings SET title=title;
ALTER TABLE job_listings ALTER COLUMN matching_revision SET NOT NULL;

CREATE VIEW matching_open_jobs AS
    SELECT DISTINCT ON(l.job_id) l.job_id,l.matching_revision
    FROM job_listings l JOIN job_sources s ON s.id=l.source_id
    WHERE l.closed_at IS NULL AND (l.expires_at IS NULL OR l.expires_at>now())
    ORDER BY l.job_id,(s.provider<>'manual' AND s.enabled AND l.missing_count=0) DESC,
        l.posted_at DESC NULLS LAST,l.last_seen_at DESC,l.source_id,l.source_key;

CREATE TABLE matching_requirements (
    job_revision text NOT NULL REFERENCES matching_job_revisions,
    extractor text NOT NULL,
    document jsonb NOT NULL CHECK(jsonb_typeof(document)='object'),
    PRIMARY KEY(job_revision,extractor)
);
CREATE TABLE matching_results (
    job_id uuid NOT NULL REFERENCES jobs ON DELETE CASCADE,
    job_revision text NOT NULL,
    extractor text NOT NULL,
    profile_version uuid NOT NULL,
    profile_revision integer NOT NULL,
    preference_id bigint NOT NULL REFERENCES matching_preferences,
    config_id bigint NOT NULL REFERENCES matching_configs,
    score integer NOT NULL CHECK(score BETWEEN 0 AND 100),
    confidence integer NOT NULL CHECK(confidence BETWEEN 0 AND 100),
    eligibility text NOT NULL CHECK(eligibility IN ('eligible','potentially_eligible','confirmed_mismatch','insufficient_information')),
    result jsonb NOT NULL CHECK(jsonb_typeof(result)='object'),
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY(job_id,job_revision,extractor,profile_version,profile_revision,preference_id,config_id),
    FOREIGN KEY(profile_version,profile_revision) REFERENCES resume_profiles(version_id,revision) ON DELETE CASCADE,
    FOREIGN KEY(job_revision,extractor) REFERENCES matching_requirements(job_revision,extractor)
);
CREATE INDEX matching_rank_idx ON matching_results(profile_version,profile_revision,preference_id,config_id,score DESC);
CREATE TABLE matching_runs (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    profile_version uuid NOT NULL,
    profile_revision integer NOT NULL,
    preference_id bigint NOT NULL REFERENCES matching_preferences,
    config_id bigint NOT NULL REFERENCES matching_configs,
    status text NOT NULL DEFAULT 'queued' CHECK(status IN ('queued','running','completed','canceled','failed')),
    available_at timestamptz NOT NULL DEFAULT now(),
    lease_until timestamptz,
    lease_token uuid,
    retries integer NOT NULL DEFAULT 0,
    processed integer NOT NULL DEFAULT 0,
    created_at timestamptz NOT NULL DEFAULT now(),
    finished_at timestamptz,
    error_code text,
    FOREIGN KEY(profile_version,profile_revision) REFERENCES resume_profiles(version_id,revision) ON DELETE CASCADE
);
CREATE UNIQUE INDEX matching_one_active ON matching_runs ((true)) WHERE status IN ('queued','running');
CREATE INDEX matching_run_history ON matching_runs(created_at DESC);
CREATE TABLE matching_saved_jobs (job_id uuid PRIMARY KEY REFERENCES jobs ON DELETE CASCADE);

-- +goose Down
DROP TABLE matching_saved_jobs;
DROP TABLE matching_runs;
DROP TABLE matching_results;
DROP TABLE matching_requirements;
DROP VIEW matching_open_jobs;
DROP TRIGGER matching_listing_revision ON job_listings;
DROP FUNCTION matching_track_listing();
ALTER TABLE job_listings DROP COLUMN matching_revision;
DROP TABLE matching_job_revisions;
DROP TABLE matching_settings;
DROP TABLE matching_configs;
DROP TABLE matching_preferences;
