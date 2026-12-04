// Run with: npm test
// Tests the proxy against a fake Go API that records what it receives.

import assert from "node:assert/strict";
import { createServer, type IncomingHttpHeaders, type Server } from "node:http";
import type { AddressInfo } from "node:net";
import { after, before, beforeEach, describe, test } from "node:test";

import { bodyLimit, forwardToApi, maxBodyBytes, maxUploadBytes } from "./api-proxy.ts";
import type { Settings } from "./settings.ts";

const appOrigin = "http://127.0.0.1:3000";

type Received = { method: string; url: string; headers: IncomingHttpHeaders; body: string };

let server: Server;
let received: Received[] = [];
let settings: Settings;

before(async () => {
  server = createServer((req, res) => {
    let body = "";
    req.setEncoding("utf8");
    req.on("data", (chunk: string) => (body += chunk));
    req.on("end", () => {
      received.push({ method: req.method ?? "", url: req.url ?? "", headers: req.headers, body });
      if (req.url === "/api/redirect") {
        res.writeHead(302, { Location: "https://evil.example/" }).end();
        return;
      }
      res.writeHead(200, {
        "Content-Type": "application/json",
        "Set-Cookie": "session=PRIVATE",
        "X-Internal": "PRIVATE",
      });
      res.end(`{"ok":true}`);
    });
  });
  await new Promise<void>((resolve) => server.listen(0, "127.0.0.1", resolve));
  settings = { appOrigin, apiOrigin: `http://127.0.0.1:${(server.address() as AddressInfo).port}` };
});

after(() => server.close());
beforeEach(() => {
  received = [];
});

function apiRequest(path: string, init: { method?: string; headers?: Record<string, string>; body?: string } = {}) {
  return new Request(appOrigin + path, {
    method: init.method ?? "GET",
    headers: { host: "127.0.0.1:3000", ...init.headers },
    body: init.body,
  });
}

function postAccount(headers: Record<string, string>, body = `{"name":"Everyday","type":"current"}`) {
  return apiRequest("/api/accounts", {
    method: "POST",
    headers: { "content-type": "application/json", "content-length": String(body.length), ...headers },
    body,
  });
}

async function assertError(response: Response, status: number, code: string) {
  assert.equal(response.status, status);
  assert.equal(((await response.json()) as { error: { code: string } }).error.code, code);
  assert.equal(received.length, 0, "the request shouldn't reach the API");
}

