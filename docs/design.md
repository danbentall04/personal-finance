# Design

How the system works. See [brief.md](brief.md) for the product vision and [decisions/](decisions/README.md) for the reasons behind accepted decisions.

**Status: Phase 1 is in progress.** See the [plan](phase-1-plan.md) for what's been built. The developer has confirmed how money and raw data are stored, the Next.js connection, how savings accounts are used, and that savings figures must include transfers to savings. They've also confirmed [choices A–H](phase-1-plan.md#confirmed-choices-for-slice-1), which cover development tools, the import process and limits, and when to add the first real bank. Unless a point is listed here or comes from the brief, `CLAUDE.md` or an accepted decision, it's a **proposal**. Confirm the relevant proposals and [open questions](#open-questions) with the developer before building each slice.

This document covers concepts, rules and behaviour. Once migrations exist, they define the exact schema.

## Phase 1 scope

Phase 1 turns bank CSV exports into a trustworthy transaction history and a basic monthly view of income, spending and savings. Later forecasts depend on this data, so accuracy matters more than the number of features.

**Included**

- Multiple accounts
- CSV import with a preview, validation and deduplication
- Normalised transactions that can be traced back to their source rows
- Categories for each payment type, rule-based categorisation and corrections for single transactions
- Money moved to savings, recorded with a Savings category
- Transfers between the user's own imported accounts, and credit card payments
- A basic monthly dashboard

**Not included**

- Open Banking
- LLM features
- Recurring payment detection, trend analysis, goals, forecasts, net worth and simulations
- Savings balances and interest rates, which are added with forecasting in Phase 2
- Background workers or scheduled jobs
- Currency conversion
- Public deployment. Phase 1 runs locally, and the security requirements in `CLAUDE.md` must be met before any deployment.

## Architecture

```text
Browser
   │
   ▼
Next.js (pages and API proxy)
   │ HTTP
   ▼
Go API ──► Domain logic ──► PostgreSQL
              ▲
              │ parsed records
       CSV bank profiles
```

| Component | Responsibility |
| --- | --- |
| API | Handles HTTP requests, input validation and error responses |
| Import | Coordinates preview, deduplication and saving |
| Bank profiles | Convert each bank's CSV format into a common record |
| Ledger | Manages accounts, transactions and transfers |
| Categorisation | Applies rules and user corrections |
| Reporting | Calculates monthly figures |

- The browser only connects to Next.js, which forwards API requests to Go. The browser therefore only uses one address, and the Go API doesn't need CORS. Next.js doesn't contain business logic or connect to the database.
- Next.js forwards uploaded files without saving or logging them. Both Next.js and Go limit upload sizes.
- The Go backend calculates every financial figure. The frontend only formats and displays the results.
- Bank-specific logic stays in the bank profiles. The rest of the system doesn't depend on CSV, so Open Banking can be added as another source later.
- These are areas of responsibility, not a required package layout. Choose the Go packages while building the first slice.
- Imports run within the HTTP request because the files should be small.

## Data model

| Concept | Purpose |
| --- | --- |
| Account | One of the user's imported accounts, with a name, type and currency. Full account numbers aren't needed. Savings accounts without statements aren't added as accounts. Money moved to them uses a Savings category. See [decision 0004](decisions/0004-savings-as-a-category.md). |
| Import | Details of a saved file: account, bank profile and version, file hash, period covered and time of import |
| Source record | An original record received from a source. For CSV, this is one parsed row and its row number. It never changes after it's saved. |
| Transaction | A normalised transaction with a stable ID |
| Transaction source | Links a transaction to every source record that contains it. Overlapping statements can give one transaction several sources. |
| Category | An income, spending or savings category. The user can create more. |
| Payment type | Every transaction with exactly the same description. It's derived from transactions, not stored. The user's category for it is stored separately from rules. |
| Category rule | Suggests a category for payment types whose description matches part of it. It's built in or created by the user. A suggestion only applies once the user accepts it. |
| Category override | The user's category for one transaction, stored separately from derived data |
| Transfer | Links two transactions in different imported accounts, or marks one when the other side isn't available. Stores whether it's suggested, confirmed or rejected. |

The transaction fields in the brief are a starting point. In this model:

- The source and its external ID belong to the source record, because a transaction can have several sources.
- The category isn't stored on the transaction. It's worked out each time it's read, from the override and the payment type's category. See **Categorisation**.
- The original description is always kept. Payment types group transactions by their exact description, without cleaning it. **Different descriptions are never grouped automatically**, even when they're probably the same shop, such as `M&S 1234 LEEDS` and `M&S 0987 YORK`. Setting the same category on several payment types is safer than giving a transaction the wrong category.

### Raw data

Store the headers, parsed cell values, row numbers and file hash, but not the original file. Keep cell values exactly as parsed, except for columns the bank profile excludes as unnecessary, such as account numbers.

This limits the sensitive data stored and still allows transactions to be normalised again. The trade-off is that fixing some parsing errors, such as the wrong text encoding or delimiter, requires the original file. See [decision 0003](decisions/0003-store-parsed-csv-rows.md).

### Reprocessing

Reprocessing rebuilds derived values from source records. It must:

- Keep transaction IDs, category overrides and transfer decisions
- Show any changes to dates, amounts or transaction matching for review before saving them
- Record which versions of the bank profile and matching logic were used

Phase 1 needs to store the data that makes this possible, but doesn't need a reprocessing screen.

### Money

See [decision 0002](decisions/0002-store-money-as-whole-pence.md) for the reasons behind the storage and API format.

- Store amounts as whole pence, using PostgreSQL `bigint` and Go `int64`, alongside a currency code.
- Support only GBP in Phase 1 and reject other currencies. Never add amounts in different currencies together.
- Convert decimal text directly to pence, never through a float. Reject invalid amounts, unsupported precision and values that are too large. Never round them silently. Calculations must also check for overflow.
- From the account's point of view, **positive means money in and negative means money out**. Each bank profile converts its bank's signs to match:

| Event | Amount |
| --- | --- |
| Salary paid into a current account | Positive |
| Purchase from a current account | Negative |
| Credit card purchase | Negative |
| Payment received by a credit card account | Positive |
| Refund | Positive |

### Dates

- Store statement dates as PostgreSQL `date` values, with no time zone conversion. In Go, use `civil.Date`, which has no time or time zone.
- Each bank profile sets its exact date format. Never guess whether a date is day-first or month-first. Reject dates that don't exactly match the format, such as `5/1/2026` for `DD/MM/YYYY`.
- Reject dates before 1990 or after 2099, as they're almost certainly a format mistake.
- If an export has both transaction and posting dates, keep both. Monthly reports must always use the same one ([question 3](#open-questions)).

## CSV import

### Bank profiles

Each supported export format has a versioned profile that defines:

- The expected headers, text encoding and delimiter
- The date format and the meaning of each date
- How amounts and signs work, including separate debit and credit columns
- How to find the description and any external ID, and whether that ID is reliable
- How to handle pending transactions
- Which columns not to store

The user chooses the account and profile. If the file doesn't match the profile, reject it rather than guessing. Profiles are written in Go for now, as a configurable mapping system isn't needed yet.

### Import steps

1. **Upload:** the user chooses an account, profile and file. Files can be up to 5 MB, with up to 10,000 data rows.
2. **Preview:** the server checks and normalises the whole file without saving anything. It shows:
   - New transactions, existing transactions and possible duplicates
   - Money in, money out and the dates found
   - Any errors, with row numbers
3. **Review:** the user resolves possible duplicates and confirms the period the file covers. This defaults to the first and last dates found, but the user can change it because days without transactions don't appear in the file.
4. **Confirm:** the browser sends the file again with the user's choices and the preview details. The server checks that the file is the same and repeats all checks. If the result no longer matches the preview, it returns a new preview without saving anything. This avoids storing unconfirmed uploads.
5. **Save:** one database transaction saves the import, source records, transactions and links. If anything fails, nothing is saved.

In Phase 1, one invalid row rejects the whole file so that missing transactions don't go unnoticed. A profile can skip known non-transaction rows, such as totals, but the preview must show how many were skipped.

Categories are worked out after the transactions are saved. Transfer suggestions are also updated then. If either step fails, the import is kept and the step can be run again.

### Deduplication

Importing the same data again must not create duplicates, but identical-looking transactions can both be genuine. All matching happens **within one account**.

1. **Same file:** if the account already has a saved import with the same file hash, return that import. Failed imports aren't saved, so they can be retried. A changed file has a different hash, so row matching is still needed.
2. **Reliable external ID:** match using the account, source and external ID. If the ID matches but the date or amount differs, ask the user to review it. Never overwrite the transaction automatically.
3. **No reliable ID:** create a fingerprint from the date, amount, currency and consistently normalised description. Don't include the running balance, as it can change when rows are reordered.
   - Compare how many times each fingerprint appears in the file and in the account.
   - If the file has `M` matches and the account has `N`, then by default `min(M, N)` rows link to existing transactions and `max(0, M - N)` are new.

| Already in account | In new file | Default result |
| --- | --- | --- |
| 0 | 2 | Add 2, as both could be genuine |
| 2 | 2 | Add none |
| 1 | 2 | Match 1 and add 1 |
| 2 | 1 | Match 1 and keep both existing transactions |

Fingerprint matching has known limits:

- **Split days:** two exports might cover different parts of the same day. If each contains an identical-looking but separate purchase, counting alone would treat them as one. When a fingerprint match falls on the first or last date of either file, show it as a possible duplicate for the user to review.
- **Changed details:** a bank might change a description or date between exports, such as when a pending transaction is posted. The fingerprint would no longer match, creating a duplicate. **Proposal:** exclude pending transactions where the export identifies them, and show the number excluded. Also flag likely matches with the same amount and a nearby date for review, but never merge them automatically.
- **Mixed sources:** a CSV row and an Open Banking record for the same transaction might not share an ID. Decide how to match them in Phase 4. The source links in this model allow one transaction to have both.

Database constraints must support these rules:

- Saved file hashes are unique within an account.
- Reliable external IDs are unique within an account and source. They're stored in a way that lets several source records refer to the same ID.
- Fingerprints need an occurrence number so that genuine repeats are allowed. The unique key is the account, fingerprint version, fingerprint and occurrence number.
- Fingerprints are stored separately from transactions, so each transaction can have more than one. If the user matches a changed row to an existing transaction, save the new fingerprint too. Otherwise, the next overlapping file could add the same row as a new transaction. Each existing transaction can only match one row per file. Unclear matches need review.
- Saving locks the account so that simultaneous imports can't both add the same transaction. Deduplication must run after the lock is acquired.

Version the fingerprint logic. Changing it must not make existing transactions look new, so fingerprints need to be migrated before the new version is used.

## Categorisation

Every category has a kind:

| Kind | Used for | Default categories |
| --- | --- | --- |
| Income | Money earned, such as a salary | Income |
| Spending | Money spent. Refunds in a spending category reduce it. | Bills, Groceries, Transport, Holiday, Eating out, Clothes |
| Savings | Money moved to savings that the app doesn't import. It's neither income nor spending. | Savings |

The default categories are created with the database. The user can create more of each kind, such as a second savings category for an ISA. Transfers between two imported accounts are handled separately, not as a category.

Only the user's choices set a category. The first match in this order applies:

1. The user's override for that transaction
2. The user's category for the transaction's payment type
3. Uncategorised

The category is worked out each time it's read, with a SQL join on the two stored choices, and isn't saved. Nothing needs updating after an import, and the result can't be out of date. Suggestions are worked out in Go when they're shown.

Rules never set a category by themselves, because a pattern such as "M&S" could give a clothes purchase the Groceries category. They only **suggest** one for uncategorised payment types. See **Rules** below.

- **Payment types:** a separate page lists every payment type imported so far, with its number of transactions, money in, money out and category. The user sets the category for each one. It applies to past and future transactions with that exact description, in either direction, so a refund from a shop reduces that category's spending. Two payment types are never merged, so the same shop can appear several times, each with its own category.
- **Overrides:** the user can change the category of a single transaction, for example clothes bought at a shop that's normally groceries. The override is kept when the payment type's category or other rules change, and when data is reprocessed. The user can remove it to go back to the inherited category.
- **Rules:** user-created rules and built-in rules match part of the description, ignoring case, and suggest a category for payment types that don't have one. A suggestion is shown on the payment types page with the rule that made it, such as "Groceries, suggested by the M&S rule". The payment type stays uncategorised until the user accepts it, which sets the payment type's category. The user can accept one suggestion or several at once.
- **Built-in rules** are a small list that only matches money going out, such as TfL and Trainline for Transport and the large supermarkets for Groceries. They leave out shops that sell several kinds of things, such as M&S, and there are no built-in income rules.
- Each rule matches money coming in or going out, so a match alone doesn't suggest income for an incoming payment, as it could be a refund. A payment type's direction is its **net** amount, money in plus money out. A shop with one refund is still money going out, and a payment type that nets to zero gets no suggestion.
- User rules come before built-in rules. If the matching rules in the first group that matches suggest different categories, nothing is suggested. There's no explicit priority yet. Add one if real data shows it's needed.
- Built-in rules are kept in Go code, not the database. User rules are stored, and can be created, previewed and deleted, but not edited. Categories can't be renamed or deleted yet, which avoids deciding what happens to the transactions that use them.
- **Corrections:** when correcting a category, the user chooses **only this transaction** (an override) or **every transaction of this payment type**. The second option shows which existing transactions it would change before saving.
- Show why each category applies: an override or the payment type. For an uncategorised transaction, show any suggestion and the rule behind it.

## Transfers

Money moved between the user's own accounts isn't income or spending. Confirmed transfers are excluded from both.

**Suggesting matches:** look for transactions in two different accounts with opposite amounts, the same currency and dates within a few days. A matching amount and date doesn't prove it's a transfer, so **the user confirms every match between imported accounts in Phase 1**. If there are several possible matches, show them all. Until it's confirmed, a suggestion doesn't change the totals, but it does mark the affected months as needing review.

- A transaction can belong to only one confirmed transfer.
- If the user rejects a match, don't suggest that pair again.
- If the other account hasn't been imported, the user can mark one transaction as a transfer. If the other side is imported later, suggest linking the two without counting the money twice.
- Fees aren't part of a transfer. Phase 1 doesn't support transfers where the two amounts differ, or splitting transactions.

**Savings:** money moved to savings accounts that aren't imported uses a Savings category, not a transfer. See [decision 0004](decisions/0004-savings-as-a-category.md). If a savings account is imported later, money moved to it is a transfer between imported accounts instead.

**Credit card payments** depend on whether the card's transactions have been imported:

- **Card purchases imported:** the purchases count as spending, and the payment from the current account is a transfer.
- **Card purchases not imported:** treating the payment as a transfer would hide the spending. **Proposal:** count the payment as "Unitemised card spending" and mark the month as incomplete.
- **Some purchases imported:** a card payment often covers purchases from an earlier month or only part of the balance. Counting both the payment and purchases could count spending twice, while leaving out the payment could miss some. Ask the user to review it and mark the affected months as incomplete. When card history is added later, ask the user to review earlier unitemised payments too.

## Monthly reporting

Use one set of reporting rules throughout the app. Calculate figures from current transactions, overrides and transfer decisions. Stored summaries aren't needed yet.

| Figure | Proposed definition |
| --- | --- |
| Income | The net total of transactions in income categories, including any reversals |
| Spending | The net amount leaving accounts through spending categories and uncategorised money out. Refunds in spending categories reduce it. It's normally shown as a positive number, but can be negative if refunds exceed purchases. |
| Unclassified money in | Uncategorised money coming in. It's shown separately until reviewed and isn't counted as income. |
| Total saved | Income minus spending. This already includes money moved to savings. Negative means more was spent than earned. |
| Moved to savings | Money out in savings categories minus money back in from them. Show the money out, money in and total for each savings category. Negative means more was withdrawn than deposited. |
| Left over | Total saved minus moved to savings. Negative means more was moved to savings than was saved that month, so some came from existing money. |
| Share of income saved | Total saved divided by income. Not available if income is zero or negative. |

**Savings must include money moved to savings.** Show total saved split into its two parts: **total saved = moved to savings + left over**. Savings categories aren't spending, so never add them to total saved, as that would count them twice.

| Example | Income | Spending | Total saved | Moved to savings | Left over |
| --- | --- | --- | --- | --- | --- |
| Some savings moved | £3,000 | £2,200 | £800 | £500 | £300 |
| Existing money also moved | £2,000 | £1,900 | £100 | £500 | -£400 |

- Total saved only covers income and spending in the included imported accounts. Left over isn't the change in the current account balance, as other transfers and unclassified money in also affect that balance.
- Moved to savings only includes transactions in savings categories in the included imported accounts. Moves between two savings accounts don't appear in the statements, so they don't change it.
- Interest paid directly into a savings account doesn't appear in the statements, so it isn't included in income or either savings figure. It can be added when savings balances are tracked in Phase 2.
- In the app, use **share of income saved** for the percentage of income saved and **interest rate** for the rate earned by a savings account. Avoid the unclear term "savings rate".
- Refunds count in the month they're received, even if the purchase was in an earlier month.
- Spending category totals must add up to total spending, including uncategorised and unitemised card spending.
- The user can open any total to see the transactions behind it.

**Incomplete data:** mark a month as incomplete if its included imported accounts don't have confirmed import coverage for the whole month, or if card spending is unitemised or only partly imported. Mark it as needing review if it has unclassified money in, uncategorised spending or unresolved transfer suggestions. Show these reasons next to the figures. Gaps between imports must not count as covered. The app can't know about accounts the user hasn't added, so "complete" only refers to accounts included in reports.

## API

These are the main operations. Decide the exact request and response formats while building each slice.

| Area | Operations |
| --- | --- |
| Accounts | Create, list and update |
| Imports | Preview, confirm, list and view |
| Transactions | List with filters, view source records and set or clear a category override |
| Payment types | List every payment type with its totals and category, and set or clear its category |
| Categories and rules | List and create categories; create, preview, update and delete user rules; accept suggestions |
| Transfers | List suggestions; confirm, reject, mark one transaction or undo a decision |
| Reports | Monthly summary, category breakdown and reasons a month is incomplete or needs review |

- Return amounts as strings of whole pence with a currency code. For example, -£12.50 is `"-1250"` with `"GBP"`. The frontend formats them without converting them to a JavaScript `number`.
- Use one JSON error format. Import errors include the row number, field and reason.
- Repeating a confirmed import returns the existing import instead of creating another.
- Paginate transaction lists.

### Import routes

These are the formats built in slice 1. IDs and amounts are strings, dates are `YYYY-MM-DD` and times are UTC.

| Route | Request | Responses |
| --- | --- | --- |
| `GET /api/import-profiles` | | `200` with `{"profiles": [{name, label, version}]}` |
| `POST /api/imports/preview` | Multipart form with `account_id`, `profile` and `file` | `200` with a preview. `422` with `invalid_input` (one field) or `invalid_file` (row problems). |
| `POST /api/imports` | The same form, plus the `preview_id` from the preview | `201` with the new import, or `200` with the existing import if the file was already imported. `409` with `import_overlaps` or `preview_changed`, and the new preview. `422` as for the preview. |
| `GET /api/imports` | Optional `?account_id=` | `200` with `{"imports": [...]}`, newest first and without headers. Not paginated in slice 1. |
| `GET /api/imports/{id}` | | `200` with the import, including its saved headers, or `404` |

- **Preview:** `preview_id`, `account_id`, `profile`, `profile_version`, `file_hash`, `status` (`ready`, `already_imported` or `overlaps`), `existing_import` (`{id, first_date, last_date, imported_at}` or `null`), `currency`, `money_in`, `money_out` (negative), `first_date`, `last_date` and `transactions` (`[{line, date, description, amount}]`).
- **Import:** `id`, `account_id`, `profile`, `profile_version`, `file_hash`, `first_date`, `last_date`, `row_count`, `imported_at`, and `header` for a single import.
- **Conflict:** the usual error format with the new preview added: `{"error": {"code", "message"}, "preview": {...}}`. `import_overlaps` takes priority over `preview_changed`.
- **Row problems:** `{"error": {"code": "invalid_file", "message", "fields": [{line, field, reason}], "total"}}`, with up to 100 problems. Reasons never include values from the file.

### Transaction routes

| Route | Request | Responses |
| --- | --- | --- |
| `GET /api/transactions` | Optional `?account_id=`, `?import_id=` and `?cursor=` | `200` with `{"transactions": [...], "next_cursor"}`. Pages have 100 transactions, newest first by date and then ID. `next_cursor` is `null` on the last page. `422` for an invalid filter or cursor. |
| `GET /api/transactions/{id}` | | `200` with the transaction and its `sources`, or `404` |

- **Transaction:** `id`, `account_id`, `date`, `description`, `amount` and `currency`.
- **Source:** `import_id`, `line`, `header`, `cells` and `imported_at`. `cells` line up with `header`. Slice 1 always has one source, but slice 3 can have several.
- **Cursor:** `YYYY-MM-DD_id`, the date and ID of the last transaction on the previous page. The next page starts after it, so imports added between requests don't repeat or skip transactions. Clients pass it on without reading it.

Confirming locks the account with `pg_advisory_xact_lock`, then repeats every check before saving, so simultaneous confirmations for one account can't both save. The import, source records, transactions and links are saved in one database transaction.

### Category routes

Built in slice 2. Later checkpoints add the payment type, override and rule routes.

| Route | Request | Responses |
| --- | --- | --- |
| `GET /api/categories` | | `200` with `{"categories": [{id, name, kind, created_at}]}`, grouped by kind in the order `income`, `spending`, `savings`, then sorted by name ignoring case |
| `POST /api/categories` | JSON `{name, kind}`. The name is trimmed and can have up to 50 characters. | `201` with the category. `422` with `invalid_input`. `409` with `category_exists`, and an error for the `name` field, if the name is already used, ignoring case. |

## Security in Phase 1

The rules in `CLAUDE.md` always apply. Phase 1 also needs to:

- Accept connections to the API, frontend and database only from the local machine. With Docker, publish ports only on `127.0.0.1`.
- Protect both Next.js and Go from requests made by other websites open in the browser, as the Go API's local port can still be reached directly:
  - Both check the `Host` header on every request against their own expected addresses. This includes requests that only read data.
  - For requests that change data, including import previews, Next.js checks that `Origin` matches the frontend address, then forwards it unchanged. Go checks it again. Both reject requests where `Origin` is missing or incorrect.
  - The Go API doesn't send CORS headers. Next.js only forwards requests to the configured Go API, never to an address supplied in a request.
- Treat filenames and cell values as untrusted text. Don't use uploaded filenames as file paths, and clean up any temporary upload files.
- Keep cell values, descriptions and amounts out of logs, including database logs and error messages. Log import IDs, row counts, error types and timings instead.
- Stop PostgreSQL from logging errors, as their messages can include values. The app only logs safe details, such as error codes and constraint names. It also leaves out URLs and panic values.
- Use separate database users for migrations and the app, with only the permissions each needs. PostgreSQL's default public access is removed, so each migration must give the app any access it needs.
- Run database tests on a separate, temporary PostgreSQL server that doesn't share any data with development.
- Use only synthetic data during development. Before importing real data, check that the local disk and any backups are encrypted, and that restoring a backup works.

### Real data

Real financial data has its own database, separate from development and tests:

| Database | Contains | Can be reset? | Backed up? |
| --- | --- | --- | --- |
| Development | Synthetic data only | Yes, at any time | No |
| Tests | Temporary synthetic data | Deleted when the server stops | No |
| Real data | The developer's real finances | **Never** | Yes, encrypted, with restores tested |

- Each has its own Docker Compose project, volume, port and passwords. Commands for one, such as `docker compose down -v`, can't affect the others.
- The real-data database has a separate settings file that Git ignores. The app uses development settings unless the real-data settings are chosen.
- Test migrations against the development database first. Make a backup before running them against the real-data database.
- Automated tests never connect to the real-data database. Claude doesn't connect to it or change it without the developer's approval.
- A deployed server would replace the real-data database on this computer, but the same rules would apply.

Localhost-only access doesn't replace authentication. Strong authentication is required before the app is available from anywhere else.

## Testing

Most tests should cover the rules that could produce incorrect figures. Use only synthetic data.

| Area | Cases to cover |
| --- | --- |
| Money | Signs, separate debit/credit columns, thousands separators, unsupported precision and very large values |
| Profiles | Wrong headers, text encoding, invalid or ambiguous dates, and quoted commas or line breaks |
| Deduplication | Repeated files, overlapping files, genuine repeats, changed rows, split days and simultaneous imports |
| Imports | A failure at each stage saves nothing; changes after the preview are caught |
| Categories | Payment type categories apply to past and future transactions; overrides are kept when payment types change or data is reprocessed; rules only suggest, never set, a category; rule order, ties and refunds in suggestions |
| Local security | Missing or incorrect `Host` and `Origin` headers, sent through Next.js and directly to Go |
| Transfers | Several possible matches, rejected matches, one-sided transfers and credit card payments with full, partial or no card history |
| Savings | Money out and back in, several savings categories and overrides; savings aren't counted as spending, and total saved always equals moved to savings plus left over, including when figures are negative |
| Reports | Refunds, zero or negative income, months with gaps, and totals that match their transactions |

Use table-driven Go tests for calculations and parsing. Fuzz tests are a good fit for the money and CSV parsers. Test constraints, locking and database transactions against a real PostgreSQL database, not mocks.

## Build order

Each slice should include everything needed to use it, from the database to the UI. See the [Phase 1 plan](phase-1-plan.md) for the tasks and checks:

1. **First import:** create an account, preview and save one synthetic CSV format, then list its transactions. Include the Next.js proxy, local security checks, source records, safe money and date handling, and repeated-file detection. Don't allow different files with overlapping dates yet. Lock the account while checking and saving, so simultaneous imports can't get around these checks.
2. **Categories:** add the default categories, creating categories, the payment types page, overrides for single transactions, rules that suggest categories for the user to accept, and explanations. This comes before real data, so categories are ready for the first real import.
3. **Overlapping imports and first real bank:** add deduplication, review of possible duplicates and coverage, including protection for simultaneous imports. Then add the first real bank profile. Don't import real statements until the duplicate checks and profile are finished, storage and backups are encrypted, and restoring a backup has been tested.
4. **Transfers:** add suggestions, confirmation and one-sided transfers between imported accounts, and credit card payments.
5. **Dashboard:** add monthly figures, including the savings breakdown, plus category totals, links to transactions and data warnings.
6. **Finish Phase 1:** add any other bank profiles, reprocessing and final checks. Reprocessing is a local command that previews changes before saving them.

Test every bank profile with synthetic files that match its format. Check totals against real statements locally, without adding real data to the repo. Agree the first real bank's format before starting slice 3, as it affects deduplication.

**Phase 1 is complete when** the chosen accounts can be imported from overlapping CSV files without known missing or duplicate transactions, corrections are kept when data is reprocessed, and every dashboard total matches its transactions and clearly shows when data is incomplete or needs review.

## Open questions

When a question is answered, update the relevant section and remove it from this table. Add a [decision note](decisions/README.md) if the choice would be costly to reverse. Keep the remaining question numbers unchanged so links to them still work.

| # | Question | Current proposal | Decide before |
| --- | --- | --- | --- |
| 1 | Which banks, account types and CSV formats come first? | Start with a synthetic format. The developer will choose the first real one. | Slice 3 |
| 3 | Should monthly reports use the transaction date or posting date? | Use the transaction date if every account's export provides it. Otherwise, choose a consistent rule once the formats are known. | Slice 3 |
| 5 | Does the fingerprint method suit the chosen banks? Do their exports include reliable IDs, pending transactions or changing descriptions? | Use the method above, but check it against the real formats | Slice 3 |
| 7 | How many days apart can transfer matches be? How should card payments be handled when card history is missing or partial? | For transfers between imported accounts, allow up to 3 days and confirm every match. Use the card rules above. | Slice 4 |
| 8 | Which imported accounts should reports include? | Include all imported current and credit card accounts. Money moved to savings accounts that aren't imported is in the savings categories. | Slice 5 |

## Later phases

Don't design these in detail yet. Phase 1 only needs to avoid making them harder:

- **Financial intelligence:** recurring payment detection and forecasts need stable transaction IDs, reliable dates, confirmed transfers and known data gaps. Forecasts also need account balances. Phase 1 doesn't calculate balances because statement rows don't always include a reliable starting balance.
- **Savings in forecasts (Phase 2):** the user will enter each savings account's balance and interest rate. These requirements prevent transfers or interest from being counted twice:
  - Save each balance with its date and keep earlier balances. Treat it as the balance at the end of that day, and make clear that it should already include any interest paid by then.
  - Estimate the current balance from the latest entered balance, plus later deposits and interest, minus later withdrawals. Don't add transfers dated on or before the balance date again. Ask the user to review transfers close to that date, as money might leave one account and reach the other on different days.
  - When the user enters a newer balance, use it as the new starting point and stop adding earlier estimated interest. Don't assume any difference from the estimate is interest, income or spending.
  - Save each interest rate with its start date, type (such as AER or gross) and any known end date. Store rates as exact decimals, not floats. Decide the calculation rules, including compounding and tax, in Phase 2.
  - Show estimated interest separately from deposits. Show future balances as estimates, as rates and deposits can change.
- **LLM interface:** it can use the same backend calculations as the dashboard. It must not work out financial figures itself.
- **Open Banking:** source records aren't tied to CSV. Matching across sources, pending transactions, deletions, consent and sync will be designed in Phase 4.
