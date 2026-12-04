"use client";

// Runs in the browser. It sends the file to /api/imports/preview through the
// Next.js proxy and shows the result, without saving anything. Confirming sends
// the same file again to /api/imports with the preview ID, so no unconfirmed
// upload is stored on the server.

import Link from "next/link";
import { useState, type FormEvent } from "react";

import { accountTypes, type Account } from "@/lib/accounts";
import {
  formatDate,
  parseConflict,
  parseImport,
  parsePreview,
  parseProblems,
  type Preview,
  type Problem,
  type Profile,
  type SavedImport,
} from "@/lib/imports";
import { formatPence } from "@/lib/money";

const maxFileBytes = 5 * 1024 * 1024;
const shownTransactions = 100;

type Result =
  // changed explains why a confirmation was refused and the preview replaced.
  | { kind: "preview"; preview: Preview; changed?: string }
  | { kind: "saved"; saved: SavedImport; created: boolean }
  | { kind: "problems"; message: string; problems: Problem[]; total: number }
  | { kind: "error"; message: string };

/** The form values that were previewed, kept so the same file can be sent again. */
type Chosen = { accountId: string; profile: string; file: File };

type Props = { accounts: Account[]; profiles: Profile[] };

export function ImportPreviewForm({ accounts, profiles }: Props) {
  const [pending, setPending] = useState(false);
  const [confirming, setConfirming] = useState(false);
  const [result, setResult] = useState<Result | null>(null);
  const [chosen, setChosen] = useState<Chosen | null>(null);

  // Any change to the form makes the preview out of date.
  function onChange() {
    setResult(null);
    setChosen(null);
  }

  async function onSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const data = new FormData(event.currentTarget);
    const file = data.get("file");

    if (!(file instanceof File) || file.size === 0) {
      setResult({ kind: "problems", message: "Choose a file.", problems: [], total: 0 });
      return;
    }
    if (file.size > maxFileBytes) {
      setResult({ kind: "problems", message: "The file is larger than 5 MB.", problems: [], total: 0 });
      return;
    }

    setPending(true);
    setResult(null);
    setChosen(null);
    try {
      // The browser sets the multipart Content-Type and length.
      const response = await fetch("/api/imports/preview", { method: "POST", body: data });
      const body: unknown = await response.json().catch(() => null);
      if (response.ok) {
        setResult({ kind: "preview", preview: parsePreview(body) });
        setChosen({ accountId: String(data.get("account_id")), profile: String(data.get("profile")), file });
      } else if (response.status === 422) {
        const { problems, total } = parseProblems(body);
        setResult({ kind: "problems", message: "The file can't be imported.", problems, total });
      } else if (response.status === 413) {
        setResult({ kind: "error", message: "The file is too large." });
      } else {
        setResult({ kind: "error", message: "The file couldn't be checked. Try again." });
      }
    } catch {
      setResult({ kind: "error", message: "The file couldn't be checked. Check that the API is running." });
    } finally {
      setPending(false);
    }
  }

  async function onConfirm(preview: Preview) {
    if (!chosen) {
      return;
    }
    const data = new FormData();
    data.set("account_id", chosen.accountId);
    data.set("profile", chosen.profile);
    data.set("preview_id", preview.previewId);
    data.set("file", chosen.file);

    setConfirming(true);
    try {
      const response = await fetch("/api/imports", { method: "POST", body: data });
      const body: unknown = await response.json().catch(() => null);
      if (response.status === 201 || response.status === 200) {
        setResult({ kind: "saved", saved: parseImport(body), created: response.status === 201 });
        setChosen(null);
      } else if (response.status === 409) {
        const conflict = parseConflict(body);
        setResult({ kind: "preview", preview: conflict.preview, changed: conflict.message });
      } else if (response.status === 422) {
        const { problems, total } = parseProblems(body);
        setResult({ kind: "problems", message: "The file can't be imported.", problems, total });
        setChosen(null);
      } else {
        setResult({ kind: "preview", preview, changed: "The file couldn't be imported. Try again." });
      }
    } catch {
      setResult({ kind: "preview", preview, changed: "The file couldn't be imported. Check that the API is running." });
    } finally {
      setConfirming(false);
    }
  }

  return (
    <>
      <form onSubmit={onSubmit} onChange={onChange} className="form" noValidate>
        <div className="field">
          <label htmlFor="account_id">Account</label>
          <select id="account_id" name="account_id" required>
            {accounts.map((account) => (
              <option key={account.id} value={account.id}>
                {account.name} ({accountTypes[account.type]})
              </option>
            ))}
          </select>
        </div>

        <div className="field">
          <label htmlFor="profile">Bank format</label>
          <select id="profile" name="profile" required>
            {profiles.map((profile) => (
              <option key={profile.name} value={profile.name}>
                {profile.label}
              </option>
            ))}
          </select>
        </div>

        <div className="field">
          <label htmlFor="file">CSV file (up to 5 MB)</label>
          <input id="file" name="file" type="file" accept=".csv,text/csv" required />
        </div>

        <button type="submit" disabled={pending || confirming}>
          {pending ? "Previewing…" : "Preview import"}
        </button>
      </form>

      <div aria-live="polite">
        {result && <ResultView result={result} confirming={confirming} onConfirm={chosen ? onConfirm : null} />}
      </div>
    </>
  );
}

