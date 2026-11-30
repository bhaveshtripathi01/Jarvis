"use client";

import { FormEvent, useEffect, useState } from "react";
import { Card } from "@/components/ui/card";
import MatchingPanel from "./matching";

type Run = {
  id: string; status: string; attempts: number; jobCount: number | null;
  errorCode: string | null; createdAt: string; finishedAt: string | null;
};
type Source = {
  id: string; provider: string; board: string; company: string; enabled: boolean;
  intervalMinutes: number; nextSyncAt: string; latestRun?: Run;
};
type Job = {
  id: string; provider: string; board: string; sourceKey: string; company: string; title: string; location: string;
  workplace: string; description: string; sourceUrl: string; applyUrl: string; status: string;
  verification: string; freshness: string; postedAt: string | null; updatedAt: string | null;
  firstSeenAt: string; lastCheckedAt: string;
  skills: { name: string; kind: string; evidence: string }[];
};

const field = "w-full rounded border border-border bg-background px-2 py-1";
const button = "rounded border border-border px-3 py-2 text-sm hover:bg-muted disabled:opacity-50";
const providerNames: Record<string, string> = {
  greenhouse: "Greenhouse", lever: "Lever", "lever-eu": "Lever EU", ashby: "Ashby", manual: "Manual import",
};
const errorMessages: Record<string, string> = {
  INVALID_REQUEST: "Check the board identifier, date, URL, or filter values.",
  SOURCE_LIMIT: "The workspace already has 50 registered sources.",
  SOURCE_DISABLED: "Enable this board before scheduling a sync.",
  API_UNAVAILABLE: "The local jobs API could not be reached.",
  BOARD_NOT_FOUND: "The provider could not find this board.",
  PROVIDER_RATE_LIMITED: "The provider delayed this source because of a rate limit.",
  PROVIDER_UNREACHABLE: "The public board could not be reached.",
  PROVIDER_FORMAT: "The provider returned an incomplete or unsupported snapshot.",
  PROVIDER_HTTP_ERROR: "The provider returned an HTTP error.",
  WORKER_INTERRUPTED: "The last sync ended after repeated worker interruptions.",
};
const statuses: Record<string, string> = {
  board_listed: "Listed on public board", unverified: "Unverified manual import",
  not_currently_confirmed: "Listing not currently confirmed",
};
const date = (value: string | null) => value ? new Date(value).toLocaleString() : "Unknown";

