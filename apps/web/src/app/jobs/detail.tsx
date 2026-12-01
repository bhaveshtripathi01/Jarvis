"use client";

import { useEffect, useState } from "react";
import { ExternalLink, MapPin } from "lucide-react";
import { Card } from "@/components/ui/card";
import { CompanyMark, Pill, Skeleton } from "@/components/workspace/primitives";
import { SaveJob } from "@/components/workspace/save-job";
import { MotionDisclosure } from "@/components/workspace/disclosure";
import { NumberTicker } from "@/components/workspace/number-ticker";
import { api, date, providerNames, statuses, type Job, type Browse } from "./data";
import { ScoreDetails, api as matchingApi, type Match } from "./matching";

function locationEligibility(job: Job) {
  if (job.workplace === "remote" && (job.eligibilityScope === "worldwide" || job.eligibleCountries?.includes("IN"))) {
    if (job.timezoneRestrictions?.length && !job.timezoneRestrictions.includes(5.5)) {
      return "Source lists time zones outside India";
    }
    return "Remote from India according to the source";
  }
  if (job.locationCountry === "IN" && job.workplace !== "remote") return "Work location in India";
  if (job.eligibilityScope === "restricted") return "Source limits eligible countries";
  return "Country eligibility unknown";
}

export function JobDetail({ id, item, exit, sync }: { id: string; item?: Job; exit: () => void; sync: () => void }) {
  const [provenance, setProvenance] = useState<Job[]>();
  const [match, setMatch] = useState<Match>();
  const [saved, setSaved] = useState(item?.saved ?? false);
  const [error, setError] = useState("");
  const [retry, setRetry] = useState(0);
  useEffect(() => {
    const controller = new AbortController();
    void api<Job[]>("/" + id, undefined, controller.signal).then(setProvenance).catch((cause: Error) => {
      if (!controller.signal.aborted) setError(cause.message);
    });
    void matchingApi<Match>("/matches/" + id, controller.signal).then(setMatch).catch(() => undefined);
    if (item?.saved === undefined) {
      void api<Browse>("/browse?status=all&saved=true&limit=1&job=" + id, undefined, controller.signal)
        .then((data) => { if (!controller.signal.aborted) setSaved(data.items.some((v) => v.id === id)); }).catch(() => undefined);
    }
    return () => controller.abort();
  }, [id, item?.saved, retry]);
  const first = provenance?.find((entry) => entry.sourceKey === item?.sourceKey && entry.provider === item.provider) ?? provenance?.[0] ?? item;
  const role = match?.requirements?.items;
  return <Card className="job-detail space-y-4">
    <button className="ui-button mobile-job-back" onClick={exit}>Back to job results</button>
    {error && <p className="notice notice-error" role="alert">{error} <button className="underline" onClick={() => { setError(""); setRetry(retry + 1); }}>Retry</button></p>}
    {!first ? !error && <div id="job-detail-title" tabIndex={-1}><Skeleton /></div> : <>
      <header className="flex items-start gap-3">
        <CompanyMark company={first.company} />
        <div className="min-w-0 flex-1">
          <p className="text-sm font-semibold text-muted-foreground">{first.company}</p>
          <h2 id="job-detail-title" tabIndex={-1}>{first.title}</h2>
        </div>
        <SaveJob key={id} id={id} saved={item?.saved ?? saved} onChange={() => { setSaved(!(item?.saved ?? saved)); sync(); }} />
      </header>
      <div className="flex flex-wrap gap-2 text-sm text-muted-foreground">
        <span className="inline-flex gap-1"><MapPin size={16} aria-hidden />{first.location || "Location unknown"}</span>
        {first.workplace && <Pill>{first.workplace}</Pill>}{(item?.employment || first.employmentType || match?.employment) && <Pill>{item?.employment || first.employmentType || match?.employment}</Pill>}
        {(first.experienceMinYears != null || first.experienceMaxYears != null || item?.experienceYears != null) &&
          <Pill>{first.experienceMinYears != null && first.experienceMaxYears != null ? `${first.experienceMinYears}–${first.experienceMaxYears} years` :
            first.experienceMinYears != null ? `${first.experienceMinYears}+ years` : first.experienceMaxYears != null ? `Up to ${first.experienceMaxYears} years` : `${item?.experienceYears}+ years`}</Pill>}
      </div>
      <p className="text-sm text-muted-foreground">Source: {providerNames[first.provider]} · {locationEligibility(first)}</p>
      {(first.salaryMin != null || first.salaryMax != null) && <p className="text-sm">Published compensation: {first.salaryCurrency || "Currency unspecified"} {first.salaryMin ?? "—"}–{first.salaryMax ?? "—"} {first.salaryPeriod || "period unspecified"}</p>}
      <p className="text-sm text-muted-foreground">Published {first.postedAt ? date(first.postedAt) : "date unknown"} · {statuses[first.verification]}</p>
      <div className="inline-actions">
        {first.applyUrl ? <a className="ui-button ui-primary" href={first.applyUrl} target="_blank" rel="noopener noreferrer">Open application <ExternalLink size={15} aria-hidden /></a> :
          <span className="text-sm text-muted-foreground">Application details are in the private screenshot review.</span>}
        {first.sourceUrl && <a className="ui-button" href={first.sourceUrl} target="_blank" rel="noopener noreferrer">Source listing{first.provider === "himalayas" ? " · Himalayas" : ""}</a>}
      </div>
      {match && <div className="inline-actions rounded-md bg-background p-2">
        <Pill tone="accent"><NumberTicker value={match.match.score} suffix="/100" accessibleLabel={`${match.match.score} out of 100 compatibility`} /></Pill>
        <span className="text-sm capitalize">{match.match.eligibility.replaceAll("_", " ")}</span>
        <a className="section-link" href="#job-match-evidence">View match evidence</a>
      </div>}
      <div className="space-y-2 border-t border-border pt-3">
        <h3>Job description</h3><p className="whitespace-pre-wrap text-sm leading-6">{first.description || "The source did not include a description."}</p>
      </div>
      {first.skills.length > 0 && <MotionDisclosure title="Recognized skills" count={first.skills.length}>
        <ul className="mt-2 space-y-2 text-sm">{first.skills.map((skill) => <li key={skill.name + skill.kind}>
          <Pill tone={skill.kind === "required" ? "accent" : "neutral"}>{skill.name}</Pill> · {skill.kind}
          <p className="text-muted-foreground">{skill.evidence}</p></li>)}</ul>
      </MotionDisclosure>}
      {match && <section id="job-match-evidence" className="scroll-mt-20 space-y-2 border-t border-border pt-3"><h3>Match explanation</h3><ScoreDetails item={match} />
        {role?.length ? <p className="text-sm text-muted-foreground">Review unverified requirements in the evidence breakdown.</p> : null}</section>}
      {!match && <p className="text-sm text-muted-foreground">Current compatibility appears after matching runs for a selected resume.</p>}
      {provenance?.length ? <MotionDisclosure title="Source history" count={provenance.length}><ul className="mt-2 space-y-2 text-sm">
        {provenance.map((entry) => <li key={entry.provider + entry.board + entry.sourceKey}>
          {entry.sourceUrl ? <a className="section-link" href={entry.sourceUrl} target="_blank" rel="noopener noreferrer">{providerNames[entry.provider]}{entry.board ? ` · ${entry.board}` : ""}</a> :
            <span>Reviewed screenshot</span>}
          <p className="text-muted-foreground">First seen {date(entry.firstSeenAt)} · Last seen {date(entry.lastVerifiedAt)} · Checked {date(entry.lastCheckedAt)}{entry.updatedAt && ` · Provider update ${date(entry.updatedAt)}`}</p>
        </li>)}</ul></MotionDisclosure> : null}
    </>}
  </Card>;
}
