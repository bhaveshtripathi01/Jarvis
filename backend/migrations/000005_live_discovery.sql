-- +goose Up
ALTER TABLE job_sources DROP CONSTRAINT job_sources_provider_check;
ALTER TABLE job_sources ADD CONSTRAINT job_sources_provider_check
    CHECK (provider IN ('greenhouse','lever','lever-eu','ashby','himalayas','manual'));
ALTER TABLE job_sources
    ADD COLUMN careers_url text NOT NULL DEFAULT '',
    ADD COLUMN endpoint_url text NOT NULL DEFAULT '',
    ADD COLUMN geographic_relevance text NOT NULL DEFAULT '',
    ADD COLUMN restrictions text NOT NULL DEFAULT '',
    ADD COLUMN verified_at timestamptz,
    ADD COLUMN last_attempt_at timestamptz,
    ADD COLUMN last_success_at timestamptz,
    ADD COLUMN failure_count bigint NOT NULL DEFAULT 0 CHECK (failure_count >= 0),
    ADD COLUMN last_error text,
    ADD COLUMN last_fetched_count integer NOT NULL DEFAULT 0 CHECK (last_fetched_count >= 0),
    ADD COLUMN last_inserted_count integer NOT NULL DEFAULT 0 CHECK (last_inserted_count >= 0),
    ADD COLUMN last_updated_count integer NOT NULL DEFAULT 0 CHECK (last_updated_count >= 0),
    ADD COLUMN last_closed_count integer NOT NULL DEFAULT 0 CHECK (last_closed_count >= 0),
    ADD COLUMN last_duration_ms bigint NOT NULL DEFAULT 0 CHECK (last_duration_ms >= 0);

ALTER TABLE job_sync_runs
    ADD COLUMN fetched_count integer NOT NULL DEFAULT 0 CHECK (fetched_count >= 0),
    ADD COLUMN inserted_count integer NOT NULL DEFAULT 0 CHECK (inserted_count >= 0),
    ADD COLUMN updated_count integer NOT NULL DEFAULT 0 CHECK (updated_count >= 0),
    ADD COLUMN closed_count integer NOT NULL DEFAULT 0 CHECK (closed_count >= 0),
    ADD COLUMN duration_ms bigint NOT NULL DEFAULT 0 CHECK (duration_ms >= 0),
    ADD COLUMN complete boolean NOT NULL DEFAULT false;

ALTER TABLE job_listings
    ADD COLUMN content_hash text NOT NULL DEFAULT '',
    ADD COLUMN eligible_countries text[] NOT NULL DEFAULT '{}',
    ADD COLUMN eligibility_scope text NOT NULL DEFAULT 'unknown'
        CHECK (eligibility_scope IN ('unknown','worldwide','restricted')),
    ADD COLUMN salary_min numeric CHECK (salary_min IS NULL OR salary_min >= 0),
    ADD COLUMN salary_max numeric CHECK (salary_max IS NULL OR salary_max >= 0),
    ADD COLUMN salary_currency text NOT NULL DEFAULT '',
    ADD COLUMN salary_period text NOT NULL DEFAULT '',
    ADD COLUMN employment_type text NOT NULL DEFAULT '',
    ADD COLUMN seniority text NOT NULL DEFAULT '',
    ADD COLUMN location_country text NOT NULL DEFAULT '',
    ADD COLUMN experience_min_years smallint CHECK (experience_min_years IS NULL OR experience_min_years BETWEEN 0 AND 80),
    ADD COLUMN experience_max_years smallint CHECK (experience_max_years IS NULL OR experience_max_years BETWEEN 0 AND 80),
    ADD COLUMN timezone_restrictions numeric[] NOT NULL DEFAULT '{}';

ALTER TABLE job_listings ADD CONSTRAINT job_listing_salary_range
    CHECK (salary_min IS NULL OR salary_max IS NULL OR salary_min <= salary_max);
ALTER TABLE job_listings ADD CONSTRAINT job_listing_experience_range
    CHECK (experience_min_years IS NULL OR experience_max_years IS NULL OR experience_min_years <= experience_max_years);
