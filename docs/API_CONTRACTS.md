# REST API contracts

The API listens on port 8080 inside Compose.

| Method and path | Result |
|---|---|
| `GET /api/v1/health/live` | HTTP 200 with `{"status":"live"}`. Checks the HTTP process. |
| `GET /api/v1/health/ready` | HTTP 200 when PostgreSQL has the `vector` extension and Redis responds to PING. HTTP 503 with `DEPENDENCY_UNAVAILABLE` when a check fails or exceeds the deadline. |

Health responses use `Cache-Control: no-store`. Each readiness check returns `up` or `unavailable`, and the two checks share a two-second deadline. Example HTTP 503 response:

```json
{
  "status": "degraded",
  "code": "DEPENDENCY_UNAVAILABLE",
  "checks": {
    "postgres": "up",
    "redis": "unavailable"
  }
}
```

The HTTP 200 body uses status `ready` and two `up` checks. Unknown routes use HTTP 404 and code `NOT_FOUND`. Handler recovery uses code `INTERNAL_ERROR`.

## Phase 3 resume API

The paths below are relative to `/api/v1`. Direct callers inside the local trust boundary use `X-CareerPilot-Local: 1`. The Next.js workspace uses a same-origin `/internal/resumes` proxy. Its mutations require `X-CareerPilot-Request: 1`, and cross-site requests are rejected. Private responses use `Cache-Control: no-store`.

| Method and path | Contract |
|---|---|
| `GET /resumes/limits` | Upload limit in bytes as `maxBytes`. |
| `POST /resumes` | Multipart with exactly one part called `file`. Returns HTTP 201 and the first version in pending state. |
| `GET /resumes` | Latest version of each resume. Supports `limit` and `offset`. |
| `GET /resumes/:id` | Metadata for the latest version. |
| `GET, POST /resumes/:id/versions` | List immutable versions or upload a new version with the same multipart contract. |
| `GET /resumes/:id/versions/:version` | Metadata for a specific immutable version. |
| `GET .../:version/file` | Download original as an attachment. |
| `GET .../:version/status` | Pending, processing, ready or failed with a stable failure code. |
| `POST .../:version/analyze` | Queue a failed version again or return its existing task status. HTTP 202 until ready. |
| `GET, POST /resumes/:id/analyze` | Read status or queue analysis for the latest version. |
| `GET, PATCH .../:version/profile` | Read current profile or apply corrections to an expected revision. |
| `GET, PATCH /profile?resumeId=:id&versionId=:version` | Alias for profile retrieval and correction. Omit versionId for the latest version. |
| `GET .../:version/profile/revisions` | Most recent 20 immutable snapshots. |
| `GET .../:version/evidence` | Source excerpts keyed by current claim index. |
| `GET .../:version/privacy-preview` | Local redaction preview with generic skill categories and detected personal-field counts. |
| `DELETE /resumes/:id` | Delete the resume, all versions and derivatives. Returns HTTP 204 after the cleanup pass, or HTTP 202 with `cleanup_pending` if private file cleanup is queued. |

Version metadata includes `id`, `resumeId`, `number`, `filename`, `mime`, `bytes`, `sha256`, `status`, optional `errorCode`, and `createdAt`. A profile has revision, method, quality, warnings, review state, aggregate experience months, and section-tagged claims. A PATCH body has `revision` and `edits`. Each edit can replace an indexed claim, remove it with `remove: true`, or add a claim by omitting the index. A claim takes `section`, `value`, and optional `start` and `end` month strings for employment. Corrected claims record user provenance and retain the original source for comparison. A stale revision returns HTTP 409 `PROFILE_REVISION_CONFLICT`.

Stable upload errors include HTTP 409 `DUPLICATE_FILE`, 413 `FILE_TOO_LARGE`, 415 `UNSUPPORTED_DOCUMENT`, and 422 `MALFORMED_DOCUMENT` or `ENCRYPTED_DOCUMENT`. PDF failures discovered during parsing appear on the persisted version status. The profile becomes available when processing finishes.

## Phase 4 job discovery

All paths use `/api/v1/jobs` and `X-CareerPilot-Local: 1` at the internal Go API. The Next.js client uses `/internal/jobs`; mutations require the same-origin request marker used by the resume workspace.

