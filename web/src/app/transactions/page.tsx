import type { Metadata } from "next";
import Link from "next/link";
import { Suspense } from "react";

import { getAccounts, getTransactions } from "@/lib/api-server";
import { listSearch, readListQuery, type ListQuery } from "@/lib/transactions";

import { TransactionTable } from "./transaction-table";

export const metadata: Metadata = { title: "Transactions" };

// The filters and page come from the URL, which is only known when the page is
// requested, so they're read inside <Suspense> with the data.
export default function TransactionsPage({ searchParams }: PageProps<"/transactions">) {
  return (
    <main>
      <h1>Transactions</h1>
      <Suspense fallback={<p className="muted">Loading transactions…</p>}>
        {searchParams.then((params) => (
          <TransactionList query={readListQuery(params)} />
        ))}
      </Suspense>
    </main>
  );
}

async function TransactionList({ query }: { query: ListQuery }) {
  const [page, accounts] = await Promise.all([getTransactions(query), getAccounts()]);

  if (!page.ok || !accounts.ok) {
    return (
      <p role="alert" className="error">
        Transactions couldn&apos;t be loaded. Check that the API is running, or{" "}
        <Link href="/transactions">start again from the newest transactions</Link>.
      </p>
    );
  }

  const accountNames = new Map(accounts.data.map((a) => [a.id, a.name]));
  const { transactions, nextCursor } = page.data;
  const filters = { accountId: query.accountId, importId: query.importId };

  return (
    <>
      {/* A plain GET form, so filtering works without browser JavaScript. */}
      <form action="/transactions" className="filters">
        {/* Next.js keeps earlier pages in the document, hidden, so IDs must be
            unique across pages. The import form also has an account_id field. */}
        <label htmlFor="transactions-account">Account</label>
        <select id="transactions-account" name="account_id" defaultValue={query.accountId ?? ""}>
          <option value="">All accounts</option>
          {accounts.data.map((a) => (
            <option key={a.id} value={a.id}>
              {a.name}
            </option>
          ))}
        </select>
        <button type="submit">Filter</button>
      </form>

      {query.importId && (
        <p>
          Showing transactions from <Link href={`/imports/${query.importId}`}>one import</Link>.{" "}
          <Link href="/transactions">Show all transactions</Link>
        </p>
      )}

      {transactions.length === 0 ? (
        <p className="muted">There are no transactions to show.</p>
      ) : (
        <TransactionTable transactions={transactions} accountNames={query.accountId ? undefined : accountNames} />
      )}

      <nav aria-label="Pages" className="pages">
        {query.cursor && <Link href={`/transactions${listSearch(filters)}`}>← Newest</Link>}
        {nextCursor && (
          <Link href={`/transactions${listSearch({ ...filters, cursor: nextCursor })}`} className="older">
            Older transactions →
          </Link>
        )}
      </nav>
    </>
  );
}
