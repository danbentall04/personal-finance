// Account types and checks for API responses. Browser and server code can both
// use this file.

export const accountTypes = {
  current: "Current account",
  credit_card: "Credit card",
} as const;

export type AccountType = keyof typeof accountTypes;

export type Account = {
  id: string;
  name: string;
  type: AccountType;
  currency: string;
  createdAt: string;
};

/** A problem with one field, from the API's 422 response. */
export type FieldError = { field: string; reason: string };

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === "object" && value !== null && !Array.isArray(value);
}

/** Checks an account from the API. Throws if it isn't in the expected format. */
export function parseAccount(value: unknown): Account {
  if (
    !isRecord(value) ||
    typeof value.id !== "string" ||
    !/^\d+$/.test(value.id) ||
    typeof value.name !== "string" ||
    typeof value.type !== "string" ||
    !Object.hasOwn(accountTypes, value.type) ||
    typeof value.currency !== "string" ||
    typeof value.created_at !== "string"
  ) {
    throw new Error("unexpected account format");
  }
  return {
    id: value.id,
    name: value.name,
    type: value.type as AccountType,
    currency: value.currency,
    createdAt: value.created_at,
  };
}

/** Checks the response from GET /api/accounts. */
export function parseAccountList(value: unknown): Account[] {
  if (!isRecord(value) || !Array.isArray(value.accounts)) {
    throw new Error("unexpected account list format");
  }
  return value.accounts.map(parseAccount);
}

/** Reads field errors from an API error response, ignoring anything unexpected. */
export function parseFieldErrors(value: unknown): FieldError[] {
  if (!isRecord(value) || !isRecord(value.error) || !Array.isArray(value.error.fields)) {
    return [];
  }
  return value.error.fields.filter(
    (f): f is FieldError => isRecord(f) && typeof f.field === "string" && typeof f.reason === "string",
  );
}
