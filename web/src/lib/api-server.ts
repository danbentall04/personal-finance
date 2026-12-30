// Reads data from the Go API for Server Components. "server-only" stops this
// file from being included in browser code by mistake.
import "server-only";

import { parseAccountList, type Account } from "./accounts";
import { parseCategoryList, type Category } from "./categories";
import { isId, parseImport, parseImportList, parseProfiles, type Profile, type SavedImport } from "./imports";
import { loadSettings } from "./settings";
import {
  listSearch,
  parseTransactionDetails,
  parseTransactionPage,
  type ListQuery,
  type TransactionDetails,
  type TransactionPage,
} from "./transactions";

const settings = loadSettings();
const timeoutMs = 10_000;

/** notFound is true when the API returned 404. */
export type Result<T> = { ok: true; data: T } | { ok: false; notFound: boolean };

/**
 * Reads a GET route from the Go API and checks the response. Returns
 * { ok: false } if the API is unavailable or returns something unexpected.
 */
async function getFromApi<T>(path: string, parse: (value: unknown) => T): Promise<Result<T>> {
  try {
    const response = await fetch(`${settings.apiOrigin}${path}`, {
      // Never cache financial data.
      cache: "no-store",
      signal: AbortSignal.timeout(timeoutMs),
    });
    if (!response.ok) {
      return { ok: false, notFound: response.status === 404 };
    }
    return { ok: true, data: parse(await response.json()) };
  } catch {
    return { ok: false, notFound: false };
  }
}

/** Lists accounts. */
export function getAccounts(): Promise<Result<Account[]>> {
  return getFromApi("/api/accounts", parseAccountList);
}

/** Lists categories, grouped by kind and sorted by name. */
export function getCategories(): Promise<Result<Category[]>> {
  return getFromApi("/api/categories", parseCategoryList);
}

/** Lists the supported bank formats. */
export function getProfiles(): Promise<Result<Profile[]>> {
  return getFromApi("/api/import-profiles", parseProfiles);
}

/** Lists saved imports, newest first. */
export function getImports(): Promise<Result<SavedImport[]>> {
  return getFromApi("/api/imports", parseImportList);
}

/** Reads one saved import. id usually comes from the URL, so it's checked first. */
export async function getImport(id: string): Promise<Result<SavedImport>> {
  if (!isId(id)) {
    return { ok: false, notFound: true };
  }
  return getFromApi(`/api/imports/${id}`, parseImport);
}

/** Reads a page of transactions. The query usually comes from the URL, and is encoded. */
export function getTransactions(query: ListQuery): Promise<Result<TransactionPage>> {
  return getFromApi(`/api/transactions${listSearch(query)}`, parseTransactionPage);
}

/** Reads one transaction with its source rows. id usually comes from the URL, so it's checked first. */
export async function getTransaction(id: string): Promise<Result<TransactionDetails>> {
  if (!isId(id)) {
    return { ok: false, notFound: true };
  }
  return getFromApi(`/api/transactions/${id}`, parseTransactionDetails);
}
