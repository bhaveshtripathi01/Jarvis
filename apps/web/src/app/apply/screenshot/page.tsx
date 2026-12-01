import { PageHeading } from "@/components/workspace/primitives";
import { ScreenshotWorkspace } from "./workspace";

export default function ScreenshotPage() {
  return <>
    <PageHeading title="Screenshot Intelligence" description="Extract a recruitment post locally, review the evidence, and add an opportunity to your job catalog." />
    <ScreenshotWorkspace />
  </>;
}
