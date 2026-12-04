// Reads data from the Go API for Server Components. "server-only" stops this
// file from being included in browser code by mistake.
import "server-only";

import { parseAccountList, type Account } from "./accounts";
import { loadSettings } from "./settings";

const settings = loadSettings();
const timeoutMs = 10_000;

export type Result<T> = { ok: true; data: T } | { ok: false };

/** Lists accounts. Returns { ok: false } if the API is unavailable or returns something unexpected. */
export async function getAccounts(): Promise<Result<Account[]>> {
  try {
    const response = await fetch(`${settings.apiOrigin}/api/accounts`, {
      // Never cache financial data.
      cache: "no-store",
      signal: AbortSignal.timeout(timeoutMs),
    });
    if (!response.ok) {
      return { ok: false };
    }
    return { ok: true, data: parseAccountList(await response.json()) };
  } catch {
    return { ok: false };
  }
}
