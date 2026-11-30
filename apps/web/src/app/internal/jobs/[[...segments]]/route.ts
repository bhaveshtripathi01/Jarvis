import { localProxy } from "@/lib/local-proxy";

const uuid = "[a-f0-9]{8}(?:-[a-f0-9]{4}){3}-[a-f0-9]{12}";
const detail = new RegExp(`^(?:${uuid}|sources/${uuid}/runs)$`);
const routes = new Set(["", "browse", "sources", "discover", "imports"]);
const proxy = localProxy("jobs", (path) => routes.has(path) || detail.test(path));

export const GET = proxy;
export const PUT = proxy;
export const POST = proxy;
