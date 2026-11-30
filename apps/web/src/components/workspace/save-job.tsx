"use client";

import { useState } from "react";
import { useRouter } from "next/navigation";
import { AnimatePresence } from "motion/react";
import * as m from "motion/react-m";
import { Bookmark } from "lucide-react";
import { IconButton } from "./primitives";
import { motionTransitions } from "@/lib/motion";

export function SaveJob({ id, saved, onChange }: { id: string; saved: boolean; onChange?: () => void }) {
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const router = useRouter();
  return <span className="inline-flex flex-wrap items-center gap-1">
    <IconButton label={saved ? "Remove saved job" : "Save job"} aria-pressed={saved} disabled={busy}
      onClick={async () => {
        const next = !saved;
        setBusy(true); setError("");
        try {
          const response = await fetch(`/internal/matching/matches/${id}/saved`, {
            method: "PUT", cache: "no-store",
            headers: { "content-type": "application/json", "x-careerpilot-request": "1" },
            body: JSON.stringify({ saved: next }),
          });
          if (!response.ok) throw new Error();
          if (onChange) onChange(); else router.refresh();
        } catch { setError("Could not update saved jobs. Try again."); }
        finally { setBusy(false); }
      }}><AnimatePresence mode="sync" initial={false}><m.span key={saved ? "saved" : "unsaved"}
        initial={{ scale: 0.72, rotate: saved ? -10 : 8 }} animate={{ scale: 1, rotate: 0 }}
        exit={{ scale: 0.72 }} transition={motionTransitions.quick}>
        <Bookmark size={17} fill={saved ? "currentColor" : "none"} aria-hidden />
      </m.span></AnimatePresence></IconButton>
    {error && <span role="alert" className="text-xs text-red-800">{error}</span>}
  </span>;
}
