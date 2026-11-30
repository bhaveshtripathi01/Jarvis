import { localProxy } from "@/lib/local-proxy";

const uuid = "[a-f0-9]{8}(?:-[a-f0-9]{4}){3}-[a-f0-9]{12}";
const parent = new RegExp(`^${uuid}(?:/versions)?$`);
const version = new RegExp(`^${uuid}/versions/${uuid}(?:/(?:file|preview|status|analyze|profile(?:/revisions)?|evidence|privacy-preview))?$`);

const proxy = localProxy("resumes", (path) => !path || path === "limits" || parent.test(path) || version.test(path));

export const GET = proxy;
export const POST = proxy;
export const PATCH = proxy;
export const DELETE = proxy;
