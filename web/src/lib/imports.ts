// Types and checks for import API responses. Browser and server code can both
// use this file.

import { isPence } from "./money.ts";

export type Profile = { name: string; label: string; version: number };

export type ImportStatus = "ready" | "already_imported" | "overlaps";

export type ExistingImport = { id: string; firstDate: string; lastDate: string; importedAt: string };

export type PreviewTransaction = { line: number; date: string; description: string; amount: string };

export type Preview = {
  previewId: string;
  accountId: string;
  profile: string;
  profileVersion: number;
  fileHash: string;
  status: ImportStatus;
  existingImport: ExistingImport | null;
  currency: string;
  moneyIn: string;
  /** Negative, like the transactions it adds up. */
  moneyOut: string;
  firstDate: string;
  lastDate: string;
  transactions: PreviewTransaction[];
};

/** A saved import. header is only included for a single import. */
export type SavedImport = {
  id: string;
  accountId: string;
  profile: string;
  profileVersion: number;
  fileHash: string;
  firstDate: string;
  lastDate: string;
  rowCount: number;
  importedAt: string;
  header: string[] | null;
};

export type ConflictCode = "preview_changed" | "import_overlaps";

/** A 409 response from POST /api/imports: why it failed, and the new preview. */
export type Conflict = { code: ConflictCode; message: string; preview: Preview };

/** A problem with a form field or a row in the file. */
export type Problem = { line: number | null; field: string; reason: string };

const statuses: readonly string[] = ["ready", "already_imported", "overlaps"];
const datePattern = /^\d{4}-\d{2}-\d{2}$/;
const hexPattern = /^[0-9a-f]{64}$/;
const idPattern = /^\d+$/;

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === "object" && value !== null && !Array.isArray(value);
}

function isDate(value: unknown): value is string {
  return typeof value === "string" && datePattern.test(value);
}

function fail(what: string): never {
  throw new Error(`unexpected ${what} format`);
}

/** Checks the response from GET /api/import-profiles. */
export function parseProfiles(value: unknown): Profile[] {
  if (!isRecord(value) || !Array.isArray(value.profiles)) {
    fail("profile list");
  }
  return value.profiles.map((p): Profile => {
    if (!isRecord(p) || typeof p.name !== "string" || typeof p.label !== "string" || typeof p.version !== "number") {
      fail("profile");
    }
    return { name: p.name, label: p.label, version: p.version };
  });
}

function parseExisting(value: unknown): ExistingImport | null {
  if (value === null) {
    return null;
  }
  if (
    !isRecord(value) ||
    typeof value.id !== "string" ||
    !idPattern.test(value.id) ||
    !isDate(value.first_date) ||
    !isDate(value.last_date) ||
    typeof value.imported_at !== "string"
  ) {
    fail("existing import");
  }
  return { id: value.id, firstDate: value.first_date, lastDate: value.last_date, importedAt: value.imported_at };
}

function parseTransaction(value: unknown): PreviewTransaction {
  if (
    !isRecord(value) ||
    typeof value.line !== "number" ||
    !Number.isInteger(value.line) ||
    !isDate(value.date) ||
    typeof value.description !== "string" ||
    !isPence(value.amount)
  ) {
    fail("transaction");
  }
  return { line: value.line, date: value.date, description: value.description, amount: value.amount };
}

/** Checks the response from POST /api/imports/preview. */
export function parsePreview(value: unknown): Preview {
  if (
    !isRecord(value) ||
    typeof value.preview_id !== "string" ||
    !hexPattern.test(value.preview_id) ||
    typeof value.account_id !== "string" ||
    !idPattern.test(value.account_id) ||
    typeof value.profile !== "string" ||
    typeof value.profile_version !== "number" ||
    typeof value.file_hash !== "string" ||
    !hexPattern.test(value.file_hash) ||
    typeof value.status !== "string" ||
    !statuses.includes(value.status) ||
    value.currency !== "GBP" ||
    !isPence(value.money_in) ||
    !isPence(value.money_out) ||
    !isDate(value.first_date) ||
    !isDate(value.last_date) ||
    !Array.isArray(value.transactions)
  ) {
    fail("preview");
  }
  return {
    previewId: value.preview_id,
    accountId: value.account_id,
    profile: value.profile,
    profileVersion: value.profile_version,
    fileHash: value.file_hash,
    status: value.status as ImportStatus,
    existingImport: parseExisting(value.existing_import),
    currency: value.currency,
    moneyIn: value.money_in,
    moneyOut: value.money_out,
    firstDate: value.first_date,
    lastDate: value.last_date,
    transactions: value.transactions.map(parseTransaction),
  };
}

