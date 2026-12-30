# Phase 1 Plan

The order of work for Phase 1 and how to tell when each part is finished. [design.md](design.md) defines how features behave. If this plan conflicts with it, follow the design and fix the plan.

**Status: slice 2 is in progress.** Slice 1 is finished and merged. Slice 2 was planned in detail and confirmed on 2026-12-30. Checkpoint 2.1 (categories) is built and checked locally on `phase-1/categories`, and needs the developer's browser check, its pull request and CI. Categories moved ahead of overlapping imports and real data on 2026-12-06, so categories are ready for the first real import. Later slices are only outlined, because what we learn along the way will change them. Plan each one in detail before starting it.

## Overview

| Slice | Result | Size | Branch |
| --- | --- | --- | --- |
| 1. First import | Import a synthetic CSV and view its transactions | Large | `phase-1/first-import` (1.1), `phase-1/accounts` (1.2), `phase-1/csv-parsing` (1.3), `phase-1/import-preview` (1.4), then one branch per checkpoint |
| 2. Categories | Set a category for each payment type, and override single transactions | Medium | `phase-1/categories` (2.1), then one branch per checkpoint |
| 3. Overlapping imports | Safely import overlapping files, then add the first real bank format | Large | `phase-1/overlapping-imports`, then `phase-1/first-bank` |
| 4. Transfers | Track money moved between imported accounts, and credit card payments | Medium, depending on accounts | `phase-1/transfers` |
| 5. Dashboard | View monthly figures and data warnings | Medium | `phase-1/dashboard` |
| 6. Finish Phase 1 | Add any other bank formats, reprocessing and final checks | Medium | `phase-1/finish` |

Sizes are relative, not time estimates. Use at least one pull request per branch, and merge it before starting the next. Within a branch, make each checkpoint at least one commit, with passing tests.

**Every slice is finished when:**

- It works from the browser through to the database, and its "done when" checks pass.
- Tests and CI pass, including the relevant cases from the design's [testing section](design.md#testing).
- Logs and error messages don't contain financial data, and only synthetic data is in the repo.
- The design, this plan and the commands in `CLAUDE.md` are up to date.

## Confirmed choices for slice 1

The developer confirmed these on 2026-11-30. Choices that affect how the system works are also in the design.

| # | Choice | Reason |
| --- | --- | --- |
| A | Run PostgreSQL in Docker, and run Go and Next.js directly on Windows | Faster feedback and easier debugging. App containers can wait until deployment. |
| B | Use Goose for SQL migrations, through a small `cmd/migrate` program | Migrations stay in plain SQL, and sqlc can read Goose files. There's no separate tool to install, and migrations use their own database user. |
| C | Run a fixed version of sqlc through Docker, and commit the generated code | Everyone, including CI, uses the same version without installing sqlc. |
| D | Use `net/http` without Chi, and npm for the frontend | Go's built-in router supports methods and path parameters. npm comes with Node.js. |
| E | Use the project layout and synthetic CSV format below | Keeps the structure small, while covering the main parsing rules. |
| F | Preview before saving, then send the file again to confirm. One invalid row rejects the whole file. | Follows the design. No unconfirmed uploads are stored, and rows can't be missed silently. |
| G | Limit files to 5 MB and 10,000 data rows | Should be plenty for personal statements, while limiting memory use. |
| H | Add the first real bank format at the end of the overlapping imports slice, now slice 3 | Tests duplicate checks against a real format before building features that depend on them. |

Use stable versions that work together, and fix them in the repo. PostgreSQL 18 was chosen instead of the newly released version 19, as the latest sqlc release is older than version 19. Use Node.js LTS.

### Project layout

```text
cmd/
  api/                 API server
  migrate/             Migration command
internal/
  bankcsv/             CSV parsing, bank profiles and testdata/
  civil/               Dates without a time or time zone
  config/              Settings from environment variables
  httpapi/             Routes, request checks and JSON responses
  imports/             Import preview and saving
  ledger/              Accounts and transactions
  money/               Parsing and checked calculations in pence
  postgres/            Connections, transactions and generated sqlc code
db/
  init/                Database roles, created on first start
  migrations/          Goose SQL migrations
  queries/             SQL used by sqlc
web/                   Next.js app
compose.yaml           Development database
compose.test.yaml      Temporary database server for tests
sqlc.yaml
```

Only create a package when it's needed. Define interfaces in the package that uses them, and only when there's a real need. Don't add a general repository or service layer. Go can't use `import` as a package name because it's a keyword, so the package is called `imports`.

### Synthetic CSV format

This made-up format doesn't represent a real bank. Its profile is called `synthetic`, version 1.

```csv
Date,Description,Amount,Balance,Account Number
05/01/2026,EXAMPLE EMPLOYER,2500.00,3000.00,00000000
06/01/2026,"EXAMPLE SHOP, TOWN",-12.50,2987.50,00000000
06/01/2026,EXAMPLE CAFE,-3.00,2984.50,00000000
06/01/2026,EXAMPLE CAFE,-3.00,2981.50,00000000
```

