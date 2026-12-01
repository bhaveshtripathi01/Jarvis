"use client";

import { useEffect, useState } from "react";
import Link from "next/link";
import { ScoreDetails } from "@/app/jobs/matching";
import { MotionDisclosure } from "@/components/workspace/disclosure";
import { Pill } from "@/components/workspace/primitives";
import { fields, request, warnings, type Claim, type MatchResponse, type Review } from "./data";

export function ReviewEditor({ assetId, review, onEvidence, reload }: {
  assetId: string;
  review: Review;
  onEvidence: (claim: Claim) => void;
  reload: () => Promise<void>;
}) {
  const [values, setValues] = useState(() => Object.fromEntries(fields.map(([key]) => [key, review.extraction.fields[key]?.value ?? ""])));
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const [acknowledged, setAcknowledged] = useState(false);
  const [match, setMatch] = useState<MatchResponse>();
  const [matchError, setMatchError] = useState("");
  const [matchRetry, setMatchRetry] = useState(0);

  const path = `/${assetId}/opportunities/${review.opportunity}`;
  const changes = Object.fromEntries(fields.filter(([key]) => values[key] !== (review.extraction.fields[key]?.value ?? ""))
    .map(([key]) => [key, values[key] || null]));
  const dirty = Object.keys(changes).length > 0;
  const imported = review.status === "imported";

  useEffect(() => {
    if (!review.jobId) return;
    const controller = new AbortController();
    let timer: ReturnType<typeof setTimeout>;
    async function load() {
      try {
        const next = await request<MatchResponse>(path + "/match", { signal: controller.signal });
        if (controller.signal.aborted) return;
        setMatch(next);
        setMatchError("");
        timer = setTimeout(load, next.status === "ready" ? 6000 : 2500);
      } catch (cause) {
        if (!controller.signal.aborted) setMatchError((cause as Error).message);
      }
    }
    void load();
    return () => { controller.abort(); clearTimeout(timer); };
  }, [path, review.jobId, matchRetry]);

  function action(kind: "edit" | "confirm" | "import") {
    setBusy(true);
    setNotice("");
    setError("");
    void (async () => {
      try {
        await request<Review>(path + (kind === "edit" ? "" : "/" + kind), {
          method: kind === "edit" ? "PATCH" : "POST",
          body: kind === "edit" ? { revision: review.revision, fields: changes } : { revision: review.revision },
        });
        await reload();
        setNotice(kind === "edit" ? "Corrections saved." : kind === "confirm" ? "Revision confirmed." : "Opportunity added to the job catalog.");
      } catch (cause) {
        setError((cause as Error).message);
      } finally {
        setBusy(false);
      }
    })();
  }

  function update(key: string, value: string) {
    setValues((previous) => ({ ...previous, [key]: value }));
    setAcknowledged(false);
  }

  return <div className="space-y-4">
    <div className="section-header"><h2>Extracted fields</h2><Pill>Revision {review.revision}</Pill></div>
    {!!review.extraction.warnings.length && <ul className="notice space-y-1 text-sm" aria-label="Review warnings">
      {review.extraction.warnings.map((warning) => <li key={warning}>{warnings[warning] ?? warning}</li>)}
    </ul>}
    {review.duplicateJobId && <p className="notice text-sm">A matching listing already exists. Import will associate this review with it.{" "}
      <Link className="section-link" href={`/jobs?job=${review.duplicateJobId}`}>View existing listing</Link></p>}
    {!!review.extraction.emails.length && <div className="space-y-2">
      <h3 className="text-sm font-semibold">Potential recipients</h3>
      <ul className="space-y-1 text-sm">
        {review.extraction.emails.map((candidate) => <li key={candidate.value} className="flex flex-wrap items-center gap-2">
          <span className="break-all">{candidate.value}</span>
          {candidate.confidence != null && <span className="text-muted-foreground">{Math.round(candidate.confidence)}% OCR</span>}
          <button className="section-link" type="button" onClick={() => onEvidence(candidate)}>Evidence</button>
          {!imported && <button className="section-link" type="button" onClick={() => { update("email", candidate.value); onEvidence(candidate); }}>Use address</button>}
        </li>)}
      </ul>
    </div>}
    <form className="space-y-3" onSubmit={(event) => { event.preventDefault(); if (dirty) action("edit"); }}>
      <div className="grid gap-3 xl:grid-cols-2">
        {fields.map(([key, label, max]) => {
          const claim = review.extraction.fields[key];
          const fieldId = "review-field-" + key;
          return <div key={key} className={max > 500 ? "space-y-1 xl:col-span-2" : "space-y-1"}>
            <div className="flex flex-wrap items-center gap-2">
              <label className="text-sm font-medium" htmlFor={fieldId}>{label}</label>
              {claim?.lines?.length ? <button type="button" className="section-link text-xs" onClick={() => onEvidence(claim)} aria-label={`Show ${label.toLowerCase()} evidence`}>Evidence</button> : null}
            </div>
            {max > 500 && key !== "applicationUrl" ?
              <textarea id={fieldId} className="ui-field" rows={3} placeholder="Unknown" maxLength={max} value={values[key]} readOnly={imported}
                onChange={(event) => update(key, event.target.value)} /> :
              <input id={fieldId} className="ui-field" placeholder="Unknown" maxLength={max} value={values[key]} readOnly={imported}
                onChange={(event) => update(key, event.target.value)} />}
            {claim && <p className="text-xs text-muted-foreground">{claim.origin === "user" ? "User correction" : claim.confidence != null ? `${Math.round(claim.confidence)}% OCR confidence` : "Confidence unavailable"}</p>}
          </div>;
        })}
      </div>
      {review.skills.length > 0 && <div className="flex flex-wrap gap-1" aria-label="Recognized skills">
        {review.skills.map((skill) => <Pill key={skill.name + skill.kind}>{skill.name} · {skill.kind}</Pill>)}
      </div>}
      {!imported && <button type="submit" className="ui-button" disabled={busy || !dirty}>Save corrections</button>}
    </form>
    {error && <p className="notice notice-error" role="alert">{error} <button type="button" className="section-link" onClick={() => void reload().catch(() => undefined)}>Reload saved review</button></p>}
    {notice && <p className="notice" role="status">{notice}</p>}
    {review.catalogPreview && !imported && <MotionDisclosure title="Preview catalog listing">
      <p className="text-sm">{review.catalogPreview.title} · {review.catalogPreview.company}</p>
      <p className="text-sm whitespace-pre-wrap">{review.catalogPreview.description}</p>
      <p className="text-xs text-muted-foreground">Recruiter contacts and application instructions stay in Screenshot Intelligence.</p>
    </MotionDisclosure>}
    {review.status === "review_required" && <div className="space-y-2">
      <label className="flex gap-2 text-sm"><input type="checkbox" checked={acknowledged} onChange={(event) => setAcknowledged(event.target.checked)} />
        I reviewed the saved fields, potential recipients and warnings.</label>
      <button type="button" className="ui-button ui-primary" disabled={busy || dirty || !acknowledged || !review.catalogPreview}
        onClick={() => action("confirm")}>Confirm review</button>
    </div>}
    {review.status === "confirmed" && <button type="button" className="ui-button ui-primary" disabled={busy || dirty}
      onClick={() => action("import")}>{review.duplicateJobId ? "Associate with existing job" : "Import to job catalog"}</button>}
    {imported && <section className="space-y-2 border-t border-border pt-3">
      <h3 className="font-semibold">Resume compatibility</h3>
      {review.jobId && <Link className="section-link" href={`/jobs?job=${review.jobId}`}>Open catalog job</Link>}
      {match?.status === "ready" ? <ScoreDetails item={match.match} /> : review.jobId ?
        <p className="text-sm text-muted-foreground">No current match yet. Matching runs automatically for an active processed resume and an open job.</p> :
        <p className="text-sm text-muted-foreground">The associated catalog job is no longer available.</p>}
      {matchError && <p className="notice notice-error" role="alert">{matchError} <button type="button" className="section-link" onClick={() => setMatchRetry((n) => n + 1)}>Retry</button></p>}
    </section>}
  </div>;
}