function parseSavedImport(value: unknown, withHeader: boolean): SavedImport {
  if (
    !isRecord(value) ||
    typeof value.id !== "string" ||
    !idPattern.test(value.id) ||
    typeof value.account_id !== "string" ||
    !idPattern.test(value.account_id) ||
    typeof value.profile !== "string" ||
    typeof value.profile_version !== "number" ||
    typeof value.file_hash !== "string" ||
    !hexPattern.test(value.file_hash) ||
    !isDate(value.first_date) ||
    !isDate(value.last_date) ||
    typeof value.row_count !== "number" ||
    !Number.isInteger(value.row_count) ||
    typeof value.imported_at !== "string"
  ) {
    fail("import");
  }
  let header: string[] | null = null;
  if (withHeader) {
    if (!Array.isArray(value.header) || !value.header.every((h) => typeof h === "string")) {
      fail("import header");
    }
    header = value.header;
  }
  return {
    id: value.id,
    accountId: value.account_id,
    profile: value.profile,
    profileVersion: value.profile_version,
    fileHash: value.file_hash,
    firstDate: value.first_date,
    lastDate: value.last_date,
    rowCount: value.row_count,
    importedAt: value.imported_at,
    header,
  };
}

/** Checks the response from GET /api/imports/{id} or a successful POST /api/imports. */
export function parseImport(value: unknown): SavedImport {
  return parseSavedImport(value, true);
}

/** Checks the response from GET /api/imports. */
export function parseImportList(value: unknown): SavedImport[] {
  if (!isRecord(value) || !Array.isArray(value.imports)) {
    fail("import list");
  }
  return value.imports.map((i) => parseSavedImport(i, false));
}

/** Checks a 409 response from POST /api/imports. */
export function parseConflict(value: unknown): Conflict {
  if (
    !isRecord(value) ||
    !isRecord(value.error) ||
    (value.error.code !== "preview_changed" && value.error.code !== "import_overlaps") ||
    typeof value.error.message !== "string"
  ) {
    fail("conflict");
  }
  return { code: value.error.code, message: value.error.message, preview: parsePreview(value.preview) };
}

/** Reads problems from an API error response, ignoring anything unexpected. */
export function parseProblems(value: unknown): { problems: Problem[]; total: number } {
  if (!isRecord(value) || !isRecord(value.error) || !Array.isArray(value.error.fields)) {
    return { problems: [], total: 0 };
  }
  const problems = value.error.fields.flatMap((f): Problem[] => {
    if (!isRecord(f) || typeof f.field !== "string" || typeof f.reason !== "string") {
      return [];
    }
    const line = typeof f.line === "number" && Number.isInteger(f.line) && f.line > 0 ? f.line : null;
    return [{ line, field: f.field, reason: f.reason }];
  });
  const total = typeof value.error.total === "number" ? Math.max(value.error.total, problems.length) : problems.length;
  return { problems, total };
}

/** Checks that a value is a database ID, such as one from a URL. */
export function isId(value: string): boolean {
  return idPattern.test(value) && value.length <= 19;
}

/** Formats a YYYY-MM-DD date as "5 Jan 2026", without time zone conversion. */
export function formatDate(date: string): string {
  if (!isDate(date)) {
    return date;
  }
  const [year, month, day] = date.split("-");
  const months = ["Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"];
  return `${Number(day)} ${months[Number(month) - 1] ?? ""} ${year}`;
}
