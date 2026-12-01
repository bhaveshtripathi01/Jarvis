# Resume and screenshot privacy

Reviewed on 25 November 2026. India is the working jurisdiction assumption based on the local environment, and Google lists India as an available region. For India, apply Google's standard Unpaid Services data terms. Those terms permit Google to use submitted content and generated responses to provide, develop, and improve products and machine learning technology, with possible human review. Google prohibits submitting sensitive, confidential, or personal information to Unpaid Services. The terms apply different data-use provisions to users in the EEA, Switzerland, and the UK, and separately restrict making API clients available to users there to Paid Services. Recheck the terms and region before any change in where the app is used or distributed. [Google Gemini API Additional Terms](https://ai.google.dev/gemini-api/terms) · [Google's supported regions](https://ai.google.dev/gemini-api/docs/available-regions)

## Cloud boundary

| Data | Handling |
|---|---|
| Original resumes and screenshots, extracted text and OCR, exact profile facts, source evidence and redaction maps | Keep exclusively local. Never send raw files or raw extracted text to Gemini Unpaid Services. |
| Names, emails, phone numbers, addresses, personal and recruiter handles, profile and portfolio URLs, photos, signatures, dates of birth, identity numbers, and application or recruiter identifiers | Remove before external processing. Check document metadata, hyperlinks, comments, image text and QR codes as well as visible text. |
| Confidential employment details, distinctive client or project names, internal metrics, exact dates and locations, and combinations of facts that could identify a person | Keep local. Drop or generalize any such material. Replacing a name with a placeholder is insufficient when remaining details can identify someone. |
| Generic skill categories, broad role descriptions, synthetic placeholders, and nonconfidential, nonpersonal public job text | May be sent after local minimization, a check for direct and indirect identifiers, and explicit consent for the sanitized payload. Keep redaction mappings and evidence local. Treat uncertain cases as local-only. |

The Phase 2 live probe accepts only its fixed synthetic fixtures. The general backend provider does not detect PII or verify de-identification. Its consent flag is neither a redaction control nor permission to transmit data Google forbids. Before any future feature connects user uploads to that provider, it must enforce an explicit local-only or sanitized path. A local preview should show exactly what would be sent.

## Storage and retention

Phase 2 has no upload, profile, or AI result persistence. Its probe holds fixture bytes, responses, and vectors in process memory. The opt-in in-memory response cache applies only to public or synthetic text, has a five-minute TTL and 64-entry cap, and bypasses attachments and embeddings. TTL limits serving stale entries and does not guarantee physical memory erasure at expiry.

Future upload and storage work must meet these requirements:

- Store immutable resume originals and screenshots in an owner-restricted local directory outside the web root, using generated IDs and validated MIME, size and content. Store local source references and resume versions in PostgreSQL. Remove extraction scratch files when processing finishes. Never use Google-hosted file storage for private documents.
- Store only validated response fields and necessary local evidence in PostgreSQL. Keep vectors local in pgvector, versioned by provider, model, dimension, and source version. Treat vectors and AI-derived records as sensitive. Disable durable raw-response storage by default.
- Keep API keys, prompts, documents, transcripts, raw responses, vectors, and identifiers out of logs. Record operational metadata such as operation, result code, retries, latency, and token counts. Phase 2 logs to standard error and has no app-level log rotation. For real data workflows, configure bounded metadata log retention, with seven days as the proposed local default.
- Retain originals and approved versions until user deletion. Delete unneeded screenshot copies and intermediate artifacts after extraction and review. A delete operation must remove linked derivatives, embeddings and cache entries, with backups kept private and expired under a documented retention schedule. Local deletion cannot remove copies Google may hold from a permitted transmission. The project does not promise a Google deletion deadline for Unpaid Services.

## Feasibility decision

Raw personal resume analysis and recruiter screenshot extraction with contact details conflict with the standard Unpaid Services terms. Free-tier Gemini remains a candidate for synthetic tests, generalized nonpersonal tasks, and verified de-identified material. The zero-cost path for private data is local parsing and OCR, deterministic extraction, and user review, with cloud assistance limited to eligible inputs. An on-device model could be evaluated separately with explicit approval if local extraction is insufficient. A paid service would require a separate decision and is outside the current budget and authorization.

## Phase 3 resume implementation

The resume API stores immutable originals in its private volume and source excerpts in PostgreSQL. Local parser subprocesses receive only local paths and a minimal environment. Neither the upload nor processing flow can call Gemini. The local preview derives a fixed set of generic skill categories and counts of detected names, contact fields and links. Arbitrary text, dates, organization names, original files, corrections and evidence stay local. A preview does not certify that a resume is de-identified.

## Phase 5 matching

Matching reads processed profile revisions and explicit preferences locally and persists result evidence only in PostgreSQL. It makes no outbound API calls. The loopback web proxy follows the same local-only, same-origin mutation requirements as resumes and marks responses no-store. Candidate sources and private preference values stay out of logs. Deleting a resume removes its linked match results and runs. User-entered preferences have their own lifecycle and can be cleared in the settings form.

## Phase 6 screenshots

The screenshot module operates locally. A private, owner-only volume stores read-only originals keyed by generated IDs. The API returns a metadata-free preview, and PostgreSQL stores bounded OCR, word evidence, review revisions and confirmed recruiter contact information. Links with embedded access credentials or recognized sensitive query parameters are rejected. Review links for private identifiers the detector cannot recognize. The catalog preview shows which fields will be copied. Recognizable direct contact values are suppressed in that projection, and manual review remains necessary for other identifiers. The module never connects to Gemini, mail providers or extracted URLs. Deleting the screenshot removes private metadata, its revisions and its file. A separately approved catalog job can be retained.
