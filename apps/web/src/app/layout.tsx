import type { Metadata } from "next";
import type { ReactNode } from "react";
import { Shell } from "@/components/workspace/shell";
import "./globals.css";

export const metadata: Metadata = {
  title: { default: "Jarvis", template: "%s | Jarvis" },
  description: "Your local career intelligence workspace.",
};

export default function RootLayout({ children }: { children: ReactNode }) {
  return <html lang="en"><body><Shell>{children}</Shell></body></html>;
}
