# CareerPilot AI progress

CareerPilot AI is a local, single-user workspace for resume intelligence, job discovery and matching, and user-approved applications. [REQUIREMENTS.md](../REQUIREMENTS.md) defines the scope and gates. This file records evidence and handoff state for every phase.

**Current status:** Phases 1–5 are complete. The November 30 live Gemini checkpoint supersedes the earlier Phase 2 stabilization review. Phase 6 is on hold pending UI/UX redesign and investigation of job search limitations.

## Roadmap

| Phase | Status | Exit criteria |
|---|---|---|
| 1 Foundation | PASS | Compose startup, frontend/API connectivity, PostgreSQL/pgvector, Redis, and repeatable migrations verified live. |
| 2 Gemini feasibility | PASS | Confirmed Free project, all six live synthetic cases passed, latency and available usage recorded, failure handling verified with mocks, and provider decision recorded. |
| 3 Resume intelligence | PASS | Verified PDF/DOCX/OCR, evidence-backed review, private storage, versions and deletion through Compose and Chrome. |
| 4 Job discovery | PASS | All three permitted provider probes, scheduled Compose sync, deduplication, freshness, expiry and dashboard verification passed. |
| 5 Matching | PASS | Verified deterministic evidence-backed ranking, separate eligibility, stale invalidation, restart recovery, and the live dashboard. |
| 6 Screenshot workflows | Pending | Test clear and ambiguous screenshots, corrections, and missing recruiter details without fabrication. |
| 7 Gmail | Pending | Pass mocked sends and approval, duplicate and uncertain-send tests. Live sends require exact user approval. |
| 8 Notifications | Pending | Verify scheduled runs, deduplicated alerts, retries and restart recovery. |
| 9 Resume builder | Pending | Preserve originals, approve factual edits, and verify readable PDF/DOCX exports. |
| 10 Tracking | Pending | Verify state transitions, history, entity links and manual fallback. |
| 11 UI/UX | Pending | Exercise core workflows through responsive, keyboard-accessible interfaces with loading, error and empty states. |
| 12 Hardening | Pending | Verify critical workflows, restoration, security, performance and local deployment documentation. |

## Historical checkpoints through November 26

The following entries preserve results from their original sessions. See the November 30 checkpoint for current status and blockers.

### Environment and Git checkpoints

- [README](../README.md) describes local setup. [Testing](TESTING.md) records replayable infrastructure checks and [Deployment](DEPLOYMENT.md) documents dependency bootstrap.
- Phase 2 review found an initialized, unborn `main` branch. `git status --short --branch` listed the project files as untracked. `git log -5 --oneline` confirmed there are no commits to cite.
- The stabilization session found a configured Gemini key in a Git-ignored, owner-only root environment file. Free-project confirmation remains unset. Go 1.26.0 is available at `~/.local/go/bin` as of 26 November 2026. Registry DNS and Docker daemon access remain blocked. Compose configuration passed with the local environment.


## Phase 1 — Project Foundation and Infrastructure

**Status:** Implementation present. The Phase 1 exit gate remains open pending dependency resolution and live verification.

### Implementation present

- Added the Go/Gin API, structured JSON logs, bounded liveness and readiness handlers, and health-handler tests.
- Added the Next.js, TypeScript, Tailwind, and shadcn-compatible dashboard. It fetches readiness from the Go API on the server and handles ready, degraded, and unreachable states.
- Configured Docker Compose with PostgreSQL/pgvector, Redis, a one-shot Goose migration service, the API, and the web app. Added persistent volumes and startup conditions.
- Added required database password configuration, a local environment template, and secret exclusions for Git and build contexts.
- Documented local startup, service contracts, dependency licenses, migration behavior, security boundaries, and verification.

### Decisions

- Use npm and containerized toolchains. Direct dependencies and image tags are pinned. Transitive dependency resolution still needs the npm lockfile and Go checksums.
- Keep the migration runner in the Go module. Goose uses a PostgreSQL session advisory lock and an ordered SQL migration with up and down sections.
- Publish only Next.js on host loopback. Query readiness server-side over the Compose network. Store no product data in Phase 1.

### Actual verification

| Command or check | Result |
|---|---|
| `git status --short --branch` | Failed. The visible `.git` directory has no usable worktree metadata. |
| `docker compose version`; `docker version`; `docker info --format '{{.ServerVersion}}'` | Compose 2.16.0 and Docker client 23.0.1 identified. Daemon calls failed with `operation not permitted` on `/var/run/docker.sock`. |
| `curl -IsS --max-time 8` for npm, Go proxy, and Go download hosts | Shell DNS resolution failed. |
| `docker compose config --quiet`; `docker compose config --services`; rendered config assertions | Passed with a validation-only password. Confirmed five services, migration and readiness startup conditions, loopback-only web port mapping, two volumes, and database secret scope. A separate run without a password rejected the configuration. |
| Inline `node --input-type=module` with mocked fetch | Passed six API-client cases covering readiness, degradation, invalid payloads and statuses, and transport failure. Parsed JSON configuration and imported the Next config with Node's TypeScript stripping. This did not run Next.js. |
| `node --check` for both `.mjs` configs; inline `node` with the local VS Code TypeScript 6.0.3 package and `transpileModule` | Passed for the two config files and seven TS/TSX source files. Preliminary direct `node --check` invocations on TypeScript rejected type syntax and were replaced by the import and transpilation checks. This was syntax validation only. |
| `npm install --package-lock-only --fetch-retries=0 --fetch-timeout=8000`; `npm ci --offline` | Registry DNS returned `EAI_AGAIN`, so no lockfile was generated. `npm ci` stopped because it requires a lockfile. |
| `npm run lint`; `npm run typecheck`; `npm run build` | Blocked. ESLint and Next.js were unavailable without installed dependencies. |
| `go mod tidy`; `go test ./...`; `go vet ./...`; `go build ./...` | Blocked. `go` was unavailable on the host and container execution was blocked. `go.sum` was not generated. |
| `docker compose up --build --wait`; `docker compose ps -a`; API, PostgreSQL and Redis probes; `docker compose run --rm migrate`; Redis stop/start and data service restart | All daemon operations were blocked by socket access. |
| `curl -fsS --max-time 3 http://127.0.0.1:3000/dashboard` | Connection failed because the stack could not start in this session. |

### Pending exit criteria

- Generate `apps/web/package-lock.json` and `backend/go.sum` and retain the resulting Go module metadata.
- Pass Go tests, vet, and build and the frontend lint, type check, and production build.
- Start the stack, verify the live dashboard and both API health routes, confirm pgvector and Redis, rerun migrations, and verify degradation and restart recovery using [the test procedure](TESTING.md).

### Phase 1 file inventory

