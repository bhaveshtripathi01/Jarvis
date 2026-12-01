# Gemini feasibility

Phase 2 introduces a backend-only AI service. Use its opt-in test to exercise Gemini with fixed synthetic fixtures. The regular Compose stack and health checks still start with AI disabled.

## Local setup and test

1. In [Google AI Studio](https://aistudio.google.com/api-keys), choose an eligible Gemini Developer API **Free** project with no billing account linked. Check both configured models and current quotas in [AI Studio rate limits](https://aistudio.google.com/rate-limit). A paid project can incur charges. The API key does not expose the billing tier to this service.
2. In the existing ignored, owner-readable root `.env`, set `AI_PROVIDER=gemini`, `AI_FREE_TIER_CONFIRMED=1`, and set `GEMINI_API_KEY` to the local key. Use `.env.example` for the other settings. Keep the key in the local file and avoid shell tracing.
3. Run the opt-in test from the root with the Go toolchain and dependency access. It makes six fixture requests before retries and prints only test results, model configuration, timings, and available usage counters.

```sh
(
  set -a
  . ./.env
  set +a
  cd backend || exit
  go mod tidy &&
    AI_RUN_LIVE_TESTS=1 go test ./internal/ai/gemini -run '^TestGeminiLive$' -count=1 -v
)
```

Ordinary `go test ./...` skips the live probe. The probe has no HTTP entrypoint and accepts no user files. A quota error means the request should be deferred.

## Models and local defaults

| Setting | Default |
|---|---|
| `AI_PROVIDER` | `disabled` |
| `GEMINI_MODEL` | `gemini-3.5-flash-lite` for text, JSON, PNG, JPEG and PDF |
| `GEMINI_EMBEDDING_MODEL` | `gemini-embedding-2` for text vectors |
| `GEMINI_EMBEDDING_DIMENSIONS` | 768 |
| `AI_REQUEST_TIMEOUT` | 30 seconds, including local waiting and retries |
| `AI_MAX_RETRIES` | 2 transient retries after the initial attempt |
| `AI_MAX_CONCURRENT_REQUESTS` | 2 in-flight operations |
| `AI_REQUESTS_PER_MINUTE` | 6 spaced upstream attempts per minute |
| `AI_REQUESTS_PER_DAY` | 20 upstream attempts per UTC day per service instance |

These are application limits. Google tracks project-level request and token quotas, and its daily request quota resets at midnight Pacific time. The local counters reset on process restart. HTTP 429 stops the operation without retry. Temporary network failures and selected HTTP 5xx/408 responses use bounded exponential backoff with jitter. No SDK retry or automatic continuation is enabled. The November 30, 2026 probe verified authentication, all six fixture operations, observed usage and elapsed time on an operator-confirmed Free project. See the [Phase 2 live results](PROGRESS.md#november-30-2026--phase-2-live-gemini-verification). Exact project limits and capacity remain unmeasured. [Google pricing](https://aistudio.google.com/docs/pricing) · [Rate limits](https://aistudio.google.com/docs/rate-limits) · [Flash-Lite model](https://aistudio.google.com/docs/models/gemini-3.5-flash-lite) · [Embedding model](https://aistudio.google.com/docs/models/gemini-embedding-2)

A caller should persist model and dimensions alongside any future vector and reindex when either changes. Phase 2 does not write embeddings to the database. Alternate model IDs require confirming free eligibility, capabilities, and dimensions, then running the fixture test.

## Data handling

Google's Unpaid Services terms allow use of submitted content and generated responses for product improvement and describe possible human review. Use synthetic or public fixtures. Sensitive, confidential, or personal information must stay out of these requests. The consent flag records caller approval and cannot make prohibited data eligible for processing. [Google Gemini API terms](https://aistudio.google.com/docs/terms)

The service keeps trusted instructions in the system message and transmits untrusted text or attachments as data. It makes calls only to the Gemini Developer API and configures no tools. Its outputs are data for callers to validate before any use. Structured output uses a versioned JSON Schema and local validation with external schema loading disabled. Evidence snippets in the probe are checked against the known fixture. Future feature modules must independently validate factual evidence.

Single inline attachments are capped at 4 MiB. PNG and JPEG headers are checked for dimensions. PDF checks here cover the signature and size. Full file intake, storage, parsing, and DOCX extraction belong to the resume phase. No URL ingestion is provided. The in-memory cache has a five-minute TTL and a 64-entry cap. It is opt-in for synthetic and public text and bypassed for attachments and embeddings. Logs contain operation, result, attempts, elapsed time and available token counters. They omit API keys, payloads, model output, and provider error bodies.

See [Resume and screenshot privacy](PRIVACY.md) for approved data boundaries and future storage requirements.

## Phase 6 local OCR

Phase 6 uses Tesseract and deterministic parsing for screenshots. It leaves the Gemini adapter outside the upload, OCR, review and import paths. Existing Gemini synthetic fixture tests remain separately opt-in and were not a prerequisite for this workflow.
