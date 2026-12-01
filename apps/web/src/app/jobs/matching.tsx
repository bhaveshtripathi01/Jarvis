"use client";

import { HimalayasCredit } from "@/components/workspace/himalayas-credit";

import { FormEvent, useEffect, useState } from "react";
import { AnimatePresence } from "motion/react";
import * as m from "motion/react-m";
import { Card } from "@/components/ui/card";
import { CompanyMark, Empty, Pill, Skeleton, TextLink } from "@/components/workspace/primitives";
import { SaveJob } from "@/components/workspace/save-job";
import { Dialog } from "@/components/workspace/dialog";
import { MotionDisclosure } from "@/components/workspace/disclosure";
import { NumberTicker } from "@/components/workspace/number-ticker";
import { motionTransitions } from "@/lib/motion";
import Link from "next/link";

type Choice = { values?: string[]; strict?: boolean };
const choiceFields = [
  ["titles", "Target job titles"], ["technologies", "Preferred technologies"],
  ["levels", "Seniority levels"], ["locations", "Preferred locations"],
  ["workplaces", "Workplace modes"], ["employment", "Employment types"], ["companies", "Preferred companies"],
] as const;
type ChoiceKey = typeof choiceFields[number][0];
type Preferences = Partial<Record<ChoiceKey, Choice>> & {
  excludedCompanies?: string[];
  salaryMin?: number;
  salaryCurrency?: string;
  salaryStrict?: boolean;
  currentLocation?: string;
  relocation?: boolean | null;
  needsSponsorship?: boolean | null;
  confirmedExperienceMonths?: number | null;
};
export type Settings = {
  profileVersion: string;
  profileRevision: number;
  preferenceVersion: number;
  scoringVersion: number;
  preferences: Preferences;
  weights: number[];
  algorithm: string;
  paused: boolean;
  profiles: { id: string; filename: string; number: number; revision: number }[];
};
type Source = { page?: number; paragraph: number; text: string };
type Finding = {
  requirement: { kind: string; mode: string; options?: string[]; evidence: string; uncertain?: boolean; min?: number; max?: number };
  state: string;
  matched?: string;
  candidateEvidence?: Source;
  candidateStatement?: string;
};
export type Match = {
  jobId: string; jobRevision: string; profileRevision: number; preferenceVersion: number; scoringVersion: number;
  job: { title: string; company: string; location: string; workplace: string; applyUrl: string; url: string };
  match: {
    score: number; eligibility: string; coverage: number; confidence: number; priority: string; explanation: string;
    findings?: Finding[];
    components: { name: string; value: number | null; weight: number; effectiveWeight: number; coverage: number }[];
  };
  saved: boolean;
  employment?: string;
  skills?: string[];
  requirements?: { items: Finding["requirement"][] };
};
type Run = { id: string; status: string; processed: number; retries: number; errorCode: string | null };

const components = ["Required skills", "Preferred skills", "Experience", "Role and projects", "Education", "Preferences"];
const eligibility: Record<string, string> = {
  eligible: "Eligible", potentially_eligible: "Potentially eligible",
  confirmed_mismatch: "Confirmed mismatch", insufficient_information: "Insufficient information",
};
const state: Record<string, string> = {
  matched: "Documented match", not_evidenced: "No supporting profile evidence",
  inferred_only: "Inferred only", transferable: "Related skill", ambiguous: "Ambiguous",
  unknown: "Unknown", confirmed_mismatch: "Confirmed mismatch", not_required: "Optional or explicitly negated",
  not_aligned: "Preference not met", duration_aligned_relevance_unverified: "Duration aligns, relevance unverified",
  documented_duration_below_requirement: "Documented duration is below the stated range",
};
const hints: Partial<Record<ChoiceKey, string>> = {
  levels: "intern, junior, mid, senior, principal",
  workplaces: "remote, hybrid, onsite",
  employment: "full-time, part-time, contract, internship",
};
const errors: Record<string, string> = {
  PROFILE_REQUIRED: "Choose a resume version with a processed profile.",
  INVALID_REQUEST: "Check the form values. Six positive weights must total 100.",
  NOT_FOUND: "This result is unavailable or being recomputed.",
  API_UNAVAILABLE: "The local matching API is unavailable.",
};
const button = "ui-button";
const field = "ui-field";
const split = (s: FormDataEntryValue | null) => String(s ?? "").split("\n").map((v) => v.trim()).filter(Boolean);
const triState = (value: FormDataEntryValue | null) => value === "yes" ? true : value === "no" ? false : null;
const boolValue = (value: boolean | null | undefined) => value == null ? "" : value ? "yes" : "no";

