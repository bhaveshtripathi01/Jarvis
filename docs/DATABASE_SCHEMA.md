# Database schema

Phase 1 installs the `vector` PostgreSQL extension through `backend/migrations/000001_enable_vector.sql`. Goose records migration state in its default `goose_db_version` table. A PostgreSQL session advisory lock serializes migration runners, and Goose runs this SQL migration in a transaction. The runner applies pending versions and exits. Re-running it against an up-to-date database should report zero applied versions.

PostgreSQL files live in the `postgres_data` Compose volume. Redis persists its append-only log in `redis_data`. Application tables, embedding columns, and indexes are introduced as their phases require them.

## Phase 3 resume records

Migration `000002_resumes.sql` adds four tables. `resumes` groups an immutable original and later uploads. `resume_versions` owns a generated UUID, per-resume version number, safe display filename, validated media type, byte count, globally unique SHA-256, and processing state. The UUID is also the only storage key in the private API volume. The partial processing index supports the database-backed local queue.

`resume_profiles` stores immutable revisions keyed by document-version UUID and revision number. A profile document groups name/contact, education, experience, internships, projects, skills, certifications and other claims with metadata, review state and source page/paragraph excerpts. The normalized technology and project relationships live in the same revision snapshot, so replacing a claim cannot leave a stale external join record. Every revision stores a 128-dimensional, versioned local skill-hash vector for later evaluation. It is a lexical representation of recognized skills.

Upload uses a transaction, a per-resume row lock for version numbering, and a database advisory lock to serialize writes with file reconciliation. Processing publishes ready state and the first profile in one transaction. Review locks the version, checks the expected revision, and appends a new snapshot. Deleting the resume cascades through all versions and profiles and commits a deletion queue entry for every original. A periodic process retries file removal. Startup reconciliation also removes generated files left by interrupted writes. Deletion covers active data, while filesystem and database backups have independent retention.

## Phase 4 jobs

Migration 5 extends the Phase 4 tables. The registry stores catalog provenance, verification, schedule and latest health. Runs store counts, duration and snapshot completeness. Listings store normalized employment, seniority, country and timezone eligibility, compensation, experience and a content digest. Canonical identity and per-source provenance remain independent. New metadata participates in matching revision identity. Indexes cover country arrays, employer, location country, employment type, seniority, work mode and publication/observation freshness alongside the existing full-text GIN index.

Migration `000003_jobs.sql` adds four tables. `job_sources` stores the provider, board token, company, enabled state, schedule interval and next eligible sync time. The unique provider/board pair lets the registry upsert its settings. `job_sync_runs` records queued, running, successful and failed attempts, cooldown, leases, last error and counts. A partial unique index permits one active run per board.

`jobs` stores canonical identities and first-seen timestamps. `job_listings` retains per-board source IDs, company/title/location, source and application links, known publication/update/expiry timestamps, observation timestamps, status inputs and evidence-backed skills. Jobs can have several listings. The generated `search` column and GIN index support local full-text queries. A source ID keeps its canonical job on repeat sync. New listings match a canonical URL first, then an open listing on another source with the same company/title/location fingerprint.

Complete snapshots and their run status are committed in one transaction. Two complete omissions close a source listing, and a later reappearance reopens it without changing first seen. A job remains open while at least one listing is open. Manual imports can supply an expiry. Invalid, truncated or failed snapshots never mark jobs missing. Search and deduplication are local.

## Phase 5 matching

Migration `000004_matching.sql` adds singleton current settings and immutable preference and scoring versions. A trigger computes the SHA-256 revision of matching-relevant job listing content, including source and application links. Observation-only changes retain their revision. The open-job view chooses one active provenance per canonical job. Requirements are cached by content revision and extractor version.

Each immutable match is keyed by canonical job, content revision, extractor, resume version and revision, preference version and scoring version. The JSON result stores component values and weights, eligibility, coverage, confidence, gaps and respective source evidence. Recommendation queries join the current open-job revision and exact current settings and profile, hiding older results immediately. Resume deletion cascades to matching runs and results through their profile revision foreign keys. Saved jobs reference canonical jobs.

The worker leases a single active run and persists bounded batches. A changed profile or settings supersedes the older run. A restarted process can claim the expired lease. Matching extracts and publishes a complete batch transactionally, with idempotency enforced by the result primary key. Requirements and old job snapshots are retained locally so prior results have reproducible inputs.

## Phase 6 screenshots

Migration `000006_screenshots.sql` adds `screenshot_assets` (validated metadata and unique SHA-256), `screenshot_runs` (monotonic per-asset runs with an active-run constraint and expiring leases), `screenshot_ocr` (bounded raw TSV and parsed boxes), `screenshot_revisions` (immutable OCR or user revisions per opportunity), `screenshot_reviews` (confirmation and optional canonical job association for an exact revision), and `screenshot_file_cleanup` (durable unlink queue). A result and its first extraction revisions commit atomically, as do the canonical job write and the screenshot association. The original file is flushed before its metadata transaction commits. Startup reconciliation clears files left behind by interrupted uploads. Deletion cascades through OCR and all review revisions and queues the private file for unlink. The reviewed catalog job remains independent after deletion.
