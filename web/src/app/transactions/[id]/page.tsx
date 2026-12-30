import type { Metadata } from "next";
import Link from "next/link";
import { Suspense } from "react";

import { getAccounts, getTransaction } from "@/lib/api-server";
import { formatDate } from "@/lib/imports";
import { formatPence } from "@/lib/money";
import type { Source } from "@/lib/transactions";

export const metadata: Metadata = { title: "Transaction" };

export default function TransactionPage({ params }: PageProps<"/transactions/[id]">) {
  return (
    <main>
      <p>
        <Link href="/transactions">← All transactions</Link>
      </p>
      <h1>Transaction</h1>
      <Suspense fallback={<p className="muted">Loading transaction…</p>}>
        {params.then(({ id }) => (
          <TransactionDetails id={id} />
        ))}
      </Suspense>
    </main>
  );
}

async function TransactionDetails({ id }: { id: string }) {
  const [result, accounts] = await Promise.all([getTransaction(id), getAccounts()]);

  if (!result.ok) {
    return result.notFound ? (
      <p>This transaction doesn&apos;t exist.</p>
    ) : (
      <p role="alert" className="error">
        The transaction couldn&apos;t be loaded. Check that the API is running, then refresh the page.
      </p>
    );
  }

  const t = result.data;
  const account = accounts.ok ? accounts.data.find((a) => a.id === t.accountId) : undefined;
  return (
    <>
      <dl className="summary">
        <dt>Date</dt>
        <dd>{formatDate(t.date)}</dd>
        <dt>Description</dt>
        <dd>{t.description}</dd>
        <dt>Amount</dt>
        <dd>{formatPence(t.amount)}</dd>
        <dt>Account</dt>
        <dd>{account?.name ?? `Account ${t.accountId}`}</dd>
      </dl>

      <section aria-labelledby="sources-heading">
        <h2 id="sources-heading">{t.sources.length === 1 ? "Source row" : "Source rows"}</h2>
        {t.sources.map((s) => (
          <SourceRow key={`${s.importId}-${s.line}`} source={s} />
        ))}
      </section>
    </>
  );
}

// Shows each saved cell next to its heading. React escapes the text, so
// imported values can't add HTML.
function SourceRow({ source }: { source: Source }) {
  const count = Math.max(source.header.length, source.cells.length);
  return (
    <>
      <p>
        Line {source.line} of <Link href={`/imports/${source.importId}`}>an import</Link> on{" "}
        {formatDate(source.importedAt.slice(0, 10))}.
      </p>
      <table>
        <thead>
          <tr>
            <th scope="col">Column</th>
            <th scope="col">Saved value</th>
          </tr>
        </thead>
        <tbody>
          {Array.from({ length: count }, (_, i) => (
            <tr key={i}>
              <th scope="row">{source.header[i] ?? "–"}</th>
              <td>{source.cells[i] ?? "–"}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </>
  );
}
