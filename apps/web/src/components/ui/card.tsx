import type { ComponentProps } from "react";
import { cn } from "@/lib/utils";

export function Card({ className, ...props }: ComponentProps<"section">) {
  return (
    <section
      data-slot="card"
      className={cn("rounded-[9px] border border-border bg-card p-4 text-card-foreground shadow-[0_1px_2px_#22234108]", className)}
      {...props}
    />
  );
}
