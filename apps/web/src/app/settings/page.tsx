import { PageHeading, TextLink } from "@/components/workspace/primitives";
import MatchingPanel from "../jobs/matching";

export const metadata = { title: "Settings" };

export default function SettingsPage() {
  return <><PageHeading title="Settings" description="Choose the resume and preferences Jarvis uses for matching."
    actions={<TextLink href="/jobs?sources=1">Manage job sources</TextLink>} /><MatchingPanel preferencesOnly /></>;
}
