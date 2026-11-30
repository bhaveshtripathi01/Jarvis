import Link from "next/link";
import type { ComponentProps, ReactNode } from "react";
import { Inbox } from "lucide-react";

export function PageHeading({ title, description, actions }: { title: string; description?: string; actions?: ReactNode }) {
  return <div className="page-heading"><div><h1>{title}</h1>{description && <p>{description}</p>}</div>{actions && <div className="page-actions">{actions}</div>}</div>;
}

export function TextLink({ href, children, primary = false }: { href: string; children: ReactNode; primary?: boolean }) {
  return <Link className={primary ? "ui-button ui-primary" : "ui-button"} href={href}>{children}</Link>;
}

export function Empty({ title, children, action }: { title: string; children: ReactNode; action?: ReactNode }) {
  return <div className="empty-state"><span className="empty-icon"><Inbox size={22} aria-hidden /></span>
    <h3>{title}</h3><p>{children}</p>{action}</div>;
}

export function Pill({ tone = "neutral", children }: { tone?: "neutral" | "accent" | "success" | "warning" | "danger"; children: ReactNode }) {
  return <span className={`pill pill-${tone}`}>{children}</span>;
}

export function Skeleton({ rows = 3 }: { rows?: number }) {
  return <div className="skeletons" role="status"><span className="sr-only">Loading</span>
    {Array.from({ length: rows }, (_, i) => <span key={i} aria-hidden />)}</div>;
}

export function IconButton({ label, className, ...props }: ComponentProps<"button"> & { label: string }) {
  return <button type="button" aria-label={label} data-tooltip={label} className={`icon-button ${className ?? ""}`} {...props} />;
}

export function CompanyMark({ company, className }: { company: string; className?: string }) {
  const initials = company.trim().split(/\s+/).slice(0, 2).map((word) => Array.from(word)[0]?.toUpperCase()).join("") || "—";
  const tones = ["violet", "blue", "green", "rose", "amber"];
  const tone = tones[Array.from(company).reduce((n, char) => n + (char.codePointAt(0) ?? 0), 0) % tones.length];
  return <span aria-hidden="true" className={`company-mark company-${tone} ${className ?? ""}`}>{initials}</span>;
}
