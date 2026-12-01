"use client";

import { useEffect, useState } from "react";
import { BriefcaseBusiness, Filter, MapPin, Plus, Radio, Search } from "lucide-react";
import Link from "next/link";
import { AnimatePresence } from "motion/react";
import * as m from "motion/react-m";
import { Card } from "@/components/ui/card";
import { CompanyMark, Empty, PageHeading, Pill, Skeleton } from "@/components/workspace/primitives";
import { api, type Browse, type Source, providerNames } from "./data";
import { JobSourceForm } from "./sources";
import { HimalayasCredit } from "@/components/workspace/himalayas-credit";
import { Dialog } from "@/components/workspace/dialog";
import { AnimatedRegion } from "@/components/workspace/disclosure";
import { JobDetail } from "./detail";
import { NumberTicker } from "@/components/workspace/number-ticker";
import { motionTransitions } from "@/lib/motion";

const pageSize = 15;
const defaults = { status: "open", workplace: "", employment: "", freshness: "", discovery: "", provider: "", experience: "-1", minScore: "0", country: "", eligibility: "", level: "", sort: "relevance" };
const filterLabels: [keyof typeof defaults, string, [string, string][]][] = [
  ["workplace", "Work mode", [["", "Any mode"], ["remote", "Remote"], ["hybrid", "Hybrid"], ["onsite", "On-site"], ["unknown", "Unknown"]]],
  ["employment", "Employment", [["", "Any type"], ["full-time", "Full-time"], ["part-time", "Part-time"], ["contract", "Contract"], ["internship", "Internship"], ["unknown", "Unknown"]]],
  ["freshness", "Publication", [["", "Any date"], ["recent", "Past 24 hours"], ["week", "Past 7 days"], ["unknown", "Unknown date"]]],
  ["discovery", "Discovered", [["", "Any discovery date"], ["recent", "Added in past 24 hours"], ["week", "Added in past 7 days"]]],
  ["provider", "Source", [["", "Any source"], ...Object.entries(providerNames)]],
  ["experience", "Minimum experience", [["-1", "Any experience"], ["0", "0 years"], ["2", "Up to 2 years"], ["5", "Up to 5 years"], ["10", "Up to 10 years"]]],
  ["minScore", "Match score", [["0", "Any score"], ["65", "65 or higher"], ["80", "80 or higher"], ["90", "90 or higher"]]],
  ["country", "Country", [["", "Any country"], ["IN", "India location or eligibility"]]],
  ["eligibility", "India availability", [["", "Any evidence"], ["eligible", "India-eligible remote"], ["based", "Based in India"], ["unknown", "Unknown eligibility"]]],
  ["level", "Experience level", [["", "Any level"], ["entry", "Entry / graduate / up to 2 years"], ["mid", "Mid-level"], ["senior", "Senior"]]],
  ["status", "Status", [["open", "Open"], ["closed", "Closed"], ["all", "All statuses"]]],
  ["sort", "Sort by", [["relevance", "Relevance"], ["newest", "Publication date"], ["discovered", "Recently discovered"], ["match", "Highest match"], ["company", "Company"]]],
];