- Files use UTF-8, with or without a byte order mark (BOM), and commas as separators. Headers must match exactly.
- Dates use `DD/MM/YYYY`. Amounts are negative for money out and positive for money in.
- Amounts must have two decimal places. Thousands separators are optional, but must be in the right place, such as `"1,234.56"`. Reject zero amounts unless a real format needs them.
- `Balance` is saved with the source row but isn't used. `Account Number` is never saved.
- The two identical café purchases are both genuine and must both be imported.

## Slice 1: First import

**Goal:** create an account, preview and save a synthetic CSV file, then view its transactions and their source rows.

### 1.0 Developer setup

- [x] Install Go and Node.js LTS, then restart the terminal and Claude Code so they can find the new tools.
- [x] Start Docker Desktop and check that `docker info` shows a server version.
- [x] Confirm the proposals above.

### 1.1 Project foundations

- [x] Add `.gitattributes` before any CSV fixtures. Use LF line endings for source files, and mark `testdata/` files with `-text` so Git never changes their line endings. Otherwise, the same fixture could have a different hash on Windows and in CI.
- [x] Add PostgreSQL to `compose.yaml`, available only on `127.0.0.1`, with a fixed version and a named volume. Document that `docker compose down -v` deletes the data.
- [x] Add `.env.example` without real secrets. Use `godotenv` to load `.env` locally, without replacing existing environment variables.
- [x] Create `finance_migrator`, which owns the schema, and `finance_app`, which only gets the permissions it needs. Neither should be a superuser. Document that Docker's database setup scripts only run when the volume is first created.
- [x] Keep financial values out of PostgreSQL logs. Don't log statements, slow queries, parameters or errors, as error messages can include values. Check this by causing database errors with known values, and test the settings automatically.
- [x] Set up the Go module, migrations, sqlc, configuration, `slog`, server timeouts, clean shutdown and a health check that includes the database. The API only listens on `127.0.0.1`.
- [x] Add one JSON error format. Log database error codes and constraint names, not the full error, because PostgreSQL error details can include row values.
- [x] Check `Host` on every request, and `Origin` on every request that changes data or previews an import. Don't send CORS headers.
- [x] Set up database tests on a separate, temporary PostgreSQL server that doesn't share any data with development. Each database test creates its own database. Run migrations as `finance_migrator` and application queries as `finance_app`. Only allow cleanup of databases whose names start with `finance_test_`. Tests must fail, not be skipped, if the server isn't available.
- [x] Add GitHub Actions for formatting, `go vet`, tests, `govulncheck` and checking that the sqlc code is up to date. Run Go's race detector in Linux CI, as it needs extra C tools on Windows.

**Done when:** a new checkout can start the database, run migrations and pass the health check by following the documented commands. Requests with the wrong `Host` or `Origin` are rejected, and CI passes.

### 1.2 Accounts, from database to browser

- [x] Add accounts with a name, type (`current` or `credit_card`) and currency (`GBP` only). Manual savings accounts were later replaced by savings categories. See [decision 0004](decisions/0004-savings-as-a-category.md).
- [x] Add API routes to create and list accounts. Use database-generated `bigint` IDs, and return them as strings in JSON.
- [x] Create the Next.js app with strict TypeScript. Use `http://127.0.0.1:3000` everywhere, and make both the development and production servers listen only on `127.0.0.1`. Adjust the development server's origin settings if needed. `localhost` and `127.0.0.1` count as different origins.
- [x] Add a Next.js proxy route for browser requests, using only a fixed Go API address from the server's configuration. Limit request sizes, only forward the headers needed and pass on `Origin` unchanged. Check `Host` for both pages and API requests. `proxy.ts` checks pages, and the Route Handler checks API requests, because `proxy.ts` would store request bodies in memory and silently cut off large ones.
- [x] Let server-rendered pages read from Go directly. Don't cache financial data in Next.js, and turn off Next.js telemetry. Cache Components is on, so nothing is cached unless it uses `"use cache"`, which financial data never does.
- [x] Add a page to create and list accounts, including loading, empty and error states.
- [x] Add frontend type checks, linting, tests and a production build to CI.

**Done when:** an account created in the browser is still there after restarting the app. Automated tests check `Host` and `Origin` through Next.js and directly against Go.

### 1.3 Money, dates and CSV parsing

This checkpoint is plain Go code, without HTTP or a database.

