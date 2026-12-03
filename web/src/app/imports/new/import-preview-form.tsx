"use client";

// Runs in the browser. It sends the file to /api/imports/preview through the
// Next.js proxy and shows the result. Nothing is saved. Confirming is added in
// 1.5.

import { useState, type FormEvent } from "react";

import { accountTypes, type Account } from "@/lib/accounts";
import { formatDate, parsePreview, parseProblems, type Preview, type Problem, type Profile } from "@/lib/imports";
import { formatPence } from "@/lib/money";

const maxFileBytes = 5 * 1024 * 1024;
const shownTransactions = 100;

type Result =
  | { kind: "preview"; preview: Preview }
  | { kind: "problems"; message: string; problems: Problem[]; total: number }
  | { kind: "error"; message: string };

type Props = { accounts: Account[]; profiles: Profile[] };

export function ImportPreviewForm({ accounts, profiles }: Props) {
  const [pending, setPending] = useState(false);
  const [result, setResult] = useState<Result | null>(null);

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
    try {
      // The browser sets the multipart Content-Type and length.
      const response = await fetch("/api/imports/preview", { method: "POST", body: data });
      const body: unknown = await response.json().catch(() => null);
      if (response.ok) {
        setResult({ kind: "preview", preview: parsePreview(body) });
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

  return (
    <>
      <form onSubmit={onSubmit} className="form" noValidate>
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

        <button type="submit" disabled={pending}>
          {pending ? "Checking…" : "Check file"}
        </button>
      </form>

      <div aria-live="polite">{result && <ResultView result={result} />}</div>
    </>
  );
}

function ResultView({ result }: { result: Result }) {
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
  return <PreviewView preview={result.preview} />;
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

function PreviewView({ preview }: { preview: Preview }) {
  const count = preview.transactions.length;
  const existing = preview.existingImport;

  return (
    <section aria-labelledby="preview-heading">
      <h2 id="preview-heading">Preview</h2>

      {preview.status === "ready" && (
        <p className="success">This file can be imported. Saving imports is added in the next update.</p>
      )}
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
