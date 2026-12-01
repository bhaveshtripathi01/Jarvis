"use client";

import Image from "next/image";
import { useCallback, useEffect, useState } from "react";
import { UploadCloud } from "lucide-react";
import { Card } from "@/components/ui/card";
import { Dialog } from "@/components/workspace/dialog";
import { Empty, Pill, Skeleton } from "@/components/workspace/primitives";
import { ReviewEditor } from "./review";
import { describeError, hasExtraction, isPending, request, RequestError, root, statusLabel, type Asset, type Claim, type Limits, type OCR, type Review } from "./data";

const pageSize = 30;
const formatDate = (value: string) => new Date(value).toLocaleString();

export function ScreenshotWorkspace() {
  const [id, setID] = useState("");
  const [offset, setOffset] = useState(0);
  const [history, setHistory] = useState<Asset[]>();
  const [limits, setLimits] = useState<Limits>();
  const [asset, setAsset] = useState<Asset>();
  const [reviews, setReviews] = useState<Review[]>();
  const [ocr, setOCR] = useState<OCR>();
  const [observed, setObserved] = useState<number[]>([]);
  const [opportunity, setOpportunity] = useState(1);
  const [busy, setBusy] = useState(false);
  const [dragging, setDragging] = useState(false);
  const [deleting, setDeleting] = useState(false);
  const [previewError, setPreviewError] = useState(false);
  const [feedback, setFeedback] = useState("");
  const [error, setError] = useState("");
  const [refresh, setRefresh] = useState(0);

  useEffect(() => {
    const controller = new AbortController();
    request<Limits>("/limits", { signal: controller.signal }).then(setLimits).catch((cause: Error) => {
      if (!controller.signal.aborted) setError(cause.message);
    });
    return () => controller.abort();
  }, [refresh]);
  useEffect(() => {
    const controller = new AbortController();
    let timer: ReturnType<typeof setTimeout>;
    async function load() {
      try {
        const items = await request<Asset[]>(`?limit=${pageSize}&offset=${offset}`, { signal: controller.signal });
        if (controller.signal.aborted) return;
        setHistory(items);
        if (items.some((entry) => isPending(entry.status))) timer = setTimeout(load, 1600);
      } catch (cause) {
        if (!controller.signal.aborted) setError((cause as Error).message);
      }
    }
    void load();
    return () => { controller.abort(); clearTimeout(timer); };
  }, [offset, refresh]);

  const reload = useCallback(async (signal?: AbortSignal) => {
    if (!id) return;
    const active = await request<Asset>("/" + id, { signal });
    if (signal?.aborted) return;
    setAsset(active);
    if (hasExtraction(active.status)) {
      const [extractions, output] = await Promise.all([
        request<Review[]>(`/${id}/extractions`, { signal }), request<OCR>(`/${id}/ocr`, { signal }),
      ]);
      if (signal?.aborted) return;
      setReviews(extractions);
      setOCR(output);
    }
    return active;
  }, [id]);

  useEffect(() => {
    if (!id) return;
    const controller = new AbortController();
    let timer: ReturnType<typeof setTimeout>;
    async function load() {
      try {
        const next = await reload(controller.signal);
        if (next && isPending(next.status)) timer = setTimeout(load, 900);
      } catch (cause) {
        if (!controller.signal.aborted) setError((cause as Error).message);
      }
    }
    void load();
    return () => { controller.abort(); clearTimeout(timer); };
  }, [id, refresh, reload]);

  function choose(next: string) {
    setID(next); setAsset(undefined); setReviews(undefined); setOCR(undefined);
    setPreviewError(false); setOpportunity(1); setObserved([]); setError("");
    setRefresh((n) => n + 1);
  }

  async function upload(files: File[]) {
    if (!files.length || busy) return;
    if (files.length > 12) { setError("Upload up to 12 screenshots at once."); return; }
    setBusy(true); setError(""); setFeedback("");
    let first = "";
    let added = 0;
    let duplicates = 0;
    const failures: string[] = [];
    for (const file of files) {
      if (limits && file.size > limits.maxBytes) { failures.push("An image exceeds the upload size limit."); continue; }
      const form = new FormData();
      form.set("file", file, file.name || "clipboard.png");
      try {
        const item = await request<Asset>("", { method: "POST", body: form });
        first ||= item.id;
        added++;
      } catch (cause) {
        if (cause instanceof RequestError && cause.existingId) {
          first ||= cause.existingId;
          duplicates++;
        } else failures.push((cause as Error).message);
      }
    }
    setOffset(0);
    if (first) choose(first);
    else setRefresh((n) => n + 1);
    setFeedback(`${added} uploaded${duplicates ? ` · ${duplicates} already in history` : ""}`);
    setError([...new Set(failures)].join(" "));
    setBusy(false);
  }

  async function assetAction(kind: "cancel" | "retry" | "delete") {
    setBusy(true); setError("");
    try {
      if (kind === "delete") {
        await request("/" + id, { method: "DELETE" });
        choose(""); setDeleting(false);
        setFeedback("Screenshot and extraction history deleted.");
      } else {
        await request(`/${id}/${kind}`, { method: "POST" });
        setRefresh((n) => n + 1);
      }
    } catch (cause) {
      setError((cause as Error).message);
    } finally { setBusy(false); }
  }

  const activeReview = reviews?.find((item) => item.opportunity === opportunity) ?? reviews?.[0];
  const evidence = observed.flatMap((line) => ocr?.lines[line]?.words ?? []);

  return <div className="space-y-4">
    <Card className="space-y-3">
      <div className="section-header"><h2>Upload screenshots</h2><Pill>Local processing</Pill></div>
      <div tabIndex={0} aria-label="Paste or drop screenshot images" className={`rounded-lg border border-dashed p-5 text-center ${dragging ? "border-primary bg-primary/5" : "border-border"}`}
        onDragOver={(event) => { event.preventDefault(); setDragging(true); }}
        onDragLeave={() => setDragging(false)}
        onDrop={(event) => { event.preventDefault(); setDragging(false); void upload(Array.from(event.dataTransfer.files)); }}
        onPaste={(event) => { const files = Array.from(event.clipboardData.files); if (files.length) { event.preventDefault(); void upload(files); } }}>
        <UploadCloud aria-hidden className="mx-auto mb-2 text-primary" size={22} />
        <p className="text-sm">Drop screenshots here or focus this area and paste an image.</p>
        <label className="ui-button mt-3 cursor-pointer">
          Choose images
          <input type="file" className="sr-only" multiple accept=".png,.jpg,.jpeg,image/png,image/jpeg" disabled={busy} onChange={(event) => {
            const files = Array.from(event.currentTarget.files ?? []); event.currentTarget.value = ""; void upload(files);
          }} />
        </label>
        <p className="mt-2 text-xs text-muted-foreground">PNG or JPEG{limits ? ` · up to ${(limits.maxBytes / 1048576).toFixed(1)} MiB per image · ${limits.maxDimension}px per side · ${limits.maxPixels.toLocaleString()} pixels` : ""}</p>
      </div>
      {(busy || feedback) && <p className="text-sm" role="status">{busy ? "Working…" : feedback}</p>}
      {error && <p className="notice notice-error text-sm" role="alert">{error}{" "}
        <button type="button" className="section-link" onClick={() => { setError(""); setRefresh((n) => n + 1); }}>Refresh</button></p>}
    </Card>

    <Card className="space-y-3">
      <div className="section-header"><h2>Screenshot history</h2></div>
      {history === undefined ? <Skeleton /> : history.length ? <ul className="grid gap-2 sm:grid-cols-2 lg:grid-cols-3">
        {history.map((item) => <li key={item.id}><button type="button" className="ui-button w-full justify-between" aria-pressed={id === item.id} onClick={() => choose(item.id)}>
          <span className="truncate text-sm">{formatDate(item.createdAt)}</span><span className="capitalize">{statusLabel(item.status)}</span>
        </button></li>)}
      </ul> : <p className="text-sm text-muted-foreground">No screenshots on this page.</p>}
      <div className="inline-actions">
        {offset > 0 && <button type="button" className="ui-button" onClick={() => setOffset((n) => Math.max(0, n - pageSize))}>Previous</button>}
        {history?.length === pageSize && <button type="button" className="ui-button" onClick={() => setOffset((n) => n + pageSize)}>Next</button>}
      </div>
    </Card>

    {!id ? <Card><Empty title="Select a screenshot">Upload an image or pick an item from history to review it.</Empty></Card> : !asset ? <Skeleton /> :
      <div className="grid items-start gap-4 lg:grid-cols-2">
        <Card className="space-y-3">
          <div className="section-header"><h2>Screenshot preview</h2><Pill>{statusLabel(asset.status)}</Pill></div>
          <p className="text-xs text-muted-foreground">{asset.width} × {asset.height} · Run {asset.run} · {asset.attempts} attempts</p>
          {previewError ? <p className="notice notice-error" role="alert">Preview unavailable. <button className="section-link" type="button" onClick={() => setPreviewError(false)}>Retry preview</button></p> :
            <div className="relative overflow-hidden rounded border border-border">
              <Image key={id} unoptimized alt="Private recruitment screenshot" src={`${root}/${id}/preview`}
                width={asset.width} height={asset.height} className="h-auto w-full" onError={() => setPreviewError(true)} />
              {evidence.map(({ box }, index) => <span key={index} aria-hidden="true" className="pointer-events-none absolute border-2 border-amber-500 bg-amber-300/30"
                style={{ left: box.x * 100 + "%", top: box.y * 100 + "%", width: box.w * 100 + "%", height: box.h * 100 + "%" }} />)}
            </div>}
          {observed.length > 0 && <div className="space-y-1 text-sm" aria-live="polite">
            {observed.map((line) => ocr?.lines[line] && <p key={line}>{ocr.lines[line].text}</p>)}
            <button className="section-link" type="button" onClick={() => setObserved([])}>Clear evidence highlight</button>
          </div>}
          {ocr && <details className="text-sm"><summary className="cursor-pointer font-medium">OCR output · {Math.round(ocr.confidence)}% average confidence</summary>
            <pre className="mt-2 whitespace-pre-wrap break-words">{ocr.text || "No readable text."}</pre>
            <a href={`${root}/${id}/ocr?format=tsv`} className="section-link" target="_blank" rel="noopener noreferrer">Raw OCR and word coordinates</a>
          </details>}
          {asset.errorCode && <p className="notice notice-error text-sm" role="alert">{describeError(asset.errorCode)}</p>}
          <div className="inline-actions">
            {isPending(asset.status) && <button type="button" className="ui-button" disabled={busy} onClick={() => void assetAction("cancel")}>Cancel OCR</button>}
            {["failed", "cancelled"].includes(asset.status) && <button type="button" className="ui-button" disabled={busy} onClick={() => void assetAction("retry")}>Retry OCR</button>}
            <button type="button" className="ui-button" disabled={busy} onClick={() => setDeleting(true)}>Delete screenshot</button>
          </div>
        </Card>
        <Card className="space-y-3">
          {reviews && reviews.length > 1 && <label className="ui-label">Opportunity
            <select className="ui-field" value={opportunity} onChange={(event) => {setOpportunity(Number(event.target.value)); setObserved([]);}}>
              {reviews.map((item) => <option key={item.opportunity} value={item.opportunity}>
                {item.extraction.fields.title?.value || `Opportunity ${item.opportunity}`} · {statusLabel(item.status)}
              </option>)}
            </select>
          </label>}
          {activeReview ? <ReviewEditor key={`${id}/${activeReview.opportunity}/${activeReview.revision}`} assetId={id} review={activeReview}
            onEvidence={(claim: Claim) => setObserved(claim.lines ?? [])}
            reload={async () => { await reload(); setRefresh((n) => n + 1); }} /> :
            <Empty title={isPending(asset.status) ? "OCR in progress" : "No extraction available"}>
              {isPending(asset.status) ? "Review becomes available after local OCR finishes." : "Retry a failed or cancelled screenshot to extract text."}
            </Empty>}
        </Card>
      </div>}
    {deleting && <Dialog title="Delete screenshot?" close={() => setDeleting(false)}>
      <p className="mb-3 text-sm">The private original, OCR and review history will be removed. Imported catalog jobs are retained.</p>
      <div className="inline-actions">
        <button className="ui-button" type="button" disabled={busy} onClick={() => setDeleting(false)}>Keep screenshot</button>
        <button className="ui-button ui-primary" type="button" disabled={busy} onClick={() => void assetAction("delete")}>Confirm deletion</button>
      </div>
    </Dialog>}
  </div>;
}
