import type { Metadata } from "next";
import Link from "next/link";
import { Suspense } from "react";

import { getAccounts, getImport } from "@/lib/api-server";
import { formatDate } from "@/lib/imports";

export const metadata: Metadata = { title: "Import details" };

// The ID is only known when the page is requested, so it's read inside
// <Suspense>, like the data it loads.
export default function ImportPage({ params }: PageProps<"/imports/[id]">) {
  return (
    <main>
      <p>
        <Link href="/imports">← All imports</Link>
      </p>
      <h1>Import details</h1>
      <Suspense fallback={<p className="muted">Loading import…</p>}>
        {params.then(({ id }) => (
          <ImportDetails id={id} />
        ))}
      </Suspense>
    </main>
  );
}

async function ImportDetails({ id }: { id: string }) {
  const [result, accounts] = await Promise.all([getImport(id), getAccounts()]);

  if (!result.ok) {
    return result.notFound ? (
      <p>This import doesn&apos;t exist.</p>
    ) : (
      <p role="alert" className="error">
        The import couldn&apos;t be loaded. Check that the API is running, then refresh the page.
      </p>
    );
  }

  const i = result.data;
  const account = accounts.ok ? accounts.data.find((a) => a.id === i.accountId) : undefined;
  return (
    <>
      <dl className="summary">
        <dt>Account</dt>
        <dd>{account?.name ?? `Account ${i.accountId}`}</dd>
        <dt>Bank format</dt>
        <dd>
          {i.profile} (version {i.profileVersion})
        </dd>
        <dt>Dates</dt>
        <dd>
          {formatDate(i.firstDate)} to {formatDate(i.lastDate)}
        </dd>
        <dt>Transactions</dt>
        <dd>{i.rowCount}</dd>
        <dt>Imported</dt>
        <dd>
          <time dateTime={i.importedAt}>{formatDate(i.importedAt.slice(0, 10))}</time>
        </dd>
        <dt>Saved columns</dt>
        <dd>{i.header?.join(", ")}</dd>
      </dl>
      <p className="muted">The transactions from this import are shown in the next update.</p>
    </>
  );
}
