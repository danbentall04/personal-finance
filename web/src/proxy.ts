// Runs before every page request, like Rack middleware. It doesn't run for
// /api/... requests, as Next.js stores the whole request body in memory here
// and silently cuts off bodies over its limit. The API Route Handler does the
// same checks itself.

import { NextResponse, type NextRequest } from "next/server";

import { hostAllowed, isSafeMethod } from "@/lib/request-checks";
import { loadSettings } from "@/lib/settings";

const settings = loadSettings();

export function proxy(request: NextRequest) {
  if (!hostAllowed(request.headers.get("host"), settings.appOrigin)) {
    return new NextResponse("This host isn't allowed.", { status: 403 });
  }
  // Pages are only read, never used to change data. This also blocks
  // Server Actions, which this app doesn't use.
  if (!isSafeMethod(request.method)) {
    return new NextResponse("This method isn't allowed.", { status: 405, headers: { Allow: "GET, HEAD" } });
  }
  return NextResponse.next();
}

export const config = {
  // Every path except /api/..., including static files.
  matcher: "/((?!api/).*)",
};