| Method and path relative to /api/v1/jobs | Contract |
|---|---|
| `GET /` | Paginated canonical results. Filters include `q`, `status=open,closed,all`, `freshness=recent,unknown`, `limit`, and `offset`. Default status is open and default page size is 25. |
| `GET /:id` | Per-source listings for the canonical job with source and application links, dates, status, verification label and skill evidence. |
| `GET /sources` | Public board registry and latest run state. |
| `PUT /sources` | Upsert `provider`, `board`, `company`, `enabled` and `intervalMinutes` (15–10,080; default 30). |
| `POST /discover` | Queue an eligible run for `sourceId` or return its active run. Returns HTTP 202. A one-minute minimum cadence and provider cooldown apply. |
| `GET /sources/:id/runs` | Latest 20 sync runs for a board. |
| `POST /imports` | Import `company`, `title`, and `sourceUrl`, plus optional location, workplace, description, apply URL, and RFC3339 publication/expiry timestamps. Returns the canonical job ID. Links are stored without automatic fetching. |

An unknown publication is JSON null. Greenhouse's update timestamp is separate, and Ashby exposes the last publication timestamp. Manual listings are unverified. Listed on a board indicates an observation from that source. A canonical job is open while one or more listings remain open. The detail route also exposes individual listing status and provider source IDs.

## Phase 5 recommendations

Under `/api/v1/matching` and the scoped `/internal/matching` web proxy, use the existing local header and same-origin mutation contract. Responses use no-store. `/api/v1/preferences` and `/api/v1/jobs/:id/match` provide equivalent Go API entry points.

| Method and path | Contract |
|---|---|
| `GET /preferences` | Current settings, local processed profile versions, and scoring version. |
| `PUT /preferences` | Select `profileVersion`, save explicit `preferences` and six `weights` totaling 100. Each list preference may be strict or flexible. |
| `GET /recommendations` | Current summaries with `eligibility`, `minScore`, `confidence`, `saved`, `limit`, and `offset` filters. |
| `GET /matches/:id` | Detailed compatibility, components, job requirements, eligibility, findings and evidence for a canonical job. |
| `GET /matches/:id/gaps` | Only unfulfilled, unverified or ambiguous scored mandatory/preferred and strict findings. |
| `PUT /matches/:id/saved` | Set the boolean `saved` state for a job. |
| `GET /compare?ids=id1,id2` | Two or three current match explanations. |
| `GET /runs`, `GET /runs/:id` | Recent runs or the status for one run. |
| `POST /runs` | Resume paused matching and queue missing work. Current cached matches are reused. HTTP 202. |
| `POST /runs/:id/cancel` | Cancel an active run and pause automatic processing until refresh or settings change. |

Current result reads omit stale drafts. A mismatched detail or comparison may return 404 while work is pending. A manual run without a selected processed resume returns 409 with `PROFILE_REQUIRED`.

## Phase 5.1 workspace additions

- `GET /api/v1/jobs/browse` returns `items` and the exact filtered canonical `total`, including when the requested page is empty. In addition to keyword, status and pagination, it accepts location text, provider, workplace, employment, publication window, maximum required minimum years (`experience`), minimum current score, saved state, sort order and a specific canonical job ID. Missing employment and experience metadata remains unknown.

### Phase 5.2 live discovery

