import assert from "node:assert/strict";
import { test } from "node:test";

import { loadSettings } from "./settings.ts";

test("uses local defaults", () => {
  assert.deepEqual(loadSettings({}), {
    appOrigin: "http://127.0.0.1:3000",
    apiOrigin: "http://127.0.0.1:8080",
  });
});

test("accepts other ports", () => {
  const settings = loadSettings({ APP_ORIGIN: "http://127.0.0.1:4000", API_ORIGIN: "http://127.0.0.1:9000" });
  assert.equal(settings.appOrigin, "http://127.0.0.1:4000");
  assert.equal(settings.apiOrigin, "http://127.0.0.1:9000");
});

test("rejects addresses that aren't on 127.0.0.1", () => {
  for (const value of [
    "http://localhost:8080",
    "http://example.com",
    "https://127.0.0.1:8080",
    "http://127.0.0.1:8080/",
    "http://127.0.0.1:8080/api",
    "http://user:pass@127.0.0.1:8080",
    "127.0.0.1:8080",
  ]) {
    assert.throws(() => loadSettings({ API_ORIGIN: value }), /API_ORIGIN/, value);
    assert.throws(() => loadSettings({ APP_ORIGIN: value }), /APP_ORIGIN/, value);
  }
});
