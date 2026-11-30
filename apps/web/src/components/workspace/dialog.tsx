"use client";

import { useEffect, useId, useRef, type ReactNode } from "react";
import { X } from "lucide-react";
import { useReducedMotion } from "motion/react";
import * as m from "motion/react-m";
import { IconButton } from "./primitives";
import { motionTransitions } from "@/lib/motion";

export function Dialog({ title, children, close, wide = false }: { title: string; children: ReactNode; close: () => void; wide?: boolean }) {
  const ref = useRef<HTMLDialogElement>(null);
  const titleId = useId();
  const reduced = useReducedMotion();
  useEffect(() => {
    const dialog = ref.current;
    const previous = document.activeElement;
    dialog?.showModal();
    return () => {
      dialog?.close();
      if (previous instanceof HTMLElement) previous.focus();
    };
  }, []);
  return <dialog ref={ref} className={wide ? "ui-dialog ui-dialog-wide" : "ui-dialog"} aria-labelledby={titleId} onCancel={(event) => { event.preventDefault(); close(); }}>
    <m.div className="dialog-motion-panel" initial={{ opacity: 0, y: 4, scale: 0.99 }} animate={{ opacity: 1, y: 0, scale: 1 }}
      transition={reduced ? { duration: 0 } : motionTransitions.panel}>
      <div className="section-header"><h2 id={titleId}>{title}</h2>
        <IconButton label="Close dialog" onClick={close}><X size={18} aria-hidden /></IconButton>
      </div>
      {children}
    </m.div>
  </dialog>;
}
