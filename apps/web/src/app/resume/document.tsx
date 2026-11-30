"use client";

import Image from "next/image";
import { useState } from "react";
import { FileText } from "lucide-react";
import { Card } from "@/components/ui/card";

export default function ResumeDocument({ base, isPDF, excerpts }: { base: string; isPDF: boolean; excerpts: { key: string; text: string }[] }) {
  const [failed, setFailed] = useState(false);
  return <Card className="space-y-3">
    <div className="section-header"><h2>Document preview</h2><FileText size={16} className="text-muted-foreground" aria-hidden /></div>
    {isPDF && !failed ? <>
      <p className="text-sm text-muted-foreground">First page · rendered locally</p>
      <Image unoptimized src={base + "/preview"} alt="First page of your resume" width={740} height={950}
        className="resume-frame object-contain" onError={() => setFailed(true)} />
    </> : excerpts.length ? <div className="max-h-108 space-y-2 overflow-auto rounded-lg border border-border bg-background p-3">
      <p className="text-sm font-semibold">{isPDF ? "Source excerpts" : "Extracted DOCX text"}</p>
      {excerpts.map(({ key, text }) => <p key={key} className="break-words text-sm leading-6">{text}</p>)}
    </div> : <p className="text-sm text-muted-foreground">Preview unavailable. Use Download original to review this file.</p>}
  </Card>;
}
