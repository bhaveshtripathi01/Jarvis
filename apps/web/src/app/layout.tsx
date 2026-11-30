import type { Metadata } from "next";
import Link from "next/link";
import type { ReactNode } from "react";
import "./globals.css";

export const metadata: Metadata = {
  title: "CareerPilot AI",
  description: "Your local CareerPilot AI workspace.",
};

export default function RootLayout({ children }: { children: ReactNode }) {
  return (
    <html lang="en">
      <body>
        <header className="border-b border-border bg-card">
          <div className="mx-auto flex max-w-4xl flex-wrap items-center justify-between gap-4 px-6 py-5">
            <span className="font-semibold tracking-tight">CareerPilot AI</span>
            <nav className="flex flex-wrap gap-4" aria-label="Main navigation">
              <Link href="/dashboard" className="rounded text-sm font-medium text-primary underline-offset-4 hover:underline focus-visible:outline-2 focus-visible:outline-offset-4">
                Dashboard
              </Link>
              <Link href="/resume" className="rounded text-sm font-medium text-primary underline-offset-4 hover:underline">
                Resumes
              </Link>
              <Link href="/jobs" className="rounded text-sm font-medium text-primary underline-offset-4 hover:underline">
                Jobs
              </Link>
            </nav>
          </div>
        </header>
        <main className="mx-auto max-w-4xl px-6 py-12">{children}</main>
      </body>
    </html>
  );
}