class MatchError extends Error {
  constructor(readonly status: number, code?: string) {
    super(errors[code ?? ""] ?? "The local matching request could not complete.");
  }
}
export async function api<T>(path: string, signal?: AbortSignal, method = "GET", payload?: unknown): Promise<T> {
  const response = await fetch("/internal/matching" + path, {
    method, signal, cache: "no-store",
    headers: method === "GET" ? undefined : { "content-type": "application/json", "x-careerpilot-request": "1" },
    body: payload === undefined ? undefined : JSON.stringify(payload),
  });
  if (!response.ok) {
    const body: { code?: string } = await response.json().catch(() => ({}));
    throw new MatchError(response.status, body.code);
  }
  return response.json() as Promise<T>;
}

export function ScoreDetails({ item }: { item: Match }) {
  const { job, match } = item;
  return <article className="space-y-3 rounded border border-border p-3">
    <h3 className="font-semibold">{job.title} · {job.company}</h3>
    <p>{match.explanation}</p>
    <p className="text-sm"><NumberTicker value={match.score} suffix="/100" accessibleLabel={`${match.score} out of 100 compatibility`} /> · {eligibility[match.eligibility]} · {match.confidence}% confidence · {match.coverage}% coverage</p>
    <ul className="space-y-1 text-sm">
      {match.components.map((c, i) => <li key={c.name}>
        {components[i]} · {c.value == null ? "Not applicable" : `${c.value}/100 · ${c.effectiveWeight}% weight · ${c.coverage}% coverage`}
      </li>)}
    </ul>
    <MotionDisclosure title="Requirements and evidence" count={(match.findings ?? []).length}>
      <ul className="mt-2 space-y-2 text-sm">
        {(match.findings ?? []).map((finding, i) => <li key={i} className="border-t border-border pt-2">
          <p><strong>{finding.requirement.options?.join(" or ") ?? finding.requirement.kind.replaceAll("_", " ")}</strong>
            {" · "}{finding.requirement.mode} · {state[finding.state] ?? finding.state.replaceAll("_", " ")}</p>
          <p className="break-words">{finding.requirement.evidence}</p>
          {finding.requirement.uncertain && <p>Review the source wording.</p>}
          {finding.candidateEvidence && <p className="break-words">Resume {finding.candidateEvidence.page ? `page ${finding.candidateEvidence.page}, ` : ""}
            paragraph {finding.candidateEvidence.paragraph} · {finding.candidateEvidence.text}</p>}
          {finding.candidateStatement && <p className="break-words">Confirmed input · {finding.candidateStatement}</p>}
        </li>)}
      </ul>
    </MotionDisclosure>
    {item.requirements?.items.length ? <MotionDisclosure title="Extracted job requirements" count={item.requirements.items.length}>
      <ul className="mt-2 space-y-1 text-sm">
        {item.requirements.items.map((requirement, i) => <li key={i}>
          <strong>{requirement.kind.replaceAll("_", " ")}</strong> · {requirement.mode} · {requirement.evidence}
          {requirement.uncertain && " · Review wording"}
        </li>)}
      </ul>
    </MotionDisclosure> : null}
    <div className="flex flex-wrap gap-3">
      {job.applyUrl && <a href={job.applyUrl} target="_blank" rel="noopener noreferrer" className="text-primary underline">Open application</a>}
      <HimalayasCredit url={job.url} />
    </div>
  </article>;
}

