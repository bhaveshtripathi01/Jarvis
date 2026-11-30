"use client";

/**
 * Adapted from Magic UI's MIT Number Ticker component.
 * Copyright (c) Magic UI. The complete MIT notice is in NOTICE.md.
 * Source pattern: https://magicui.design/docs/components/number-ticker
 */
import { useEffect, useRef, type ComponentPropsWithoutRef } from "react";
import { animate, useInView, useMotionValue, useMotionValueEvent, useReducedMotion } from "motion/react";
import { motionTransitions } from "@/lib/motion";

type Props = Omit<ComponentPropsWithoutRef<"span">, "children"> & {
  value: number;
  accessibleLabel: string;
  suffix?: string;
};

const format = (value: number) => Math.max(0, Math.round(value)).toLocaleString("en");

export function NumberTicker({ value, accessibleLabel, suffix = "", className, ...props }: Props) {
  const ref = useRef<HTMLSpanElement>(null);
  const hasEntered = useRef(false);
  const current = useMotionValue(value);
  const inView = useInView(ref, { once: true, margin: "-12% 0px" });
  const reduced = useReducedMotion();

  useMotionValueEvent(current, "change", (latest) => {
    if (ref.current) ref.current.textContent = format(latest) + suffix;
  });

  useEffect(() => {
    if (!inView) return;
    if (reduced) {
      current.set(value);
      hasEntered.current = true;
      return;
    }
    if (!hasEntered.current) {
      current.set(0);
      hasEntered.current = true;
    }
    const controls = animate(current, value, motionTransitions.count);
    return () => controls.stop();
  }, [current, inView, reduced, value]);

  return <span ref={ref} className={`tabular-nums ${className ?? ""}`} {...props}>
    <span aria-hidden="true">{format(value)}{suffix}</span>
    <span className="sr-only">{accessibleLabel}</span>
  </span>;
}
