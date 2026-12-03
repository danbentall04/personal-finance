import assert from "node:assert/strict";
import { test } from "node:test";

import { formatDate, parsePreview, parseProblems, parseProfiles } from "./imports.ts";

const hash = "a".repeat(64);
const preview = {
  preview_id: hash,
  account_id: "1",
  profile: "synthetic",
  profile_version: 1,
  file_hash: hash,
  status: "ready",
  existing_import: null,
  currency: "GBP",
  money_in: "250000",
  money_out: "-1850",
  first_date: "2026-01-05",
  last_date: "2026-01-06",
  transactions: [{ line: 2, date: "2026-01-05", description: "EXAMPLE EMPLOYER", amount: "250000" }],
};

test("parses a preview", () => {
  const p = parsePreview(preview);
  assert.equal(p.status, "ready");
  assert.equal(p.moneyOut, "-1850");
  assert.equal(p.existingImport, null);
  assert.deepEqual(p.transactions, [{ line: 2, date: "2026-01-05", description: "EXAMPLE EMPLOYER", amount: "250000" }]);

  const overlapping = parsePreview({
    ...preview,
    status: "overlaps",
    existing_import: { id: "7", first_date: "2026-01-01", last_date: "2026-01-05", imported_at: "2026-01-10T09:00:00Z" },
  });
  assert.equal(overlapping.existingImport?.id, "7");
});

test("rejects unexpected preview data", () => {
  for (const bad of [
    null,
    { ...preview, status: "saved" },
    { ...preview, money_in: 250000 },
    { ...preview, money_out: "-18.50" },
    { ...preview, currency: "USD" },
    { ...preview, first_date: "05/01/2026" },
    { ...preview, preview_id: "short" },
    { ...preview, transactions: [{ line: 2, date: "2026-01-05", description: "X", amount: 1 }] },
    { ...preview, existing_import: { id: 7 } },
  ]) {
    assert.throws(() => parsePreview(bad), JSON.stringify(bad));
  }
});

test("parses profiles", () => {
  assert.deepEqual(parseProfiles({ profiles: [{ name: "synthetic", label: "Synthetic test format", version: 1 }] }), [
    { name: "synthetic", label: "Synthetic test format", version: 1 },
  ]);
  assert.throws(() => parseProfiles({ profiles: [{ name: 1 }] }));
});

test("reads problems with line numbers and totals", () => {
  const body = {
    error: {
      code: "invalid_file",
      fields: [
        { line: 2, field: "Date", reason: "Enter a real date." },
        { field: "file", reason: "Choose a file." },
        { line: "x", field: "", reason: "Bad line value is ignored." },
        "not an object",
      ],
      total: 150,
    },
  };
  assert.deepEqual(parseProblems(body), {
    problems: [
      { line: 2, field: "Date", reason: "Enter a real date." },
      { line: null, field: "file", reason: "Choose a file." },
      { line: null, field: "", reason: "Bad line value is ignored." },
    ],
    total: 150,
  });
  assert.deepEqual(parseProblems({ error: { code: "x" } }), { problems: [], total: 0 });
});

test("formats dates without time zones", () => {
  assert.equal(formatDate("2026-01-05"), "5 Jan 2026");
  assert.equal(formatDate("2026-12-31"), "31 Dec 2026");
  assert.equal(formatDate("not a date"), "not a date");
});