- `GET /api/v1/jobs/sources` includes catalog URLs, geographic relevance, restrictions, verification time, attempt and success times, consecutive failure count, last error, counts, fetch duration, schedule and latest run. `PUT /api/v1/jobs/sources` edits activation and schedule using the existing provider and board ID. Provider URLs are constructed by the server. Himalayas accepts only board `india` and a sync interval of at least 60 minutes.
- `GET /api/v1/jobs/sources/:id/runs` includes fetched, inserted, updated and closed counts, fetch duration and `complete`. A capped Himalayas fetch publishes verified rows with `status=succeeded`, `complete=false` and `errorCode=PROVIDER_SNAPSHOT_INCOMPLETE`. An upstream failure preserves the previous snapshot. `POST /api/v1/jobs/discover` follows the existing lease and cooldown rules, including the configured schedule interval for Himalayas.
- `GET /api/v1/jobs/browse` adds `company` (case insensitive substring), `country` (uppercase ISO alpha-2), `eligibility` (`based`, `eligible`, `unknown` for India), `level` (`entry`, `mid`, `senior`), `discovery` (`recent`, `week`) and `sort=discovered`. Publication freshness is separate. India-eligible remote requires remote mode, compatible country evidence and an allowed UTC+05:30 offset when offsets are provided. Entry-level is a heuristic based on source seniority, title and minimum years.
- Job results carry provider attribution and original source/application links, eligible countries, eligibility scope, timezone restrictions, location country, optional salary and experience bounds, employment type, seniority and `lastVerifiedAt` from the last successful observation of that listing. A check that does not observe the listing changes only `lastCheckedAt` and lifecycle state.
- `GET /api/v1/matching/summary` returns exact saved-job and current compatibility ≥80 counts. Recommendation summaries include recognized requirement skill names and employment when available.
- `GET /api/v1/resumes/:id/versions/:version/preview` returns a bounded first-page PNG for a ready PDF. It uses the existing local access checks and no-store header. Other originals continue to use the attachment download route.

## Phase 6 screenshot intelligence

Routes below use `/api/v1/screenshots` internally and `/internal/screenshots` through the Next.js loopback proxy. Requests that change data use the local mutation marker. Responses use `Cache-Control: no-store`. Unknown field values are omitted from the extraction field map. Known claims include their exact displayed value, zero-based OCR line references, confidence or `null`, and OCR or user origin.

| Method and route suffix | Purpose |
|---|---|
| `GET /limits` | Report configured byte and side limits plus the hard pixel limit. |
| `POST /` | Upload one PNG or JPEG as multipart field `file`. Return 201 and queued asset metadata. A byte-identical duplicate returns 409 `DUPLICATE_SCREENSHOT` with `existingId`. The workspace submits multiple selections sequentially. |
| `GET /` | List assets newest first. `limit` is 1–50 and `offset` is 0–10,000. |
| `GET /:id` | Read status, latest run number, attempts, error code, and dimensions. Status progresses from queued to processing and review required, then reflects confirmation and import across the extracted opportunities. |
| `GET /:id/preview` | Return a local, metadata-free PNG preview. The immutable original is never served from a public path. |
| `GET /:id/ocr` | Return recognized lines and words, confidence, timing and normalized image boxes. Set `format=tsv` for the bounded original Tesseract output of the selected pass. |
| `GET /:id/extractions` | Return the current review for each detected opportunity with candidate emails, warnings, recognized skills, a catalog preview, and any existing job association. |
| `PATCH /:id/opportunities/:opportunity` | Supply `{"revision":1,"fields":{"title":"Platform Engineer","email":null}}`. Fields receive user provenance. Null or blank clears a field. |
| `POST /:id/opportunities/:opportunity/confirm` | Supply `{"revision":2}` to confirm the exact saved revision. Requires company and title, with syntactically valid optional email and HTTPS application URL. |
| `POST /:id/opportunities/:opportunity/import` | Supply the confirmed revision. Attach it to an existing canonical job when a conservative duplicate is found or insert a reviewed manual listing. Repeated requests return the same association. |
| `GET /:id/opportunities/:opportunity/match` | Return the current match with the existing evidence breakdown. Return 202 `no_current_match` until an active processed resume produces a current result or when the associated job is closed. |
| `POST /:id/cancel`, `POST /:id/retry` | Cancel queued or running OCR. Retry a failed or cancelled run by creating a new run number. Cancelled and replaced leases cannot write a result. |
| `DELETE /:id` | Return 204. Delete asset metadata, OCR, reviews, and private provenance, then remove the file with durable cleanup recovery. The separately confirmed catalog listing remains. |

A stale edit, confirmation or import returns 409 `SCREENSHOT_REVISION_CONFLICT`. Import before confirmation returns 409 `SCREENSHOT_CONFIRMATION_REQUIRED`. Oversized bytes or image dimensions return 413; unsupported signatures return 415. No route visits application links or sends recruiter data to a provider.
