import assert from "node:assert/strict";
import { test } from "node:test";

import { groupByKind, parseCategoryList } from "./categories.ts";

const valid = { id: "3", name: "Groceries", kind: "spending", created_at: "2026-12-30T10:00:00Z" };

test("parses a category list", () => {
  assert.deepEqual(parseCategoryList({ categories: [valid] }), [
    { id: "3", name: "Groceries", kind: "spending", createdAt: "2026-12-30T10:00:00Z" },
  ]);
  assert.deepEqual(parseCategoryList({ categories: [] }), []);
});

test("rejects unexpected category data", () => {
  for (const bad of [
    null,
    [],
    {},
    { categories: null },
    { categories: [{ ...valid, id: 3 }] },
    { categories: [{ ...valid, id: "-3" }] },
    { categories: [{ ...valid, kind: "transfer" }] },
    { categories: [{ ...valid, kind: "toString" }] },
    { categories: [{ ...valid, name: undefined }] },
    { categories: [{ ...valid, created_at: undefined }] },
  ]) {
    assert.throws(() => parseCategoryList(bad), JSON.stringify(bad));
  }
});

test("groups categories by kind in their original order", () => {
  const list = parseCategoryList({
    categories: [
      { ...valid, id: "1", name: "Income", kind: "income" },
      { ...valid, id: "2", name: "Bills" },
      { ...valid, id: "3", name: "Groceries" },
      { ...valid, id: "4", name: "Savings", kind: "savings" },
    ],
  });
  const groups = groupByKind(list);
  assert.deepEqual(
    groups.spending.map((c) => c.name),
    ["Bills", "Groceries"],
  );
  assert.deepEqual(
    groups.income.map((c) => c.name),
    ["Income"],
  );
  assert.deepEqual(
    groups.savings.map((c) => c.name),
    ["Savings"],
  );
  assert.deepEqual(groupByKind([]), { income: [], spending: [], savings: [] });
});
