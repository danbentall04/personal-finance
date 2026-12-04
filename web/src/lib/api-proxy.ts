// Forwards browser requests for /api/... to the Go API. This uses standard web
// Request and Response objects without Next.js, so tests can call it directly.

import { hostAllowed, isSafeMethod, jsonError, originAllowed } from "./request-checks.ts";
import type { Settings } from "./settings.ts";

/** The largest request body forwarded, matching the Go API's JSON limit. */
export const maxBodyBytes = 64 * 1024;

/**
 * The limit for file uploads: the 5 MB file limit plus room for the other form
 * fields. Matches maxUploadRequest in internal/httpapi/imports.go.
 */
export const maxUploadBytes = 5 * 1024 * 1024 + 64 * 1024;

// Only these routes accept files, so only they get the higher limit.
const uploadPaths = new Set(["/api/imports/preview", "/api/imports"]);

/** Returns the largest body allowed for a path. */
export function bodyLimit(pathname: string): number {
  return uploadPaths.has(pathname) ? maxUploadBytes : maxBodyBytes;
}

const timeoutMs = 30_000;
const allowedMethods = new Set(["GET", "HEAD", "POST", "PUT", "PATCH", "DELETE"]);
// Only these headers are forwarded. Cookies and other browser headers aren't
// needed by the API, so they're left out.
const requestHeaders = ["accept", "content-type", "origin"];
const responseHeaders = ["allow", "content-type"];

export async function forwardToApi(request: Request, settings: Settings): Promise<Response> {
  if (!hostAllowed(request.headers.get("host"), settings.appOrigin)) {
    return jsonError(403, "invalid_host", "This host isn't allowed.");
  }
  if (!allowedMethods.has(request.method)) {
    return jsonError(405, "method_not_allowed", "This method isn't supported here.");
  }
  if (!originAllowed(request.method, request.headers.get("origin"), settings.appOrigin)) {
    return jsonError(403, "invalid_origin", "This origin isn't allowed.");
  }

  // Keep the path exactly as received. Adding it to the fixed API origin as
  // text, rather than resolving it as a URL, means a path such as
  // //example.com can't change which server receives the request.
  const incoming = new URL(request.url);
  const target = new URL(settings.apiOrigin + incoming.pathname + incoming.search);
  if (target.origin !== settings.apiOrigin || !target.pathname.startsWith("/api/")) {
    return jsonError(400, "invalid_path", "This path isn't valid.");
  }

  let body: ArrayBuffer | undefined;
  if (!isSafeMethod(request.method)) {
    const result = await readBody(request, bodyLimit(target.pathname));
    if (result instanceof Response) {
      return result;
    }
    body = result;
  }

  const headers = new Headers();
  for (const name of requestHeaders) {
    const value = request.headers.get(name);
    if (value !== null) {
      headers.set(name, value);
    }
  }

  let upstream: Response;
  try {
    upstream = await fetch(target, {
      method: request.method,
      headers,
      body,
      // Return any redirect as it is, rather than following it.
      redirect: "manual",
      cache: "no-store",
      signal: AbortSignal.timeout(timeoutMs),
    });
  } catch {
    // The error could describe the request, so don't include it.
    return jsonError(502, "api_unavailable", "The API is unavailable.");
  }

  const outHeaders = new Headers({ "Cache-Control": "no-store", "X-Content-Type-Options": "nosniff" });
  for (const name of responseHeaders) {
    const value = upstream.headers.get(name);
    if (value !== null) {
      outHeaders.set(name, value);
    }
  }
  return new Response(upstream.body, { status: upstream.status, headers: outHeaders });
}

/** Reads the body, or returns an error response if it's too large. */
async function readBody(request: Request, limit: number): Promise<ArrayBuffer | Response> {
  const length = request.headers.get("content-length");
  if (length === null) {
    // Browsers send Content-Length for the requests this app makes. Requiring
    // it means the size can be checked before reading the body.
    return jsonError(411, "length_required", "The request must include its length.");
  }
  if (!/^\d+$/.test(length) || Number(length) > limit) {
    return jsonError(413, "request_too_large", "The request is too large.");
  }
  const body = await request.arrayBuffer();
  if (body.byteLength > limit) {
    return jsonError(413, "request_too_large", "The request is too large.");
  }
  return body;
}