CREATE INDEX job_listings_eligible_countries ON job_listings USING gin (eligible_countries);
CREATE INDEX job_listings_company ON job_listings (lower(company));
CREATE INDEX job_listings_employment ON job_listings (employment_type) WHERE employment_type <> '';
CREATE INDEX job_listings_seniority ON job_listings (seniority) WHERE seniority <> '';
CREATE INDEX job_listings_location_country ON job_listings (location_country) WHERE location_country <> '';
CREATE INDEX job_listings_workplace ON job_listings (workplace) WHERE workplace <> '';
CREATE INDEX job_listings_freshness ON job_listings (posted_at DESC NULLS LAST, last_seen_at DESC);

-- Matching identity includes newly searchable eligibility, pay, seniority and employment facts.
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION matching_track_listing() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE snapshot jsonb;
BEGIN
    IF TG_OP='UPDATE' THEN
        IF (NEW.company,NEW.title,NEW.location,NEW.workplace,NEW.description,NEW.source_url,NEW.apply_url,
            NEW.eligible_countries,NEW.eligibility_scope,NEW.timezone_restrictions,NEW.salary_min,NEW.salary_max,
            NEW.salary_currency,NEW.salary_period,NEW.employment_type,NEW.seniority,NEW.location_country,
            NEW.experience_min_years,NEW.experience_max_years)
            IS NOT DISTINCT FROM
           (OLD.company,OLD.title,OLD.location,OLD.workplace,OLD.description,OLD.source_url,OLD.apply_url,
            OLD.eligible_countries,OLD.eligibility_scope,OLD.timezone_restrictions,OLD.salary_min,OLD.salary_max,
            OLD.salary_currency,OLD.salary_period,OLD.employment_type,OLD.seniority,OLD.location_country,
            OLD.experience_min_years,OLD.experience_max_years)
            AND OLD.matching_revision IS NOT NULL THEN
            NEW.matching_revision := OLD.matching_revision;
            RETURN NEW;
        END IF;
    END IF;
    snapshot := jsonb_build_object('company',NEW.company,'title',NEW.title,'location',NEW.location,
        'workplace',NEW.workplace,'description',NEW.description,'url',NEW.source_url,'applyUrl',NEW.apply_url,
        'eligibleCountries',NEW.eligible_countries,'eligibilityScope',NEW.eligibility_scope,
        'timezoneRestrictions',NEW.timezone_restrictions,'salaryMin',NEW.salary_min,'salaryMax',NEW.salary_max,
        'salaryCurrency',NEW.salary_currency,'salaryPeriod',NEW.salary_period,'employmentType',NEW.employment_type,
        'seniority',NEW.seniority,'locationCountry',NEW.location_country,'experienceMinYears',NEW.experience_min_years,
        'experienceMaxYears',NEW.experience_max_years);
    NEW.matching_revision := encode(sha256(convert_to(snapshot::text,'UTF8')),'hex');
    INSERT INTO matching_job_revisions(id,document) VALUES(NEW.matching_revision,snapshot) ON CONFLICT DO NOTHING;
    RETURN NEW;
END;
$$;
-- +goose StatementEnd
DROP TRIGGER matching_listing_revision ON job_listings;
CREATE TRIGGER matching_listing_revision BEFORE INSERT OR UPDATE OF company,title,location,workplace,description,source_url,apply_url,
    eligible_countries,eligibility_scope,timezone_restrictions,salary_min,salary_max,salary_currency,salary_period,
    employment_type,seniority,location_country,experience_min_years,experience_max_years
    ON job_listings FOR EACH ROW EXECUTE FUNCTION matching_track_listing();