- [x] Convert amount text directly to `int64` pence, and check calculations for overflow. Cover the largest and smallest allowed values.
- [x] Parse dates using the profile's exact format. Use `YYYY-MM-DD` in JSON. `civil.Date` stores dates without a time or time zone, so they can't change day when converted. Saving them as PostgreSQL `date` values is part of 1.5.
- [x] Add the `synthetic` profile. Check the headers, text encoding, number of columns and row limit. Reject NUL characters, which PostgreSQL text can't store. Dates must be between 1990 and 2099, as anything else is almost certainly a format mistake.
- [x] Use Go's `encoding/csv` with strict quoting. A row's number is the line where it starts in the file, so errors are still correct after blank lines or line breaks inside quotes. Go changes CRLF to LF inside quoted cells, so saved cells contain the parsed value, not the original bytes.
- [x] Remove excluded columns before rows reach the code that saves them.
- [x] Collect validation errors across the file where possible. Return up to 100, plus the total. If broken CSV syntax makes later rows unreliable, stop at that error. Errors include the row, field and reason, but never the cell value.
- [x] Add table-driven tests, synthetic fixtures and fuzz tests for money and CSV parsing.

**Done when:** valid fixtures produce the expected rows, and invalid files return safe, useful errors. Fuzz tests haven't found any crashes.

### 1.4 Import preview

- [x] Add a list of supported profiles to `bankcsv`, which only contains `synthetic` for now. Add API routes to list profiles and preview an import.
- [x] Limit the whole request, not just the file, in both Next.js and Go. Allow a little extra for form data. The Next.js proxy currently has one 64 KB limit (`maxBodyBytes` in `web/src/lib/api-proxy.ts`), so give only the upload routes a higher limit. Set Go's multipart memory limit high enough to keep allowed uploads in memory, and always clean up the form.
- [x] Show the number of transactions, total money in and out, first and last dates and any errors. Use `money.Add` for the totals. `bankcsv.Parse` accepts a file with only a header, so the preview must reject files with no transactions.
- [x] Return `bankcsv` problems, up to 100 plus the total, using the API's JSON error format. Add the row number to that format.
- [x] Calculate a SHA-256 hash from the original file bytes. Also create a **preview ID** by hashing the account, profile version, file hash and results. It detects changes since the preview, but isn't a security check.
- [x] Show if the file has already been imported. Block different files if their transaction dates overlap an existing import for that account, including the first and last dates. Slice 3 removes this limit.
- [x] Add the upload and preview page. Format pence using `BigInt` or text, never a JavaScript `number`.

The preview can only check imports after the `imports` table is added, so create that table here. Add the other tables in 1.5.

`bankcsv` can't skip rows yet, and the synthetic format doesn't need to. When a real bank format has rows to skip, such as totals, add that feature and show how many were skipped in the preview.

**Done when:** previewing a file shows the correct totals or errors and doesn't save anything.

### 1.5 Confirm and save

**Branch:** `phase-1/confirm-import`, created from `tooling/skills-and-checks` to continue the stack, as nothing has been merged into `main` yet.

The developer confirmed these choices on 2026-12-03:

| Choice | Reason |
| --- | --- |
| Lock the account with `pg_advisory_xact_lock(account_id)`, not `SELECT ... FOR UPDATE` | PostgreSQL's `FOR UPDATE` needs `UPDATE` permission on the table, which `finance_app` doesn't have. Advisory locks need no extra permission and are released automatically when the transaction ends. This is the only advisory lock in the app, so the account ID can be the key. |
| Store the first and last transaction dates as the period a file covers. Let the user change the period in slice 3. | Changing the period matters for overlapping imports and incomplete months, which slices 3 and 5 build. |
| `201` for a new import, `200` for an existing one, `409` when the result changed after the preview, and `422` for an invalid file | Repeating a confirmed import isn't an error, so it returns the existing import. |
| Insert each row with one statement that saves its source record, transaction and link, and send all the statements in one `pgx.Batch` | `COPY` is faster, but it can't return the new IDs needed to link transactions to source rows. Reconsider if the 10,000-row test is slow. |

The developer confirmed these details on 2026-12-04:

| Choice | Reason |
| --- | --- |
| Build the batch with sqlc's `:batchexec`, using one data-modifying CTE for each row | sqlc builds the `pgx.Batch`, so there's no hand-written batch code. |
| A `409` response uses the usual error format, with the new preview added as `preview` | The frontend reads errors the same way and can replace the preview. |
| If a preview that was `ready` now overlaps another import, return `import_overlaps`, not `preview_changed` | The message explains the actual reason. |
| `GET /api/imports` isn't paginated in 1.5 | There will only be a few dozen imports. Transactions get pagination in 1.6. |
| `Confirm` parses the file before starting the database transaction, then runs the database checks with the account locked | The lock isn't held during CPU work, and `Preview` and `Confirm` share the same parse and check functions. |

#### Database

- [x] Add migration `00004` with these tables. `imports` was added in 1.4.

| Table | Main fields and rules |
| --- | --- |
| `imports` (from 1.4) | Account, profile and version, file hash, saved headers, first and last transaction dates, row count and time. Each file hash is unique within an account. |
| `source_records` | Import, row number (above 0) and cells in their original order (`text[]`). Each row number is unique within an import. |
| `transactions` | Account, date, original description (not empty), `amount_pence` (not zero), currency (`GBP` only) and time created. There's no import ID, as transactions link to imports through their source records. Slice 3 needs this, because one transaction can come from several files. |
| `transaction_sources` | Links transactions to source records. Each source record can only belong to one transaction. |

