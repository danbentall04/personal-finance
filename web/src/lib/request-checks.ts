// Checks that block requests from other websites. The Go API does the same
// checks again. See "Security in Phase 1" in docs/design.md.

/** Methods that must never change data, so they don't need an Origin check. */
export function isSafeMethod(method: string): boolean {
  return method === "GET" || method === "HEAD";
}

/**
 * Checks the Host header exactly. This protects against DNS rebinding, where
 * another website points its own domain at 127.0.0.1 so the browser lets it
 * read this app's responses.
 */
export function hostAllowed(host: string | null, appOrigin: string): boolean {
  return host === new URL(appOrigin).host;
}

/**
 * Requires the app's own Origin on requests that can change data. Browsers
 * don't let websites fake this header. A request with several Origin values is
 * rejected, as Headers.get would join them with commas.
 */
export function originAllowed(method: string, origin: string | null, appOrigin: string): boolean {
  return isSafeMethod(method) || origin === appOrigin;
}

/** A JSON error in the same format as the Go API. */
export function jsonError(status: number, code: string, message: string): Response {
  return Response.json(
    { error: { code, message } },
    {
      status,
      headers: { "Cache-Control": "no-store", "X-Content-Type-Options": "nosniff" },
    },
  );
}