function PreferenceForm({ settings, busy, submit }: {
  settings: Settings; busy: boolean; submit: (event: FormEvent<HTMLFormElement>) => void;
}) {
  const p = settings.preferences;
  return <form onSubmit={submit} className="mt-3 grid gap-3 sm:grid-cols-2">
    <label className="text-sm sm:col-span-2">Resume version
      <select name="profileVersion" className={field} defaultValue={settings.profileVersion}>
        <option value="">Choose a processed resume</option>
        {settings.profiles.map((v) => <option key={v.id} value={v.id}>{v.filename} · version {v.number} · revision {v.revision}</option>)}
      </select>
    </label>
    <p className="text-sm text-muted-foreground sm:col-span-2">Enter one value per line. Strict requirements appear in the eligibility review.</p>
    {choiceFields.map(([key, label]) => <div key={key}>
      <label className="block text-sm">{label}
        <textarea className={field} name={key} rows={2} maxLength={3200} defaultValue={p[key]?.values?.join("\n")} />
      </label>
      {hints[key] && <p className="text-xs text-muted-foreground">{hints[key]}</p>}
      <label className="text-sm"><input type="checkbox" name={key + "Strict"} aria-label={`Require ${label.toLowerCase()}`} defaultChecked={p[key]?.strict} /> Strict</label>
    </div>)}
    <label className="text-sm">Excluded companies
      <textarea className={field} name="excludedCompanies" rows={2} maxLength={3200} defaultValue={p.excludedCompanies?.join("\n")} />
    </label>
    <label className="text-sm">Current location
      <input className={field} name="currentLocation" maxLength={150} defaultValue={p.currentLocation} />
    </label>
    <label className="text-sm">Willing to relocate
      <select className={field} name="relocation" defaultValue={boolValue(p.relocation)}>
        <option value="">Unspecified</option><option value="yes">Yes</option><option value="no">No</option>
      </select>
    </label>
    <label className="text-sm">Need visa sponsorship
      <select className={field} name="needsSponsorship" defaultValue={boolValue(p.needsSponsorship)}>
        <option value="">Unspecified</option><option value="yes">Yes</option><option value="no">No</option>
      </select>
    </label>
    <label className="text-sm">Confirmed overall professional experience (months)
      <input className={field} name="confirmedExperienceMonths" type="number" min={0} max={960} defaultValue={p.confirmedExperienceMonths ?? ""} />
    </label>
    <label className="text-sm">Minimum annual salary
      <input className={field} name="salaryMin" type="number" min={0} max={100000000} defaultValue={p.salaryMin || ""} />
    </label>
    <div>
      <label className="block text-sm">Salary currency
        <select className={field} name="salaryCurrency" defaultValue={p.salaryCurrency ?? ""}>
          <option value="">Unspecified</option>
          {["USD", "EUR", "GBP", "CAD", "INR"].map((v) => <option key={v}>{v}</option>)}
        </select>
      </label>
      <label className="text-sm"><input type="checkbox" name="salaryStrict" defaultChecked={p.salaryStrict} /> Strict salary</label>
    </div>
    <fieldset className="grid gap-2 sm:col-span-2 sm:grid-cols-3">
      <legend className="mb-2 text-sm">Scoring weights (total 100)</legend>
      {components.map((label, i) => <label key={label} className="text-sm">{label}
        <input className={field} name={`weight${i}`} required type="number" min={1} max={100} defaultValue={settings.weights[i]} />
      </label>)}
    </fieldset>
    <div><button className={button} disabled={busy}>Save matching preferences</button></div>
  </form>;
}

