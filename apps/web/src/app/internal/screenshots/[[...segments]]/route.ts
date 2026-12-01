import { localProxy } from "@/lib/local-proxy";

const id = "[0-9a-f]{8}(?:-[0-9a-f]{4}){3}-[0-9a-f]{12}";
const assetPath = new RegExp(`^${id}(?:/(?:preview|ocr|extractions|retry|cancel|opportunities/[1-9][0-9]?(?:/(?:confirm|import|match))?))?$`);
const proxy = localProxy("screenshots", (path) => path === "" || path === "limits" || assetPath.test(path));

export const GET = proxy;
export const POST = proxy;
export const PATCH = proxy;
export const DELETE = proxy;
