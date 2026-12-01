# CareerPilot AI

CareerPilot AI is a local, single-user workspace for resume intelligence, job matching, and user-approved applications. Phase 1 provides the development stack and a dashboard that shows API, PostgreSQL/pgvector, and Redis health.

## Run locally

Use a working Docker daemon (Engine 28 or newer for localhost-only port publishing), Docker Compose v2 with `up --wait` support, OpenSSL, and access to container and package registries. The stack builds with its own Node and Go toolchains.

From the repository root, create a private `.env` for the first run and start the stack.

```sh
(
  umask 077
  set -C
  db_password=$(openssl rand -hex 32) &&
    printf 'POSTGRES_PASSWORD=%s\nWEB_PORT=3000\n' "$db_password" > .env
)
docker compose config --quiet
docker compose up --build --wait
docker compose ps -a
```

Open [the local dashboard](http://127.0.0.1:3000/dashboard). Set `WEB_PORT` in `.env` to change the host port. Expect the migration container to exit successfully and the remaining services to be healthy. See [Deployment](docs/DEPLOYMENT.md) for migration commands, logs, and shutdown.

## Development

- `apps/web` contains the Next.js dashboard and server-side API client.
- `backend` contains the Go API, migration runner, and SQL migrations.
- [Architecture](docs/ARCHITECTURE.md), [API contracts](docs/API_CONTRACTS.md), and [database schema](docs/DATABASE_SCHEMA.md) describe the implementation.
- [Testing](docs/TESTING.md), [Security](docs/SECURITY.md), and [Progress](docs/PROGRESS.md) cover verification, local credentials, and outstanding checks.

The Phase 1 runtime needs only the local services and PostgreSQL password. See [Progress](docs/PROGRESS.md) for the current build and runtime verification status.

## Gemini development probe

Phase 2 adds an opt-in backend test for Gemini. See [Gemini feasibility](docs/AI.md) for free-tier setup, model configuration, and the synthetic test command.

## Resume workspace

Open `http://127.0.0.1:3000/resume` after starting Compose. Upload a PDF or DOCX, select its version, review the extracted profile against its evidence, and save any corrections. A new version preserves the previous original and its profile revisions. Deleting a resume removes its versions, derived profiles and original files.

The API runs Poppler for PDFs and English Tesseract OCR for low-text PDF pages. DOCX uses local Go parsing. Original files live in the private `resume_data` volume. Configure `RESUME_MAX_BYTES` in the root environment. The default is 10 MiB, and PDFs are limited to 15 pages. Resume intake, OCR, review and local lexical vectors operate without cloud access. Extraction is heuristic and requires review, especially for multi-column layouts, scanned text, date ranges without months, and unfamiliar technologies.

## Job discovery

Open `http://127.0.0.1:3000/jobs` and register the employer's public board token, company name and ATS provider. Greenhouse, Lever global/EU and Ashby are supported. Each enabled board syncs while the stack is running, on a 30-minute default schedule. You can queue a manual sync from the source row. Manual syncs have a one-minute minimum cadence and honor provider delays.

Use the search and status/date filters to browse local results. Open a listing for job text, skill evidence, original links and per-source timestamps. Unknown publication dates remain unknown. For permitted feeds, career pages or authorized alerts outside the supported ATS adapters, use the manual import form. Those links and descriptions stay local and are marked unverified. No third-party pages are fetched by the manual importer.

### Local recommendations

On the Jobs page, open Matching preferences and weights and select a processed resume. Enter only preferences you want evaluated. Saving settings starts a local match run on open jobs. Each recommendation links compatibility, eligibility, evidence, and gaps. You can filter by confidence, eligibility and saved status and compare up to three results. New jobs, edited job descriptions and profile corrections trigger incremental recomputation.

## Screenshot Intelligence

Open [Screenshot Intelligence](http://127.0.0.1:3000/apply/screenshot) in the local workspace. Choose, paste, or drop PNG and JPEG screenshots. Review each detected opportunity with the highlighted OCR evidence. Save corrections, confirm the saved revision, then import it to the catalog. Compatibility appears when there is an active processed resume and a current match.

Private originals live in the `screenshot_data` volume. The defaults allow 5 MiB per image, up to 4,096 px per side and eight million pixels. The first two limits are configurable in `.env`. OCR runs locally using Tesseract. Review warnings and unknown fields before confirming, especially for small text, multiple opportunities, or private contact details. See [Phase 6 verification](docs/PROGRESS.md#phase-6--screenshot-intelligence).