export default function MatchingPanel({ preferencesOnly = false }: { preferencesOnly?: boolean }) {
  const [settings, setSettings] = useState<Settings>();
  const [jobs, setJobs] = useState<Match[]>([]);
  const [runs, setRuns] = useState<Run[]>([]);
  const [detail, setDetail] = useState<Match>();
  const [comparison, setComparison] = useState<Match[]>([]);
  const [picked, setPicked] = useState<string[]>([]);
  const [showCompare, setShowCompare] = useState(false);
  const [open, setOpen] = useState("");
  const [status, setStatus] = useState("");
  const [confidence, setConfidence] = useState("0");
  const [minimum, setMinimum] = useState("0");
  const [saved, setSaved] = useState(false);
  const [offset, setOffset] = useState(0);
  const [refresh, setRefresh] = useState(0);
  const [loading, setLoading] = useState(true);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");

  useEffect(() => {
    const controller = new AbortController();
    let timer: ReturnType<typeof setTimeout>;
    const signal = controller.signal;
    const optional = async <T,>(path: string): Promise<T | undefined> => {
      if (!path) return;
      try { return await api<T>(path, signal); }
      catch (e) { if (e instanceof MatchError && e.status === 404) return; throw e; }
    };
    async function load() {
      try {
        const params = new URLSearchParams({ eligibility: status, confidence, minScore: minimum, offset: String(offset), saved: String(saved) });
        const [config, rows, history, item, compared] = await Promise.all([
          api<Settings>("/preferences", signal), api<Match[]>("/recommendations?" + params, signal), api<Run[]>("/runs", signal),
          optional<Match>(open ? "/matches/" + open : ""),
          optional<Match[]>(showCompare && picked.length >= 2 ? "/compare?ids=" + picked.join(",") : ""),
        ]);
        if (!signal.aborted) {
          setSettings(config); setJobs(rows); setRuns(history); setDetail(item); setComparison(compared ?? []);
        }
      } catch (cause) {
        if (!signal.aborted) setError((cause as Error).message);
      } finally {
        if (!signal.aborted) {
          setLoading(false);
          timer = setTimeout(load, 4000);
        }
      }
    }
    void load();
    return () => { controller.abort(); clearTimeout(timer); };
  }, [open, status, confidence, minimum, saved, offset, refresh, showCompare, picked]);

  async function action(fn: () => Promise<string>) {
    setBusy(true); setError(""); setNotice("");
    try { setNotice(await fn()); setRefresh((value) => value + 1); }
    catch (cause) { setError((cause as Error).message); }
    finally { setBusy(false); }
  }

  function savePreferences(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const form = new FormData(event.currentTarget);
    const preferences: Preferences = {
      excludedCompanies: split(form.get("excludedCompanies")),
      salaryMin: Number(form.get("salaryMin")),
      salaryCurrency: String(form.get("salaryCurrency")),
      salaryStrict: form.has("salaryStrict"),
      currentLocation: String(form.get("currentLocation")),
      relocation: triState(form.get("relocation")),
      needsSponsorship: triState(form.get("needsSponsorship")),
      confirmedExperienceMonths: form.get("confirmedExperienceMonths") === "" ? null : Number(form.get("confirmedExperienceMonths")),
    };
    for (const [key] of choiceFields) preferences[key] = { values: split(form.get(key)), strict: form.has(key + "Strict") };
    void action(async () => {
      const config = await api<Settings>("/preferences", undefined, "PUT", {
        profileVersion: form.get("profileVersion"), preferences, weights: components.map((_, i) => Number(form.get(`weight${i}`))),
      });
      setSettings(config); setOpen(""); setPicked([]); setShowCompare(false); setOffset(0);
      setJobs([]); setDetail(undefined); setComparison([]);
      return "Preferences saved.";
    });
  }

  const active = runs.find((run) => run.status === "running" || run.status === "queued");
  return <Card className="space-y-4">
    <div className="section-header"><h2>{preferencesOnly ? "Matching preferences" : "Personalized recommendations"}</h2>
      {!preferencesOnly && <Link className="section-link" href="/settings">Career preferences</Link>}
    </div>
    {!preferencesOnly && <p className="text-sm text-muted-foreground">Compatibility measures documented alignment. Review eligibility and evidence before applying.</p>}
    {error && <p role="alert" className="notice notice-error">{error}</p>}
    <p role="status" className="text-sm">{busy ? "Working…" : notice}</p>
    {preferencesOnly && (settings ? <PreferenceForm key={`${settings.profileVersion}/${settings.preferenceVersion}/${settings.scoringVersion}`}
        settings={settings} busy={busy} submit={savePreferences} /> : loading && <Skeleton />)}
    {!preferencesOnly && <>
    {settings?.profileVersion && <div className="flex flex-wrap gap-2">
      <button className={button} disabled={busy} onClick={() => void action(async () => {
        const run = await api<Run>("/runs", undefined, "POST");
        return run.status === "completed" ? "Current matches already reflect the latest inputs." : "Matching run requested.";
      })}>Refresh matches</button>
      {active && <button className={button} disabled={busy} onClick={() => void action(async () => {
        await api(`/runs/${active.id}/cancel`, undefined, "POST");
        return "Matching paused. Refresh matches to resume.";
      })}>Cancel run</button>}
      <span className="self-center text-sm" role="status">{settings.paused ? "Paused" : runs[0] ?
        `${runs[0].status} · ${runs[0].processed} processed · ${runs[0].retries} retries` : "Waiting for matching run"}</span>
    </div>}
    {runs[0]?.errorCode && <p className="text-sm" role="status">Matching was interrupted or could not complete a batch. Check the run status or request a refresh.</p>}
    {settings?.profileVersion && <div className="grid gap-2 sm:grid-cols-4">
      <label className="text-sm">Eligibility
        <select className={field} value={status} onChange={(e) => { setStatus(e.target.value); setOffset(0); }}>
          <option value="">All</option>{Object.entries(eligibility).map(([key, label]) => <option key={key} value={key}>{label}</option>)}
        </select>
      </label>
      <label className="text-sm">Minimum score
        <select className={field} value={minimum} onChange={(e) => { setMinimum(e.target.value); setOffset(0); }}>
          {[0, 50, 65, 80, 90].map((v) => <option key={v}>{v}</option>)}
        </select>
      </label>
      <label className="text-sm">Minimum confidence
        <select className={field} value={confidence} onChange={(e) => { setConfidence(e.target.value); setOffset(0); }}>
          {[0, 50, 70, 90].map((v) => <option key={v}>{v}</option>)}
        </select>
      </label>
      <label className="self-center text-sm">
        <input type="checkbox" checked={saved} onChange={(e) => { setSaved(e.target.checked); setOffset(0); }} /> Saved jobs
      </label>
    </div>}
    {!preferencesOnly && picked.length >= 2 && <button className="ui-button ui-primary" onClick={() => setShowCompare(true)}>Compare {picked.length} jobs</button>}
    {loading ? <Skeleton /> :
      !settings?.profileVersion ? <Empty title="Set up recommendations" action={<TextLink href="/settings">Open settings</TextLink>}>Choose a processed resume and set your career preferences.</Empty> :
        jobs.length === 0 ? <Empty title={active ? "Matching in progress" : "No current recommendations"}>Open jobs are ranked as matching completes. Try another filter or browse stored jobs.</Empty> :
        <ul className="space-y-3">{jobs.map((row) => <li key={row.jobId} className="border-t border-border pt-2">
          <div className="flex flex-wrap items-start gap-3">
            <CompanyMark company={row.job.company} />
            <div className="min-w-0 flex-1">
              <button className="job-title text-left" aria-expanded={open === row.jobId}
                onClick={() => { setDetail(undefined); setOpen(open === row.jobId ? "" : row.jobId); }}>{row.job.title}</button>
              <p className="break-words text-sm text-muted-foreground">{row.job.company} · {row.job.location || "Location unknown"}{row.employment ? " · " + row.employment : ""}</p>
              <HimalayasCredit url={row.job.url} />
            </div>
            <Pill tone="accent"><NumberTicker value={row.match.score} suffix="/100" accessibleLabel={`${row.match.score} out of 100 compatibility`} /></Pill>
            <SaveJob id={row.jobId} saved={row.saved} onChange={() => setRefresh((value) => value + 1)} />
          </div>
          <div className="mt-2 flex flex-wrap items-center gap-3">
            <Pill tone={row.match.eligibility === "eligible" ? "success" : row.match.eligibility === "confirmed_mismatch" ? "warning" : "neutral"}>{eligibility[row.match.eligibility]}</Pill>
            <span className="text-sm text-muted-foreground">{row.match.confidence}% confidence · {row.match.priority} priority</span>
            <label className="text-sm"><input type="checkbox" checked={picked.includes(row.jobId)}
              disabled={picked.length >= 3 && !picked.includes(row.jobId)}
              onChange={(e) => {
                setShowCompare(false);
                setPicked((values) => e.target.checked ? [...values, row.jobId] : values.filter((v) => v !== row.jobId));
              }} /> Compare</label>
          </div>
          <AnimatePresence initial={false}>
            {open === row.jobId && <m.div key={row.jobId} initial={{ opacity: 0, height: 0 }} animate={{ opacity: 1, height: "auto" }}
              exit={{ opacity: 0, height: 0 }} transition={motionTransitions.standard} className="overflow-hidden">
              <div className="pt-2">{detail && detail.jobId === row.jobId ? <ScoreDetails item={detail} /> :
                <p className="text-sm" role="status">Loading current evidence…</p>}</div>
            </m.div>}
          </AnimatePresence>
        </li>)}</ul>}
    <div className="flex flex-wrap gap-2">
      {offset > 0 && <button className={button} onClick={() => setOffset(offset - 15)}>Previous recommendations</button>}
      {jobs.length === 15 && <button className={button} onClick={() => setOffset(offset + 15)}>More recommendations</button>}
    </div>
    {showCompare && <Dialog title="Compare recommendations" wide close={() => setShowCompare(false)}>
      <div className="grid gap-3 md:grid-cols-2" aria-label="Job comparison">
        {comparison.length ? comparison.map((row) => <ScoreDetails key={row.jobId} item={row} />) :
          <p role="status">Waiting for current results for all selected jobs.</p>}
      </div>
    </Dialog>}
    </>}
  </Card>;
}
