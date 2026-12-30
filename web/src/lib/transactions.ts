// Types and checks for transaction API responses, and the list's query string.
// Browser and server code can both use this file.

import { isId } from "./imports.ts";
import { isPence } from "./money.ts";

export type Transaction = {
  id: string;
  accountId: string;
  date: string;
  description: string;
  amount: string;
  currency: string;
};

/** A saved row a transaction came from. cells line up with header. */
export type Source = { importId: string; line: number; header: string[]; cells: string[]; importedAt: string };

export type TransactionDetails = Transaction & { sources: Source[] };

/** nextCursor is null on the last page. */
export type TransactionPage = { transactions: Transaction[]; nextCursor: string | null };

/** The list's filters and page. Each is optional. */
export type ListQuery = { accountId?: string; importId?: string; cursor?: string };

const datePattern = /^\d{4}-\d{2}-\d{2}$/;

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === "object" && value !== null && !Array.isArray(value);
}

function isStrings(value: unknown): value is string[] {
  return Array.isArray(value) && value.every((v) => typeof v === "string");
}

function fail(what: string): never {
  throw new Error(`unexpected ${what} format`);
}

function parseTransaction(value: unknown): Transaction {
  if (
    !isRecord(value) ||
    typeof value.id !== "string" ||
    !isId(value.id) ||
    typeof value.account_id !== "string" ||
    !isId(value.account_id) ||
    typeof value.date !== "string" ||
    !datePattern.test(value.date) ||
    typeof value.description !== "string" ||
    !isPence(value.amount) ||
    value.currency !== "GBP"
  ) {
    fail("transaction");
  }
  return {
    id: value.id,
    accountId: value.account_id,
    date: value.date,
    description: value.description,
    amount: value.amount,
    currency: value.currency,
  };
}

function parseSource(value: unknown): Source {
  if (
    !isRecord(value) ||
    typeof value.import_id !== "string" ||
    !isId(value.import_id) ||
    typeof value.line !== "number" ||
    !Number.isInteger(value.line) ||
    !isStrings(value.header) ||
    !isStrings(value.cells) ||
    typeof value.imported_at !== "string"
  ) {
    fail("source");
  }
  return {
    importId: value.import_id,
    line: value.line,
    header: value.header,
    cells: value.cells,
    importedAt: value.imported_at,
  };
}

/** Checks the response from GET /api/transactions. */
export function parseTransactionPage(value: unknown): TransactionPage {
  if (
    !isRecord(value) ||
    !Array.isArray(value.transactions) ||
    (value.next_cursor !== null && typeof value.next_cursor !== "string")
  ) {
    fail("transaction page");
  }
  return { transactions: value.transactions.map(parseTransaction), nextCursor: value.next_cursor };
}

/** Checks the response from GET /api/transactions/{id}. */
export function parseTransactionDetails(value: unknown): TransactionDetails {
  if (!isRecord(value) || !Array.isArray(value.sources)) {
    fail("transaction details");
  }
  return { ...parseTransaction(value), sources: value.sources.map(parseSource) };
}

/**
 * Reads the list's query from a page's searchParams. A value given more than
 * once, or an empty one, is ignored. The API checks the values.
 */
export function readListQuery(params: Record<string, string | string[] | undefined>): ListQuery {
  const query: ListQuery = {};
  const accountId = params.account_id;
  const importId = params.import_id;
  const cursor = params.cursor;
  if (typeof accountId === "string" && accountId !== "") query.accountId = accountId;
  if (typeof importId === "string" && importId !== "") query.importId = importId;
  if (typeof cursor === "string" && cursor !== "") query.cursor = cursor;
  return query;
}

/** Returns the query string for a list, such as "?account_id=1&cursor=…", or "". */
export function listSearch(query: ListQuery): string {
  const params = new URLSearchParams();
  if (query.accountId) params.set("account_id", query.accountId);
  if (query.importId) params.set("import_id", query.importId);
  if (query.cursor) params.set("cursor", query.cursor);
  const s = params.toString();
  return s === "" ? "" : `?${s}`;
}
