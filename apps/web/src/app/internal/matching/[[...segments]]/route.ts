import { localProxy } from "@/lib/local-proxy";

const uuid = "[a-f0-9]{8}(?:-[a-f0-9]{4}){3}-[a-f0-9]{12}";
const specific = new RegExp(`^(?:runs/${uuid}(?:/cancel)?|matches/${uuid}(?:/gaps|/saved)?)$`);
const routes = new Set(["summary", "preferences", "recommendations", "compare", "runs"]);
const proxy = localProxy("matching", (path) => routes.has(path) || specific.test(path));

export const GET = proxy;
export const PUT = proxy;
export const POST = proxy;
