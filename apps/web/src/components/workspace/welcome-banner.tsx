"use client";

import { useEffect, useRef, useState, type RefObject } from "react";
import type { ReactNode } from "react";
import { Compass, Pause, Play } from "lucide-react";
import { animate, useInView, useReducedMotion } from "motion/react";
import * as m from "motion/react-m";
import { motionTransitions } from "@/lib/motion";

function useDocumentVisible() {
  const [visible, setVisible] = useState(true);
  useEffect(() => {
    const update = () => setVisible(document.visibilityState === "visible");
    update();
    document.addEventListener("visibilitychange", update);
    return () => document.removeEventListener("visibilitychange", update);
  }, []);
  return visible;
}

function OrbitalIllustration({ artRef }: { artRef: RefObject<HTMLDivElement | null> }) {
  const inView = useInView(artRef, { amount: 0.25 });
  const documentVisible = useDocumentVisible();
  const reducedMotion = useReducedMotion();
  const [paused, setPaused] = useState(false);
  const outerRef = useRef<HTMLDivElement>(null);
  const innerRef = useRef<HTMLDivElement>(null);
  const compassRef = useRef<HTMLSpanElement>(null);
  const animations = useRef<ReturnType<typeof animate>[]>([]);
  const active = inView && documentVisible && !paused && !reducedMotion;

  useEffect(() => {
    if (!active) {
      animations.current.forEach((animation) => animation.pause());
      return;
    }
    if (animations.current.length) {
      animations.current.forEach((animation) => animation.play());
      return () => animations.current.forEach((animation) => animation.pause());
    }
    if (!outerRef.current || !innerRef.current || !compassRef.current) return;
    animations.current = [
      animate(outerRef.current, { rotate: 360 }, motionTransitions.outerOrbit),
      animate(innerRef.current, { rotate: -360 }, motionTransitions.innerOrbit),
      animate(compassRef.current, { rotate: [-9, 5, -9], y: [0, -4, 0] }, motionTransitions.compassFloat),
    ];
    // Pause at the current transforms when the artwork leaves view or the tab is hidden.
    return () => animations.current.forEach((animation) => animation.pause());
  }, [active]);

  const toggleLabel = reducedMotion
    ? "Decorative animation disabled by reduced-motion preference"
    : paused ? "Resume decorative animation" : "Pause decorative animation";

  return <>
    <m.div ref={artRef} className="welcome-art-visual" aria-hidden="true" initial={{ opacity: 0, scale: 0.97 }}
      animate={{ opacity: 0.65, scale: 1 }} transition={motionTransitions.panel}>
      <div className="welcome-orbits">
        <m.div ref={outerRef} className="orbit-spin orbit-outer" initial={{ rotate: 0 }}>
          <span className="orbit-ring" /><span className="orbit-satellite orbit-satellite-outer" />
        </m.div>
        <m.div ref={innerRef} className="orbit-spin orbit-inner" initial={{ rotate: 0 }}>
          <span className="orbit-ring" /><span className="orbit-satellite orbit-satellite-inner" />
        </m.div>
        <m.span ref={compassRef} className="art-core-float" initial={{ rotate: -9, y: 0 }}>
          <span className="art-core"><Compass size={50} strokeWidth={1.3} /></span>
        </m.span>
      </div>
    </m.div>
    <button type="button" className="art-motion-toggle" aria-label={toggleLabel}
      aria-pressed={!!reducedMotion || paused} disabled={!!reducedMotion}
      title={toggleLabel} onClick={() => setPaused((value) => !value)}>
      {paused || reducedMotion ? <Play size={12} aria-hidden /> : <Pause size={12} aria-hidden />}
    </button>
  </>;
}

export function WelcomeBanner({ description, action }: { description: string; action: ReactNode }) {
  const artRef = useRef<HTMLDivElement>(null);
  return <section className="welcome" aria-labelledby="welcome-title">
    <div className="welcome-art-entrance">
      <OrbitalIllustration artRef={artRef} />
    </div>
    <div><h2 id="welcome-title">Welcome to Jarvis</h2><p>{description}</p>{action}</div>
  </section>;
}
