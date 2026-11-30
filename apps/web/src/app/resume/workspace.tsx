"use client";

import { useEffect, useState } from "react";
import { useReducedMotion } from "motion/react";
import * as m from "motion/react-m";
import { Card } from "@/components/ui/card";
import { UploadCloud, FileText, Download, Trash2 } from "lucide-react";
import { Empty, PageHeading, Pill, Skeleton } from "@/components/workspace/primitives";
import { Dialog } from "@/components/workspace/dialog";
import { MotionDisclosure } from "@/components/workspace/disclosure";
import ResumeDocument from "./document";
import { motionTransitions } from "@/lib/motion";

type Version = {
  id: string;
  resumeId: string;
  number: number;
  filename: string;
  status: "pending" | "processing" | "ready" | "failed";
  errorCode?: string;
  mime?: string;
  createdAt: string;
};
type Source = { page?: number; paragraph: number; text: string };
type Claim = {
  section: string;
  value: string;
  origin: string;
  confidence: string;
  category?: string;
  start?: string;
  end?: string;
  relatedSkills?: string[];
  evidence?: Source;
};
type Profile = {
  revision: number;
  claims: Claim[];
  warnings: string[];
  quality: string;
  method: string;
  reviewed: boolean;
  experienceMonths: number;
};
type Edit = { index?: number; section: string; value: string; start?: string; end?: string; remove?: boolean };

const base = "/internal/resumes";
const labels: Record<string, string> = {
  name: "Candidate name", contact: "Contact", summary: "Summary", education: "Education",
  experience: "Work experience", internships: "Internships", projects: "Projects",
  skills: "Technical skills", certifications: "Certifications", achievements: "Achievements",
  links: "Professional links", languages: "Languages", other: "Other details",
};
const messages: Record<string, string> = {
  FILE_TOO_LARGE: "The file exceeds the upload limit.",
  DUPLICATE_FILE: "This exact file is already in your workspace.",
  UNSUPPORTED_DOCUMENT: "Choose a supported PDF or DOCX file. PDFs are limited to 15 pages.",
  MALFORMED_DOCUMENT: "The document could not be read. Try an intact PDF or DOCX copy.",
  ENCRYPTED_DOCUMENT: "Upload an unencrypted copy.",
  LOW_EXTRACTION_QUALITY: "Too little readable text was found. Try a clearer scan or a text document.",
  PROCESSING_TIMEOUT: "Processing reached its time limit. Try again or upload a simpler document.",
  EXTRACTOR_UNAVAILABLE: "A local document processing tool is unavailable.",
  PROFILE_REVISION_CONFLICT: "The profile has another revision. Reopen it before making changes.",
  API_UNAVAILABLE: "The local API is unavailable.",
};

async function request<T>(path: string, options?: RequestInit): Promise<T> {
  const headers = new Headers(options?.headers);
  if (options?.method) headers.set("x-careerpilot-request", "1");
  const response = await fetch(base + path, { ...options, headers, cache: "no-store" });
  if (!response.ok) {
    const data = await response.json().catch(() => ({}));
    throw new Error(messages[data.code] ?? "The local API could not complete the request.");
  }
  return (response.status === 204 ? undefined : await response.json()) as T;
}

const field = "ui-field";
const action = "ui-button";
const versionPath = (v: Version) => `/${v.resumeId}/versions/${v.id}`;

