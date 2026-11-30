import JobsWorkspace from "./workspace";

export const dynamic = "force-dynamic";
export const metadata = { title: "Discover Jobs" };

export default async function JobsPage({ searchParams }: { searchParams: Promise<{ job?: string; sources?: string }> }) {
  const params = await searchParams;
  const validJob = /^[a-f0-9]{8}(?:-[a-f0-9]{4}){3}-[a-f0-9]{12}$/.test(params.job ?? "") ? params.job : "";
  return <JobsWorkspace job={validJob} openSources={params.sources === "1"} />;
}
