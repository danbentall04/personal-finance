# 0003: Store parsed CSV rows, not original files

- **Status:** Accepted
- **Date:** 2026-11-30

## Context

Keeping source data makes it possible to trace transactions and process them again. However, bank exports are sensitive and can include details the app doesn't need, such as account numbers.

## Decision

- For each saved CSV import, store the headers, parsed cell values, row numbers and file hash.
- Keep cell values exactly as parsed, except for columns the bank profile excludes as unnecessary.
- Don't store the original file. Delete any temporary copies after each request.

## Alternatives

- **Store the original file:** this would allow the whole file to be parsed again, but would store more sensitive data that needs to be protected and backed up.
- **Store only normalised transactions:** this would store less data, but the original values couldn't be checked or processed again.

## Consequences

- Dates, amounts, descriptions and categories can be worked out again from the saved rows.
- Some parsing errors can't be fixed using the saved rows, such as using the wrong text encoding or delimiter, or excluding a column by mistake. The user needs the original file to fix these, so exports should be kept somewhere secure outside the repo.
- The hash can identify the same file, but can't be used to recover it.
- Saved rows still contain sensitive financial data and need the same protection as transactions.
- Reconsider this if parsing errors often require the original files. Files that weren't kept can't be recovered later.
