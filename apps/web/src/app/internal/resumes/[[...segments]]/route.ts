import { NextRequest } from "next/server";

const uuid = "[a-f0-9]{8}(?:-[a-f0-9]{4}){3}-[a-f0-9]{12}";
const parent = new RegExp(`^${uuid}(?:/versions)?$`);
const version = new RegExp(`^${uuid}/versions/${uuid}(?:/(?:file|status|analyze|profile(?:/revisions)?|evidence|privacy-preview))?$`);

function localHost(request: NextRequest) {
  const host = request.headers.get("host") ?? "";
  return /^(?:127\.0\.0\.1|localhost|\[::1\])(?::\d+)?$/i.test(host) ? host : null;
}

async function proxy(request: NextRequest, context: { params: Promise<{ segments?: string[] }> }) {
  const host = localHost(request);
  const origin = request.headers.get("origin");
  const crossSite = request.headers.get("sec-fetch-site") === "cross-site";
  const mutation = request.method !== "GET";
  if (!host || crossSite || (origin && origin !== `http://${host}` && origin !== `https://${host}`) ||
      (mutation && request.headers.get("x-careerpilot-request") !== "1")) {
    return Response.json({ code: "LOCAL_ACCESS_REQUIRED" }, { status: 403 });
  }
  const path = (await context.params).segments?.join("/") ?? "";
  if (path && path !== "limits" && !parent.test(path) && !version.test(path)) {
    return Response.json({ code: "NOT_FOUND" }, { status: 404 });
  }
  const base = process.env.API_BASE_URL ?? "http://127.0.0.1:8080";
  const target = new URL(`/api/v1/resumes${path ? `/${path}` : ""}`, base);
  target.search = request.nextUrl.search;
  const headers = new Headers({ "X-CareerPilot-Local": "1" });
  const contentType = request.headers.get("content-type");
  if (contentType) headers.set("content-type", contentType);
  type StreamingRequest = RequestInit & { duplex: "half" };
  const options: StreamingRequest = {
    method: request.method,
    headers,
    body: mutation ? request.body : undefined,
    duplex: "half",
    cache: "no-store",
    redirect: "error",
    signal: AbortSignal.any([request.signal, AbortSignal.timeout(15000)]),
  };
  try {
    const upstream = await fetch(target, options);
    const responseHeaders = new Headers({
      "cache-control": "no-store",
      "x-content-type-options": "nosniff",
      "referrer-policy": "no-referrer",
    });
    for (const name of ["content-type", "content-disposition", "content-security-policy"]) {
      const value = upstream.headers.get(name);
      if (value) responseHeaders.set(name, value);
    }
    return new Response(upstream.body, { status: upstream.status, headers: responseHeaders });
  } catch {
    return Response.json({ code: "API_UNAVAILABLE" }, { status: 502, headers: { "cache-control": "no-store" } });
  }
}

export const GET = proxy;
export const POST = proxy;
export const PATCH = proxy;
export const DELETE = proxy;