- [x] Give `finance_app` `SELECT` and `INSERT` on the three new tables, and `INSERT` on `imports`. Don't give it `UPDATE` or `DELETE`, and test that both fail on all four tables.
- [x] Add the index for listing transactions in 1.6, when its query is written. Moved to 1.6.

#### Saving

- [x] Rename `Previewer` to `Importer`, with `Preview` and `Confirm` methods. Both use one check function, which can use either the connection pool or a database transaction, so the preview and confirmation checks can't drift apart.
- [x] Save `civil.Date` values with `postgres.ToDate` and `postgres.FromDate`. Save source records from `bankcsv.File.Header` and each `Row.Cells`, and save the profile name and `ProfileVersion` with the import. Excluded columns are already removed.
- [x] `Confirm` takes the account, profile, file and preview ID, then:
  1. Checks the whole file again. If it's invalid, it returns the row errors without saving anything.
  2. Starts a database transaction and locks the account.
  3. If this account already has the same file, it returns the existing import.
  4. Builds the preview again. If the dates now overlap another import, or the preview ID is different, it returns a conflict with the new preview and saves nothing.
  5. Saves the import, then the source records, transactions and source links in one batch.
  6. Commits, then logs the import ID, row count and duration. It never logs values from the file.

#### API and browser

- [x] Add these routes:

| Route | Result |
| --- | --- |
| `POST /api/imports` | Multipart form with `account_id`, `profile`, `preview_id` and `file`. Returns `201` with the new import, or `200` with the existing import if the file was already imported. Returns `409` (`preview_changed` or `import_overlaps`) with a new preview, or `422` with row errors. |
| `GET /api/imports` | Lists imports, newest first. `?account_id=` limits the list to one account. |
| `GET /api/imports/{id}` | One import's account, profile and version, dates, row count, headers and time imported. Its transactions are added in 1.6. |

- [x] Use the upload size limit for `POST /api/imports` in the Next.js proxy.
- [x] Add a **Confirm import** button to the preview page, shown only when the status is `ready`. Keep the chosen file in the page's state so it can be sent again. Show the result for each response. After a `409`, replace the preview and explain what changed.
- [x] Add an import history page (`/imports`) and an import details page (`/imports/[id]`). Rename the **Import** menu link to **Imports**, and add a **New import** button to the history page.

#### Tests

- [x] **Saved data:** both identical café purchases are saved. The account number is never saved. Source cells line up with the saved headers, and dates are correct.
- [x] **Failures:** a test-only hook, the `failAfter` field, makes saving fail after each step in turn. Check that nothing was saved each time. The tests are in the same package, so they set it directly and don't need `export_test.go`.
- [x] **Changes after the preview:** importing another file between the preview and confirmation, or sending the wrong preview ID, returns `409` and saves nothing.
- [x] **Repeated and simultaneous requests:** confirming the same file twice returns the same import ID. Two simultaneous confirmations of the same file create one import. Of two different files with overlapping dates confirmed at the same time, one is saved and the other gets `409`.
- [x] **Size:** a 10,000-row synthetic file saves in a reasonable time. Previewing and confirming it took about 5 seconds locally, with other tests running, so `COPY` isn't needed.
- [x] **API and frontend:** test each response code from the API, and test that the frontend checks the new response formats.

#### Docs