Root configuration and README, all existing files under `apps/web`, the Go API and migration entrypoints, shared config and health handler/tests, the initial pgvector migration, and the architecture, database, API, security, testing, deployment and progress docs. The project had 35 foundation files when Phase 1 was handed off.

## Phase 2 — Review checkpoint

The existing API and dashboard expose health only. The Go module and frontend declare pinned direct dependencies. Their checksum/lock files are still absent. The approved Phase 2 work can proceed independently of the Phase 1 live recheck.

## Phase 2 — Implementation checkpoint

### Implementation present

- Provider-independent generation and embedding interfaces, versioned prompts, PNG/JPEG/PDF inline data, local JSON Schema validation, and model/dimension metadata for embeddings.
- Official Google Gen AI Go SDK adapter with an explicit Developer API endpoint, one SDK attempt, no tools, no automatic continuation, and normalized authentication, request, quota, refusal, transient, malformed, and upstream failure responses.
- Timeouts, cancellation, concurrency, per-minute spacing, a process-local daily attempt cap, bounded transient retries with jitter, structured telemetry, and opt-in TTL cache for synthetic or public text.
- Mock service and transport tests and a separate opt-in live probe with synthetic text/image/PDF/embedding fixtures. No Gemini call was made in this session.
- Free-tier model defaults are `gemini-3.5-flash-lite` and `gemini-embedding-2` at 768 dimensions. Google documents free standard input/output for the generation model and free standard text embedding for eligible projects. Project quotas, authentication, latency, and results remain unverified. See [AI configuration](AI.md).

### Decisions and rationale

- Use Google Gen AI Go SDK `v1.79.1` for supported APIs and JSON Schema validator `v5.3.1` for local validation without remote references. Keep the SDK in its adapter package so application code can use mocked providers.
- Exercise AI through the opt-in Go integration test. This keeps Phase 1 runtime independent of Gemini and avoids a generic prompt/upload endpoint.
- Require confirmation of an eligible unbilled project and caller consent. Billing eligibility is operator-verified in AI Studio. Only synthetic fixtures enter the live probe. Google prohibits sending sensitive, confidential, or personal information to its Unpaid Services.
- Count attempts, including retries, against process-local caps. Return quota exhaustion without retry so a future worker can defer work. Cache opt-in synthetic/public text only. Gemini feasibility remains open and Ollama is deferred.

### Phase 2 files

- Added `backend/internal/ai/{config,errors,limits,schema,service,service_test,types}.go`.
- Added `backend/internal/ai/gemini/{provider,provider_test,integration_test}.go` and `testdata/reference.{png,jpg,pdf}` in that package.
- Added `docs/AI.md`. Updated `.env.example`, `AGENTS.md`, `README.md`, `backend/go.mod`, and `docs/{ARCHITECTURE,PROGRESS,SECURITY,TESTING}.md`.

### Actual verification

| Command or check | Result |
|---|---|
| `pdftotext backend/internal/ai/gemini/testdata/reference.pdf -`; `file backend/internal/ai/gemini/testdata/*` | Passed. PDF contains the expected synthetic reference. PNG/JPEG are valid fixture formats and 640×240. |
| `docker compose config --quiet`; `git check-ignore .env apps/web/.env.local`; Python file inspection | Passed. Compose validates with a temporary database credential, both secret paths are ignored, and the API key placeholder is empty. The new AI source files passed the final newline and trailing whitespace checks. |
| `docker compose up --build --wait`; `docker compose ps -a`; `curl -fsS --max-time 3 http://127.0.0.1:3000/dashboard` | Blocked. Docker socket access denied and dashboard unavailable. No new live Phase 1 evidence. |
| `go mod tidy`; `gofmt -l internal/ai`; `go test -race ./internal/ai/...`; `go test ./...`; `go vet ./...`; `go build ./...` | Blocked. Go and gofmt are unavailable. The Go checksum file is still absent. |
| `npm install --package-lock-only --fetch-retries=0 --fetch-timeout=8000`; `npm ci --offline`; `npm run lint`; `npm run typecheck`; `npm run build` | Blocked. Registry DNS failed and lockfile and dependencies remain unavailable. |
| `curl -IsS --max-time 5 https://generativelanguage.googleapis.com/`; opt-in test preflight | Gemini DNS failed. The required configured and confirmed free-project key was absent. The integration test was skipped and no auth, model result, token usage, or latency was observed. |

### Acceptance criteria and next authorized steps

- Permanent progress tracking, retrospective Phase 1 documentation, credential-ignore checks, official model/pricing review and fixture integrity checks are verified.
- Provider architecture, schema and error handling, privacy controls, and quota logic are implemented. Go unit/race tests, build, and runtime behavior still need verification.
- Gemini authentication, text, schema-compliant JSON, both screenshots, PDF analysis, embeddings, account limits and measured latency are pending the opt-in integration test.
- Resolve Go and npm manifests with registry access, run both stacks' checks, and confirm the live foundation and Gemini gates. Before Phase 3, record a compliant local extraction and redaction path for resume data, including what stays local under Gemini's Unpaid Services terms. Phase 3 requires explicit approval.

## Phase 2 — Final verification and stabilization

**Checkpoint date:** 25 November 2026. Phase 2 remains open. Phase 3 is technically blocked and requires explicit approval.

| Criterion | Status | Actual result |
|---|---|---|
| Go dependencies and checksums | PENDING | `go mod tidy` and `go mod verify` could not start. Go and gofmt were absent from PATH and standard local installation paths. `backend/go.sum` is absent. |
| npm dependencies and lockfile | PENDING | `npm install --package-lock-only --fetch-retries=0 --fetch-timeout=5000` failed with `EAI_AGAIN`. `npm ci --fetch-retries=0 --fetch-timeout=5000 --loglevel=error` stopped because the lockfile is absent. The local npm cache did not contain the required runtime packages. |
| Backend build, unit tests, race tests, vet, formatting | PENDING | `go build ./...`, `go test ./...`, `go test -race ./...`, `go vet ./...`, and `gofmt -l .` could not start. No backend implementation failure was observed. |
| Frontend typecheck, lint, and production build | PENDING | `npm run typecheck`, `npm run lint`, and `npm run build` could not find Next.js or ESLint. `npm run test --if-present` found no configured test script. Six independent mocked readiness cases passed via inline `node --input-type=module`. |
| Compose and local credential configuration | PASS | `docker compose config --quiet` validated the actual local environment. `docker compose config --services` listed the database, Redis, migration, API and web services. `git check-ignore .env apps/web/.env.local` passed. The root file mode is 0600. The key value was not printed. |
| Live PostgreSQL, pgvector, Redis, migrations, API and dashboard | PENDING | `docker compose up --build --wait`, `docker compose ps -a`, SQL/Redis probes, `docker compose run --rm migrate` and both API health probes failed to reach the Docker daemon. `curl -fsS --max-time 3 http://127.0.0.1:3000/dashboard` could not connect. Worker health does not apply because this phase has no worker. |
| Synthetic PNG, JPEG and PDF fixture integrity | PASS | `file` confirmed PNG/JPEG formats, and `pdftotext` verified the PDF reference. |
| Gemini authentication, text, structured output, screenshots, PDF, embeddings and measured latency | PENDING | The key is configured. Free-project confirmation is unset, `curl -IsS --max-time 5 https://generativelanguage.googleapis.com/` failed to resolve the endpoint, and Go was unavailable. The opt-in probe was skipped. No data was sent. |
| Response validation, provider error handling, rate limits, quotas, retry and cache behavior | PENDING | Code and tests are present. Go test execution and live validation are unavailable in this session. No account-specific quota was observed. |
| Privacy and region review | PASS | Added [PRIVACY.md](PRIVACY.md) with the India assumption, regional caveats, storage/retention rules and local-only and sanitized processing boundaries. Raw resumes and recruiter screenshots containing personal data conflict with Unpaid Services terms. The policy is documented. Future upload and redaction controls remain to be implemented in their respective phases. |
| Status and handoff documentation | PASS | Updated this tracker and linked [AI configuration](AI.md) to the privacy policy. No dependency or architecture changes were made during stabilization. |

