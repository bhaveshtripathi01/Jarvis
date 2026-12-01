import type { Match } from "@/app/jobs/matching";

export const root = "/internal/screenshots";
export type Limits = { maxBytes: number; maxDimension: number; maxPixels: number };
export type Asset = {
  id: string; mime: string; bytes: number; width: number; height: number;
  createdAt: string; status: string; run: number; attempts: number; errorCode?: string;
};
type Box = { x: number; y: number; w: number; h: number };
export type OCR = {
  text: string; confidence: number; durationMs: number; rotation: number;
  lines: { text: string; confidence: number; words: { text: string; confidence: number; box: Box }[] }[];
};
export type Claim = { value: string; lines?: number[]; confidence: number | null; origin: "ocr" | "user" };
export type Review = {
  opportunity: number; revision: number; origin: string; status: string; jobId?: string; duplicateJobId?: string;
  extraction: { fields: Record<string, Claim>; emails: Claim[]; warnings: string[] };
  skills: { name: string; kind: string; evidence: string }[];
  catalogPreview?: { company: string; title: string; description: string; location: string; applyUrl: string };
};
export type MatchResponse = { status: "ready"; match: Match } | { status: "no_current_match"; jobId: string };

export const fields = [
  ["company", "Company", 200], ["title", "Job title", 240], ["location", "Location", 400],
  ["workMode", "Work mode", 80], ["employmentType", "Employment type", 80], ["experience", "Experience", 240],
  ["jobId", "Job ID or requisition", 120], ["applicationUrl", "Application URL", 2048], ["deadline", "Application deadline", 100],
  ["salary", "Salary", 240], ["currency", "Currency code", 3], ["education", "Education", 1200],
  ["requiredSkills", "Required skills", 1600], ["preferredSkills", "Preferred skills", 1600],
  ["description", "Job description", 5000], ["recruiter", "Recruiter name", 160], ["email", "Reviewed recipient email", 254],
  ["contact", "Other contact information", 800], ["instructions", "Application instructions", 2000],
] as const;

export const warnings: Record<string, string> = {
  LOW_OCR_CONFIDENCE: "Limited OCR confidence. Compare the fields with the image.",
  AMBIGUOUS_EMAIL: "The email text may be incomplete or misread. Enter an address only after checking it.",
  MULTIPLE_RECIPIENTS: "Multiple addresses found. Choose a recipient only if the screenshot supports it.",
  SUSPICIOUS_APPLICATION_LINK: "An application link may be unsafe, incomplete, or private. Review its text before using it.",
  RECRUITMENT_FEE_REQUEST: "The text mentions a fee or advance payment. Verify this independently.",
  FINANCIAL_INFORMATION_REQUEST: "The text mentions sensitive financial information. Verify this independently.",
  MISSING_COMPANY: "Company information is missing.",
  EXPIRED_DEADLINE: "The stated application deadline has passed.",
  UNKNOWN_DEADLINE: "The deadline format could not be interpreted.",
  CONFLICTING_FIELDS: "The post has conflicting values. Check the original.",
  MULTIPLE_OPPORTUNITIES: "Several opportunities were detected. Review each individually.",
  OPPORTUNITY_LIMIT: "Only the first 12 detected opportunities are shown.",
};
const errors: Record<string, string> = {
  API_UNAVAILABLE: "The local screenshot API is unavailable.",
  NOT_FOUND: "This screenshot or result is no longer available.",
  INVALID_REQUEST: "Check the upload or request format.",
  INVALID_IMAGE: "The image is malformed or incomplete.",
  UNSUPPORTED_IMAGE: "Use a PNG or JPEG image.",
  FILE_TOO_LARGE: "This image exceeds the upload size limit.",
  IMAGE_DIMENSIONS_EXCEEDED: "This image exceeds the pixel or dimension limit.",
  INVALID_REVIEW_FIELDS: "Check the company, title, email, currency code, and application URL. Remove any unsupported URL.",
  SCREENSHOT_STATE_CONFLICT: "This action is unavailable in the current state.",
  SCREENSHOT_REVISION_CONFLICT: "This revision changed. Reload the saved review before continuing.",
  SCREENSHOT_CONFIRMATION_REQUIRED: "Confirm the current revision before importing it.",
  SCREENSHOT_RETRY_LIMIT: "This item has reached its revision or retry limit.",
  SCREENSHOT_BUSY: "The image processor is busy. Try again shortly.",
  OCR_TIMEOUT: "OCR did not finish within its time limit.",
  OCR_UNAVAILABLE: "Local Tesseract is unavailable.",
  OCR_FAILED: "Local OCR could not process this image.",
  OCR_OUTPUT_LIMIT: "The image produced more OCR output than the service can accept.",
  WORKER_INTERRUPTED: "The worker was interrupted repeatedly. Retry to start a new run.",
  SCREENSHOT_STORAGE_UNAVAILABLE: "The private screenshot store is unavailable.",
};

export class RequestError extends Error {
  constructor(readonly code: string, readonly existingId?: string) {
    super(errors[code] ?? "The local screenshot request did not complete.");
  }
}

export function describeError(code: string) { return errors[code] ?? "Processing failed."; }

export async function request<T>(path: string, opts: { method?: string; body?: unknown; signal?: AbortSignal } = {}): Promise<T> {
  const method = opts.method ?? "GET";
  const headers = new Headers();
  if (method !== "GET") headers.set("x-careerpilot-request", "1");
  const form = opts.body instanceof FormData;
  if (opts.body !== undefined && !form) headers.set("content-type", "application/json");
  const response = await fetch(root + path, {
    method, headers, signal: opts.signal, cache: "no-store",
    body: form ? opts.body as FormData : opts.body !== undefined ? JSON.stringify(opts.body) : undefined,
  });
  if (!response.ok) {
    const error = await response.json().catch(() => ({})) as { code?: string; existingId?: string };
    throw new RequestError(error.code ?? "INTERNAL_ERROR", error.existingId);
  }
  if (response.status === 204) return undefined as T;
  return response.json();
}

export const isPending = (status: string) => ["uploaded", "queued", "processing"].includes(status);
export const hasExtraction = (status: string) => ["extracted", "review_required", "confirmed", "imported"].includes(status);
export const statusLabel = (status: string) => status.replaceAll("_", " ");
