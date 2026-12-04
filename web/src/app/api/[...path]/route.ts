// Forwards every /api/... request from the browser to the Go API. Reading the
// request headers makes Next.js run this for every request, rather than
// building it ahead of time.

import { forwardToApi } from "@/lib/api-proxy";
import { loadSettings } from "@/lib/settings";

const settings = loadSettings();

function handle(request: Request): Promise<Response> {
  return forwardToApi(request, settings);
}

export { handle as DELETE, handle as GET, handle as HEAD, handle as PATCH, handle as POST, handle as PUT };
