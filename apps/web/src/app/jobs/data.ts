export type Run = {
  id: string; status: string; attempts: number; jobCount: number | null;
  errorCode: string | null; createdAt: string; finishedAt: string | null;
  fetchedCount: number; insertedCount: number; updatedCount: number; closedCount: number; durationMs: number; complete: boolean;
};
export type Source = {
  id: string; provider: string; board: string; company: string; enabled: boolean;
  intervalMinutes: number; nextSyncAt: string; latestRun?: Run;
  careersUrl?: string; endpointUrl?: string; geographicRelevance?: string; restrictions?: string;
  verifiedAt?: string | null; lastAttemptAt?: string | null; lastSuccessAt?: string | null;
  failureCount: number; lastError?: string | null; lastFetchedCount: number; lastInsertedCount: number;
  lastUpdatedCount: number; lastClosedCount: number; lastDurationMs: number;
};
export type Job = {
  id: string; provider: string; board: string; sourceKey: string; company: string; title: string; location: string;
  workplace: string; description: string; sourceUrl: string; applyUrl: string; status: string;
  verification: string; freshness: string; postedAt: string | null; updatedAt: string | null;
  firstSeenAt: string; lastCheckedAt: string; lastVerifiedAt: string;
  skills: { name: string; kind: string; evidence: string }[];
  eligibilityScope?: string; eligibleCountries?: string[]; timezoneRestrictions?: number[];
  salaryMin?: number | null; salaryMax?: number | null; salaryCurrency?: string; salaryPeriod?: string;
  employmentType?: string; seniority?: string; locationCountry?: string;
  experienceMinYears?: number | null; experienceMaxYears?: number | null;
  employment?: string; experienceYears?: number | null; compatibility?: number | null; saved?: boolean;
};

export const providerNames: Record<string, string> = {
  greenhouse: "Greenhouse", lever: "Lever", "lever-eu": "Lever EU", ashby: "Ashby", himalayas: "Himalayas", manual: "Manual import",
};
export const errorMessages: Record<string, string> = {
  INVALID_REQUEST: "Check the board identifier, date, URL, or filter values.",
  SOURCE_LIMIT: "The workspace already has 50 registered sources.",
  SOURCE_DISABLED: "Enable this board before scheduling a sync.",
  API_UNAVAILABLE: "The local jobs API could not be reached.",
  BOARD_NOT_FOUND: "The provider could not find this board.",
  PROVIDER_RATE_LIMITED: "The provider delayed this source because of a rate limit.",
  PROVIDER_UNREACHABLE: "The public board could not be reached.",
  PROVIDER_FORMAT: "The provider returned an incomplete or unsupported snapshot.",
  PROVIDER_SNAPSHOT_INCOMPLETE: "Sync reached its coverage limit. Previously seen jobs were preserved.",
  PROVIDER_HTTP_ERROR: "The provider returned an HTTP error.",
  WORKER_INTERRUPTED: "The last sync ended after repeated worker interruptions.",
};
export const statuses: Record<string, string> = {
  board_listed: "Listed on public board", unverified: "Unverified manual import",
  not_currently_confirmed: "Listing not currently confirmed",
};
export const date = (value: string | null) => value ? new Date(value).toLocaleString() : "Unknown";

export async function api<T>(path: string, options?: { method: string; body: unknown }, signal?: AbortSignal): Promise<T> {
  const response = await fetch("/internal/jobs" + path, {
    method: options?.method,
    headers: options ? { "content-type": "application/json", "x-careerpilot-request": "1" } : undefined,
    body: options ? JSON.stringify(options.body) : undefined,
    cache: "no-store",
    signal,
  });
  if (!response.ok) {
    const data: { code?: string } = await response.json().catch(() => ({}));
    throw new Error(errorMessages[data.code ?? ""] ?? "The local API could not complete the request.");
  }
  return response.json() as Promise<T>;
}


export type Browse = { items: Job[]; total: number };
