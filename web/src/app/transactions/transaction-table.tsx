// A table of transactions, used by the transactions page and the import
// details page. It's a Server Component, so it adds no browser JavaScript.

import Link from "next/link";

import { formatDate } from "@/lib/imports";
import { formatPence } from "@/lib/money";
import type { Transaction } from "@/lib/transactions";

type Props = {
  transactions: Transaction[];
  /** Shows an account column when given. */
  accountNames?: Map<string, string>;
};

export function TransactionTable({ transactions, accountNames }: Props) {
  return (
    <table>
      <thead>
        <tr>
          <th scope="col">Date</th>
          <th scope="col">Description</th>
          {accountNames && <th scope="col">Account</th>}
          <th scope="col" className="amount">
            Amount
          </th>
        </tr>
      </thead>
      <tbody>
        {transactions.map((t) => (
          <tr key={t.id}>
            <td>{formatDate(t.date)}</td>
            <td>
              {/* React escapes the description, so imported text can't add HTML. */}
              <Link href={`/transactions/${t.id}`}>{t.description}</Link>
            </td>
            {accountNames && <td>{accountNames.get(t.accountId) ?? `Account ${t.accountId}`}</td>}
            <td className="amount">{formatPence(t.amount)}</td>
          </tr>
        ))}
      </tbody>
    </table>
  );
}
