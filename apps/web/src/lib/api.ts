import "server-only";

type Check = "up" | "unavailable";

type Readiness =
  | { status: "ready" | "degraded"; checks: { postgres: Check; redis: Check } }
  | { status: "unreachable" };

function isCheck(value: unknown): value is Check {
  return value === "up" || value === "unavailable";
}

export async function getReadiness(): Promise<Readiness> {
  const base = process.env.API_BASE_URL ?? "http://127.0.0.1:8080";
  try {
    const response = await fetch(new URL("/api/v1/health/ready", base), {
      cache: "no-store",
      redirect: "error",
      signal: AbortSignal.timeout(3000),
    });
    const data: unknown = await response.json();
    if (
      typeof data === "object" &&
      data !== null &&
      "status" in data &&
      "checks" in data &&
      typeof data.checks === "object" &&
      data.checks !== null &&
      "postgres" in data.checks &&
      isCheck(data.checks.postgres) &&
      "redis" in data.checks &&
      isCheck(data.checks.redis)
    ) {
      const { postgres, redis } = data.checks;
      const bothUp = postgres === "up" && redis === "up";
      if (
        (data.status === "ready" && response.status === 200 && bothUp) ||
        (data.status === "degraded" && response.status === 503 && !bothUp)
      ) {
        return { status: data.status, checks: { postgres, redis } };
      }
    }
  } catch {
    return { status: "unreachable" };
  }

  return { status: "unreachable" };
}

export async function readLocal<T>(path: string): Promise<T | null> {
  const base = process.env.API_BASE_URL ?? "http://127.0.0.1:8080";
  try {
    const response = await fetch(new URL("/api/v1/" + path, base), {
      cache: "no-store", redirect: "error", signal: AbortSignal.timeout(6000),
      headers: { "X-CareerPilot-Local": "1" },
    });
    return response.ok ? await response.json() as T : null;
  } catch {
    return null;
  }
}