export default function ResumeWorkspace() {
  const reducedMotion = useReducedMotion();
  const [items, setItems] = useState<Version[]>([]);
  const [versions, setVersions] = useState<Version[]>([]);
  const [selected, setSelected] = useState<Version>();
  const [profile, setProfile] = useState<Profile>();
  const [edits, setEdits] = useState<Edit[]>([]);
  const [added, setAdded] = useState<Edit>({ section: "other", value: "" });
  const [maxBytes, setMaxBytes] = useState(0);
  const [loading, setLoading] = useState(true);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const [replace, setReplace] = useState(false);
  const [progress, setProgress] = useState<number>();
  const [confirmDelete, setConfirmDelete] = useState(false);
  const [offset, setOffset] = useState(0);
  const [versionOffset, setVersionOffset] = useState(0);
  const [dragging, setDragging] = useState(false);

  useEffect(() => {
    let active = true;
    Promise.all([request<Version[]>(`?limit=25&offset=${offset}`), request<{ maxBytes: number }>("/limits")])
      .then(([list, limits]) => {
        if (active) { setItems(list); setMaxBytes(limits.maxBytes); setSelected((previous) => previous ?? list[0]); }
      }).catch((err: Error) => { if (active) setError(err.message); })
      .finally(() => { if (active) setLoading(false); });
    return () => { active = false; };
  }, [offset]);

  const selectedPath = selected ? versionPath(selected) : "";
  const parent = selected?.resumeId;
  useEffect(() => {
    if (!parent) return;
    let active = true;
    request<Version[]>(`/${parent}/versions?limit=25&offset=${versionOffset}`)
      .then((list) => { if (active) setVersions(list); })
      .catch((err: Error) => { if (active) setError(err.message); });
    return () => { active = false; };
  }, [parent, selectedPath, versionOffset]);

  useEffect(() => {
    if (!selectedPath) return;
    let active = true;
    let timer: ReturnType<typeof setTimeout>;
    async function poll() {
      try {
        const current = await request<Version>(selectedPath + "/status");
        if (!active) return;
        setSelected(current);
        if (current.status === "ready") {
          const result = await request<Profile>(selectedPath + "/profile");
          if (active) setProfile(result);
        } else if (current.status === "pending" || current.status === "processing") {
          timer = setTimeout(poll, 1000);
        }
      } catch (err) {
        if (active) setError((err as Error).message);
      }
    }
    void poll();
    return () => { active = false; clearTimeout(timer); };
  }, [selectedPath, selected?.status]);

  function select(version?: Version) {
    if (version?.id && version.id === selected?.id) return;
    setReplace(false);
    if (version?.resumeId !== selected?.resumeId) {
      setVersions([]);
      setVersionOffset(0);
    }
    setSelected(version);
    setProfile(undefined);
    setEdits([]);
    setAdded({ section: "other", value: "" });
    setNotice("");
    setError("");
  }

  async function actionCall(fn: () => Promise<void>) {
    setBusy(true);
    setError("");
    try { await fn(); }
    catch (err) { setError((err as Error).message); }
    finally { setBusy(false); }
  }

  function upload(file: File) {
    if (!/\.(pdf|docx)$/i.test(file.name)) { setError(messages.UNSUPPORTED_DOCUMENT); return; }
    if (maxBytes && file.size > maxBytes) { setError(messages.FILE_TOO_LARGE); return; }
    const target = replace && parent ? `/${parent}/versions` : "";
    const form = new FormData();
    form.append("file", file);
    void actionCall(async () => {
      setProgress(0);
      let version: Version;
      try {
        version = await new Promise<Version>((resolve, reject) => {
          const upload = new XMLHttpRequest();
          upload.open("POST", base + target);
          upload.setRequestHeader("x-careerpilot-request", "1");
          upload.timeout = 30000;
          upload.upload.onprogress = (event) => {
            if (event.lengthComputable) setProgress(Math.round(event.loaded * 100 / event.total));
          };
          upload.onerror = upload.ontimeout = () => reject(new Error(messages.API_UNAVAILABLE));
          upload.onload = () => {
            try {
              const data = JSON.parse(upload.responseText);
              if (upload.status >= 200 && upload.status < 300) resolve(data as Version);
              else reject(new Error(messages[data.code] ?? "The upload could not complete."));
            } catch { reject(new Error("The upload could not complete.")); }
          };
          upload.send(form);
        });
      } finally { setProgress(undefined); }
      select(version);
      setReplace(false);
      setVersionOffset(0);
      setOffset(0);
      setItems(await request<Version[]>("?limit=25"));
    });
  }

  function update(index: number, claim: Claim, values: Partial<Edit>) {
    setEdits((previous) => {
      const current = previous.find((edit) => edit.index === index) ??
        { index, section: claim.section, value: claim.value, start: claim.start, end: claim.end };
      return [...previous.filter((edit) => edit.index !== index), { ...current, ...values }];
    });
  }

  const sections = new Set(profile?.claims.map((claim) => claim.section) ?? []);
  const excerpts = new Map<string, string>();
  for (const claim of profile?.claims ?? []) {
    if (claim.evidence) excerpts.set(`${claim.evidence.page ?? ""}:${claim.evidence.paragraph}`, claim.evidence.text);
  }

  return (
    <div className="space-y-4">
      <PageHeading title="My Resume" description="Review the experience and skills Jarvis extracted from your resume." />
      <div className="resume-grid">
      <div className="space-y-4">
      {selected && <Card className="space-y-4">
        <h2 className="break-words text-lg font-semibold">{selected.filename}</h2>
        <div className="flex flex-wrap items-center gap-3">
          <label>Version{" "}
            <select className="ui-field max-w-56" value={selected.id}
              onChange={(event) => select(versions.find((version) => version.id === event.target.value))}>
              {!versions.some((version) => version.id === selected.id) && <option value={selected.id}>{selected.number}</option>}
              {versions.map((version) => <option key={version.id} value={version.id}>{version.number} — {version.filename}</option>)}
            </select>
          </label>
          {versionOffset > 0 && <button className={action} onClick={() => setVersionOffset(versionOffset - 25)}>Newer versions</button>}
          {versions.length === 25 && <button className={action} onClick={() => setVersionOffset(versionOffset + 25)}>Older versions</button>}
          <a className={action} href={base + selectedPath + "/file"}><Download size={15} aria-hidden /> Download original</a>
          <button className={action} disabled={busy} onClick={() => setConfirmDelete(true)}><Trash2 size={15} aria-hidden /> Delete resume</button>
        </div>
        <div className="inline-actions"><Pill tone={selected.status === "ready" ? "success" : selected.status === "failed" ? "danger" : "accent"}><span className="capitalize">{selected.status}</span></Pill>
          <p className="text-sm text-muted-foreground">Uploaded {new Date(selected.createdAt).toLocaleDateString()}</p>
        </div>
        {(selected.status === "pending" || selected.status === "processing") && <div className="grid gap-2" role="status" aria-live="polite">
          <p className="text-sm text-muted-foreground">Extracting your profile locally…</p><div className="processing-progress" aria-hidden="true" />
        </div>}
        {selected.status === "failed" && <div className="space-y-2">
          <p>{messages[selected.errorCode ?? ""] ?? "Local processing failed."}</p>
          <button className={action} disabled={busy} onClick={() => void actionCall(async () => {
            setSelected(await request<Version>(selectedPath + "/analyze", { method: "POST" }));
          })}>Retry processing</button>
        </div>}
        {selected.status === "ready" && !profile && <p role="status">Loading profile…</p>}
      </Card>}
      {selected && profile && <ResumeDocument key={selected.id} base={base + selectedPath}
        isPDF={selected.mime === "application/pdf" || /\.pdf$/i.test(selected.filename)}
        excerpts={[...excerpts].map(([key, text]) => ({ key, text }))} />}
      <Card id="upload" className="space-y-3">
        <h2 className="text-lg font-semibold">Upload resume</h2>
        <p className="text-sm text-muted-foreground">PDF or DOCX{maxBytes ? `, up to ${(maxBytes / 1048576).toFixed(1)} MiB` : ""}. Files and extraction stay on this computer.</p>
        {selected && <label className="flex gap-2 text-sm">
          <input type="checkbox" checked={replace} onChange={(event) => setReplace(event.target.checked)} />
          Add a version to the selected resume
        </label>}
        <m.div className={`upload-drop ${dragging ? "upload-drop-active" : ""}`}
          animate={{ scale: dragging ? 1.006 : 1, backgroundColor: dragging ? "#eeecff" : "#f8f7ff", borderColor: dragging ? "#5145d9" : "#a69eeb" }}
          transition={motionTransitions.quick}
          onDragEnter={(event) => { event.preventDefault(); setDragging(true); }}
          onDragOver={(event) => event.preventDefault()}
          onDragLeave={(event) => { if (!event.currentTarget.contains(event.relatedTarget as Node | null)) setDragging(false); }}
          onDrop={(event) => { event.preventDefault(); setDragging(false); if (!busy && event.dataTransfer.files[0]) upload(event.dataTransfer.files[0]); }}>
          <span className="empty-icon"><UploadCloud size={21} aria-hidden /></span>
          <strong className="text-sm">Drag a resume here</strong>
          <label className="ui-button ui-primary cursor-pointer focus-within:outline-2 focus-within:outline-offset-2 focus-within:outline-primary">
            <span>Choose file</span>
            <input className="sr-only" type="file" accept=".pdf,.docx" disabled={busy} onChange={(event) => {
              const file = event.target.files?.[0];
              event.target.value = "";
              if (file) upload(file);
            }} />
          </label>
        </m.div>
        {progress != null && <div className="ui-label" role="progressbar" aria-label="Resume upload" aria-valuemin={0} aria-valuemax={100}
          aria-valuenow={progress} aria-valuetext={`Uploading ${progress} percent`}>
          <span>Uploading · {progress}%</span><div className="upload-progress-track"><m.span initial={reducedMotion ? false : { scaleX: 0 }}
            style={reducedMotion ? { width: `${progress}%` } : undefined} animate={{ scaleX: reducedMotion ? 1 : progress / 100 }} transition={motionTransitions.quick} /></div>
        </div>}
      </Card>
      {error && <p role="alert" className="notice notice-error">{error}</p>}
      {(busy || notice) && <p role="status" className="notice">{busy ? "Saving or uploading…" : notice}</p>}
      <Card className="space-y-3">
        <h2 className="text-lg font-semibold">Saved resumes</h2>
        {loading ? <Skeleton rows={1} /> : items.length === 0 ? <Empty title="No resumes on this page">Your uploads stay in this local workspace.</Empty> :
          <ul className="space-y-2">{items.map((item) => <li key={item.resumeId}>
            <button className={action} aria-pressed={parent === item.resumeId} disabled={busy} onClick={() => select(item)}>
              <FileText size={16} aria-hidden /><span className="min-w-0 break-all">{item.filename}</span>
            </button>
          </li>)}</ul>}
        <div className="flex gap-2">
          {offset > 0 && <button className={action} onClick={() => setOffset(offset - 25)}>Previous resumes</button>}
          {items.length === 25 && <button className={action} onClick={() => setOffset(offset + 25)}>More resumes</button>}
        </div>
      </Card>
      </div>
      <div className="min-w-0">
      {!profile && <Card><Empty title={selected ? "Candidate profile" : "Your extracted profile"}>
        {selected ? "Profile fields appear when extraction is ready." : "Upload a resume to review your skills, experience, and their source evidence."}
      </Empty></Card>}
      {profile && <Card className="space-y-4">
        <h2 className="text-lg font-semibold">Candidate profile</h2>
        <p className="text-sm text-muted-foreground">{sections.size} profile sections present · Revision {profile.revision} · {profile.reviewed ? "Reviewed" : "Needs review"} · {profile.experienceMonths} months with usable dates</p>
        {profile.warnings.map((warning) => <p className="text-sm" key={warning}>{warning}</p>)}
        {Object.entries(labels).map(([section, label]) => {
          const claims = profile.claims.map((claim, index) => ({ claim, index })).filter(({ claim }) => claim.section === section);
          if (!claims.length) return null;
          const categories = section === "skills" ? [...new Set(claims.map(({ claim }) => claim.category ?? "Other skills"))] : [label];
          return <MotionDisclosure key={section} title={label} count={claims.length} className="space-y-2" defaultOpen={section === "name" || section === "skills"}>
            {categories.map((category) => <div className="space-y-2" key={category}>
              {section === "skills" && <h4 className="text-sm font-medium">{category}</h4>}
              {claims.filter(({ claim }) => section !== "skills" || (claim.category ?? "Other skills") === category).map(({ claim, index }) => {
                const edit = edits.find((item) => item.index === index);
                return <div key={index} className="space-y-1 border-b border-border pb-2">
                  <label className="block text-sm">
                    <span className="sr-only">{label} claim {index + 1}</span>
                    <textarea className={field} rows={2} disabled={edit?.remove} maxLength={1000}
                      value={edit?.value ?? claim.value} onChange={(event) => update(index, claim, { value: event.target.value })} />
                  </label>
                  {(section === "experience" || section === "internships") && <div className="flex flex-wrap gap-3">
                    <label className="text-sm">Start month <input type="month" disabled={edit?.remove}
                      value={edit?.start ?? claim.start ?? ""} onChange={(event) => update(index, claim, { start: event.target.value })} /></label>
                    <label className="text-sm">End month <input type="month" disabled={edit?.remove}
                      value={edit?.end ?? claim.end ?? ""} onChange={(event) => update(index, claim, { end: event.target.value })} /></label>
                  </div>}
                  <div className="flex flex-wrap gap-3 text-sm">
                    <span>{claim.origin.replaceAll("_", " ")} · {claim.confidence.replaceAll("_", " ")}</span>
                    <label><input type="checkbox" checked={edit?.remove ?? false} onChange={(event) => update(index, claim, { remove: event.target.checked })} /> Remove</label>
                  </div>
                  {!!claim.relatedSkills?.length && <p className="text-sm">Related technologies: {claim.relatedSkills.join(", ")}</p>}
                  {claim.evidence && <MotionDisclosure title={claim.origin === "user" ? "Original source for corrected claim" : "Source evidence"}>
                    <p className="mt-1 break-words">{claim.evidence.page ? `Page ${claim.evidence.page}, line` : "Paragraph"} {claim.evidence.paragraph}: {claim.evidence.text}</p>
                  </MotionDisclosure>}
                </div>;
              })}
            </div>)}
          </MotionDisclosure>;
        })}
        <div className="space-y-2">
          <h3 className="font-semibold">Add missing information</h3>
          <label className="block text-sm">Section
            <select className={field} value={added.section} onChange={(event) => setAdded({ section: event.target.value, value: added.value })}>
              {Object.entries(labels).map(([key, value]) => <option key={key} value={key}>{value}</option>)}
            </select>
          </label>
          <label className="block text-sm">Claim
            <textarea className={field} maxLength={1000} value={added.value} onChange={(event) => setAdded({ ...added, value: event.target.value })} />
          </label>
        </div>
        <button className="ui-button ui-primary" disabled={busy} onClick={() => void actionCall(async () => {
          const updates = added.value.trim() ? [...edits, added] : edits;
          const result = await request<Profile>(selectedPath + "/profile", {
            method: "PATCH", headers: { "content-type": "application/json" },
            body: JSON.stringify({ revision: profile.revision, edits: updates }),
          });
          setProfile(result);
          setEdits([]);
          setAdded({ section: "other", value: "" });
          setNotice("Reviewed profile saved.");
        })}>Save reviewed profile</button>
      </Card>}
      </div>
      </div>
      {confirmDelete && selected && <Dialog title="Delete this resume?" close={() => setConfirmDelete(false)}>
        <p className="text-sm text-muted-foreground">All versions, extracted profiles, and associated matches for this resume will be removed.</p>
        <div className="inline-actions mt-4">
          <button type="button" className="ui-button" onClick={() => setConfirmDelete(false)}>Keep resume</button>
          <button type="button" className="ui-button border-red-300 text-red-800" disabled={busy} onClick={() => {
            setConfirmDelete(false);
            void actionCall(async () => {
              await request(`/${selected.resumeId}`, { method: "DELETE" }); select();
              setItems(await request<Version[]>(`?limit=25&offset=${offset}`));
              setNotice("Resume deleted.");
            });
          }}>Delete resume</button>
        </div>
      </Dialog>}
    </div>
  );
}