type ResultViewProps = {
  result: Result;
  confirming: boolean;
  /** null when there's no file to send again. */
  onConfirm: ((preview: Preview) => void) | null;
};

function ResultView({ result, confirming, onConfirm }: ResultViewProps) {
  if (result.kind === "error") {
    return (
      <p role="alert" className="error">
        {result.message}
      </p>
    );
  }
  if (result.kind === "problems") {
    return <ProblemList message={result.message} problems={result.problems} total={result.total} />;
  }
  if (result.kind === "saved") {
    return <SavedView saved={result.saved} created={result.created} />;
  }
  return (
    <PreviewView preview={result.preview} changed={result.changed} confirming={confirming} onConfirm={onConfirm} />
  );
}

function SavedView({ saved, created }: { saved: SavedImport; created: boolean }) {
  return (
    <section aria-labelledby="saved-heading">
      <h2 id="saved-heading">{created ? "Import saved" : "Already imported"}</h2>
      <p className={created ? "success" : "warning"}>
        {created
          ? `Saved ${saved.rowCount} transactions from ${formatDate(saved.firstDate)} to ${formatDate(saved.lastDate)}.`
          : "This file was already imported, so nothing new was saved."}
      </p>
      <p>
        <Link href={`/imports/${saved.id}`}>View the import</Link>
      </p>
    </section>
  );
}

function ProblemList({ message, problems, total }: { message: string; problems: Problem[]; total: number }) {
  return (
    <section aria-labelledby="problems-heading">
      <h2 id="problems-heading" className="error">
        {message}
      </h2>
      {problems.length > 0 && (
        <table>
          <thead>
            <tr>
              <th scope="col">Line</th>
              <th scope="col">Column</th>
              <th scope="col">Problem</th>
            </tr>
          </thead>
          <tbody>
            {problems.map((p, i) => (
              <tr key={i}>
                <td>{p.line ?? "–"}</td>
                <td>{p.field || "–"}</td>
                <td>{p.reason}</td>
              </tr>
            ))}
          </tbody>
        </table>
      )}
      {total > problems.length && (
        <p className="muted">
          Showing the first {problems.length} of {total} problems.
        </p>
      )}
    </section>
  );
}

type PreviewViewProps = {
  preview: Preview;
  changed?: string | undefined;
  confirming: boolean;
  onConfirm: ((preview: Preview) => void) | null;
};

function PreviewView({ preview, changed, confirming, onConfirm }: PreviewViewProps) {
  const count = preview.transactions.length;
  const existing = preview.existingImport;

  return (
    <section aria-labelledby="preview-heading">
      <h2 id="preview-heading">{changed ? "Updated preview" : "Preview"}</h2>

      {changed && (
        <p role="alert" className="error">
          {changed}
        </p>
      )}
      {preview.status === "ready" && <p className="success">This file can be imported.</p>}
      {preview.status === "already_imported" && existing && (
        <p className="warning">
          This file was already imported on {formatDate(existing.importedAt.slice(0, 10))}. Importing it again
          won&apos;t add any transactions.
        </p>
      )}
      {preview.status === "overlaps" && existing && (
        <p className="warning">
          This file can&apos;t be imported yet, because another import for this account covers some of the same
          dates ({formatDate(existing.firstDate)} to {formatDate(existing.lastDate)}).
        </p>
      )}

      <dl className="summary">
        <dt>Transactions</dt>
        <dd>{count}</dd>
        <dt>Dates</dt>
        <dd>
          {formatDate(preview.firstDate)} to {formatDate(preview.lastDate)}
        </dd>
        <dt>Money in</dt>
        <dd>{formatPence(preview.moneyIn)}</dd>
        <dt>Money out</dt>
        <dd>{formatPence(preview.moneyOut, { absolute: true })}</dd>
      </dl>

      {preview.status === "ready" && onConfirm && (
        <p>
          <button type="button" onClick={() => onConfirm(preview)} disabled={confirming}>
            {confirming ? "Importing…" : "Confirm import"}
          </button>
        </p>
      )}

      <table>
        <thead>
          <tr>
            <th scope="col">Line</th>
            <th scope="col">Date</th>
            <th scope="col">Description</th>
            <th scope="col" className="amount">
              Amount
            </th>
          </tr>
        </thead>
        <tbody>
          {preview.transactions.slice(0, shownTransactions).map((t) => (
            // React escapes the description, so file contents can't add HTML.
            <tr key={t.line}>
              <td>{t.line}</td>
              <td>{formatDate(t.date)}</td>
              <td>{t.description}</td>
              <td className="amount">{formatPence(t.amount)}</td>
            </tr>
          ))}
        </tbody>
      </table>
      {count > shownTransactions && (
        <p className="muted">
          Showing the first {shownTransactions} of {count} transactions.
        </p>
      )}
    </section>
  );
}
