// Slice 1 from start to finish in a real browser: create an account, preview
// and confirm a synthetic statement, then view its transactions and source
// rows.

import path from "node:path";

import { expect, test } from "@playwright/test";

// Next.js keeps earlier pages in the document, hidden, after moving to another
// page. Role locators skip hidden elements, but getByLabel and getByText don't,
// so this test finds elements by role where it can.

const fixture = path.join(import.meta.dirname, "..", "..", "internal", "bankcsv", "testdata", "synthetic", "valid.csv");

test("create an account, import a statement and trace a transaction", async ({ page }) => {
  // A new account each run, so earlier runs' imports don't overlap.
  const accountName = `Browser test ${Date.now()}`;

  await test.step("create an account", async () => {
    await page.goto("/accounts");
    await page.getByRole("textbox", { name: "Name", exact: true }).fill(accountName);
    await page.getByRole("combobox", { name: "Type", exact: true }).selectOption("current");
    await page.getByRole("button", { name: "Create account" }).click();
    await expect(page.getByRole("cell", { name: accountName })).toBeVisible();
  });

  await test.step("preview the file", async () => {
    await page.getByRole("navigation", { name: "Main" }).getByRole("link", { name: "Imports" }).click();
    await page.getByRole("link", { name: "New import" }).click();
    // Clicking a link doesn't wait for the next page, so wait for its heading.
    await expect(page.getByRole("heading", { name: "Import a statement" })).toBeVisible();
    await page.getByRole("combobox", { name: "Account", exact: true }).selectOption({ label: `${accountName} (Current account)` });
    await page.getByRole("combobox", { name: "Bank format", exact: true }).selectOption("synthetic");
    await page.getByLabel(/CSV file/).setInputFiles(fixture);
    await page.getByRole("button", { name: "Preview import" }).click();
    await expect(page.getByText("This file can be imported.")).toBeVisible();
  });

  await test.step("confirm the import", async () => {
    await page.getByRole("button", { name: "Confirm import" }).click();
    await expect(page.getByRole("heading", { name: "Import saved" })).toBeVisible();
    await expect(page.getByText("Saved 4 transactions from 5 Jan 2026 to 6 Jan 2026.")).toBeVisible();
  });

  await test.step("view the import's transactions", async () => {
    await page.getByRole("link", { name: "View the import" }).click();
    await expect(page).toHaveURL(/\/imports\/\d+$/);
    await expect(page.getByRole("heading", { name: "Import details" })).toBeVisible();
    // Both identical café purchases are genuine, so both are shown.
    await expect(page.getByRole("link", { name: "EXAMPLE CAFE" })).toHaveCount(2);
    await expect(page.getByRole("link", { name: "EXAMPLE EMPLOYER" })).toBeVisible();
  });

  await test.step("trace a transaction to its source row", async () => {
    await page.getByRole("link", { name: "EXAMPLE SHOP, TOWN" }).click();
    await expect(page).toHaveURL(/\/transactions\/\d+$/);
    await expect(page.getByRole("heading", { name: "Transaction", exact: true })).toBeVisible();
    await expect(page.getByRole("definition").filter({ hasText: "-£12.50" })).toBeVisible();
    await expect(page.getByRole("row", { name: "Balance 2987.50" })).toBeVisible();
    // The account number column is never saved.
    await expect(page.getByText("Account Number")).toHaveCount(0);
    await expect(page.getByText("00000000")).toHaveCount(0);
  });

  await test.step("filter the transaction list by account", async () => {
    await page.getByRole("link", { name: "All transactions" }).click();
    await expect(page.getByRole("heading", { name: "Transactions" })).toBeVisible();
    await page.getByRole("combobox", { name: "Account", exact: true }).selectOption({ label: accountName });
    await page.getByRole("button", { name: "Filter" }).click();
    await expect(page).toHaveURL(/account_id=\d+/);
    // A header row and four transactions.
    await expect(page.getByRole("table").getByRole("row")).toHaveCount(5);
  });
});
