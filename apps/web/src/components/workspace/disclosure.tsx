"use client";

import { useId, useState, type ReactNode } from "react";
import { AnimatePresence, useReducedMotion } from "motion/react";
import * as m from "motion/react-m";
import { ChevronDown } from "lucide-react";
import { motionTransitions } from "@/lib/motion";

export function AnimatedRegion({
  id, open, label, children, className = "",
}: { id: string; open: boolean; label: string; children: ReactNode; className?: string }) {
  const reduced = useReducedMotion();
  return <AnimatePresence initial={false}>
    {open && <m.div key={id} id={id} role="region" aria-label={label} className={className}
      initial={{ height: 0, opacity: 0 }} animate={{ height: "auto", opacity: 1 }} exit={{ height: 0, opacity: 0 }}
      transition={reduced ? { duration: 0 } : motionTransitions.standard}>
      {children}
    </m.div>}
  </AnimatePresence>;
}

export function MotionDisclosure({
  title, children, defaultOpen = false, className = "", count,
}: { title: string; children: ReactNode; defaultOpen?: boolean; className?: string; count?: number }) {
  const [open, setOpen] = useState(defaultOpen);
  const id = useId();
  const reduced = useReducedMotion();
  return <section className={`motion-disclosure ${className}`}>
    <h3 className="motion-disclosure-heading">
      <button type="button" className="motion-disclosure-trigger" aria-expanded={open} aria-controls={id}
        onClick={() => setOpen((value) => !value)}>
        <span>{title}{count != null && <span className="motion-disclosure-count">({count})</span>}</span>
        <m.span aria-hidden="true" animate={{ rotate: open ? 180 : 0 }} transition={reduced ? { duration: 0 } : motionTransitions.quick}>
          <ChevronDown size={16} />
        </m.span>
      </button>
    </h3>
    <AnimatedRegion id={id} open={open} label={title} className="motion-disclosure-content">
      <div className="motion-disclosure-inner">{children}</div>
    </AnimatedRegion>
  </section>;
}
