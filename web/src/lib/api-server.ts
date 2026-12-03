// Reads data from the Go API for Server Components. "server-only" stops this
// file from being included in browser code by mistake.
import "server-only";

import { parseAccountList, type Account } from "./accounts";
import { parseProfiles, type Profile } from "./imports";
import { loadSettings } from "./settings";

const settings = loadSettings();
const timeoutMs = 10_000;

export type Result<T> = { ok: true; data: T } | { ok: false };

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
      return { ok: false };
    }
    return { ok: true, data: parse(await response.json()) };
  } catch {
    return { ok: false };
  }
}

/** Lists accounts. */
export function getAccounts(): Promise<Result<Account[]>> {
  return getFromApi("/api/accounts", parseAccountList);
}

/** Lists the supported bank formats. */
export function getProfiles(): Promise<Result<Profile[]>> {
  return getFromApi("/api/import-profiles", parseProfiles);
}
