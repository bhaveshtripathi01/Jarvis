import type { Transition, Variants } from "motion/react";

export const motionDuration = {
  instant: 0.12,
  quick: 0.18,
  standard: 0.24,
  panel: 0.28,
  count: 0.72,
  outerOrbit: 24,
  innerOrbit: 16,
  compassFloat: 5,
} as const;

export const motionEase = {
  standard: [0.2, 0.8, 0.2, 1] as const,
  enter: [0.16, 1, 0.3, 1] as const,
};

export const motionTransitions = {
  quick: { duration: motionDuration.quick, ease: motionEase.standard },
  standard: { duration: motionDuration.standard, ease: motionEase.standard },
  panel: { duration: motionDuration.panel, ease: motionEase.enter },
  sidebar: { duration: motionDuration.panel, ease: motionEase.standard },
  count: { duration: motionDuration.count, ease: motionEase.enter } satisfies Transition,
  spring: { type: "spring", stiffness: 360, damping: 34 } satisfies Transition,
  score: { type: "spring", stiffness: 95, damping: 28, mass: 0.8 } satisfies Transition,
  outerOrbit: { duration: motionDuration.outerOrbit, ease: "linear", repeat: Infinity, repeatType: "loop" } satisfies Transition,
  innerOrbit: { duration: motionDuration.innerOrbit, ease: "linear", repeat: Infinity, repeatType: "loop" } satisfies Transition,
  compassFloat: { duration: motionDuration.compassFloat, ease: "easeInOut", repeat: Infinity, repeatType: "loop" } satisfies Transition,
} satisfies Record<string, Transition>;

export const motionVariants: Record<string, Variants> = {
  page: {
    initial: { opacity: 0, y: 5 },
    enter: { opacity: 1, y: 0, transition: motionTransitions.panel },
    exit: { opacity: 0, y: -2, pointerEvents: "none", transition: motionTransitions.quick },
  },
  banner: {
    initial: { opacity: 0, y: 6 },
    enter: { opacity: 1, y: 0, transition: motionTransitions.panel },
  },
  card: {
    rest: { y: 0, transition: motionTransitions.quick },
    hover: { y: -2, transition: motionTransitions.quick },
    press: { scale: 0.99, transition: motionTransitions.quick },
  },
  disclosure: {
    closed: { height: 0, opacity: 0, transition: motionTransitions.quick },
    open: { height: "auto", opacity: 1, transition: motionTransitions.standard },
  },
};

export const motionStagger = { delayChildren: 0.04, staggerChildren: 0.045 } satisfies Transition;

export const uploadProgressTransition = { duration: motionDuration.quick, ease: motionEase.standard };
