import type { Metadata } from "next";
import { Suspense } from "react";

import { accountTypes } from "@/lib/accounts";
import { getAccounts } from "@/lib/api-server";

import { CreateAccountForm } from "./create-account-form";

export const metadata: Metadata = { title: "Accounts" };

// The heading and form are built ahead of time. The account list loads from
// the API on every request, so it's inside <Suspense> and shows a loading
// message until it arrives.
export default function AccountsPage() {
  return (
    <main>
      <h1>Accounts</h1>

      <section aria-labelledby="list-heading">
        <h2 id="list-heading">Your accounts</h2>
        <Suspense fallback={<p className="muted">Loading accounts…</p>}>
          <AccountList />
        </Suspense>
      </section>

      <section aria-labelledby="create-heading">
        <h2 id="create-heading">Add an account</h2>
        <CreateAccountForm />
      </section>
    </main>
  );
}

async function AccountList() {
  const result = await getAccounts();

  if (!result.ok) {
    return (
      <p role="alert" className="error">
        Accounts couldn&apos;t be loaded. Check that the API is running, then refresh the page.
      </p>
    );
  }
  if (result.data.length === 0) {
    return <p className="muted">You haven&apos;t added any accounts yet.</p>;
  }
  return (
    <table>
      <thead>
        <tr>
          <th scope="col">Name</th>
          <th scope="col">Type</th>
          <th scope="col">Currency</th>
        </tr>
      </thead>
      <tbody>
        {result.data.map((account) => (
          // React escapes text, so imported or user-entered names can't add HTML.
          <tr key={account.id}>
            <td>{account.name}</td>
            <td>{accountTypes[account.type]}</td>
            <td>{account.currency}</td>
          </tr>
        ))}
      </tbody>
    </table>
  );
}
