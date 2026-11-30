import JobsWorkspace from "../jobs/workspace";

export const metadata = { title: "Saved Jobs" };

export default function SavedJobsPage() {
  return <JobsWorkspace savedOnly />;
}