export default function JobsWorkspace({ savedOnly = false, job = "", openSources = false }: { savedOnly?: boolean; job?: string; openSources?: boolean }) {
  const base = savedOnly ? { ...defaults, status: "all" } : defaults;
  const [filters, setFilters] = useState(base);
  const [keyword, setKeyword] = useState("");
  const [location, setLocation] = useState("");
  const [company, setCompany] = useState("");
  const [search, setSearch] = useState({ q: "", location: "", company: "" });
  const [offset, setOffset] = useState(0);
  const [selected, setSelected] = useState(job);
  const [dialog, setDialog] = useState<"sources" | "import" | null>(openSources ? "sources" : null);
  const [more, setMore] = useState(false);
  const [result, setResult] = useState<Browse>();
  const [sources, setSources] = useState<Source[]>();
  const [refresh, setRefresh] = useState(0);
  const [error, setError] = useState("");
  const [loading, setLoading] = useState(true);

  useEffect(() => {
    const timer = setTimeout(() => {
      setSearch({ q: keyword.trim(), location: location.trim(), company: company.trim() }); setOffset(0);
    }, 280);
    return () => clearTimeout(timer);
  }, [keyword, location, company]);
  useEffect(() => {
    const controller = new AbortController();
    let timer: ReturnType<typeof setTimeout>;
    async function load() {
      try {
        const params = new URLSearchParams({ ...filters, ...search, offset: String(offset), limit: String(pageSize), saved: String(savedOnly) });
        const results = await Promise.allSettled([
          api<Browse>("/browse?" + params, undefined, controller.signal),
          api<Source[]>("/sources", undefined, controller.signal),
        ]);
        if (controller.signal.aborted) return;
        if (results[0].status === "fulfilled") {
          const next = results[0].value;
          setResult(next); setError("");
          const desktop = window.matchMedia("(min-width: 651px)").matches;
          const narrowed = search.q || search.location || search.company || Object.entries(filters).some(([key, value]) =>
            key !== "sort" && value !== (savedOnly && key === "status" ? "all" : defaults[key as keyof typeof defaults]));
          setSelected((old) => {
            if (old && (!narrowed || next.items.some((entry) => entry.id === old))) return old;
            return desktop ? next.items[0]?.id ?? "" : "";
          });
        }
        else setError(results[0].reason.message);
        if (results[1].status === "fulfilled") setSources(results[1].value);
      } finally {
        if (!controller.signal.aborted) { setLoading(false); timer = setTimeout(load, 6000); }
      }
    }
    void load();
    return () => { controller.abort(); clearTimeout(timer); };
  }, [filters, search, offset, savedOnly, refresh]);

  const items = result?.items ?? [];
  const active = filterLabels.filter(([key]) => key !== "sort" && filters[key] !== base[key]);
  const filtered = Boolean(search.q || search.location || search.company || active.length);
  const update = (key: keyof typeof defaults, value: string) => { setFilters({ ...filters, [key]: value }); setOffset(0); };
  const clear = () => { setFilters(base); setKeyword(""); setLocation(""); setCompany(""); setSearch({ q: "", location: "", company: "" }); setOffset(0); };
  const choose = (id: string) => {
    setSelected(id);
    if (window.matchMedia("(max-width:650px)").matches) requestAnimationFrame(() => document.getElementById("job-detail-title")?.focus());
  };
  return <>
    <PageHeading title={savedOnly ? "Saved Jobs" : "Job discovery"} description={savedOnly ? "Keep track of roles you want to revisit." : "Search openings already collected from your sources."}
      actions={savedOnly ? <Link className="ui-button" href="/jobs">Discover jobs</Link> : <>
        <button className="ui-button" onClick={() => setDialog("sources")}><Radio size={16} aria-hidden /> Job sources</button>
        <button className="ui-button ui-primary" onClick={() => setDialog("import")}><Plus size={17} aria-hidden /> Import job</button>
      </>} />
    <Card className="jobs-toolbar mb-4">
      <form className="search-grid" onSubmit={(event) => {
        event.preventDefault(); setSearch({ q: keyword.trim(), location: location.trim(), company: company.trim() }); setOffset(0);
      }}>
        <label className="ui-label keyword-field">Keyword or job title<span className="search-input"><Search size={17} aria-hidden /><input maxLength={200} className="ui-field" value={keyword} onChange={(e) => setKeyword(e.target.value)} placeholder="e.g. Software engineer, Python" /></span></label>
        <label className="ui-label">Location<span className="search-input"><MapPin size={16} aria-hidden /><input maxLength={160} className="ui-field" value={location} onChange={(e) => setLocation(e.target.value)} placeholder="City, region, or country" /></span></label>
        <label className="ui-label">Employer<input maxLength={200} className="ui-field" value={company} onChange={(e) => setCompany(e.target.value)} placeholder="Company name" /></label>
        <button className="ui-button ui-primary">Search jobs</button>
      </form>
      <div className="inline-actions">
        <button className="ui-button" aria-expanded={more} aria-controls={more ? "job-filters" : undefined} onClick={() => setMore(!more)}><Filter size={15} aria-hidden /> Filters{active.length ? ` (${active.length})` : ""}</button>
        {search.q && <button className="pill pill-accent" aria-label="Remove keyword" onClick={() => setKeyword("")}>{search.q} ×</button>}
        {search.location && <button className="pill pill-accent" aria-label="Remove location" onClick={() => setLocation("")}>{search.location} ×</button>}
        {search.company && <button className="pill pill-accent" aria-label="Remove employer" onClick={() => setCompany("")}>{search.company} ×</button>}
        {active.map(([key, label, choices]) => <button className="pill pill-accent" key={key} aria-label={`Remove ${label} filter`} onClick={() => update(key, base[key])}>
          {choices.find(([value]) => value === filters[key])?.[1]} ×
        </button>)}
        {filtered && <button className="section-link ml-auto" onClick={clear}>Clear all</button>}
      </div>
      <AnimatedRegion id="job-filters" open={more} label="Job filters" className="filters-motion-region">
        <div className="filters-grid">
        {filterLabels.map(([key, label, choices]) => <label key={key} className="ui-label">{label}
          <select className="ui-field" value={filters[key]} onChange={(e) => update(key, e.target.value)}>
            {choices.map(([value, text]) => <option key={value} value={value}>{text}</option>)}
          </select>
        </label>)}
        </div>
      </AnimatedRegion>
    </Card>
    {error && <div className="notice notice-error mb-4" role="alert">{error} <button className="underline" onClick={() => setRefresh((n) => n + 1)}>Retry</button></div>}
    <div className={`jobs-split ${selected ? "has-job" : ""}`}>
      <Card className="job-rows p-0">
        <div className="job-list-summary"><h2 className="text-sm font-bold" role="status">{result ? `${result.total.toLocaleString()} ${result.total === 1 ? "job" : "jobs"}` : "Search results"}</h2>
          <label className="max-w-38 text-sm"><span className="sr-only">Result order</span>
            <select className="ui-field" value={filters.sort} onChange={(e) => update("sort", e.target.value)}>
              {filterLabels.find(([key]) => key === "sort")?.[2].map(([value, text]) => <option key={value} value={value}>{text}</option>)}
            </select>
          </label>
        </div>
        {loading ? <div className="p-4"><Skeleton /></div> : items.length ? <ul>
          {items.map((entry, index) => <m.li key={entry.id} initial={{ opacity: 0, y: 3 }} animate={{ opacity: 1, y: 0 }}
            transition={{ ...motionTransitions.quick, delay: Math.min(index * 0.018, 0.09) }}>
            <m.button type="button" className="job-row" aria-pressed={selected === entry.id}
              whileHover={{ backgroundColor: "#f8f8fd", y: -1 }} whileTap={{ scale: 0.995 }} transition={motionTransitions.quick}
              onClick={() => choose(entry.id)}>
              {selected === entry.id && <m.span layoutId="selected-job-indicator" className="job-selected-indicator" aria-hidden="true" transition={motionTransitions.spring} />}
              <CompanyMark company={entry.company} />
              <span className="job-row-info"><span className="job-title">{entry.title}</span>
                <small>{entry.company} · {entry.location || "Location unknown"}</small>
                <small>{entry.workplace ? entry.workplace + " · " : ""}{providerNames[entry.provider]}</small></span>
              {entry.compatibility != null && <Pill tone="accent"><NumberTicker value={entry.compatibility} suffix="/100" accessibleLabel={`${entry.compatibility} out of 100 compatibility`} /></Pill>}
            </m.button>
            {entry.provider === "himalayas" && <div className="px-4 pb-2"><HimalayasCredit url={entry.sourceUrl} /></div>}
          </m.li>)}
        </ul> : !error && <Empty title={savedOnly && !filtered ? "No saved jobs" : filtered ? "No matching jobs" : "No stored jobs"}
          action={filtered ? <button className="ui-button" onClick={clear}>Clear filters</button> : savedOnly ?
            <Link className="ui-button" href="/jobs">Discover jobs</Link> : <button className="ui-button" onClick={() => setDialog("sources")}>Manage sources</button>}>
          {filtered ? "Try different keywords or remove a filter." : savedOnly ? "Save a role from Discover Jobs or Recommendations." : sources?.length === 0 ?
            "Register a public board or import a listing to get started." : sources?.some((source) => source.latestRun?.status === "failed") ?
              "A source sync failed. Open Job sources to review it." : !sources ? "Source status is unavailable. Try opening Job sources." : "Listings appear after a source sync or manual import."}
        </Empty>}
        {(offset > 0 || (result && offset + pageSize < result.total)) && <div className="inline-actions border-t border-border p-3">
          <button className="ui-button" disabled={offset === 0} onClick={() => setOffset(Math.max(0, offset - pageSize))}>Previous</button>
          <button className="ui-button" disabled={!result || offset + pageSize >= result.total} onClick={() => setOffset(offset + pageSize)}>Next</button>
        </div>}
      </Card>
      <div className="job-detail-stage"><AnimatePresence mode="sync" initial={false}>
        {selected ? <m.div key={selected} className="job-detail-transition" initial={{ opacity: 0, x: 4 }} animate={{ opacity: 1, x: 0 }}
          exit={{ opacity: 0, x: -3, pointerEvents: "none" }} transition={motionTransitions.panel}>
          <JobDetail id={selected} item={items.find((v) => v.id === selected)} exit={() => { setSelected(""); requestAnimationFrame(() => document.querySelector<HTMLButtonElement>(".job-row")?.focus()); }} sync={() => setRefresh((n) => n + 1)} />
        </m.div> : <Card key="empty-detail" className="hidden min-h-64 place-items-center min-[651px]:grid">
          <div className="empty-state"><span className="empty-icon"><BriefcaseBusiness size={22} aria-hidden /></span>
            <h3>Job details</h3><p>Select a job to review the requirements, source, and any matching evidence.</p></div>
        </Card>}
      </AnimatePresence></div>
    </div>
    {dialog && <Dialog title={dialog === "sources" ? "Job sources" : "Import a listing"} close={() => setDialog(null)}>
      <JobSourceForm sources={sources ?? []} mode={dialog} onChange={() => setRefresh((n) => n + 1)} />
    </Dialog>}
  </>;
}
