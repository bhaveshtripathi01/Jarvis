# Architecture

The Phase 1 request path is browser → Next.js dashboard → Go/Gin readiness endpoint → PostgreSQL and Redis. Next.js fetches readiness at request time using a server-only base URL. The browser connects to the web service on loopback. The API and data services use Compose DNS on the project network. PostgreSQL and Redis use separate named volumes.

Compose runs a one-shot Goose migration service after PostgreSQL starts accepting connections. The API starts after the migration succeeds and Redis is healthy. The web service starts after API readiness succeeds. Later dependency failures produce a degraded dashboard when the page is reloaded. An unreachable or invalid API response produces an unreachable state.

The backend is one Go module. The API and migration runner have separate entrypoints and share configuration. The worker and scheduler belong to later phases. See [the requirements](../REQUIREMENTS.md) for domain boundaries and phase gates.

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