describe("forwardToApi", () => {
  test("forwards GET requests with the path and query", async () => {
    const response = await forwardToApi(apiRequest("/api/accounts?account_id=1"), settings);

    assert.equal(response.status, 200);
    assert.equal(await response.text(), `{"ok":true}`);
    assert.equal(received[0]?.method, "GET");
    assert.equal(received[0]?.url, "/api/accounts?account_id=1");
    assert.equal(received[0]?.headers.host, new URL(settings.apiOrigin).host);
  });

  test("only returns safe response headers", async () => {
    const response = await forwardToApi(apiRequest("/api/accounts"), settings);

    assert.equal(response.headers.get("content-type"), "application/json");
    assert.equal(response.headers.get("cache-control"), "no-store");
    assert.equal(response.headers.get("set-cookie"), null);
    assert.equal(response.headers.get("x-internal"), null);
  });

  test("forwards POST requests with the body and Origin unchanged", async () => {
    const response = await forwardToApi(
      postAccount({ origin: appOrigin, cookie: "session=PRIVATE", authorization: "Bearer PRIVATE" }),
      settings,
    );

    assert.equal(response.status, 200);
    const req = received[0];
    assert.equal(req?.method, "POST");
    assert.equal(req?.body, `{"name":"Everyday","type":"current"}`);
    assert.equal(req?.headers.origin, appOrigin);
    assert.equal(req?.headers["content-type"], "application/json");
    assert.equal(req?.headers.cookie, undefined);
    assert.equal(req?.headers.authorization, undefined);
  });

  for (const host of [null, "localhost:3000", "127.0.0.1", "127.0.0.1:8080", "evil.example", "127.0.0.1:3000.evil.example"]) {
    test(`rejects Host ${host ?? "(missing)"}`, async () => {
      const request = apiRequest("/api/accounts");
      if (host === null) {
        request.headers.delete("host");
      } else {
        request.headers.set("host", host);
      }
      await assertError(await forwardToApi(request, settings), 403, "invalid_host");
    });
  }

  for (const origin of [null, "", "null", "http://localhost:3000", "https://evil.example", `${appOrigin}.evil.example`, `${appOrigin}, https://evil.example`]) {
    test(`rejects POST with Origin ${origin ?? "(missing)"}`, async () => {
      const headers: Record<string, string> = origin === null ? {} : { origin };
      await assertError(await forwardToApi(postAccount(headers), settings), 403, "invalid_origin");
    });
  }

  test("checks Origin for every method that can change data", async () => {
    for (const method of ["PUT", "PATCH", "DELETE"]) {
      const response = await forwardToApi(apiRequest("/api/accounts", { method }), settings);
      await assertError(response, 403, "invalid_origin");
    }
  });

  test("rejects methods it doesn't forward", async () => {
    for (const method of ["OPTIONS", "TRACE", "CONNECT"]) {
      // Request doesn't allow TRACE or CONNECT, so change the method afterwards.
      const request = apiRequest("/api/accounts");
      Object.defineProperty(request, "method", { value: method });
      await assertError(await forwardToApi(request, settings), 405, "method_not_allowed");
    }
  });

  test("requires the body length", async () => {
    const request = postAccount({ origin: appOrigin });
    request.headers.delete("content-length");
    await assertError(await forwardToApi(request, settings), 411, "length_required");
  });

  test("rejects bodies over the limit", async () => {
    const body = "x".repeat(maxBodyBytes + 1);
    await assertError(await forwardToApi(postAccount({ origin: appOrigin }, body), settings), 413, "request_too_large");
  });

  test("allows larger bodies only for uploads", async () => {
    assert.equal(bodyLimit("/api/imports/preview"), maxUploadBytes);
    assert.equal(bodyLimit("/api/imports"), maxUploadBytes);
    assert.equal(bodyLimit("/api/imports/1"), maxBodyBytes);
    assert.equal(bodyLimit("/api/accounts"), maxBodyBytes);
    assert.equal(bodyLimit("/api/imports/preview/"), maxBodyBytes);

    // Just over the normal limit: rejected for accounts, forwarded for uploads.
    const body = "x".repeat(maxBodyBytes + 1);
    await assertError(await forwardToApi(postAccount({ origin: appOrigin }, body), settings), 413, "request_too_large");

    const upload = apiRequest("/api/imports/preview", {
      method: "POST",
      headers: { origin: appOrigin, "content-type": "text/plain", "content-length": String(body.length) },
      body,
    });
    const response = await forwardToApi(upload, settings);
    assert.equal(response.status, 200);
    assert.equal(received[0]?.body.length, body.length);
  });

  test("rejects uploads over the upload limit", async () => {
    const body = "x".repeat(maxUploadBytes + 1);
    const upload = apiRequest("/api/imports/preview", {
      method: "POST",
      headers: { origin: appOrigin, "content-type": "text/plain", "content-length": String(body.length) },
      body,
    });
    await assertError(await forwardToApi(upload, settings), 413, "request_too_large");
  });

  test("rejects a body larger than its stated length", async () => {
    const body = "x".repeat(maxBodyBytes + 1);
    const request = postAccount({ origin: appOrigin, "content-length": "10" }, body);
    await assertError(await forwardToApi(request, settings), 413, "request_too_large");
  });

  test("never sends requests to another server", async () => {
    for (const path of ["//evil.example/api/accounts", "/api/../health", "/api/%2e%2e/health"]) {
      const response = await forwardToApi(apiRequest(path), settings);
      // The path stays on the API server, so the API returns 404 if it's still
      // under /api/. Otherwise the proxy rejects it.
      assert.ok(response.status === 400 || received.every((r) => r.url.startsWith("/api/")), path);
    }
    assert.ok(received.every((r) => r.headers.host === new URL(settings.apiOrigin).host));
  });

  test("returns redirects without following them", async () => {
    const response = await forwardToApi(apiRequest("/api/redirect"), settings);
    assert.equal(response.status, 302);
    assert.equal(response.headers.get("location"), null);
    assert.equal(received.length, 1);
  });

  test("returns 502 if the API isn't running", async () => {
    const stopped: Settings = { appOrigin, apiOrigin: "http://127.0.0.1:1" };
    const response = await forwardToApi(apiRequest("/api/accounts"), stopped);
    assert.equal(response.status, 502);
    assert.equal(((await response.json()) as { error: { code: string } }).error.code, "api_unavailable");
  });
});