async function api<T>(path: string, options?: { method: string; body: unknown }, signal?: AbortSignal): Promise<T> {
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

const newSource = { provider: "greenhouse", board: "", company: "", enabled: true, intervalMinutes: 30 };

export default function JobsWorkspace() {
  const [sources, setSources] = useState<Source[]>([]);
  const [jobs, setJobs] = useState<Job[]>([]);
  const [editing, setEditing] = useState(newSource);
  const [selected, setSelected] = useState("");
  const [details, setDetails] = useState<Job[]>();
  const [history, setHistory] = useState<{ id: string; runs: Run[] }>();
  const [query, setQuery] = useState("");
  const [search, setSearch] = useState("");
  const [status, setStatus] = useState("open");
  const [freshness, setFreshness] = useState("");
  const [offset, setOffset] = useState(0);
  const [refresh, setRefresh] = useState(0);
  const [loading, setLoading] = useState(true);
  const [busy, setBusy] = useState(false);
  const [notice, setNotice] = useState("");
  const [error, setError] = useState("");

  useEffect(() => {
    const controller = new AbortController();
    let timer: ReturnType<typeof setTimeout>;
    async function load() {
      try {
        const params = new URLSearchParams({ q: search, status, freshness, offset: String(offset) });
        const [list, registry] = await Promise.all([
          api<Job[]>("?" + params, undefined, controller.signal),
          api<Source[]>("/sources", undefined, controller.signal),
        ]);
        if (!controller.signal.aborted) {
          setJobs(list);
          setSources(registry);
        }
      } catch (cause) {
        if (!controller.signal.aborted) setError((cause as Error).message);
      } finally {
        if (!controller.signal.aborted) {
          setLoading(false);
          timer = setTimeout(load, 5000);
        }
      }
    }
    void load();
    return () => { controller.abort(); clearTimeout(timer); };
  }, [search, status, freshness, offset, refresh]);

  useEffect(() => {
    if (!selected) return;
    const controller = new AbortController();
    void api<Job[]>("/" + selected, undefined, controller.signal)
      .then((result) => { if (!controller.signal.aborted) setDetails(result); })
      .catch((cause: Error) => { if (!controller.signal.aborted) setError(cause.message); });
    return () => controller.abort();
  }, [selected]);

  async function action(fn: () => Promise<string>) {
    setBusy(true);
    setNotice("");
    setError("");
    try {
      setNotice(await fn());
      setRefresh((n) => n + 1);
    } catch (cause) {
      setError((cause as Error).message);
    } finally {
      setBusy(false);
    }
  }

  function importJob(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const form = event.currentTarget;
    const values = Object.fromEntries(new FormData(form));
    for (const key of ["postedAt", "expiresAt"]) {
      if (values[key]) values[key] = new Date(String(values[key])).toISOString();
    }
    void action(async () => {
      await api("/imports", { method: "POST", body: values });
      form.reset();
      setOffset(0);
      return "Imported listing saved.";
    });
  }

  return <div className="space-y-6">
    <h1 className="text-3xl font-semibold">Job discovery</h1>
    <MatchingPanel />
    {error && <p role="alert" className="rounded border border-red-500/60 p-3">{error}</p>}
    <p role="status" className="text-sm">{busy ? "Saving…" : notice}</p>
    <Card className="space-y-3">
      <h2 className="text-lg font-semibold">Jobs</h2>
      <form className="grid gap-3 sm:grid-cols-4" onSubmit={(event) => {
        event.preventDefault();
        setLoading(true);
        setSearch(query.trim());
        setOffset(0);
        setRefresh((n) => n + 1);
      }}>
        <label className="text-sm sm:col-span-2">Search
          <input className={field} value={query} maxLength={200} onChange={(event) => setQuery(event.target.value)} />
        </label>
        <label className="text-sm">Status
          <select className={field} value={status} onChange={(event) => {
            setStatus(event.target.value); setOffset(0);
          }}><option value="open">Open</option><option value="closed">Closed</option><option value="all">All statuses</option></select>
        </label>
        <label className="text-sm">Publication
          <select className={field} value={freshness} onChange={(event) => {
            setFreshness(event.target.value); setOffset(0);
          }}><option value="">Any date</option><option value="recent">Past 24 hours</option><option value="unknown">Unknown date</option></select>
        </label>
        <div><button className={button}>Search jobs</button></div>
      </form>
      {loading ? <p role="status">Loading listings…</p> : !jobs.length ? <p>No listings match these filters.</p> :
        <ul className="space-y-2">{jobs.map((job) => <li className="border-b border-border pb-2" key={job.id}>
          <button className="text-left font-medium text-primary hover:underline" aria-expanded={selected === job.id}
            onClick={() => { setDetails(undefined); setSelected((id) => id === job.id ? "" : job.id); }}>{job.title}</button>
          <p className="text-sm">{job.company} · {job.location || "Location unknown"}{job.workplace ? ` · ${job.workplace}` : ""}</p>
          <p className="text-sm text-muted-foreground">{statuses[job.verification]} · Published {date(job.postedAt)}</p>
          {selected === job.id && <div className="my-3 space-y-3 border-l border-border pl-4">
            {!details ? <p role="status">Loading source details…</p> : details.map((item) => <section className="space-y-2 break-words" key={JSON.stringify([item.provider, item.board, item.sourceKey])}>
              <h3 className="font-medium">{providerNames[item.provider]} · {item.status}</h3>
              <p className="text-sm">First seen {date(item.firstSeenAt)} · Checked {date(item.lastCheckedAt)}</p>
              <p className="text-sm">Published {date(item.postedAt)} · Provider update {date(item.updatedAt)}</p>
              <div className="flex flex-wrap gap-3">
                <a className={button} href={item.sourceUrl} target="_blank" rel="noopener noreferrer">Open source</a>
                <a className={button} href={item.applyUrl} target="_blank" rel="noopener noreferrer">Open application</a>
              </div>
              {item.skills.length > 0 && <details><summary>Recognized skills</summary>
                <ul className="list-disc pl-5 text-sm">{item.skills.map((skill) => <li key={skill.name + skill.kind}>
                  <strong>{skill.name}</strong> · {skill.kind} · {skill.evidence}
                </li>)}</ul>
              </details>}
              {item.description && <details><summary>Job description</summary>
                <p className="whitespace-pre-wrap text-sm">{item.description}</p>
              </details>}
            </section>)}
          </div>}
        </li>)}</ul>}
      <div className="flex gap-2">
        {offset > 0 && <button className={button} onClick={() => setOffset(offset - 25)}>Previous</button>}
        {jobs.length === 25 && <button className={button} onClick={() => setOffset(offset + 25)}>Next</button>}
      </div>
    </Card>
    <Card className="space-y-3">
      <h2 className="text-lg font-semibold">Public boards</h2>
      <p className="text-sm text-muted-foreground">Use an employer’s public board identifier. Syncs run while CareerPilot is running.</p>
      <form className="grid gap-3 sm:grid-cols-2" onSubmit={(event) => {
        event.preventDefault();
        void action(async () => {
          await api("/sources", { method: "PUT", body: editing });
          setEditing(newSource);
          return "Source saved.";
        });
      }}>
        <label className="text-sm">Provider
          <select className={field} value={editing.provider} onChange={(event) => setEditing({ ...editing, provider: event.target.value })}>
            {Object.entries(providerNames).filter(([key]) => key !== "manual").map(([key, name]) => <option key={key} value={key}>{name}</option>)}
          </select>
        </label>
        <label className="text-sm">Board identifier
          <input className={field} required maxLength={80} value={editing.board} onChange={(event) => setEditing({ ...editing, board: event.target.value })} />
        </label>
        <label className="text-sm">Company
          <input className={field} required maxLength={200} value={editing.company} onChange={(event) => setEditing({ ...editing, company: event.target.value })} />
        </label>
        <label className="text-sm">Sync interval in minutes
          <input className={field} type="number" min={15} max={10080} required value={editing.intervalMinutes}
            onChange={(event) => setEditing({ ...editing, intervalMinutes: Number(event.target.value) })} />
        </label>
        <label className="text-sm"><input type="checkbox" checked={editing.enabled} onChange={(event) => setEditing({ ...editing, enabled: event.target.checked })} /> Enabled</label>
        <div><button className={button} disabled={busy}>Save source</button></div>
      </form>
      {!sources.length && <p>No boards registered.</p>}
      {sources.map((source) => <div key={source.id} className="space-y-2 border-t border-border pt-3">
        <h3 className="font-medium">{source.company} · {providerNames[source.provider]} / {source.board}</h3>
        <p className="text-sm">{source.enabled ? `Next scheduled ${date(source.nextSyncAt)}` : "Disabled"} · {source.latestRun?.status ?? "No sync yet"}
          {source.latestRun?.jobCount != null && ` · ${source.latestRun.jobCount} listings`}</p>
        {source.latestRun?.errorCode && <p className="text-sm">{errorMessages[source.latestRun.errorCode] ?? source.latestRun.errorCode}</p>}
        <div className="flex flex-wrap gap-2">
          <button className={button} onClick={() => setEditing({
            provider: source.provider, board: source.board, company: source.company, enabled: source.enabled, intervalMinutes: source.intervalMinutes,
          })}>Edit source</button>
          <button className={button} disabled={busy || !source.enabled} onClick={() => void action(async () => {
            await api("/discover", { method: "POST", body: { sourceId: source.id } });
            return "Sync queued or already active. Source pacing still applies.";
          })}>Queue sync</button>
          <button className={button} disabled={busy} onClick={() => void action(async () => {
            setHistory({ id: source.id, runs: await api<Run[]>(`/sources/${source.id}/runs`) });
            return "Sync history loaded.";
          })}>View sync history</button>
        </div>
        {history?.id === source.id && <ul className="list-disc pl-5 text-sm">
          {history.runs.map((run) => <li key={run.id}>{date(run.createdAt)} · {run.status} · {run.attempts} attempts
            {run.jobCount != null && ` · ${run.jobCount} listings`}
            {run.errorCode && ` · ${errorMessages[run.errorCode] ?? run.errorCode}`}</li>)}
          {!history.runs.length && <li>No sync runs.</li>}
        </ul>}
      </div>)}
    </Card>
    <Card className="space-y-3">
      <h2 className="text-lg font-semibold">Import a listing</h2>
      <p className="text-sm text-muted-foreground">Paste a public listing or one from an alert you’re authorized to use. CareerPilot stores the supplied link without fetching it.</p>
      <form className="grid gap-3 sm:grid-cols-2" onSubmit={importJob}>
        <label className="text-sm">Company<input className={field} name="company" required maxLength={200} /></label>
        <label className="text-sm">Title<input className={field} name="title" required maxLength={240} /></label>
        <label className="text-sm">Location<input className={field} name="location" maxLength={400} /></label>
        <label className="text-sm">Workplace<select className={field} name="workplace">
          <option value="">Unknown</option><option value="remote">Remote</option><option value="hybrid">Hybrid</option><option value="onsite">On-site</option>
        </select></label>
        <label className="text-sm sm:col-span-2">Source HTTPS URL<input className={field} name="sourceUrl" type="url" required maxLength={2048} /></label>
        <label className="text-sm sm:col-span-2">Application HTTPS URL<input className={field} name="applyUrl" type="url" maxLength={2048} /></label>
        <label className="text-sm">Publication date and time<input className={field} name="postedAt" type="datetime-local" /></label>
        <label className="text-sm">Expiry date and time<input className={field} name="expiresAt" type="datetime-local" /></label>
        <label className="text-sm sm:col-span-2">Description<textarea className={field} name="description" rows={4} maxLength={30000} /></label>
        <div><button className={button} disabled={busy}>Import listing</button></div>
      </form>
    </Card>
  </div>;
}
