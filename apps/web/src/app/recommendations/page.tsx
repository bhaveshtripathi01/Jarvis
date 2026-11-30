import { PageHeading, TextLink } from "@/components/workspace/primitives";
import MatchingPanel from "../jobs/matching";

export const metadata = { title: "Recommendations" };

export default function RecommendationsPage() {
  return <><PageHeading title="Recommendations" description="Compare roles based on documented alignment with your profile."
    actions={<TextLink href="/settings">Preferences</TextLink>} /><MatchingPanel /></>;
}
