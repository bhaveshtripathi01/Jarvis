# Architecture

The Phase 1 request path is browser → Next.js dashboard → Go/Gin readiness endpoint → PostgreSQL and Redis. Next.js fetches readiness at request time using a server-only base URL. The browser connects to the web service on loopback. The API and data services use Compose DNS on the project network. PostgreSQL and Redis use separate named volumes.

Compose runs a one-shot Goose migration service after PostgreSQL starts accepting connections. The API starts after the migration succeeds and Redis is healthy. The web service starts after API readiness succeeds. Later dependency failures produce a degraded dashboard when the page is reloaded. An unreachable or invalid API response produces an unreachable state.

The backend is one Go module. The API and migration runner have separate entrypoints and share configuration. The sections below describe the Phase 3 processing loop and Phase 4 discovery scheduler. See [the requirements](../REQUIREMENTS.md) for domain boundaries and phase gates.

## Direct dependency licenses

| Component | License |
|---|---|
| Go, pgx, go-redis, TypeScript type definitions | BSD-3-Clause for Go, MIT for pgx, go-redis, and the type definitions |
| Gin, Goose, Next.js, React, Tailwind CSS, shadcn/ui, ESLint, PostCSS, clsx, tailwind-merge, server-only | MIT |
| Node.js | MIT, with additional licenses for bundled dependencies |
| TypeScript | Apache-2.0 |
| PostgreSQL and pgvector | PostgreSQL License |
| Redis 8.2 | Choice of AGPLv3, RSALv2, or SSPLv1 |
| Docker Compose | Apache-2.0 |

Container base distributions include packages under their respective licenses. [Redis licensing](https://redis.io/legal/licenses/) and [pgvector image tags](https://github.com/pgvector/pgvector#docker) are documented upstream.

## Phase 2 AI service

`backend/internal/ai` provides generation and embedding interfaces, trusted prompt metadata, input checks, JSON Schema validation, process-local quota controls, and opt-in memory caching. `backend/internal/ai/gemini` contains Gemini SDK details and translates upstream failures into sanitized errors. The Phase 2 entrypoint is an opt-in Go test with synthetic fixtures. The web/API health path is independent of Gemini.

The Google Gen AI Go SDK is Apache-2.0. The Go JSON Schema validator is Apache-2.0. Direct versions are pinned in `backend/go.mod`. See [AI configuration](AI.md) for usage and privacy details.

## Phase 3 resume processing

The API runs one cancellable extraction loop against persisted PostgreSQL state. A timed processing lease allows recovery after process interruption. The API handles private originals in a separate local volume, runs as an unprivileged user and publishes no host port. The Next.js loopback proxy exposes only the resume routes needed by the workspace. The resume implementation depends on Go ZIP/XML, Poppler utilities 25.12.0-r0 (GPL-2.0-or-later), and Tesseract 5.5.1-r0 with English data (Apache-2.0). OCR scratch is written to a bounded temporary filesystem in Compose. See [Poppler](https://poppler.freedesktop.org/) and [Tesseract](https://tesseract-ocr.github.io/tessdoc/).

## Phase 4 job discovery

Phase 5.2 extends the same registry, scheduler and worker with an opt-in employer catalog and an India-filtered Himalayas adapter. Provider reads remain separate from local search. The worker fetches a bounded snapshot, then serializes canonical writes in a transaction. Partial Himalayas coverage can add observed listings and cannot reconcile omissions. PostgreSQL exposes current listing revisions to the existing matching worker, which processes pending jobs in batches of 24 and skips already computed revision combinations. See [the roadmap](BACKEND_ROADMAP.md#phase-52-implementation-decisions) for a deployment path to a separate worker.

The Go API hosts a small scheduled discovery loop. PostgreSQL stores due schedules, queued runs, leases and results. The persisted run and its lease enable retries after interruption without another dependency. Only one board runs at a time per API instance. Delayed retries honor Retry-After when reported, with bounded attempts and jitter. A snapshot is applied transactionally, and failed or incomplete responses leave the existing listing lifecycle untouched.

Outbound discovery is limited to provider-owned public endpoints. The worker sends read-only GETs containing a validated board identifier and documented query parameters. It refuses redirects, proxy configuration, nonpublic resolved addresses, malformed snapshots and oversized responses. Provider HTML is converted into text and external job data never enters an AI prompt. User-supplied application links are browser links with an HTTPS requirement. The server does not open them. The Phase 4 interface does not require Gmail, search grounding, candidate data, or paid services.

Provider contracts [Greenhouse](https://docs.greenhouse.io/job-board.html), [Lever](https://github.com/lever/postings-api), [Ashby](https://developers.ashbyhq.com/docs/public-job-posting-api).

## Phase 5 matching

A cancellable PostgreSQL-backed loop watches a selected local resume profile, open job revisions and explicit settings. It scores only missing version combinations, stores extraction and explanations transactionally, and uses leases for restart recovery. Each batch processes at most 24 jobs. Manual runs reuse unchanged results, while cancellation pauses the worker. There are no external requests from matching. See [the scoring and evaluation design](MATCHING.md).

## Phase 6 screenshot intelligence

The same-origin screenshot workspace at `/apply/screenshot` calls the Go API and its PostgreSQL lease queue. A single API-hosted screenshot worker decodes the bounded original, composites transparency, normalizes grayscale contrast for dark or light backgrounds, and removes isolated specks. A pinned Tesseract OSD data package enables rotation detection. English word boxes use original-image coordinates even if the OCR raster rotates. Global thresholding is the first pass; a bounded Sauvola pass is tried on weak results. The worker keeps the selected TSV and local evidence. The Go upload and preview paths have two image operation slots, and Tesseract runs single-threaded with a 25-second per-run deadline.

Each detected role has an editable current revision. OCR confidence and warnings inform review. Confirmation and import are separate explicit actions on the exact saved revision. Catalog import reuses normalization, duplicate association and matching. Four slots per matching batch can favor jobs discovered in the last two minutes, leaving the other slots for older pending matches. Screenshot assets, raw OCR, contacts, and application instructions stay in private storage and tables. [Tesseract command reference](https://github.com/tesseract-ocr/tesseract/blob/main/doc/tesseract.1.asc) · [Alpine OSD data package](https://pkgs.alpinelinux.org/package/v3.23/community/x86_64/tesseract-ocr-data-osd)
