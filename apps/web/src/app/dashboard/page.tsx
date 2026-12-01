import Link from "next/link";
import { Activity, Bookmark, BriefcaseBusiness, Compass, FileText, Plus, RefreshCw, Settings2, Sparkles } from "lucide-react";
import { Card } from "@/components/ui/card";
import { CompanyMark, Empty, PageHeading, Pill, TextLink } from "@/components/workspace/primitives";
import { SaveJob } from "@/components/workspace/save-job";
import { getReadiness, readLocal } from "@/lib/api";
import type { Browse, Source } from "../jobs/data";
import type { Match, Settings } from "../jobs/matching";
import { WelcomeBanner } from "@/components/workspace/welcome-banner";
import { NumberTicker } from "@/components/workspace/number-ticker";

export const dynamic = "force-dynamic";
type Resume = { id: string; resumeId: string; filename: string; number: number; status: string; createdAt: string };
const format = (value: string) => new Intl.DateTimeFormat("en", { dateStyle: "medium" }).format(new Date(value));
const names: Record<string, string> = { eligible: "Eligible", potentially_eligible: "Review eligibility", insufficient_information: "Eligibility unknown", confirmed_mismatch: "Requirement mismatch" };

export default async function Dashboard() {
  const [health, jobs, counts, matches, resumes, preferences, sources] = await Promise.all([
    getReadiness(), readLocal<Browse>("jobs/browse?limit=1"), readLocal<{ strong: number; saved: number }>("matching/summary"),
    readLocal<Match[]>("matching/recommendations?limit=3"), readLocal<Resume[]>("resumes?limit=25"),
    readLocal<Settings>("matching/preferences"), readLocal<Source[]>("jobs/sources"),
  ]);
  const latest = resumes?.[0];
  const active = preferences?.profiles.find((v) => v.id === preferences.profileVersion);
  const resume = active ?? latest;
  const resumeRecord = resumes?.find((v) => v.id === resume?.id);
  const activity = [
    ...(sources ?? []).flatMap((source) => source.latestRun ? [{
      id: source.latestRun.id, label: `${source.company} sync ${source.latestRun.status}`, at: source.latestRun.finishedAt ?? source.latestRun.createdAt,
    }] : []),
    ...(latest ? [{ id: latest.id, label: "Resume uploaded", at: latest.createdAt }] : []),
  ].sort((a, b) => b.at.localeCompare(a.at)).slice(0, 3);
  const selectedTitles = preferences?.preferences.titles?.values ?? [];
  const metrics = [
    { label: "Available jobs", value: jobs?.total, Icon: BriefcaseBusiness, href: "/jobs" },
    { label: "Strong matches", value: counts?.strong, Icon: Sparkles, href: "/recommendations", hint: "Compatibility of 80 or above" },
    { label: "Saved jobs", value: counts?.saved, Icon: Bookmark, href: "/saved" },
  ];
  return <div className="space-y-4">
    <PageHeading title="Overview" description="Your career workspace at a glance." actions={<TextLink href="/resume#upload"><Plus size={16} aria-hidden /> Upload resume</TextLink>} />
    <WelcomeBanner description={selectedTitles.length ? `Explore opportunities for ${selectedTitles.slice(0, 2).join(" and ")}.` :
      resume ? "Explore stored jobs and review how they line up with your resume." : "Connect a job board to find openings, then add a resume for personalized recommendations."}
      action={<TextLink href="/jobs"><Compass size={16} aria-hidden /> Discover jobs</TextLink>} />
    <div className="metrics-grid" aria-label="Workspace metrics">
      {metrics.map(({ label, value, Icon, href, hint }) => <Link key={label} href={href} title={hint} className="min-w-0">
        <Card className="metric-body h-full p-3 sm:p-4"><span className="metric-icon"><Icon size={20} aria-hidden /></span>
          <div><p className="metric-label">{label}</p><p className="metric-value">{value == null ? "—" : <NumberTicker value={value} accessibleLabel={`${value} ${label.toLowerCase()}`} />}</p></div>
        </Card>
      </Link>)}
    </div>
    <div className="dashboard-grid">
      <div className="space-y-4">
        <Card>
          <div className="section-header"><h2>Recommended opportunities</h2><Link href="/recommendations" className="section-link">View all</Link></div>
          {matches?.length ? <ul className="dashboard-list">
            {matches.map((row) => <li key={row.jobId} className="dashboard-row">
              <CompanyMark company={row.job.company} />
              <div className="min-w-0 flex-1"><Link className="job-title" href={`/jobs?job=${row.jobId}`}>{row.job.title}</Link>
                <p className="row-meta break-words">{row.job.company} · {row.job.location || "Location unknown"}</p>
                <p className="row-meta">{[row.employment, names[row.match.eligibility], ...(row.skills ?? []).slice(0, 3)].filter(Boolean).join(" · ")}</p>
                <HimalayasCredit url={row.job.url} />
              </div>
              <Pill tone="accent"><NumberTicker value={row.match.score} suffix="/100" accessibleLabel={`${row.match.score} out of 100 compatibility`} /></Pill><SaveJob id={row.jobId} saved={row.saved} />
            </li>)}
          </ul> : <Empty title={matches === null ? "Recommendations unavailable" : "No recommendations yet"}
            action={<TextLink href={active ? "/jobs" : "/settings"}>{active ? "Browse jobs" : "Set up matching"}</TextLink>}>
            {matches === null ? "The local recommendations service could not be reached." : active ? "Matches appear here as Jarvis processes open jobs." : "Choose a processed resume in Settings to rank stored jobs."}
          </Empty>}
        </Card>
        <Card>
          <div className="section-header"><h2>Recent activity</h2><Activity size={17} className="text-muted-foreground" aria-hidden /></div>
          {activity.length ? <ul>{activity.map((row) => <li key={row.id} className="dashboard-row">
            <span className="flex-1 text-sm">{row.label}</span><span className="row-meta">{format(row.at)}</span>
          </li>)}</ul> : <p className="text-sm text-muted-foreground">Resume uploads and source syncs will appear here.</p>}
        </Card>
      </div>
      <div className="space-y-4">
        <Card>
          <div className="section-header"><h2>My resume</h2><Link href="/resume" className="section-link">Manage</Link></div>
          {resume ? <div className="dashboard-row"><span className="metric-icon"><FileText size={19} aria-hidden /></span><div className="min-w-0">
            <p className="break-words text-sm font-semibold">{resume.filename}</p>
            <p className="row-meta">Version {resume.number}{active ? ` · Revision ${active.revision}` : ""} · {resumeRecord?.status ?? "Ready"}</p>
            {resumeRecord && <p className="row-meta">Uploaded {format(resumeRecord.createdAt)}</p>}
          </div></div> : <Empty title={resumes === null ? "Resume service unavailable" : "Add your resume"} action={<TextLink href="/resume#upload">Upload resume</TextLink>}>
            {resumes === null ? "Try again when the local API is available." : "Upload a PDF or DOCX to review your extracted profile."}
          </Empty>}
        </Card>
        <Card>
          <div className="section-header"><h2>Job sources</h2><Link href="/jobs?sources=1" className="section-link">Manage sources</Link></div>
          {sources?.length ? <ul>{sources.slice(0, 3).map((source) => <li className="dashboard-row" key={source.id}>
            <span className="min-w-0 flex-1 break-words text-sm font-semibold">{source.company}</span>
            <Pill tone={!source.enabled ? "neutral" : source.latestRun?.status === "failed" ? "danger" : source.latestRun?.status === "succeeded" ? "success" : "accent"}>
              {source.enabled ? source.latestRun?.status ?? "Waiting" : "Disabled"}
            </Pill></li>)}</ul> : <p className="text-sm text-muted-foreground">{sources === null ? "Source status unavailable." : "No boards registered. Add an employer’s public board to bring jobs into search."}</p>}
        </Card>
        <Card>
          <div className="section-header"><h2>Career preferences</h2><Settings2 size={17} className="text-muted-foreground" aria-hidden /></div>
          <p className="mb-3 break-words text-sm text-muted-foreground">{selectedTitles.length ? selectedTitles.join(" · ") : "Set target roles, work modes, and locations for better recommendations."}</p>
          <Link href="/settings" className="section-link">Edit preferences</Link>
        </Card>
      </div>
    </div>
    <details className="text-sm text-muted-foreground">
      <summary><RefreshCw size={13} className="mr-2 inline" aria-hidden />{health.status === "ready" ? "All services operational" :
        health.status === "degraded" ? "One or more services are unavailable" : "The API could not be reached"}</summary>
      <p className="ml-5 mt-2">API {health.status === "unreachable" ? "unreachable" : "reachable"} · PostgreSQL {("checks" in health) ? health.checks.postgres : "unknown"} · Redis {("checks" in health) ? health.checks.redis : "unknown"}</p>
    </details>
  </div>;
}
import { HimalayasCredit } from "@/components/workspace/himalayas-credit";
