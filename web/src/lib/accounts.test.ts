import assert from "node:assert/strict";
import { test } from "node:test";

import { parseAccountList, parseFieldErrors } from "./accounts.ts";

const valid = { id: "12", name: "Everyday", type: "current", currency: "GBP", created_at: "2026-12-02T10:00:00Z" };

test("parses an account list", () => {
  assert.deepEqual(parseAccountList({ accounts: [valid] }), [
    { id: "12", name: "Everyday", type: "current", currency: "GBP", createdAt: "2026-12-02T10:00:00Z" },
  ]);
  assert.deepEqual(parseAccountList({ accounts: [] }), []);
});

test("rejects unexpected account data", () => {
  for (const bad of [
    null,
    [],
    {},
    { accounts: null },
    { accounts: [{ ...valid, id: 12 }] },
    { accounts: [{ ...valid, id: "1.5" }] },
    { accounts: [{ ...valid, type: "savings" }] },
    { accounts: [{ ...valid, type: "toString" }] },
    { accounts: [{ ...valid, name: undefined }] },
  ]) {
    assert.throws(() => parseAccountList(bad), JSON.stringify(bad));
  }
});

test("reads field errors and ignores anything unexpected", () => {
  const response = {
    error: { code: "invalid_input", fields: [{ field: "name", reason: "Enter a name." }, { field: 1 }, "bad"] },
  };
  assert.deepEqual(parseFieldErrors(response), [{ field: "name", reason: "Enter a name." }]);
  assert.deepEqual(parseFieldErrors({ error: { code: "internal_error" } }), []);
  assert.deepEqual(parseFieldErrors("not an object"), []);
});
