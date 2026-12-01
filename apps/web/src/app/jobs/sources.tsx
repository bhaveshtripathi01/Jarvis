"use client";

import { useState, type FormEvent } from "react";
import { api, date, errorMessages, providerNames, type Source, type Run } from "./data";

const field = "ui-field";
const button = "ui-button";
const newSource = { provider: "greenhouse", board: "", company: "", enabled: true, intervalMinutes: 360 };

export function JobSourceForm({ sources, onChange, mode }: { sources: Source[]; onChange: () => void; mode: "sources" | "import" }) {
  const [editing, setEditing] = useState(newSource);
  const [history, setHistory] = useState<{ id: string; runs: Run[] }>();
  const [busy, setBusy] = useState(false);
  const [notice, setNotice] = useState("");
  const [error, setError] = useState("");
  async function action(fn: () => Promise<string>) {
    setBusy(true); setNotice(""); setError("");
    try { setNotice(await fn()); onChange(); }
    catch (cause) { setError((cause as Error).message); }
    finally { setBusy(false); }
  }
  function importJob(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const form = event.currentTarget;
    const values = Object.fromEntries(new FormData(form));
    for (const key of ["postedAt", "expiresAt"]) {
      if (values[key]) values[key] = new Date(String(values[key])).toISOString();
    }
    void action(async () => {
      await api("/imports", { method: "POST", body: values }); form.reset(); return "Imported listing saved.";
    });
  }
  return <div className="space-y-4">
    <p className="text-sm text-muted-foreground">{mode === "sources"
      ? "Add an employer’s public ATS board and manage synchronization. Keyword search uses only stored jobs."
      : "Enter a public listing or an authorized alert. Jarvis stores the link without visiting it."}</p>
    {error && <p className="notice notice-error" role="alert">{error}</p>}
    {notice && <p className="notice" role="status">{notice}</p>}
    {mode === "sources" ? <>
      <form className="grid gap-3 sm:grid-cols-2" onSubmit={(event) => {
        event.preventDefault();
        void action(async () => {
          await api("/sources", { method: "PUT", body: editing });
          setEditing(newSource);
          return "Source saved.";
        });
      }}>
        <label className="ui-label">Provider
          <select className={field} value={editing.provider} onChange={(event) => setEditing({ ...editing, provider: event.target.value,
            board: event.target.value === "himalayas" ? "india" : editing.provider === "himalayas" ? "" : editing.board,
            company: event.target.value === "himalayas" ? "Himalayas" : editing.provider === "himalayas" ? "" : editing.company,
            intervalMinutes: event.target.value === "himalayas" ? Math.max(60, editing.intervalMinutes) : editing.intervalMinutes })}>
            {Object.entries(providerNames).filter(([key]) => key !== "manual").map(([key, name]) => <option key={key} value={key}>{name}</option>)}
          </select>
        </label>
        <label className="ui-label">Board identifier
          <input className={field} required maxLength={80} value={editing.provider === "himalayas" ? "india" : editing.board}
            readOnly={editing.provider === "himalayas"} onChange={(event) => setEditing({ ...editing, board: event.target.value })} />
        </label>
        <label className="ui-label">Company
          <input className={field} required maxLength={200} value={editing.company} onChange={(event) => setEditing({ ...editing, company: event.target.value })} />
        </label>
        <label className="ui-label">Sync interval in minutes
          <input className={field} type="number" min={editing.provider === "himalayas" ? 60 : 15} max={10080} required value={editing.intervalMinutes}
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
        <p className="text-xs text-muted-foreground">Last success: {date(source.lastSuccessAt ?? null)} · Last attempt: {date(source.lastAttemptAt ?? null)} · Failures: {source.failureCount} · Last sync: {source.lastDurationMs} ms</p>
        <p className="text-xs text-muted-foreground">Last sync counts: {source.lastFetchedCount} fetched, {source.lastInsertedCount} new, {source.lastUpdatedCount} changed, {source.lastClosedCount} closed</p>
        {source.geographicRelevance && <p className="text-sm">{source.geographicRelevance}</p>}
        {source.restrictions && <p className="text-xs text-muted-foreground">Source terms: {source.restrictions}</p>}
        <div className="flex flex-wrap gap-3 text-xs">
          {source.careersUrl && <a className="section-link" href={source.careersUrl} target="_blank" rel="noopener noreferrer">Employer careers page</a>}
          {source.endpointUrl && <a className="section-link" href={source.endpointUrl} target="_blank" rel="noopener noreferrer">Feed endpoint</a>}
          {source.verifiedAt && <span>Endpoint verified {date(source.verifiedAt)}</span>}
        </div>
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
            {run.jobCount != null && ` · ${run.fetchedCount} fetched, ${run.insertedCount} new, ${run.updatedCount} changed, ${run.closedCount} closed · ${run.durationMs} ms`}
            {run.errorCode && ` · ${errorMessages[run.errorCode] ?? run.errorCode}`}</li>)}
          {!history.runs.length && <li>No sync runs.</li>}
        </ul>}
      </div>)}
    </> : <form className="grid gap-3 sm:grid-cols-2" onSubmit={importJob}>
        <label className="ui-label">Company<input className={field} name="company" required maxLength={200} /></label>
        <label className="ui-label">Title<input className={field} name="title" required maxLength={240} /></label>
        <label className="ui-label">Location<input className={field} name="location" maxLength={400} /></label>
        <label className="ui-label">Workplace<select className={field} name="workplace">
          <option value="">Unknown</option><option value="remote">Remote</option><option value="hybrid">Hybrid</option><option value="onsite">On-site</option>
        </select></label>
        <label className="ui-label sm:col-span-2">Source HTTPS URL<input className={field} name="sourceUrl" type="url" required maxLength={2048} /></label>
        <label className="ui-label sm:col-span-2">Application HTTPS URL<input className={field} name="applyUrl" type="url" maxLength={2048} /></label>
        <label className="ui-label">Publication date and time<input className={field} name="postedAt" type="datetime-local" /></label>
        <label className="ui-label">Expiry date and time<input className={field} name="expiresAt" type="datetime-local" /></label>
        <label className="ui-label sm:col-span-2">Description<textarea className={field} name="description" rows={4} maxLength={30000} /></label>
        <div><button className={button} disabled={busy}>Import listing</button></div>
      </form>}
  </div>;
}
