import { Card } from "@/components/ui/card";
import { getReadiness } from "@/lib/api";

export const dynamic = "force-dynamic";

const summary = {
  ready: "All services operational",
  degraded: "One or more services are unavailable",
  unreachable: "The API could not be reached",
} as const;

export default async function Dashboard() {
  const health = await getReadiness();
  const services = [
    ["API", health.status === "unreachable" ? "Unreachable" : "Reachable"],
    ["PostgreSQL / pgvector", "checks" in health ? health.checks.postgres : "Unknown"],
    ["Redis", "checks" in health ? health.checks.redis : "Unknown"],
  ];

  return (
    <>
      <h1 className="text-3xl font-semibold tracking-tight">Dashboard</h1>
      <Card className="mt-6" aria-labelledby="system-status">
        <h2 id="system-status" className="text-lg font-semibold">System status</h2>
        <p className="mt-1 text-sm text-muted-foreground">{summary[health.status]}</p>
        <dl className="mt-4 divide-y divide-border">
          {services.map(([name, status]) => (
            <div key={name} className="flex flex-wrap items-center justify-between gap-x-4 gap-y-1 py-3 text-sm">
              <dt>{name}</dt>
              <dd className="font-medium capitalize">{status}</dd>
            </div>
          ))}
        </dl>
      </Card>
    </>
  );
}
