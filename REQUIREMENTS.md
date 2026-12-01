# CareerPilot AI — Product Requirements and Technical Specification

Status: proposed implementation baseline. Scope: single-user local MVP. Budget: zero mandatory paid software/API services; hardware, electricity and internet excluded. Schedule: phase-based, not a fixed deadline.

## 1. Product objective
Build a personal AI career agent that understands an uploaded resume, discovers recent relevant jobs, ranks them with explainable match scores, converts recruiter screenshots into personalized Gmail applications, sends proactive alerts and improves resumes using market skill gaps. All sending and factual resume changes require user approval.

## 2. Functional requirements
| ID | Requirement |
|---|---|
| FR-01 | Upload PDF/DOCX, validate files, extract text (local parsing where feasible), preserve original and generate editable structured profile. |
| FR-02 | Extract education, experience dates, roles, projects, skills, certifications and achievements with source evidence. Distinguish listed skills from demonstrated usage; do not infer measured proficiency. |
| FR-03 | Configure target roles, location, remote/hybrid preferences, seniority, experience range and notification threshold. |
| FR-04 | Discover jobs using source adapters: Greenhouse, Lever, Ashby public boards; permitted feeds/career pages; LinkedIn, Naukri and Wellfound alerts/manual imports where available. Optional Gemini search grounding only if free and supported. Maintain company-board registry; public ATS APIs are not global search APIs. |
| FR-05 | Normalize jobs, deduplicate by source ID/canonical URL and company/title/location fingerprints; preserve provenance. Store posted date when known, first seen, last checked and status. Never substitute discovery date for publication date. Flag unverifiable listings; do not guarantee authenticity. |
| FR-06 | Rank jobs using deterministic weighted matching and embeddings, show evidence, missing skills, eligibility blockers and unknown requirements. Support filters, saved jobs and original apply links. |
| FR-07 | Upload PNG/JPEG recruitment screenshots; local OCR and deterministic extraction identify recruitment fields, show evidence and uncertainty, and allow corrections. Validate email syntax and require confirmation before catalog import. Keep private images, OCR, and contacts local. |
| FR-08 | Generate concise personalized subject/body using verified resume evidence and job details. Editable preview, recipient confirmation and resume version selection. No fabricated facts or contact details. |
| FR-09 | Connect Gmail through OAuth 2.0; send approved MIME email with PDF attachment via Gmail API; persist message ID, timestamp and status. No autonomous sends. |
| FR-10 | Optional Gmail read integration for job alerts and recruiter replies with separate consent and minimum required scopes. Manual imports/tracking remain available if access is blocked. |
| FR-11 | Scheduled discovery, matching and in-app/Telegram notifications. Configurable interval (default 30 min), threshold (default 80%), freshness (default 24h); respect source quotas, deduplicate alerts and handle unknown posting dates explicitly. |
| FR-12 | Maintain master resume and immutable versions; natural-language edits, diff preview, approval, tailored variants and PDF/DOCX export. |
| FR-13 | Aggregate skill demand across relevant unique jobs; distinguish required/preferred skills, report sample size and time window; recommend learning priorities without adding unearned skills. |
| FR-14 | Track saved, drafted, sent/applied, responded, interviewing, offered, rejected, withdrawn and closed states; support manual correction and follow-up reminders. |
| FR-15 | Dashboard with jobs, match explanations, resume profile, screenshot composer, application history, notifications and settings. |

## 3. Architecture
Next.js + TypeScript + Tailwind + shadcn/ui frontend; Go/Gin API and Go background worker; PostgreSQL with pgvector; Redis/Asynq; periodic scheduler; local private file storage; Docker Compose. Gemini first using official Go SDK, configurable model IDs and structured outputs. Ollama only if Gemini fails feasibility or user requests it. No Python service initially. Use separate AI generation/vision and embedding interfaces. Cache by content hash, provider/model, prompt/schema version. Queue expensive tasks, filter jobs before AI analysis, cap concurrency and daily API usage. On quota exhaustion defer work rather than silently enable billing.

## 4. Matching specification
Initial configurable weights: required skills 35%, experience 20%, projects 15%, semantic similarity 10%, education/certifications 5%, preferred skills 5%, location/preferences 10%. Each component normalized 0–100; weighted sum is alignment, not hiring probability. Evaluate mandatory eligibility separately; show unknown data and coverage/confidence; do not treat unknown as confirmed match. For genuinely inapplicable criteria redistribute weights transparently; version scoring configuration and store breakdown. Initial thresholds: >=90 excellent, >=80 strong, >=65 good, >=50 stretch, otherwise low priority. Calibrate using test fixtures and user feedback.

## 5. Data model
Use migrations and UUIDs or consistent IDs. Core entities: users/preferences, resumes/resume_versions, professional_profiles, skills/user_skills, experiences/projects/certifications, job_sources/jobs/job_skills, job_matches, screenshots, applications/email_drafts, oauth_connections, notifications, worker_runs/audit_logs. Store source evidence, timestamps, resume/profile versions, scoring/model versions and external IDs. Unique constraints for source jobs and notification/send intents. Encrypt OAuth tokens, keep files private, provide deletion and backups.

