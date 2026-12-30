import assert from "node:assert/strict";
import { test } from "node:test";

import { listSearch, parseTransactionDetails, parseTransactionPage, readListQuery } from "./transactions.ts";

const transaction = {
  id: "42",
  account_id: "1",
  date: "2026-01-06",
  description: "EXAMPLE SHOP, TOWN",
  amount: "-1250",
  currency: "GBP",
};

const source = {
  import_id: "7",
  line: 3,
  header: ["Date", "Description", "Amount", "Balance"],
  cells: ["06/01/2026", "EXAMPLE SHOP, TOWN", "-12.50", "2987.50"],
  imported_at: "2026-01-10T09:00:00Z",
};

test("parses a page of transactions", () => {
  const page = parseTransactionPage({ transactions: [transaction], next_cursor: "2026-01-06_42" });
  assert.equal(page.nextCursor, "2026-01-06_42");
  assert.deepEqual(page.transactions[0], {
    id: "42",
    accountId: "1",
    date: "2026-01-06",
    description: "EXAMPLE SHOP, TOWN",
    amount: "-1250",
    currency: "GBP",
  });
  assert.equal(parseTransactionPage({ transactions: [], next_cursor: null }).nextCursor, null);
});

test("rejects unexpected transaction data", () => {
  for (const bad of [
    null,
    { transactions: [transaction] },
    { transactions: [transaction], next_cursor: 5 },
    { transactions: [{ ...transaction, amount: -1250 }], next_cursor: null },
    { transactions: [{ ...transaction, amount: "-12.50" }], next_cursor: null },
    { transactions: [{ ...transaction, id: 42 }], next_cursor: null },
    { transactions: [{ ...transaction, currency: "USD" }], next_cursor: null },
    { transactions: [{ ...transaction, date: "06/01/2026" }], next_cursor: null },
  ]) {
    assert.throws(() => parseTransactionPage(bad), JSON.stringify(bad));
  }
});

test("parses a transaction's sources", () => {
  const d = parseTransactionDetails({ ...transaction, sources: [source] });
  assert.equal(d.amount, "-1250");
  assert.deepEqual(d.sources[0]?.cells, source.cells);
  assert.equal(d.sources[0]?.importId, "7");

  for (const bad of [
    transaction,
    { ...transaction, sources: [{ ...source, cells: ["a", 1] }] },
    { ...transaction, sources: [{ ...source, line: "3" }] },
    { ...transaction, sources: [{ ...source, import_id: 7 }] },
  ]) {
    assert.throws(() => parseTransactionDetails(bad), JSON.stringify(bad));
  }
});

test("reads and writes the list's query", () => {
  assert.deepEqual(readListQuery({ account_id: "1", cursor: "2026-01-06_42", other: "x" }), {
    accountId: "1",
    cursor: "2026-01-06_42",
  });
  // Repeated and empty values are ignored.
  assert.deepEqual(readListQuery({ account_id: ["1", "2"], import_id: "" }), {});

  assert.equal(listSearch({}), "");
  assert.equal(listSearch({ accountId: "1", cursor: "2026-01-06_42" }), "?account_id=1&cursor=2026-01-06_42");
  // Values are encoded, so they can't add other parameters.
  assert.equal(listSearch({ cursor: "x&account_id=2" }), "?cursor=x%26account_id%3D2");
});
