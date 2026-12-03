import assert from "node:assert/strict";
import { test } from "node:test";

import { formatPence, isPence } from "./money.ts";

test("formats pence as pounds", () => {
  const cases: Record<string, string> = {
    "0": "£0.00",
    "5": "£0.05",
    "-5": "-£0.05",
    "1250": "£12.50",
    "-1250": "-£12.50",
    "123456": "£1,234.56",
    "-123456789": "-£1,234,567.89",
    // Larger than Number can represent exactly.
    "9223372036854775807": "£92,233,720,368,547,758.07",
    "-9223372036854775808": "-£92,233,720,368,547,758.08",
  };
  for (const [pence, want] of Object.entries(cases)) {
    assert.equal(formatPence(pence), want, pence);
  }
});

test("can leave out the sign", () => {
  assert.equal(formatPence("-1850", { absolute: true }), "£18.50");
  assert.equal(formatPence("1850", { absolute: true }), "£18.50");
});

test("rejects values that aren't whole pence", () => {
  for (const value of ["", "12.50", "1e3", " 12", "+12", "--1", "0x10", "abc"]) {
    assert.equal(isPence(value), false, value);
    assert.throws(() => formatPence(value), value);
  }
  assert.equal(isPence(1250), false);
});