## 6. API and UI contracts
REST /api/v1; JSON errors with stable codes; pagination/filtering; async operations return task IDs with status endpoint. Routes: POST /resumes, POST /resumes/:id/analyze, GET/PATCH /profile, GET /jobs, POST /jobs/discover, GET /jobs/:id/match, POST /screenshots, POST /applications/draft, POST /applications/:id/send, GET/PATCH /applications, GET /auth/google, GET /auth/google/callback, POST /resumes/:id/revise, GET /skill-gaps, GET /notifications, GET/PUT /preferences. Add task status, approval and disconnect endpoints during relevant phases. UI: /dashboard, /jobs, /jobs/:id, /resume, /resume/builder, /resume/versions, /apply/screenshot, /applications, /skill-gaps, /notifications, /settings. Define concrete schemas before implementation.

## 7. Development phases and exit gates
| Phase | Scope | Acceptance criteria |
|---|---|---|
| 1 Foundation | Monorepo, Go API, Next.js shell, Postgres/pgvector, Redis, Compose, migrations, health checks, config, docs | Local stack starts, frontend reaches API, database/Redis checks and migrations pass; no live AI required. |
| 2 Gemini feasibility | SDK, provider abstraction, text/JSON, image and embeddings, validation, quotas, cache/retries | Representative fixtures succeed; model availability/free quotas and latency documented; failure behavior tested; decide whether Ollama is necessary. |
| 3 Resume intelligence | Upload, extraction, evidence, profile editing, storage, embeddings | PDF/DOCX fixtures yield editable traceable profiles; malformed files rejected; persistence verified. |
| 4 Job discovery | Public ATS adapters, company registry, permitted feeds, manual imports, normalization, freshness/dedup | At least two permitted sources work or blockers documented; source URLs and dates preserved; duplicate/expired handling tested. Gmail adapter can be mocked until Phase 7. |
| 5 Matching | Requirements extraction, filters, embeddings, scoring and explanations | Reproducible scores, evidence and unknowns; representative ranking tests pass. First job recommendation MVP. |
| 6 Screenshot | Private image upload, local OCR, validation, correction, confirmed import, matching | Clear and ambiguous screenshots handled with evidence; no invented email or job ID; reviewed opportunities use the existing catalog and matcher. |
| 7 Gmail | OAuth, encrypted tokens, composer, attachments, approval, sending, alert ingestion if authorized | Mock send tests pass; user-approved live test only; exact recipient/attachment verified; duplicate/uncertain sends handled. |
| 8 Notifications | Worker/scheduler, matching triggers, Telegram and in-app alerts | Scheduled discovery works while running; no duplicate alerts; retries and restart recovery tested. |
| 9 Resume builder | Market skill gaps, versioning, natural-language edits, diff, PDF/DOCX export | Original preserved; approved factual edits only; exports readable and text-extractable. |
| 10 Tracking | Lifecycle, manual applications, optional reply detection, analytics, reminders | Valid transitions and history; linked job/resume/message IDs; manual fallback works. |
| 11 UI/UX | Unified dashboard, responsive design, accessibility, all workflows | Core workflows usable without manual API calls; loading/error/empty states and keyboard navigation tested. |
| 12 Hardening | End-to-end tests, security, performance, backups, deployment docs | Critical workflows tested, restore verified, secrets protected, documented local startup and known limitations. |

Build minimal functional UI in each phase. Do not defer security/testing until Phase 12. Stop after each phase for review.

## 8. Non-functional requirements and risks
- Local deployment should use existing hardware; continuous discovery requires running machine and network. No guarantee of 24/7 free cloud hosting or instant alerts.
- Verify current API terms, free quotas, OAuth verification requirements and model availability before integration. Restricted platforms may only be available through authorized alerts/manual imports. Public deployment may introduce verification or compliance costs and is out of MVP scope.
- Protect PII: redact unnecessary identifiers before AI calls, obtain consent for cloud processing, avoid logging sensitive content. Keep original resume local where practical. Free Gemini data handling may differ from paid usage.
- Use safe uploads, SSRF protections, least privilege, secret redaction, schema validation, prompt injection isolation, bounded retries and idempotency. Never allow model output to directly execute tools or send email.
- Test with synthetic or redacted fixtures; live integrations are opt-in. Measure latency and quota consumption rather than promise throughput. Preserve data across restarts; document backup/restore.

## 9. Out of scope initially
Paid job aggregators, unrestricted scraping, automatic mass applications, commercial multi-tenant SaaS, guaranteed ATS/hiring outcomes, always-on cloud hosting, automatic Ollama installation, and autonomous factual resume edits.

## 10. Documentation and progress
Maintain README.md, docs/ARCHITECTURE.md, docs/DATABASE_SCHEMA.md, docs/API_CONTRACTS.md, docs/PROGRESS.md, docs/SECURITY.md, docs/TESTING.md and docs/DEPLOYMENT.md incrementally. Progress must record actual verification, blockers, decisions and next phase. Requirements changes require user approval.