- [x] Add the request and response formats to the design. Add database transactions, advisory locks (compared with Rails' `lock!`), `pgx.Batch` (compared with `insert_all`) and test hooks to the Rails guide. Update the status in `CLAUDE.md`.

**Done when:** confirming a file twice, even at the same time, creates one import. Failed imports save nothing, and both identical café purchases are kept.

### 1.6 Transactions

**Branch:** `phase-1/transactions`, created from `main` after the 1.5 pull request was merged.

The developer confirmed these choices on 2026-12-06:

| Choice | Reason |
| --- | --- |
| Show source rows on a transaction details page, linked from the list | Keeps the list easy to read. Slice 3 can show several sources for one transaction. |
| Show an import's transactions on its details page, using an `import_id` filter on the same route | Reuses the list, and finishes the 1.5 import details page. |
| Fix the page size at 100, with no `limit` parameter | Nothing needs another size yet. Tests call the Go function with small limits. |
| Use one `cursor` parameter, written as `YYYY-MM-DD_id`, such as `2026-01-06_42` | Go checks it strictly, and the frontend passes it on without reading it. It's readable when debugging. |
| Show only **Newest** and **Older transactions** links | A cursor only moves one way. The browser's Back button still works. |
| Add only the `transactions (account_id, date, id)` index | The list for all accounts can sort without an index at personal scale. Add one later if it's slow. |

#### Database

- [x] Add migration `00005` with the `transactions (account_id, date, id)` index. PostgreSQL can read it backwards for newest-first lists. No new permissions are needed.

#### Go and API

- [x] Add `ListTransactions` and `GetTransaction` to `internal/ledger`. Sort by date and ID, newest first, and use `(date, id) < (cursor date, cursor ID)` for the next page. Load one extra row to find out whether there's another page.
- [x] Return each transaction's sources as a list, with the import, line, saved headers, cells and time imported. Slice 1 always has one source.
- [x] Add these routes:

| Route | Result |
| --- | --- |
| `GET /api/transactions` | `?account_id=`, `?import_id=` and `?cursor=` are all optional. Returns `200` with `{"transactions": [...], "next_cursor"}`, where `next_cursor` is `null` on the last page. Returns `422` for an invalid filter or cursor. |
| `GET /api/transactions/{id}` | `200` with the transaction and its `sources`, or `404` |

#### Browser

- [x] Add a transactions page (`/transactions`) with an account filter and **Newest** and **Older transactions** links. Use a GET form and links, so the page doesn't need browser JavaScript.
- [x] Add a transaction details page (`/transactions/[id]`) that shows each source row's headings and cells. Display imported text safely, never as HTML.
- [x] Show an import's transactions on its details page. Add **Transactions** to the menu.

#### Tests

- [x] **Pages:** several transactions with the same date are split across pages. Going through every page returns each transaction once, in order.
- [x] **Imports between requests:** an import with later dates, added between page requests, doesn't change the later pages. One with earlier dates appears in its correct place.
- [x] **Filters and errors:** filter by account and by import. Unknown IDs return an empty list, invalid filters and cursors return `422`, and an unknown transaction returns `404`.
- [x] **Tracing:** every transaction leads to its source row, and the saved row doesn't include the account number.
- [x] **Frontend:** check the new response formats and cursor links with `node:test`.

#### Docs

- [x] Add the routes to the design. Add keyset pagination (compared with Kaminari), row comparisons and Next.js `searchParams` to the Rails guide. Update the status in `CLAUDE.md`.

**Done when:** every transaction can be traced to its source row, and the saved row doesn't include the account number. Pages don't repeat or skip transactions, even when an import is added between requests.

### 1.7 Finish the slice

**Branch:** `phase-1/finish-slice-1`, created from `phase-1/transactions` before the 1.6 pull request was merged.

The developer confirmed these choices on 2026-12-06:

| Choice | Reason |
| --- | --- |
| Use Playwright (`@playwright/test` 1.65.1, Chromium only) for the browser test, and run it in CI | The Confirm button runs in the browser, so the test needs a real one. 1.65.2 was only five days old, so the previous release was used. |
| Run the browser test against the development database, with the API and frontend on ports 8180 and 3100 | Follows the README's setup, and doesn't clash with servers already running on 3000 and 8080. Each run creates a new synthetic account. |
| Reset the development database with `docker compose down -v` for the empty database check | It only contains synthetic data, so it can be reset until real data is imported. |

- [x] Add one automated browser test that creates an account, then previews and confirms an import and views its transactions. See [`first-import.spec.ts`](../web/e2e/first-import.spec.ts).
- [x] Check the local ports, request checks, logs and database permissions. Every port listens only on `127.0.0.1`. A wrong `Host`, or a missing or wrong `Origin` on requests that change data, returns `403` through Next.js and directly from Go, and Go sends no CORS headers. The API and PostgreSQL logs contain no values from files or requests. `finance_app` only has `SELECT` and `INSERT` on its five tables, owns nothing and isn't a superuser.
- [x] Start from an empty database and follow the setup instructions exactly as written. Checked on 2026-12-06 with a fresh clone, after `docker compose down -v`. Every step worked as written. `next dev` logs a validation message for the home page's `redirect()`, but the redirect works, and slice 5 replaces that page with the dashboard.
- [x] Update the docs, review the full set of changes, then open a pull request. Merged in #10 on 2026-12-30, after moving to Go 1.27.5 to fix three standard library vulnerabilities found by `govulncheck`.

**Slice 1 is done when:** all its checks pass and a new checkout works using only the documented commands. **Don't import real data yet.** Until real data is imported in slice 3, the development database only contains synthetic data and can be reset.

## Slice 2: Categories

**Goal:** set a category for every payment type imported so far, override it for single transactions, and create new categories. This comes before real data, so categories are ready for the first real import.

The developer asked for these on 2026-12-06:

| Choice | Reason |
| --- | --- |
| A **payment type** is every transaction with exactly the same description. Different descriptions are never grouped automatically. | It's safer to set the same category on several payment types than to give a transaction the wrong category. |
| A separate **payment types** page lists every payment type imported so far, and sets the category for each one | Categorises past and future transactions together. Setting it stores the user's category for that exact description, separately from rules. |
| The user can **override** the category for a single transaction, such as clothes bought at a shop that's normally groceries | The override always wins, and is kept when the payment type's category changes. |
| Default categories: **Income** (income), **Bills, Groceries, Transport, Holiday, Eating out, Clothes** (spending) and **Savings** (savings). The user can create more. | Savings is its own kind, so money moved to savings isn't spending. See [decision 0004](decisions/0004-savings-as-a-category.md). |
| Keep the design's built-in rules and partial-match user rules, but they only **suggest** a category for uncategorised payment types. The user accepts each suggestion, or several at once. | A pattern such as "M&S" could mislabel a clothes purchase. Only the user's choices set categories. |

The developer confirmed these on 2026-12-30:

| Choice | Reason |
| --- | --- |
| Start with a small list of built-in rules that only match money going out, such as TfL and Trainline for Transport and the large supermarkets for Groceries. Leave out shops that sell several kinds of things, such as M&S, and don't add built-in income rules. | Rules only suggest, so a short list is cheap to extend. An incoming payment that matches a shop could be a refund, not income. |
| Work out each transaction's category when it's read, as the override or else the payment type's category, using a SQL join. Don't save the results. Work out suggestions in Go when the payment types page loads. | Since rules only suggest, the category comes from just two saved choices. A join can't be out of date, so there's nothing to rebuild after an import. |
| One branch and pull request per checkpoint, as in slice 1 | Keeps each pull request small enough to review |
| A rule's money direction is compared with the payment type's **net** amount. A net of zero gets no suggestion. | A shop with one refund still gets its spending suggestion, and a refund on its own doesn't |
| No explicit rule priority. User rules beat built-in rules, and if matching rules in the same group disagree, nothing is suggested. | Simpler. Add a priority if real data shows it's needed. |
| Rules match part of the description, ignoring case. User rules choose money in or money out. Payment types still group exact descriptions, including case. | Rules only suggest, so a looser match is safe |
| No renaming or deleting categories, and no editing rules. A rule can be deleted and created again. | Avoids deciding what happens to transactions in a deleted category before it's needed |
| The payment types page lists uncategorised payment types first, then the most transactions first, without pagination | Check the number of payment types after the first real import, as in the risks below |

### Data and code

| Table | Holds | `finance_app` permissions |
| --- | --- | --- |
| `categories` | `name` (unique, ignoring case), `kind` (`income`, `spending` or `savings`). The migration adds the defaults. | `SELECT`, `INSERT` |
| `payment_type_categories` | The category for an exact `description` | `SELECT`, `INSERT`, `UPDATE`, `DELETE` |
| `category_overrides` | The category for one `transaction_id` | `SELECT`, `INSERT`, `UPDATE`, `DELETE` |
| `category_rules` | User rules: `pattern`, `direction` (`in` or `out`) and `category_id` | `SELECT`, `INSERT`, `DELETE` |

These are the first tables where the app can update or delete rows. They only hold the user's choices, never imported data.

- A new `internal/categories` package holds categories, payment types, overrides and user rules. Built-in rules are a Go slice in `builtin.go`. Suggestions are a pure function in `suggest.go`, tested without a database.
- Transaction queries join `category_overrides` and `payment_type_categories`, and return the category and its reason (`override`, `payment_type` or none).
- Payment types are named in request bodies, not URLs, because a description can contain any characters.

### 2.1 Categories

**Branch:** `phase-1/categories`, from `main`.

- [x] Add the `categories` table with the default categories. See [`00006_categories.sql`](../db/migrations/00006_categories.sql).
- [x] Add `GET /api/categories`, and `POST /api/categories` with `{name, kind}`. A duplicate name, ignoring case, returns `409` with the code `category_exists` and an error for the `name` field.
- [ ] Add a `/categories` page that lists categories by kind and creates new ones, and add it to the navigation. Built, and checked through Next.js on ports 8180 and 3100: the page lists the defaults and a new category, and a duplicate is refused. Waiting for the developer's browser check of the form.
- [x] Tests: the defaults exist, names are unique ignoring case, invalid kinds are rejected and `finance_app` has only the permissions above. See [`categories_test.go`](../internal/categories/categories_test.go) and [`internal/httpapi/categories_test.go`](../internal/httpapi/categories_test.go).

### 2.2 Payment types

**Branch:** `phase-1/payment-types`, from `main` after 2.1 is merged.

- [ ] Add the `payment_type_categories` table.
- [ ] Add `GET /api/payment-types`: each description with its number of transactions, money in, money out, currency and category.
- [ ] Add `POST /api/payment-types/categories` with `{"changes": [{description, category_id or null}]}`, saved in one database transaction. `null` clears the category.
- [ ] Add the category and its reason to the transaction routes, and a `?category=` filter that takes a category ID or `uncategorised`.
- [ ] Add a `/payment-types` page to set or clear each category, and show the category in the transaction list, with a filter.
- [ ] Tests: the category applies to past transactions and to a later import with the same description. Descriptions that differ only in case or spacing aren't grouped. Totals match their transactions.

### 2.3 Overrides

**Branch:** `phase-1/overrides`, from `main` after 2.2 is merged.

- [ ] Add the `category_overrides` table, and `PUT` and `DELETE /api/transactions/{id}/category`.
- [ ] On the transaction details page, show the category and why it applies. Let the user change it for **only this transaction** or **every transaction of this payment type**. The second option shows how many transactions it would change, leaving out those with overrides. Let the user remove an override.
- [ ] Tests: an override wins over the payment type's category, and is kept when that category changes or is cleared. Removing it goes back to the payment type's category.

### 2.4 Rules and suggestions

**Branch:** `phase-1/rules`, from `main` after 2.3 is merged.

- [ ] Add the built-in rules in Go, and the `category_rules` table for user rules.
- [ ] Work out suggestions for uncategorised payment types, using the direction, order and tie rules above, and add them to `GET /api/payment-types` with the rule that made each one.
- [ ] Add `GET /api/category-rules`, `POST /api/category-rules/preview`, `POST /api/category-rules` and `DELETE /api/category-rules/{id}`. The preview lists the payment types the rule would suggest for.
- [ ] Add a `/rules` page to list, preview, create and delete user rules. On the payment types page, accept one suggestion or several at once.
- [ ] Tests, table-driven: matching ignores case, net direction, net zero, refunds, user rules before built-in rules, disagreeing rules, and the same input always gives the same suggestions. Rules never set a category.

### 2.5 Finish the slice

**Branch:** `phase-1/finish-slice-2`, from `main` after 2.4 is merged.

- [ ] Extend the browser test: set a payment type's category, override one transaction, then check the transaction list and its filter.
- [ ] Check the new routes' `Origin` checks, logs and database permissions, as in 1.7.
- [ ] Update the docs, review the full set of changes, then open a pull request.

**Done when:** every payment type imported so far can be given a category from one page, and new imports with that description inherit it. Overrides win over every rule and are kept when the payment type changes. Rules never set a category without the user accepting it. The same data always gives the same categories and suggestions, and incoming refunds aren't suggested as income just because the description matches.

## Slice 3: Overlapping imports and first real bank

**Before starting:** answer questions 1, 3 and 5 in the [design](design.md#open-questions). We need the first bank's column headings, date formats, amount signs, transaction IDs and pending transaction details. Describe the format without sharing real rows.

### 3A. Duplicate checks

- [ ] Create versioned fingerprints and occurrence numbers for transactions without reliable IDs. Store them separately from transactions, so each transaction can have more than one. If the user matches a changed row to an existing transaction, save the new fingerprint too, so the same row can be matched in later imports.
- [ ] Only add external ID matching if the chosen bank provides reliable IDs.
- [ ] Write the matching rules as a Go function that doesn't access the database. Each existing transaction can only match one row per file. Ask the user to review unclear matches. Test the function with many different combinations and file orders.
- [ ] Update the preview with new transactions, existing matches and possible duplicates. Let the user mark possible duplicates as the same or different.
- [ ] Include these choices in the confirmation. Lock the account, then run all the checks again before saving. Include the file's results and proposed matches in the preview ID, and check that each choice is valid for that preview.
- [ ] Add confirmed coverage periods and show any gaps between them. Keep them separate from the first and last transaction dates, which are still needed for split-day checks.
- [ ] Remove the overlapping-date limit only after all duplicate tests pass.

**Done when:** every duplicate case in the design passes its tests, including split days, changed descriptions and simultaneous imports. Confirmed matches still work in later imports, and repeated imports don't add duplicates.

### 3B. First real bank format

- [ ] Add a profile for the bank, and test it using synthetic files that match its format.
- [ ] Add a separate database for real data, so development work can never change or delete it. See [real data](design.md#real-data) in the design:
  - Add `compose.live.yaml` with its own project name, `personal-finance-live`. It uses the same PostgreSQL settings as development, but has its own volume, port and passwords.
  - Add a way to choose the settings file, so the API and migrations can use real-data settings from a separate file, such as `.env.live`, that Git ignores. Development stays the default.
  - Show a clear "Real data" label in the frontend when it uses the real-data database, so the two can't be confused.
- [ ] Add a backup script for the real-data database. It exports the database with `pg_dump`, encrypts the backup and stores it outside the repo and Docker. It must not leave an unencrypted copy behind.
- [ ] Add a restore check. Restore a backup into a temporary database, compare its row counts with the real-data database, then delete it.
- [ ] Before importing real data, check that the disk storing Docker's data is encrypted. Then make a backup and check that it can be restored.
- [ ] Document how to use real data in the README, including how to run migrations, make backups and restore them. Add rules to `CLAUDE.md` so Claude never connects to or changes the real-data database without the developer's approval.
- [ ] After the first real import, check how many payment types it creates. If one shop appears under many descriptions, such as with a store number in each, make categorising them quicker, for example by setting several at once. Never group different descriptions automatically.
- [ ] Import real statements into the real-data database, including overlapping exports. Compare transaction counts and totals with the bank. Keep real statements, results and screenshots out of the repo and AI chats.

**Done when:** real data is only in the real-data database, and resetting the development database doesn't affect it. The real imports match the bank's records, overlapping files work correctly, and a backup has been restored and checked. If there's a problem, fix it before slice 4 and test it using made-up data.

## Slice 4: Transfers

**Before starting:** answer question 7, and list the accounts that will be imported. **Only build the parts those accounts need.** If any are deferred, update the Phase 1 scope in the design. Money moved to savings accounts that aren't imported uses a savings category from slice 2, so it isn't part of this slice.

### 4A. Transfers between imported accounts

Only needed if at least two accounts will be imported.

- [ ] Suggest, confirm, reject and undo matches. Use database checks to make sure each transaction can only be in one confirmed transfer, even if there are simultaneous requests.
- [ ] Support transfers where the other account hasn't been imported, then link the other side if it's imported later.

### 4B. Credit card payments

Only needed if payments to a credit card appear in an imported account, even if the card itself won't be imported.

- [ ] Support cards with full, partial or no imported purchase history, using the rules in the design.
- [ ] When older card history is added, show earlier payments that need to be reviewed again.

**Done when:** confirmed transfers don't count as income or spending, and choices can be undone. No money is counted twice, and transfers stay correct after more imports. Card payments and purchases follow the design's rules, with any uncertainty shown to the user.

## Slice 5: Dashboard

**Before starting:** answer question 8 and confirm the monthly figure definitions. Use the reporting date agreed in question 3.

- [ ] Create a small set of synthetic transactions covering several months, then calculate the expected results by hand. Include refunds, money moved to and back from savings, missing data, zero income and negative figures.
- [ ] Build the monthly calculations in Go and test them against those results. Use consistent database data for each report, so an import can't change part of it. Agree how to round the share of income saved.
- [ ] Add income, spending, unclassified money in, total saved, moved to savings, left over, share of income saved and category totals. Include the breakdown for each savings category.
- [ ] Show why a month is incomplete or needs review, including coverage gaps and out-of-date categories or transfer suggestions.
- [ ] Link every total to the transactions used to calculate it, using the same filters and rules.
- [ ] Start with clear figures and tables. Only add charts if they make the data easier to understand.

**Done when:** every figure matches the results calculated by hand, every total matches its linked transactions, and **total saved = moved to savings + left over** in every test. Incomplete months are never shown as complete.

## Slice 6: Finish Phase 1

- [ ] Add profiles for any other banks needed, one pull request at a time. Repeat the slice 3B checks for each one.
- [ ] Add a local reprocessing command that uses saved source rows. By default, it only previews changes without saving them. Saving requires confirmation and must stop if the data has changed since the preview. Show changes only in the terminal, not in logs.
- [ ] Use one database transaction for reprocessing, and lock the affected accounts. Keep transaction IDs, category corrections and transfer decisions. Don't change source records. Record the profile and matching versions used, and handle fingerprint version changes safely.
- [ ] Test reprocessing after a profile change, and check that a failure doesn't save partial changes. If a change affects a confirmed transfer, ask the user to review it instead of silently keeping or removing it.
- [ ] Back up the database, then run through the full process using real data locally. Check the results against the bank and the dashboard.
- [ ] Review the design's security and testing sections, then fix any gaps.

**Done when:** all the Phase 1 completion requirements in the [design](design.md#build-order) are met.

## Decisions needed

| Before | Decide or provide |
| --- | --- |
| Slice 1 | Nothing. A–H are confirmed. |
| Slice 2 | Nothing. The detailed plan was confirmed on 2026-12-30. |
| Slice 3 | First bank's CSV format, reporting date and duplicate matching (questions 1, 3 and 5) |
| Slice 4 | Accounts to import, transfer matching and card payments (question 7) |
| Slice 5 | Accounts included in reports (question 8), monthly definitions and percentage rounding |
| Slice 6 | Any other bank formats |

## Main risks

| Risk | How we'll reduce it |
| --- | --- |
| Transactions are missed or duplicated | Reject invalid files, review unclear matches, use database checks and compare totals with the bank |
| The real CSV format doesn't suit the design | Describe the format before slice 3 and test it before slice 4 |
| Real descriptions create many payment types to categorise | Different descriptions are never grouped, so nothing is given the wrong category. Check the number after the first real import, and make categorising several at once quicker if needed. |
| Real data is exposed or lost | Use synthetic test data, keep financial data out of logs, encrypt storage and backups, and test restoring them. Keep real data in its own database, separate from development and tests. |
| Totals look right but are wrong | Compare reports with results calculated by hand, link totals to transactions and show incomplete data |
| Slice 1 grows too large | Finish each checkpoint before starting the next, and move extra features to later slices |
