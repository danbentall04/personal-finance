import type { Metadata } from "next";
import Link from "next/link";
import { Suspense } from "react";

import { getAccounts, getImports } from "@/lib/api-server";
import { formatDate } from "@/lib/imports";

export const metadata: Metadata = { title: "Imports" };

export default function ImportsPage() {
  return (
    <main>
      <div className="page-heading">
        <h1>Imports</h1>
        <Link href="/imports/new" className="button-link">
          New import
        </Link>
      </div>
      <Suspense fallback={<p className="muted">Loading imports…</p>}>
        <ImportList />
      </Suspense>
    </main>
  );
}

async function ImportList() {
  const [imports, accounts] = await Promise.all([getImports(), getAccounts()]);

  if (!imports.ok || !accounts.ok) {
    return (
      <p role="alert" className="error">
        Imports couldn&apos;t be loaded. Check that the API is running, then refresh the page.
      </p>
    );
  }
  if (imports.data.length === 0) {
    return <p className="muted">You haven&apos;t imported any statements yet.</p>;
  }

  const accountNames = new Map(accounts.data.map((a) => [a.id, a.name]));
  return (
    <table>
      <thead>
        <tr>
          <th scope="col">Imported</th>
          <th scope="col">Account</th>
          <th scope="col">Dates</th>
          <th scope="col" className="amount">
            Transactions
          </th>
        </tr>
      </thead>
      <tbody>
        {imports.data.map((i) => (
          <tr key={i.id}>
            <td>
              <Link href={`/imports/${i.id}`}>{formatDate(i.importedAt.slice(0, 10))}</Link>
            </td>
            <td>{accountNames.get(i.accountId) ?? `Account ${i.accountId}`}</td>
            <td>
              {formatDate(i.firstDate)} to {formatDate(i.lastDate)}
            </td>
            <td className="amount">{i.rowCount}</td>
          </tr>
        ))}
      </tbody>
    </table>
  );
}
