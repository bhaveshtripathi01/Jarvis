"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";
import { useEffect, useState, type ReactNode } from "react";
import { AnimatePresence } from "motion/react";
import * as m from "motion/react-m";
import {
  Bell, Bookmark, BriefcaseBusiness, Camera, ChevronRight, Compass, FileText, LayoutDashboard,
  Menu, PanelLeftClose, PanelLeftOpen, Settings2, ShieldCheck, Sparkles, X,
} from "lucide-react";
import { IconButton } from "./primitives";
import { WorkspaceMotion } from "./motion-provider";
import { motionTransitions, motionVariants } from "@/lib/motion";

const pages = [
  { label: "Overview", href: "/dashboard", Icon: LayoutDashboard },
  { label: "Discover Jobs", href: "/jobs", Icon: Compass },
  { label: "Recommendations", href: "/recommendations", Icon: Sparkles },
  { label: "Saved Jobs", href: "/saved", Icon: Bookmark },
  { label: "My Resume", href: "/resume", Icon: FileText },
  { label: "Screenshot Intelligence", href: "/apply/screenshot", Icon: Camera },
];
const upcoming = [
  { label: "Applications", Icon: BriefcaseBusiness },
  { label: "Notifications", Icon: Bell },
];
export function Shell({ children }: { children: ReactNode }) {
  const pathname = usePathname();
  const [collapsed, setCollapsed] = useState(false);
  const [mobile, setMobile] = useState(false);
  const label = pages.find((item) => item.href === pathname)?.label ?? (pathname === "/settings" ? "Settings" : "Workspace");
  useEffect(() => {
    const query = window.matchMedia("(max-width: 880px)");
    const reset = () => { if (query.matches) setCollapsed(false); };
    query.addEventListener("change", reset);
    return () => query.removeEventListener("change", reset);
  }, []);
  useEffect(() => {
    if (!mobile) return;
    const close = (event: KeyboardEvent) => {
      if (event.key === "Escape") {
        setMobile(false); requestAnimationFrame(() => document.getElementById("open-navigation")?.focus());
      }
      if (event.key === "Tab") {
        const links = Array.from(document.querySelectorAll<HTMLElement>("#workspace-navigation a, #workspace-navigation button"))
          .filter((item) => item.getClientRects().length);
        const first = links[0], last = links.at(-1);
        if (event.shiftKey && document.activeElement === first) { event.preventDefault(); last?.focus(); }
        if (!event.shiftKey && document.activeElement === last) { event.preventDefault(); first?.focus(); }
      }
    };
    window.addEventListener("keydown", close);
    document.getElementById("close-navigation")?.focus();
    return () => window.removeEventListener("keydown", close);
  }, [mobile]);
  const settings = pathname === "/settings";
  return <WorkspaceMotion><div className={`app-shell ${collapsed ? "rail-collapsed" : ""}`}>
    <a className="skip-link" href="#main">Skip to content</a>
    {mobile && <button className="nav-scrim" aria-label="Close navigation overlay" tabIndex={-1} onClick={() => setMobile(false)} />}
    <aside id="workspace-navigation" className={`sidebar ${mobile ? "nav-open" : ""}`}>
      <div className="sidebar-brand">
        <Link href="/dashboard" className="brand" onClick={() => setMobile(false)} aria-label="Jarvis overview">
          <span className="brand-symbol" aria-hidden><span /><span /><span /></span>
          <m.span className="rail-label" aria-hidden={collapsed} animate={{ opacity: collapsed ? 0 : 1, width: collapsed ? 0 : "auto", x: collapsed ? -4 : 0 }} transition={motionTransitions.quick}>Jarvis</m.span>
        </Link>
        <IconButton label={collapsed ? "Expand sidebar" : "Collapse sidebar"} title={collapsed ? "Expand sidebar" : "Collapse sidebar"} className="rail-toggle"
          aria-expanded={!collapsed} aria-controls="workspace-navigation" onClick={() => setCollapsed(!collapsed)}>
          {collapsed ? <PanelLeftOpen size={17} /> : <PanelLeftClose size={17} />}
        </IconButton>
        <IconButton label="Close navigation" id="close-navigation" className="mobile-close" onClick={() => {
          setMobile(false); requestAnimationFrame(() => document.getElementById("open-navigation")?.focus());
        }}><X size={19} /></IconButton>
      </div>
      <nav aria-label="Workspace" className="sidebar-nav">
        <p className="nav-caption rail-label">Workspace</p>
        {pages.map(({ label, href, Icon }) => <Link key={href} href={href} title={collapsed ? label : undefined}
          className="nav-item" aria-current={pathname === href ? "page" : undefined} aria-label={label} onClick={() => setMobile(false)}>
          {pathname === href && <m.span layoutId="active-nav-indicator" className="nav-active-indicator" aria-hidden="true" transition={motionTransitions.spring} />}
          <Icon size={18} aria-hidden /><m.span className="rail-label" aria-hidden={collapsed} animate={{ opacity: collapsed ? 0 : 1, width: collapsed ? 0 : "auto", x: collapsed ? -4 : 0 }} transition={motionTransitions.quick}>{label}</m.span>
        </Link>)}
        <p className="nav-caption nav-upcoming rail-label">Upcoming</p>
        {upcoming.map(({ label, Icon }) => <span className="nav-item nav-unavailable" key={label} title={`${label} (upcoming)`}>
          <Icon size={17} aria-hidden /><span className="rail-label">{label}</span><span className="sr-only"> — upcoming</span>
        </span>)}
      </nav>
      <div className="sidebar-footer">
        <Link href="/settings" className="nav-item" title={collapsed ? "Settings" : undefined} aria-label="Settings"
          aria-current={settings ? "page" : undefined} onClick={() => setMobile(false)}>{settings && <m.span layoutId="active-nav-indicator" className="nav-active-indicator" aria-hidden="true" transition={motionTransitions.spring} />}<Settings2 size={18} aria-hidden /><m.span className="rail-label" aria-hidden={collapsed} animate={{ opacity: collapsed ? 0 : 1, width: collapsed ? 0 : "auto", x: collapsed ? -4 : 0 }} transition={motionTransitions.quick}>Settings</m.span></Link>
        <Link href="/settings" className="account" aria-label="Local workspace preferences" onClick={() => setMobile(false)}>
          <span className="account-avatar" aria-hidden>J</span>
          <m.span className="rail-label" aria-hidden={collapsed} animate={{ opacity: collapsed ? 0 : 1, width: collapsed ? 0 : "auto", x: collapsed ? -4 : 0 }} transition={motionTransitions.quick}><strong>My workspace</strong><small>Local account</small></m.span>
        </Link>
      </div>
    </aside>
    <div className="shell-main" inert={mobile}>
      <header className="topbar">
        <div className="breadcrumbs">
          <IconButton label="Open navigation" id="open-navigation" className="mobile-toggle"
            aria-expanded={mobile} aria-controls="workspace-navigation" onClick={() => setMobile(!mobile)}><Menu size={21} /></IconButton>
          <span className="breadcrumb-root">Workspace</span><ChevronRight size={14} className="breadcrumb-root" aria-hidden />
          <span aria-current="page">{label}</span>
        </div>
        <Link className="top-local" href="/settings" aria-label="Local workspace settings"><ShieldCheck size={16} aria-hidden /><span>Local workspace</span></Link>
      </header>
      <main id="main" className="workspace-content">
        <AnimatePresence mode="sync" initial={false}>
          <m.div className="route-transition" key={pathname} initial="initial" animate="enter" exit="exit" variants={motionVariants.page}>
            {children}
          </m.div>
        </AnimatePresence>
      </main>
    </div>
  </div></WorkspaceMotion>;
}