-- These are endpoint-verified employer catalogs, deliberately registered disabled.
-- A user can review the exact endpoint and restrictions before activating any board.
INSERT INTO job_sources(provider,board,company,enabled,interval_minutes,careers_url,endpoint_url,geographic_relevance,restrictions,verified_at)
VALUES
 ('greenhouse','figma','Figma',false,360,'https://www.figma.com/careers/','https://boards-api.greenhouse.io/v1/boards/figma/jobs?content=true','Global employer board; vacancy-specific country eligibility must be checked','Published public board data; no application submission through this feed',now()),
 ('greenhouse','datadog','Datadog',false,360,'https://careers.datadoghq.com/','https://boards-api.greenhouse.io/v1/boards/datadog/jobs?content=true','Global employer board; vacancy-specific country eligibility must be checked','Published public board data; no application submission through this feed',now()),
 ('greenhouse','cloudflare','Cloudflare',false,360,'https://www.cloudflare.com/careers/','https://boards-api.greenhouse.io/v1/boards/cloudflare/jobs?content=true','Global employer board; vacancy-specific country eligibility must be checked','Published public board data; no application submission through this feed',now()),
 ('greenhouse','stripe','Stripe',false,360,'https://stripe.com/jobs','https://boards-api.greenhouse.io/v1/boards/stripe/jobs?content=true','Global employer board; vacancy-specific country eligibility must be checked','Published public board data; no application submission through this feed',now()),
 ('greenhouse','coinbase','Coinbase',false,360,'https://www.coinbase.com/careers','https://boards-api.greenhouse.io/v1/boards/coinbase/jobs?content=true','Global employer board; vacancy-specific country eligibility must be checked','Published public board data; no application submission through this feed',now()),
 ('greenhouse','duolingo','Duolingo',false,360,'https://careers.duolingo.com/','https://boards-api.greenhouse.io/v1/boards/duolingo/jobs?content=true','Global employer board; vacancy-specific country eligibility must be checked','Published public board data; no application submission through this feed',now()),
 ('greenhouse','reddit','Reddit',false,360,'https://www.redditinc.com/careers','https://boards-api.greenhouse.io/v1/boards/reddit/jobs?content=true','Global employer board; vacancy-specific country eligibility must be checked','Published public board data; no application submission through this feed',now()),
 ('greenhouse','asana','Asana',false,360,'https://asana.com/jobs','https://boards-api.greenhouse.io/v1/boards/asana/jobs?content=true','Global employer board; vacancy-specific country eligibility must be checked','Published public board data; no application submission through this feed',now()),
 ('greenhouse','twilio','Twilio',false,360,'https://www.twilio.com/en-us/company/jobs','https://boards-api.greenhouse.io/v1/boards/twilio/jobs?content=true','Global employer board; vacancy-specific country eligibility must be checked','Published public board data; no application submission through this feed',now()),
 ('greenhouse','mongodb','MongoDB',false,360,'https://www.mongodb.com/company/careers','https://boards-api.greenhouse.io/v1/boards/mongodb/jobs?content=true','Global employer board; vacancy-specific country eligibility must be checked','Published public board data; no application submission through this feed',now()),
 ('greenhouse','airbnb','Airbnb',false,360,'https://careers.airbnb.com/','https://boards-api.greenhouse.io/v1/boards/airbnb/jobs?content=true','Global employer board; vacancy-specific country eligibility must be checked','Published public board data; no application submission through this feed',now()),
 ('greenhouse','brex','Brex',false,360,'https://www.brex.com/careers','https://boards-api.greenhouse.io/v1/boards/brex/jobs?content=true','Global employer board; vacancy-specific country eligibility must be checked','Published public board data; no application submission through this feed',now()),
 ('greenhouse','block','Block',false,360,'https://block.xyz/careers','https://boards-api.greenhouse.io/v1/boards/block/jobs?content=true','Global employer board; vacancy-specific country eligibility must be checked','Published public board data; no application submission through this feed',now()),
 ('greenhouse','instacart','Instacart',false,360,'https://www.instacart.com/company/careers','https://boards-api.greenhouse.io/v1/boards/instacart/jobs?content=true','Global employer board; vacancy-specific country eligibility must be checked','Published public board data; no application submission through this feed',now()),
 ('greenhouse','roblox','Roblox',false,360,'https://careers.roblox.com/','https://boards-api.greenhouse.io/v1/boards/roblox/jobs?content=true','Global employer board; vacancy-specific country eligibility must be checked','Published public board data; no application submission through this feed',now()),
 ('greenhouse','lyft','Lyft',false,360,'https://www.lyft.com/careers','https://boards-api.greenhouse.io/v1/boards/lyft/jobs?content=true','Global employer board; vacancy-specific country eligibility must be checked','Published public board data; no application submission through this feed',now()),
 ('greenhouse','chime','Chime',false,360,'https://www.chime.com/careers/','https://boards-api.greenhouse.io/v1/boards/chime/jobs?content=true','Global employer board; vacancy-specific country eligibility must be checked','Published public board data; no application submission through this feed',now()),
 ('greenhouse','databricks','Databricks',false,360,'https://www.databricks.com/company/careers','https://boards-api.greenhouse.io/v1/boards/databricks/jobs?content=true','Global employer board; vacancy-specific country eligibility must be checked','Published public board data; no application submission through this feed',now()),
 ('greenhouse','anthropic','Anthropic',false,360,'https://www.anthropic.com/careers','https://boards-api.greenhouse.io/v1/boards/anthropic/jobs?content=true','Global employer board; vacancy-specific country eligibility must be checked','Published public board data; no application submission through this feed',now()),
 ('greenhouse','gitlab','GitLab',false,360,'https://about.gitlab.com/jobs/','https://boards-api.greenhouse.io/v1/boards/gitlab/jobs?content=true','Global and remote employer board; vacancy-specific country eligibility must be checked','Published public board data; no application submission through this feed',now()),
 ('lever','palantir','Palantir',false,360,'https://www.palantir.com/careers/','https://api.lever.co/v0/postings/palantir?mode=json','Global employer board; vacancy-specific country eligibility must be checked','Published public postings; GET only',now()),
 ('lever','wealthfront','Wealthfront',false,360,'https://www.wealthfront.com/careers','https://api.lever.co/v0/postings/wealthfront?mode=json','Global employer board; vacancy-specific country eligibility must be checked','Published public postings; GET only',now()),
 ('ashby','openai','OpenAI',false,360,'https://openai.com/careers/','https://api.ashbyhq.com/posting-api/job-board/openai','Global employer board; vacancy-specific country eligibility must be checked','Public listed postings only; no private/unlisted records',now()),
 ('ashby','cursor','Cursor',false,360,'https://www.cursor.com/careers','https://api.ashbyhq.com/posting-api/job-board/cursor','Global employer board; vacancy-specific country eligibility must be checked','Public listed postings only; no private/unlisted records',now()),
 ('ashby','replit','Replit',false,360,'https://replit.com/careers','https://api.ashbyhq.com/posting-api/job-board/replit','Global employer board; vacancy-specific country eligibility must be checked','Public listed postings only; no private/unlisted records',now()),
 ('ashby','supabase','Supabase',false,360,'https://supabase.com/careers','https://api.ashbyhq.com/posting-api/job-board/supabase','Global employer board; vacancy-specific country eligibility must be checked','Public listed postings only; no private/unlisted records',now()),
 ('ashby','ramp','Ramp',false,360,'https://ramp.com/careers','https://api.ashbyhq.com/posting-api/job-board/ramp','Global employer board; vacancy-specific country eligibility must be checked','Public listed postings only; no private/unlisted records',now()),
 ('ashby','perplexity','Perplexity',false,360,'https://www.perplexity.ai/careers','https://api.ashbyhq.com/posting-api/job-board/perplexity','Global employer board; vacancy-specific country eligibility must be checked','Public listed postings only; no private/unlisted records',now()),
 ('ashby','sentry','Sentry',false,360,'https://sentry.io/careers/','https://api.ashbyhq.com/posting-api/job-board/sentry','Global employer board; vacancy-specific country eligibility must be checked','Public listed postings only; no private/unlisted records',now()),
 ('ashby','linear','Linear',false,360,'https://linear.app/careers','https://api.ashbyhq.com/posting-api/job-board/linear','Global employer board; vacancy-specific country eligibility must be checked','Public listed postings only; no private/unlisted records',now()),
 ('himalayas','india','Himalayas',false,360,'https://himalayas.app/remote-jobs/india','https://himalayas.app/jobs/api/search?country=IN','Remote roles filtered for India; timezone restrictions remain vacancy-specific','Display Himalayas source credit; use supplied applicationLink unchanged; do not syndicate; remove expired records',now())
