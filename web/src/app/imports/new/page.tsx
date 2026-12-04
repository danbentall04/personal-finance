import type { Metadata } from "next";
import Link from "next/link";
import { Suspense } from "react";

import { getAccounts, getProfiles } from "@/lib/api-server";

import { ImportPreviewForm } from "./import-preview-form";

export const metadata: Metadata = { title: "Import a statement" };

export default function NewImportPage() {
  return (
    <main>
      <h1>Import a statement</h1>
      <p className="muted">
        Preview a CSV file to check its transactions and totals. Nothing is saved until you confirm the import. Only use
        synthetic files until real data is set up in slice 2.
      </p>
      <Suspense fallback={<p className="muted">Loading…</p>}>
        <ImportForm />
      </Suspense>
    </main>
  );
}

// Loads the accounts and bank formats on the server, then passes them to the
// form, which runs in the browser.
async function ImportForm() {
  const [accounts, profiles] = await Promise.all([getAccounts(), getProfiles()]);

  if (!accounts.ok || !profiles.ok) {
    return (
      <p role="alert" className="error">
        The import form couldn&apos;t be loaded. Check that the API is running, then refresh the page.
      </p>
    );
  }
  if (accounts.data.length === 0) {
    return (
      <p>
        <Link href="/accounts">Add an account</Link> before importing a statement.
      </p>
    );
  }
  return <ImportPreviewForm accounts={accounts.data} profiles={profiles.data} />;
}
