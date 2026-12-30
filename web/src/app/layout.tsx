import type { Metadata } from "next";
import Link from "next/link";

import "./globals.css";

export const metadata: Metadata = {
  title: { default: "Personal Finance", template: "%s · Personal Finance" },
  // This app is only for local use, so ask search engines not to index it.
  robots: { index: false, follow: false },
};

// Uses system fonts, so the app doesn't download fonts from Google.
export default function RootLayout({ children }: LayoutProps<"/">) {
  return (
    <html lang="en-GB">
      <body>
        <header className="site-header">
          <Link href="/accounts" className="site-name">
            Personal Finance
          </Link>
          <nav aria-label="Main">
            <Link href="/accounts">Accounts</Link>
            <Link href="/transactions">Transactions</Link>
            <Link href="/imports">Imports</Link>
            <Link href="/categories">Categories</Link>
          </nav>
        </header>
        {children}
      </body>
    </html>
  );
}