ON CONFLICT(provider,board) DO NOTHING;

-- +goose Down
-- Restore the original Phase 5 revision contract before removing these columns.
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION matching_track_listing() RETURNS trigger LANGUAGE plpgsql AS $$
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
DROP TRIGGER matching_listing_revision ON job_listings;
CREATE TRIGGER matching_listing_revision BEFORE INSERT OR UPDATE OF company,title,location,workplace,description,source_url,apply_url
    ON job_listings FOR EACH ROW EXECUTE FUNCTION matching_track_listing();
DROP INDEX job_listings_freshness;
DROP INDEX job_listings_workplace;
DROP INDEX job_listings_employment;
DROP INDEX job_listings_seniority;
DROP INDEX job_listings_location_country;
DROP INDEX job_listings_company;
DROP INDEX job_listings_eligible_countries;
ALTER TABLE job_listings DROP CONSTRAINT job_listing_experience_range;
ALTER TABLE job_listings DROP CONSTRAINT job_listing_salary_range;
ALTER TABLE job_listings DROP COLUMN experience_max_years, DROP COLUMN experience_min_years,
    DROP COLUMN timezone_restrictions, DROP COLUMN location_country, DROP COLUMN seniority,
    DROP COLUMN employment_type, DROP COLUMN salary_period,
    DROP COLUMN salary_currency, DROP COLUMN salary_max, DROP COLUMN salary_min,
    DROP COLUMN eligibility_scope, DROP COLUMN eligible_countries, DROP COLUMN content_hash;
