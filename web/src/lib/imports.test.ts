import assert from "node:assert/strict";
import { test } from "node:test";

import {
  formatDate,
  isId,
  parseConflict,
  parseImport,
  parseImportList,
  parsePreview,
  parseProblems,
  parseProfiles,
} from "./imports.ts";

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

const saved = {
  id: "12",
  account_id: "1",
  profile: "synthetic",
  profile_version: 1,
  file_hash: hash,
  first_date: "2026-01-05",
  last_date: "2026-01-06",
  row_count: 4,
  imported_at: "2026-01-10T09:00:00Z",
};

test("parses a saved import", () => {
  const i = parseImport({ ...saved, header: ["Date", "Description"] });
  assert.equal(i.id, "12");
  assert.equal(i.rowCount, 4);
  assert.deepEqual(i.header, ["Date", "Description"]);

  const list = parseImportList({ imports: [saved] });
  assert.equal(list.length, 1);
  assert.equal(list[0]?.header, null);
});

test("rejects unexpected import data", () => {
  for (const bad of [
    null,
    saved, // A single import must include its header.
    { ...saved, header: ["Date", 1] },
    { ...saved, header: ["Date"], id: 12 },
    { ...saved, header: ["Date"], row_count: "4" },
    { ...saved, header: ["Date"], first_date: "05/01/2026" },
  ]) {
    assert.throws(() => parseImport(bad), JSON.stringify(bad));
  }
  assert.throws(() => parseImportList({ imports: [{ ...saved, account_id: 1 }] }));
  assert.throws(() => parseImportList([saved]));
});

test("parses a conflict", () => {
  const c = parseConflict({ error: { code: "import_overlaps", message: "Overlaps." }, preview: { ...preview, status: "overlaps" } });
  assert.equal(c.code, "import_overlaps");
  assert.equal(c.preview.status, "overlaps");

  for (const bad of [
    { error: { code: "invalid_file", message: "x" }, preview },
    { error: { code: "preview_changed", message: "x" } },
    { error: { code: "preview_changed" }, preview },
  ]) {
    assert.throws(() => parseConflict(bad), JSON.stringify(bad));
  }
});

test("checks IDs", () => {
  assert.ok(isId("1"));
  assert.ok(isId("9223372036854775807"));
  for (const bad of ["", "abc", "-1", "1.5", "1e3", "../accounts", "12345678901234567890"]) {
    assert.ok(!isId(bad), bad);
  }
});
