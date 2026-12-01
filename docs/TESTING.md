# Phase 1 verification

With the pinned Go toolchain available on the host:

```sh
cd backend
go mod tidy
go test ./...
go vet ./...
go build ./...
```

The Go health-handler tests cover independent liveness, readiness, each dependency failure, and response redaction and caching behavior.

With the pinned Node toolchain available on the host:

```sh
cd apps/web
npm install --package-lock-only
npm ci
npm run lint
npm run typecheck
npm run build
```

From the repository root with `.env` configured:

```sh
docker compose config --quiet
docker compose up --build --wait
docker compose ps -a
docker compose exec -T api wget -qO- http://127.0.0.1:8080/api/v1/health/live
docker compose exec -T api wget -qO- http://127.0.0.1:8080/api/v1/health/ready
docker compose exec -T db psql -U careerpilot -d careerpilot -Atc "SELECT extversion FROM pg_extension WHERE extname = 'vector'"
docker compose exec -T redis redis-cli ping
docker compose run --rm migrate
curl -fsS http://127.0.0.1:3000/dashboard
```

The dashboard should show **All services operational**. Run `docker compose stop redis`, reload the dashboard, and confirm it reports degradation and marks Redis unavailable. The liveness endpoint should still return HTTP 200. Run `docker compose start redis` and reload after readiness recovers. Run `docker compose restart db redis` and confirm readiness recovers again.

## Phase 2 verification

```sh
cd backend
go test -race ./internal/ai/...
go test ./...
go vet ./...
go build ./...
```

The focused tests cover the mocked service, validation, caching, consent, normalized errors, quotas, deadlines, concurrency, retry, and Gemini response mapping. Follow [AI setup](AI.md) for the separately gated live probe.

## Phase 3 verification

From the repository root after `docker compose up --build --wait`:

```sh
python3 backend/internal/resume/integration/smoke.py
docker compose run --rm migrate
```

The smoke script uses only fixed synthetic fixtures and deletes the resume records it creates. It exercises the live Next.js proxy, download, retry, profile correction, local privacy preview, PDF/DOCX/OCR and deletion. Run the Go package tests with Poppler and Tesseract available to cover the extraction subprocesses independently. The Python script is a test client using the standard library.

## Phase 4 verification

Regular Go tests use mocked public API responses. Run the bounded public probe explicitly from `backend` with:

```sh
CAREERPILOT_LIVE_JOBS=1 go test -mod=readonly ./internal/jobs -run '^TestLiveBoards$' -count=1 -v
```

The current probe makes read-only GETs to the public Figma, Palantir and Cursor boards, with a deadline per board and bounded Lever pagination. Live counts and availability depend on provider contents. To test the PostgreSQL state machine with a mocked provider, run `TestPostgresDiscoveryLifecycle` with `CAREERPILOT_TEST_JOBS_DB=1` and the local PostgreSQL connection environment. The test applies migrations 2–5 in a generated schema and removes it after the run.

From the repository root after Compose is healthy, run `python3 backend/internal/jobs/integration/smoke.py`. It exercises the live web proxy and database with unique synthetic data and removes its own rows. The script uses the Python standard library as a test client.

## Phase 5 verification

Run `go test -mod=readonly -v ./internal/matching` from `backend` for the labeled ranking and edge cases. Use `go test -run '^$' -bench BenchmarkMatching -benchmem ./internal/matching` for the local CPU benchmark. The opt-in `TestPostgresMatching` uses `CAREERPILOT_TEST_MATCHING_DB=1` and the local PostgreSQL connection environment, applying migrations 2–4 in a generated temporary schema. From the repository root, `python3 backend/internal/matching/integration/smoke.py` verifies the live matching workflow using synthetic inputs and cleans up its data. Run it on a workspace without a selected matching profile. Set `CAREERPILOT_MATCH_RESTART=1` to restart the local API during the synthetic run.

## Phase 5.2 verification

From the repository root, run `python3 backend/internal/jobs/integration/live_discovery.py` to enable the selected verification sources and queue bounded public syncs. The script keeps public catalog data. Use `--report-only` to report local results without queuing syncs. Add `--match` on a workspace with no selected or paused profile to verify automatic ranking with the repository's synthetic DOCX. The script restores preferences and deletes the synthetic resume afterward.

## Phase 6 screenshot verification

Generate fictional PNG/JPEG records outside Git with the development-only Pillow and Liberation Sans tooling, then run the local Compose check from the repository root:

```sh
python3 backend/internal/screenshots/integration/fixtures.py /tmp/careerpilot-phase6-fixtures
python3 backend/internal/screenshots/integration/smoke.py /tmp/careerpilot-phase6-fixtures
CAREERPILOT_PHASE6_BROWSER=backend/internal/screenshots/integration/browser.mjs \
  python3 backend/internal/screenshots/integration/smoke.py /tmp/careerpilot-phase6-fixtures
```

The smoke uses a temporary synthetic resume and requires no active or paused matching profile. `--evaluate-only` runs validation and OCR measurement without selecting a profile. Exact-match precision and recall compare titles, job IDs, and potential email candidates, counted with multiplicity per image. Latency includes preprocessing and local OCR passes but excludes queue delay. Peak child RSS is the maximum Linux high-water RSS across the Tesseract subprocesses for each image. Test cleanup targets only its own generated records. Run `go test ./internal/screenshots` with `CAREERPILOT_TEST_SCREENSHOTS_DB=1` and configured PostgreSQL to include the isolated-schema lifecycle, restart recovery and concurrent import test.