ALTER TABLE job_sync_runs DROP COLUMN complete, DROP COLUMN duration_ms, DROP COLUMN closed_count,
    DROP COLUMN updated_count, DROP COLUMN inserted_count, DROP COLUMN fetched_count;
-- +goose StatementBegin
DO $$ BEGIN
  IF EXISTS (SELECT 1 FROM job_sources s JOIN job_listings l ON l.source_id=s.id WHERE
      (s.provider,s.board) IN (
       ('greenhouse','figma'),('greenhouse','datadog'),('greenhouse','cloudflare'),('greenhouse','stripe'),('greenhouse','coinbase'),
       ('greenhouse','duolingo'),('greenhouse','reddit'),('greenhouse','asana'),('greenhouse','twilio'),('greenhouse','mongodb'),
       ('greenhouse','airbnb'),('greenhouse','brex'),('greenhouse','block'),('greenhouse','instacart'),('greenhouse','roblox'),
       ('greenhouse','lyft'),('greenhouse','chime'),('greenhouse','databricks'),('greenhouse','anthropic'),('greenhouse','gitlab'),
       ('lever','palantir'),('lever','wealthfront'),('ashby','openai'),('ashby','cursor'),('ashby','replit'),('ashby','supabase'),
       ('ashby','ramp'),('ashby','perplexity'),('ashby','sentry'),('ashby','linear'),('himalayas','india')))
  THEN RAISE EXCEPTION 'Cannot roll back live discovery migration while catalog sources own job listings'; END IF;
END $$;
-- +goose StatementEnd
DELETE FROM job_sources WHERE (provider,board) IN (
 ('greenhouse','figma'),('greenhouse','datadog'),('greenhouse','cloudflare'),('greenhouse','stripe'),('greenhouse','coinbase'),
 ('greenhouse','duolingo'),('greenhouse','reddit'),('greenhouse','asana'),('greenhouse','twilio'),('greenhouse','mongodb'),
 ('greenhouse','airbnb'),('greenhouse','brex'),('greenhouse','block'),('greenhouse','instacart'),('greenhouse','roblox'),
 ('greenhouse','lyft'),('greenhouse','chime'),('greenhouse','databricks'),('greenhouse','anthropic'),('greenhouse','gitlab'),
 ('lever','palantir'),('lever','wealthfront'),('ashby','openai'),('ashby','cursor'),('ashby','replit'),('ashby','supabase'),
 ('ashby','ramp'),('ashby','perplexity'),('ashby','sentry'),('ashby','linear'),('himalayas','india'));
ALTER TABLE job_sources DROP COLUMN last_duration_ms, DROP COLUMN last_closed_count, DROP COLUMN last_updated_count,
    DROP COLUMN last_inserted_count, DROP COLUMN last_fetched_count, DROP COLUMN last_error, DROP COLUMN failure_count,
    DROP COLUMN last_success_at, DROP COLUMN last_attempt_at, DROP COLUMN verified_at, DROP COLUMN restrictions,
    DROP COLUMN geographic_relevance, DROP COLUMN endpoint_url, DROP COLUMN careers_url;
ALTER TABLE job_sources DROP CONSTRAINT job_sources_provider_check;
ALTER TABLE job_sources ADD CONSTRAINT job_sources_provider_check
    CHECK (provider IN ('greenhouse','lever','lever-eu','ashby','manual'));