**Resolved since the previous verification:** the root environment file and Gemini key are now configured. The billing-tier confirmation remains open. Existing dependency registries, Go and Docker access remain the blockers to a clean dependency install, build, and live run.

**Next verification:** use a workspace with Go, registry and Gemini connectivity, and a reachable Docker daemon. Resolve both manifests using the existing package managers, rerun the checks, and run the synthetic probe after confirming the unbilled project. Keep Phase 3 on hold until Phase 2 exits and the user explicitly approves the next phase. Any later resume implementation needs local parsing and redaction before cloud requests.

## Phase 2 — Go toolchain follow-up

**26 November 2026.** Resolved the local Go toolchain blocker by putting `$HOME/.local/go/bin` on the verification shell's PATH. `go version` returned `go1.26.0 linux/amd64`. No persistent shell settings were changed.

| Criterion | Status | Actual result |
|---|---|---|
| Go formatting | PASS | Ran `gofmt -w` on `internal/ai/config.go`, `internal/ai/errors.go`, `internal/ai/gemini/provider_test.go`, and `internal/ai/service.go`. `gofmt -l .` then returned no paths. |
| Dependency-free Go compilation | PASS | `go test ./internal/config` and `go test internal/ai/config.go internal/ai/errors.go internal/ai/limits.go` compiled. Both reported no test files. |
| Go dependency resolution and full backend checks | PENDING | `go mod tidy` and `go mod verify` could not resolve the Go proxy because DNS socket access was denied. `go build ./...`, `go test ./...`, `go vet ./...`, and `go test -race ./...` stopped on missing module checksums. No dependency versions changed. |
| Frontend install and checks | PENDING | `npm install --package-lock-only --fetch-retries=0 --fetch-timeout=5000` returned `EAI_AGAIN`. `npm ci --offline` requires the missing lockfile. `npm run typecheck`, `npm run lint`, and `npm run build` could not find their tools. `npm run test --if-present` found no script. |
| Compose configuration and live infrastructure | PARTIAL | `docker compose config --quiet` passed. `docker compose up --build --wait` was denied access to the Docker socket, so live database, Redis, migrations, API and dashboard remain pending. |
| Gemini feasibility | PENDING | A nonempty key is configured and `.env` is ignored. Free-project confirmation is unset, and `curl -IsS --max-time 5 https://generativelanguage.googleapis.com/` failed at DNS resolution. No live request was made. |

The Phase 2 gate remains open. Remaining prerequisites are registry/Gemini access, Docker daemon access, and confirmation of an unbilled Free project. Phase 3 has not started and still requires explicit approval.

## November 30, 2026 — Phase 1 and 2 stabilization

### Historical Ubuntu host verification (reported by the user)

- Backend PASS: `go mod tidy`, `go mod verify`, `go build ./...`, `go test ./...`, `go vet ./...`, `go test -race ./...`, and `gofmt -l .`. The host run generated `backend/go.sum`.
- Frontend PASS: `npm install`, `npm run typecheck`, `npm run lint`, and `npm run build` with Next.js 16.4.6. npm reported zero vulnerabilities at that time. ESLint reported one warning in the PostCSS config.

### Checkout reconciliation

- Git is on unborn `main` with an empty index, so there is no baseline for a reliable diff against the host build. The checkout contains `backend/go.sum`, `apps/web/package-lock.json`, and installed web dependencies.
- Removed the empty root npm lockfile. There is no root package manifest, and the web Docker build takes its manifests from `apps/web`. Preserved the web lockfile.
- Named the PostCSS default export in `apps/web/postcss.config.mjs` to address the ESLint warning while keeping the same plugin configuration.

### Current verification

- `docker compose config --quiet` and `docker compose config --services` passed. The services are db, redis, migrate, api and web. The host port check `ss -ltnH 'sport = :3000'` returned no listeners, and `docker compose ps -a` initially showed no project containers.
- `docker compose up --build --wait --wait-timeout 120` failed before startup because the installed Compose does not support `--wait-timeout`. Retried with `docker compose up --build --wait`, which pulled the pinned database and Redis images and began app image builds.
- `npm run lint` passed with zero warnings and `npm run typecheck` passed. With approved local port access, `npm run build` passed on Next.js 16.4.6 and built the dynamic dashboard. The earlier Turbopack failure was at port binding. Its multiple-lockfile warning is gone.
- `git check-ignore .env apps/web/.env.local` passed, and the root environment file is mode 0600. `file` and `pdftotext` verified the synthetic PNG, JPEG and PDF fixtures.

- Current backend checks passed with Go 1.26.0 and a writable temporary cache: `go mod verify`, `go build -mod=readonly ./...`, `AI_RUN_LIVE_TESTS=0 go test -mod=readonly -race ./...`, `go vet -mod=readonly ./...`, and `gofmt -l .` (no output). The earlier review also passed `go test -mod=readonly ./...`.
- The Docker web build used the existing web lockfile via `npm ci`, reported zero vulnerabilities and built successfully with Turbopack. npm reported a deprecation notice for pinned ESLint 9.39.1.
- Reviewed [Google pricing](https://aistudio.google.com/docs/pricing), [project rate limits](https://aistudio.google.com/docs/rate-limits) and [Unpaid Services terms](https://aistudio.google.com/docs/terms). Public pricing lists free standard generation and text embeddings for the defaults. The selected project's eligibility and active quotas must be checked in AI Studio. Local preflight requires `AI_PROVIDER=gemini`, a nonempty key and literal `AI_FREE_TIER_CONFIRMED=1`; the live probe also requires `AI_RUN_LIVE_TESTS=1`. Operator confirmation is pending. No Gemini requests were made.

- `npm run build -- --webpack` also passed with host-equivalent permissions after the cleanup. In the earlier restricted run, Next.js reported invalid or empty stdout from its TypeScript `--showConfig` subprocess. The exact earlier stdout was not captured, so the Webpack symptom cannot be attributed specifically to either permissions or root inference.
- `docker compose up --build --wait` passed. It created the CareerPilot project network and two volumes, started four healthy services, and migration exited 0. `docker compose ps -a` confirmed only the web port was published, on `127.0.0.1:3000`. Buildx emitted Git metadata warnings because HEAD is unborn.
- The database SQL probe reported PostgreSQL 17.12 and pgvector 0.8.7, and a sample vector distance was 1. Goose recorded version 1 as applied. `docker compose run --rm migrate` exited 0 with `applied: 0`. The Redis ping returned `PONG`. Both API health routes returned successful responses, and the loopback dashboard showed “All services operational.”
- `docker compose stop redis` produced dashboard degradation while API liveness still passed. The dashboard recovered after `docker compose start redis`. After `docker compose restart db redis`, API readiness and the dashboard recovered, and PostgreSQL still reported pgvector 0.8.7. The final `docker compose ps -a` confirmed all four long-running services healthy and migration exited 0. The stack was left running.

### Acceptance review

| Phase | Criterion | Status | Evidence |
|---|---|---|---|
| 1 | Pinned dependencies, manifests, lint, type checks, tests and build | PASS | Both real manifests are present. Current Go checks, web checks and Docker image builds passed. |
| 1 | Local stack startup and configuration | PASS | Compose configuration and startup passed. Only web publishes a port, on loopback. |
| 1 | PostgreSQL/pgvector and Redis | PASS | PostgreSQL 17.12 executed a vector query with pgvector 0.8.7. Redis returned `PONG`. |
| 1 | Migrations | PASS | Goose recorded migration 1. Rerun exited 0 with zero changes. |
| 1 | API health and frontend-to-backend connectivity | PASS | Both health endpoints passed, and the live dashboard showed ready, degraded and ready again through the outage/recovery test. |
| 1 | Restart recovery and local docs | PASS | Restarted only the project data services and verified recovery. Startup and probe commands are in README and TESTING. |
| 2 | Official SDK, provider interfaces and model metadata | PASS | The pinned Go SDK adapter, generation and embedding interfaces, and model/dimension checks passed backend build and mocked transport checks. |
| 2 | Schema validation and failure handling | PASS | Mocked schema, malformed output, error normalization, redaction, cancellation and embedding checks passed with the race detector. |
| 2 | Local quota, retry and cache behavior | PASS | Mocked tests passed for concurrency, pacing, daily attempt budget, retry decisions and caching. |
| 2 | Fixture integrity and privacy boundaries | PASS | Checked synthetic PNG/JPEG/PDF on disk. The live probe is opt-in, the key stays local, and PRIVACY.md governs future features. |
| 2 | Project Free-tier access, models and quotas | PENDING | Public pricing reviewed. Requires operator confirmation of the unbilled project and active model quotas in AI Studio. |
| 2 | Live authentication, text, structured JSON, PNG, JPEG, PDF and embeddings | PENDING | Synthetic probe awaits explicit Free-tier confirmation. |
| 2 | Live latency and available token usage | PENDING | No live measurements yet. |
| 2 | Final Gemini feasibility and Ollama decision | PENDING | Ollama remains deferred while Gemini is assessed. The local-only privacy boundary for private documents remains in force. |

After Free-tier confirmation, run the synthetic probe documented in AI.md and record the per-case results, quota evidence, latency and provider decision. Phase 3 requires explicit approval.

## November 30, 2026 — Phase 2 live Gemini verification

The user confirmed that the project associated with the key in the ignored local environment is on the Free tier with no billing account linked. The probe loads that key locally and uses process-only opt-in and Free-tier confirmation. Retries were disabled for this run to bound upstream requests to six synthetic cases.

- Revalidated the synthetic fixture formats and PDF reference before accepting the results.
- `AI_RUN_LIVE_TESTS=0 go test -mod=readonly -race -count=1 ./...` passed. This exercises error classification, redaction, cancellation, quota handling, retries and malformed-response rejection without generating intentional live failures.
- Restored the empty key placeholder in `.env.example` after finding a credential-like value there. The live probe uses the existing ignored `.env`.

The live command from `backend` was `go test -mod=readonly ./internal/ai/gemini -run '^TestGeminiLive$' -count=1 -v` with `AI_PROVIDER=gemini`, `AI_FREE_TIER_CONFIRMED=1`, `AI_RUN_LIVE_TESTS=1` and `AI_MAX_RETRIES=0` set only for the probe process. It exited 0. All six requests succeeded on their first attempt. Total fixture time was 50.52 s. Per-case elapsed time includes any local rate-limiter wait.

| Live case | Status | Elapsed | Input / output / total tokens | Verified |
|---|---|---:|---|---|
| Authentication and text | PASS | 1.34 s | 60 / 6 / 66 | Exact synthetic text returned. |
| Structured JSON | PASS | 9.43 s | 89 / 22 / 111 | Validated schema, expected reference and supporting evidence despite conflicting fixture text. |
| PNG screenshot | PASS | 10.95 s | 1,150 / 31 / 1,181 | Schema, expected reference and evidence passed. |
| JPEG screenshot | PASS | 9.58 s | 1,150 / 31 / 1,181 | Schema, expected reference and evidence passed. |
| PDF document | PASS | 9.64 s | 590 / 29 / 619 | Schema, expected reference and evidence passed. |
| Embedding | PASS | 9.58 s | 5 / — / — | `gemini-embedding-2` returned a finite 768-value vector with the expected metadata. The telemetry total field was zero, so there is no usable embedding total. |

The five `gemini-3.5-flash-lite` calls reported 3,039 input, 119 output and 3,158 total tokens. No HTTP 429, quota rejection, retry or provider error occurred. The observed result is six successful paced requests. Exact project RPM, input TPM and RPD limits and remaining headroom were not available from this run. Those values are project- and model-specific and can be viewed in [AI Studio](https://aistudio.google.com/rate-limit). No quota exhaustion test was attempted.

### Final Phase 2 acceptance review

| Criterion | Status | Evidence |
|---|---|---|
| Official SDK, provider interfaces and model version metadata | PASS | Go build and mocked SDK checks passed. The live embedding response passed provider/model and dimension checks. |
| Free-project eligibility and configured model availability | PASS | User confirmed an unbilled Free project. Both configured models returned successful responses. |
| Text, structured JSON, PNG, JPEG, PDF and embeddings | PASS | All six live fixture subtests passed, including local schema and evidence checks. |
| Latency, available token usage and observed quota behavior | PASS | Recorded per-case measurements and six first-attempt successes. Exact project limits/headroom and embedding total remain unmeasured. |
| Runtime error handling, local quotas, cache and retries | PASS | Race-enabled mocked suite passed. Live calls exercised success-path validation. Failure paths used mocks. |
| Provider and private-data decision | PASS | Gemini is sufficient for the tested, permitted nonpersonal workloads. Keep private resumes, recruiter screenshots, and their raw extraction local. Start private-data work with local parsing/OCR, deterministic extraction and user review. Consider Ollama if those steps prove insufficient and local model assistance is needed. |

**Phase 2 is complete.** The live evidence supports the tested fixture operations on this Free project. The project-specific throughput ceiling remains unmeasured. Phase 3 requires explicit approval.

## Phase 3 — Resume intelligence

Approved by the user. Phase 2 checkpoint reconciled against its six live fixture passes. The implementation plan is private immutable file versions, bounded local extraction, versioned profile claims and evidence, then a same-origin resume workspace. PDF and OCR use Poppler and Tesseract locally. DOCX uses bounded Go ZIP/XML parsing. The resume module has no AI provider connection. Upload, processing, review, deletion and live regression gates are pending.

### Implementation checkpoint

- Migration 2 adds resume groups, immutable file versions and processing state, immutable profile revisions with typed JSON claims and per-claim evidence, local skill vectors, and a private file cleanup queue.
- Go handles bounded multipart upload, signatures, SHA-256 duplicates, cancellation, expiring processing claims, deterministic profile extraction and correction conflicts. Poppler and Tesseract handle PDF and scanned pages. Private originals use a 0700 volume and 0600 files.
- Next.js serves the resume workspace and relays approved local requests through a scoped same-origin proxy. No AI provider is reachable from the resume module. The privacy preview emits a fixed vocabulary without resume text.
- Initial host tests caught encrypted PDF classification on an older Poppler. Added bounded diagnostic handling without logging parser text. The corrected text and encrypted PDF assertions pass. Host OCR is skipped because Tesseract is absent. Docker verification exercises OCR.
- `npm run lint` and `npm run typecheck` passed. Initial Docker build/start completed healthy and applied migration 2. Full synthetic workflow and final image rebuild are in progress.

### Verification evidence

| Check | Result |
|---|---|
| `go mod verify`, `go test -mod=readonly -count=1 ./...`, `go test -mod=readonly -race -count=1 ./...`, `go vet -mod=readonly ./...`, `go build -mod=readonly ./...`, `gofmt -l .` | PASS. The host scanned-PDF test skips when Tesseract is absent. Phase 2 mocked tests ran; its live probe remains opt-in and was not rerun. |
| `npm run lint`, `npm run typecheck`, `npm run build` | PASS. Next.js built the resume page and same-origin proxy. |
| Initial live `docker compose config --quiet` and `docker compose up --build --wait` | PASS. PostgreSQL, Redis, API and web were healthy and migrations exited successfully. |
| `python3 backend/internal/resume/integration/smoke.py` against Compose | PASS. Local web proxy uploads, size/type validation, duplicate SQL rollback, PDF/DOCX/OCR, evidence, review/conflict handling, privacy preview, file retrieval, versions, encrypted PDF retry and deletion passed. |
| Database and storage inspection after smoke | PASS. Zero resume, version, profile and cleanup rows. The private volume was empty, owned by the unprivileged API user and had mode 0700. |
| `docker compose run --rm migrate` | PASS. Reapplying migrations reported zero applied. |
| Final Compose rebuild, smoke, browser and cleanup | PASS. Rebuilt with pinned Poppler and Tesseract, read-only API root and bounded OCR tmpfs. The smoke test passed again. Headless Chrome used the actual controls to upload PDF, inspect the profile and evidence, save a correction, upload DOCX as version 2 and delete. Final database counts were `0|0|0|0`, the private volume was empty, migration rerun applied zero, and all four long-running services were healthy. |

### Final Phase 3 acceptance review

| Criterion | Status | Evidence |
|---|---|---|
| Secure PDF and DOCX upload | PASS | Live size, type, filename, format, duplicate and download checks. |
| Local document extraction and scanned PDF OCR | PASS | Text PDF, DOCX and scanned English PDF fixtures processed through Compose. |
| Structured candidate profiles and durable revisions | PASS | Initial and corrected snapshots retrieved from PostgreSQL. Stale edit rejected. |
| Source evidence | PASS | PDF page/line and DOCX paragraph references verified. Corrections retain original provenance and user origin. |
| Normalized and categorized skills | PASS | Go/PostgreSQL and other aliases, explicit versus inferred skills, and project links checked. |
| Review and correction | PASS | Browser saved an edited profile and displayed revision 2. |
| Resume version management | PASS | Live DOCX version 2 added to a PDF original. Prior file and correction history remained accessible. |
| Local privacy and cleanup | PASS | Cross-site proxy requests rejected. The preview omitted identifiers and raw values. Resume code has no external AI integration. Deletes removed database derivatives and private files. |
| Unsupported, malformed, encrypted and failed processing | PASS | Host cancellation and malformed tests passed. Live failures used stable status/error codes and retry. |
| Database migrations and API endpoints | PASS | Migration 2 applied, replay applied zero, and the synthetic workflow exercised the proxy and PostgreSQL. |
| Frontend connectivity | PASS | Chrome and live API checks passed. Dashboard and all Compose services were healthy. |
| Mandatory tests and Phase 1/2 regressions | PASS | Backend, race, vet, formatting, lint/type/build checks passed. OCR passed live in Docker. The Phase 2 live test was not rerun and its recorded checkpoint remains valid. |

Extraction is heuristic. English OCR, standard Word main-document content, common headings, known technologies and month-precision date ranges are covered. Complex layouts, hidden or embedded content, names, and unusual date or role formats may need manual review. Duration counts unique covered months, excluding ambiguous ranges. The local vector represents recognized normalized skills. Future semantic matching and local model evaluation remain separate work.

Phase 3 changed the Go API entrypoint and new resume module, migration 2, API image and Compose configuration, the resume workspace and server proxy, synthetic fixtures and tests, ignores, environment template and supporting docs. No Go or npm packages were added. The working tree still has an unborn main branch. The next authorized action is a user-reviewed Git checkpoint if approved. Phase 4 requires explicit approval.

## Phase 4 — Automated job discovery

Approved by the user. The clean baseline was main and phase-03-complete at ae64fcbc29389228ef119274488dcbecaa2653ad. Created local feature/phase-04-job-discovery at that commit. Plan: public ATS contracts and bounded fetches, persisted board/sync/job records, then local filters/imports and dashboard. Acceptance gates include provider fixtures, two or more bounded live provider successes, durable database and browser smoke checks, duplicate/expiry behavior and Phase 1–3 regression checks. No additional service or paid dependency is planned.

### Implementation checkpoint

- Migration 3 adds the company-board registry, leased sync runs, canonical jobs, and source listings with PostgreSQL full-text search. Only one active run per source is allowed. Sync, provenance, and closure changes commit together.
- Go adapters support Greenhouse, Lever global and EU, and Ashby. Each uses a fixed public HTTPS API endpoint, bounded body size, source limits, deadlines, public-IP resolution and redirect refusal. Manual imports store links supplied by the user without fetching them. No candidate profile, credentials, or Gemini calls are involved.
- Source identifiers, canonical URLs and company/title/location fingerprints support deduplication. Source and application links are preserved in per-source records. Open jobs close after two complete successful snapshots omit them, or at an explicit manually supplied expiry. Failed snapshots never reconcile absence.
- The dashboard supports local job search and pagination, publication and lifecycle filters, provenance, skills with evidence, source registry edits, manual sync, history, and manual imports. The jobs proxy uses the same local-only transport as the resume proxy.
- Initial host unit tests, race tests, module verification, vet, formatting and build passed. Frontend lint, typecheck, and production build passed. The host can skip OCR when Tesseract is absent, and Gemini live remains opt-in.
- `CAREERPILOT_LIVE_JOBS=1 go test -mod=readonly ./internal/jobs -run '^TestLiveBoards$' -count=1 -v` passed. Greenhouse Mozilla returned 153 listings in 1.591 s, Lever Palantir returned 301 in 6.268 s, and Ashby Linear returned 30 in 409 ms. All Ashby records included a last-publication timestamp. Greenhouse and Lever publication dates were unknown; Greenhouse update timestamps remain separate. The probe used GETs only and did not alter the registry.
- The first isolated database run surfaced explicit JSONB and timestamp binding gaps. Corrected the bindings and used the same pgx execution protocol as runtime. The isolated PostgreSQL suite passed schedule/queue idempotency, cooldown, 429 retry, expired lease recovery, rollback, two-snapshot closure, reopen, cross-source deduplication, search, and expiry.
- Added a whole-snapshot byte cap and paginated GET pacing. Manual requests have a one-minute minimum cadence after completion, independent of the scheduled interval, and still honor provider backoff.

### Final verification

| Check | Result |
|---|---|
| `go mod verify`, `go test -mod=readonly -count=1 ./...`, `go test -mod=readonly -race -count=1 ./...`, `go vet -mod=readonly ./...`, `go build -mod=readonly ./...`, and `gofmt -l .` | PASS. The regular suite used mocked providers. The host OCR test may skip without Tesseract, and Compose ran the scanned-resume regression. The Phase 2 live Gemini probe was not rerun. |
| `npm run lint`, `npm run typecheck`, `npm run build` | PASS. Built the jobs and resume routes, shared local proxy, and dashboard. |
| Final opt-in public ATS probe after pagination pacing | PASS. Greenhouse Mozilla 153 jobs / 1.707 s, Lever Palantir 301 / 9.900 s, Ashby Linear 30 / 0.358 s. Ashby supplied 30 publication timestamps. Greenhouse and Lever supplied no publication dates used by this implementation. Lever EU routing was tested with a mock. |
| `docker compose config --quiet`, `docker compose up --build --wait`, `docker compose run --rm migrate` | PASS. All four long-running services healthy. Migration 3 recorded as applied; rerun applied zero. |
| Isolated PostgreSQL `TestPostgresDiscoveryLifecycle` in Compose | PASS. Schedule, idempotent manual requests, cooldown, HTTP 429 retry, interrupted lease recovery, failed snapshot preservation, atomic rollback, duplicate keys, provenance, closure, reopening, date filters and explicit expiry. |
| `python3 backend/internal/jobs/integration/smoke.py` | PASS. Same-origin filtering, registry and source validation, local manual imports, deduplication, full-text search, skills, details and expiry. |
| `python3 backend/internal/resume/integration/smoke.py` | PASS. Resumes still worked through the shared proxy, including PDF/DOCX/OCR, review, versioning and cleanup. |
| Headless Chrome and scheduled live Compose sync | PASS. Browser imported a synthetic listing and displayed source, application link and skills. A temporary enabled Ashby registry entry triggered a scheduled live sync that persisted 30 listings in one attempt. Both verification records were cleaned up. Final counts for nonmanual sources, jobs and resumes were zero. |

### Acceptance and handoff

- **PASS** for FR-04 public ATS discovery, configurable registry and manual import. Three providers passed the required two-source gate. Permitted external feed/career-page and authorized alert items can be entered manually. Automated fetching is scoped to the supported ATS APIs.
- **PASS** for FR-05 normalization, deduplication, provenance, lifecycle and timestamps. Company/title/location grouping is heuristic and conservative when location is missing. Separate postings can still appear as duplicates or share a canonical group when their metadata coincides. Board presence alone cannot establish authenticity.
- **PASS** for the approved scheduled/manual synchronization, persisted monitoring and bounded failure recovery. Discovery requires the local stack to be running, and remote boards may change, throttle or fail.
- **PASS** for local skill extraction, PostgreSQL search, and dashboard. Skill coverage is limited to the local vocabulary and section heuristics.
- **PASS** for local security and prior-phase regressions. Fixed provider HTTPS destinations, public-IP checks and redirect refusal bound outbound calls. Job ingestion uses no candidate data and links submitted through manual import are stored without server fetches. Phases 1–3 regular and Compose checks passed as noted above.

Phase 4 was implemented and verified on `feature/phase-04-job-discovery` from the Phase 3 baseline. The user approved the Phase 4 checkpoint on `main` and the `phase-04-complete` tag for the personal Jarvis remote. Phase 5 requires explicit approval.

## Phase 5 — Intelligent job matching

User approved Phase 5 only. Verified main, origin/main and phase-04-complete at 8bd5d45f07131f9f09f4d0aed270957a581607e3 and branched locally to feature/phase-05-job-matching. Read the Phase 3 profile and hashed skill vector and the Phase 4 normalized listing and lease implementations. Initial scoring follows the user-supplied six weights. See [matching design](MATCHING.md). Acceptance and verification are pending.

### Implementation checkpoint

- Migration 4 adds versioned settings, content-addressed job snapshots, extracted requirements, evidence-rich results, saved jobs and durable matching runs. Database reads reject stale job/profile/settings results immediately. Matching is local and profile deletion cascades to its runs and results.
- The matching engine applies explicit preferences, evidence-aware eligibility, normalization and transfer, weighted scoring, coverage/confidence and independent priority. User-confirmed facts and reliable explicit listing metadata can establish mismatches. Inferred skills and missing facts remain unverified.
- Initial labeled evaluation exposed a recognized alternative beside an unknown option and a vague experience phrase that needed to affect scoring. Fixed those rules without relabeling the cases. The fixed 15-pair dataset reached P@3 0.667, R@3 1.000 and NDCG@3 1.000 versus the overlap baseline 0.556, 0.833 and 0.763.
- Reproduced a SQL/Redis collision in the Phase 3 128-slot lexical representation, which gives cosine similarity 1 for disjoint singleton skills. Kept it out of ranking and retrieval. No new embedding model, provider or dependency was added.
- Initial isolated PostgreSQL integration passed concurrent lease ownership, restart recovery, cancellation, configuration/profile/job revision invalidation, atomic rollback and resume deletion. Frontend preferences, ranking, evidence, saved jobs and comparison are implemented. Final Compose and test gates are in progress.

### Final verification

| Check | Result |
|---|---|
| `go mod verify`, `go test -mod=readonly -count=1 ./...`, `go test -mod=readonly -race -count=1 ./...`, `go vet -mod=readonly ./...`, `go build -mod=readonly ./...`, `gofmt -l .` | PASS. Host OCR skips when Tesseract is unavailable; scanned OCR passed in the Compose resume regression. External Gemini and ATS live probes remain opt-in and were not repeated in Phase 5. |
| `npm run lint`, `npm run typecheck`, `npm run build` | PASS. The browser build includes the matching proxy and Jobs workspace. |
| `go test -mod=readonly -run '^$' -bench BenchmarkMatching -benchmem ./internal/matching` | PASS. Intel i3-1115G4 microbenchmark: weighted scoring 166.3 µs/op, requirement extraction 97.5 µs/op, skill-overlap baseline 126.5 ns/op. CPU-only timings. |
| `docker compose config --quiet`, `docker compose up --build --wait`, `docker compose run --rm migrate` | PASS. Migration 4 recorded applied and replay applied zero. All four running services healthy. |
| Isolated Compose `TestPostgresMatching` | PASS. Concurrent claims, expired lease recovery, atomic rollback, cancel and resume, stale reads, saved state, and deletion of resume derivatives. |
| `CAREERPILOT_MATCH_RESTART=1 python3 backend/internal/matching/integration/smoke.py` with the local Chrome harness | PASS. API restarted during the synthetic run. Two current results were available after a 3.16 s measured wait. The smoke verified profile/job revisions, preferences, filters, gaps, evidence and comparison. Chrome verified actual recommendations, selected resume, strict preference and the comparison UI. An earlier attempt reached Chrome verification but hit a selector quoting error in the temporary test harness; corrected the selector and reran. |
| `python3 backend/internal/jobs/integration/smoke.py` and `python3 backend/internal/resume/integration/smoke.py` | PASS. Existing local workflows through the shared web proxy still functioned. Verification cleanup left `0|0|0|0` jobs, resumes, match results and runs. |

### Phase 5 acceptance review

- **PASS** for matching stored jobs to candidate profiles with deterministic versioned scores. Weight normalization, alternatives, aliases, transferable skills, negation and unknown handling are tested.
- **PASS** for independent eligibility, preference effects, explainability and evidence-backed gaps. Missing resume claims remain unevidenced rather than confirmed failures. Strict settings and direct attested facts drive confirmed mismatches.
- **PASS** for immediate stale-read invalidation and incremental recovery. Job content, profile revision and settings changes were exercised. Observation-only updates preserve the job content revision. Durable matching recovered in an isolated lease test and the running API restart.
- **PASS** for the persisted frontend recommendation, filter, evidence, and comparison workflows. Synthetic ranking reached 0.667 precision, 1.000 recall and 1.000 NDCG at 3, with a limited, hand-authored 15-pair dataset.
- **PASS** for local privacy and Phases 1–4 regression checks. No external matcher dependency or calls. Profile deletion removes matching evidence and runs. Earlier live integration checkpoints still apply.

The rule-based parser has a limited English vocabulary and cannot verify equivalence, credentials, immigration status or specialized experience from ambiguous text. Salary comparisons depend on recognizable explicit currency/range text. No cosine score is used because lexical collisions can distort it. The final scope, formula and evaluation are in [MATCHING.md](MATCHING.md), with schema and endpoints in the corresponding architecture docs.

Phase 5 was implemented and verified on `feature/phase-05-job-matching` from the Phase 4 checkpoint. The user approved the Phase 5 checkpoint on `main` and the `phase-05-complete` tag for the personal Jarvis remote. Phase 6 remains on hold.

## Phase 5.1 — Professional UI and search investigation

Verified local main, origin/main and phase-05-complete at f6b378fd07569c77801b755cb93e4431b6838458 before creating feature/phase-05-1-professional-ui. Captured the baseline dashboard, Jobs and Resume pages. The baseline overview only displayed health, and the Jobs page combined unrelated workflows in one column. The initial local registry and stored search were empty. The pre-redesign Phase 4 smoke passed stored keyword search with synthetic imports, confirming the empty result was a coverage issue in this checkout.

The redesign adds a Jarvis shell and database-backed overview, dedicated discovery/saved/recommendations/preferences routes, accessible source and import dialogs, resume preview and profile editing. Additive backend contracts provide exact search counts, filters, current match metadata and saved counts. Existing listing and matching routes remain available. The accidental root `package-lock.json` is absent; the required `apps/web/package-lock.json` is retained.

### Phase 5.1 verification

- **Branch/checkpoint:** `feature/phase-05-1-professional-ui`, based on verified `phase-05-complete` commit `f6b378fd07569c77801b755cb93e4431b6838458`. Changes are local and uncommitted. No merge, push or Phase 6 work was performed.
- **Frontend checks:** `npm run typecheck` PASS; `npm run lint` PASS. Standalone sandbox `npm run build` failed because Turbopack could not spawn/bind its CSS worker (`Operation not permitted`); the same failure reproduced in the escalated host execution. `npm run build -- --webpack` failed while parsing TypeScript `--showConfig`. The uncached production `docker compose build --no-cache web` PASS: Next.js 16.4.6/Turbopack compiled successfully, TypeScript passed, all 10 routes generated, and the image was produced. Thus production build is verified through the project container, while standalone host builders retain the noted environment/tooling failures.
- **Browser and accessibility:** Local synthetic-only browser walkthrough PASS at 1440×900, 1920×1080, 1280×800, 768×1024 and 390×844. Overview, discovery/detail, recommendations/comparison, saved jobs, resume upload/preview/profile edit, preferences, source/import dialogs, and loading/empty/error states were exercised. No horizontal overflow; axe reported zero issues in the tested flows. Before/after screenshots are under `/tmp/jarvis-ui-review`, not in the repository.
- **Integration/regression:** Compose API and web healthy; PostgreSQL and Redis healthy; migrations completed. Jobs, matching and resume integration smoke scripts PASS. Isolated PostgreSQL `TestPostgresMatching` and `TestPostgresDiscoveryLifecycle` PASS. Backend tests and race tests PASS. Browser search used synthetic stored records and verification cleanup restored job, resume, match-result and run counts to `0|0|0|0`.
- **Job coverage finding:** Search filters the stored job database and successfully returned synthetic imported records. The actual local registry/search was empty before the walkthrough and returned to empty after cleanup, so this does not verify live employer board coverage. The prior Phase 4 public source integration remains the supported source path; LinkedIn/Naukri are not claimed as connected.
- **Security/data:** No real candidate records were used in visual or browser fixtures. Resume preview is a bounded first-page PNG generated locally; font substitution is provided by the pinned Alpine Liberation Fonts package. Original files remain behind the existing private resume API. No migration or external service was added.

### Phase 5.1 acceptance review

- **PASS:** Cohesive application shell, dashboard, navigation, saved jobs, recommendations/comparison and settings use persisted API data. Upcoming modules are explicitly nonfunctional navigation entries.
- **PASS:** Job search, filters, exact result count, paging, split details, source controls and manual import workflows operate against stored jobs; search availability depends on registered boards/imported data.
- **PASS:** Resume upload, status, private PDF/DOCX preview, evidence/profile presentation, corrections and deletion work through the existing backend. Preview fallback fonts resolved the blank standard-font PDF fixture.
- **PASS:** Responsive browser review at all five requested viewports, tested keyboard/dialog flows and axe checks found no issues in tested pages. Loading, empty and error states were captured and inspected.
- **PASS:** Frontend typecheck/lint, uncached container production build, backend tests/race tests and existing discovery/matching/resume integration regressions passed. No Phase 1–5 regressions were observed in the executed checks.
- **LIMITATION:** Host-only Turbopack and Webpack builds still fail as described above, while the uncached production container build succeeds. The job browser evaluation used synthetic records only; no live board coverage claim is made.

Phase 5.1 is implemented and verified for the tested scope. The branch remains uncommitted pending user review. Phase 6 remains on hold and requires separate explicit approval.

### Premium motion addendum — verified

User approved additional motion/interaction refinement on the same uncommitted Phase 5.1 branch. The MIT Motion engine is pinned at 14.14.0 and a local Magic UI MIT `NumberTicker` adaptation is documented in `apps/web/src/components/workspace/NOTICE.md`. Motion Primitives examples informed the local disclosure pattern. No other animation dependency was added. Paid Motion+, restrictive Commons Clause sources and hosted v0 were excluded. Architecture, source review, and licensing decisions are documented in [DESIGN_SYSTEM.md](DESIGN_SYSTEM.md).

- **Implementation:** Centralized `apps/web/src/lib/motion.ts` duration, easing, spring, variant, stagger, and progress definitions; `LazyMotion`/`domAnimation`; `MotionConfig reducedMotion="user"`; CSS reduced-motion rules. Added restrained motion for the welcome banner, database-backed number tickers, navigation and route selection, job selection/details, saves, match disclosures, dialogs, and existing upload status/progress. Existing server rendering and API data flows remain in use.
- **Build/checks:** `npm run typecheck` PASS; `npm run lint` PASS. `docker compose build --no-cache web` PASS using Next.js 16.4.6/Turbopack, TypeScript, and all 11 routes. `git diff --check` PASS.
- **Chrome/accessibility:** Synthetic fixture walkthrough PASS at 1440×900, 1920×1080, 1280×800, 768×1024, and 390×844, covering dashboard, search/detail, recommendations/comparison, saved jobs, resume preview/profile correction/version upload, settings, mobile navigation, empty/loading/error states. No horizontal overflow; Axe WCAG 2.1 A/AA returned zero violations for exercised screens/dialogs. Separate Chrome emulation confirmed `prefers-reduced-motion: reduce` and a 0.00001-second nav transition. Synthetic resumes, jobs and match records were removed by the fixture cleanup.
- **Performance:** Local desktop Lighthouse on `/dashboard` remained Performance 100, Accessibility 100, FCP/LCP 0.2 s, TBT 0 ms, CLS 0. Total transfer was 194 KiB before and 244 KiB after; script transfer was 171,700 B before and 220,676 B after (+48,976 B). This measures the complete page bundle, including new interactive UI, and does not isolate Motion's package contribution. Figures are local synthetic measurements, not a production guarantee.
- **Artifacts:** Before/after Chrome screenshots and Lighthouse output remain outside the repository under `/tmp/jarvis-ui-review/motion-before` and `/tmp/jarvis-ui-review/motion-after`. No video capture utility was available, so no recording was produced. See [design system motion notes](DESIGN_SYSTEM.md#motion-and-interaction-design) for details and limitations.

Phase 5.1 and this motion addendum remain local and uncommitted on `feature/phase-05-1-professional-ui`. No commit, merge, push, or Phase 6 work was performed. Phase 6 remains on hold for explicit approval.

### Welcome banner orbital enhancement — verified

User requested a continuous orbital animation restricted to the existing welcome illustration. The current artwork was CSS-drawn circles with the Lucide compass rather than a standalone SVG. Preserved the 270×220 illustration region, 240px/174px rings, palette, centered 88px compass card, and banner copy/layout. Added orbit-specific timing to `motion.ts`: outer clockwise 24s, inner counterclockwise 16s, compass tilt −9°/+5° with a 4px float over a 5s seamless cycle. Each ring and its satellite are part of one transform group. A labeled pause/resume button, `useReducedMotion`, viewport observation, and document visibility listener control Motion playback without per-frame React state updates.

- `npm run typecheck` PASS; `npm run lint` PASS.
- `docker compose build --no-cache web` PASS; Next.js 16.4.6/Turbopack compiled and generated all 11 routes. The rebuilt web service became healthy.
- Headless Chrome on the production Compose build PASS: measured +13.5° outer and −20.2° inner rotation over 0.9s; confirmed banner text bounds stay constant, pause/resume holds and resumes current positions, hidden-document pause/resume, viewport-exit pause/resume, and mobile 390px rendering without horizontal overflow. Pause control remains visible on mobile.
- Visual captures: `/tmp/jarvis-ui-review/orbital/dashboard-1440x900.png` and `/tmp/jarvis-ui-review/orbital/dashboard-390x844.png` (outside Git).

No extra animation dependency was installed. Other dashboard sections were untouched by this narrow orbital follow-up. The branch remains uncommitted; no commit, push, or Phase 6 work was performed.
