---
name: add-migration
description: Add or change database tables, columns, constraints, indexes or permissions with a Goose migration, and the sqlc queries and tests that go with it. Use whenever a change needs a new migration or a new query in db/queries.
---

# Add a migration

Use this for any schema change. The development database must keep working with migrations that have already been applied, and `finance_app` must only get the permissions it needs.

## Before writing SQL

- Read the data model and the relevant parts of [docs/design.md](../../../docs/design.md), and check [docs/decisions/](../../../docs/decisions/README.md) for related decisions, such as how money is stored.
- Look at the latest files in `db/migrations/`. **Never change a migration that has been applied**, even on a feature branch, because the developer's database already has it. Add a new one instead.

## Write the migration

Create `db/migrations/NNNNN_short_name.sql`, numbered one after the latest file and starting with `-- +goose Up`. There are no `Down` sections, because rollbacks could delete data.

Follow the style of [00003_imports.sql](../../../db/migrations/00003_imports.sql):

- Use `bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY` for IDs, and `bigint` foreign keys with `REFERENCES`.
- **Name every constraint**, as `table_column_rule`, for example `imports_row_count_valid`. `postgres.ErrorAttr` logs constraint names instead of error messages, so names are how failures are found.
- Store money as `bigint` pence, with a `currency` column checked to be `GBP`. Store statement dates as `date`, times as `timestamptz` and text as `text` with `CHECK` limits.
- Add `NOT NULL` unless a value really can be missing, and say why in a comment.
- Only add an index for a query that exists or is being written in the same change. Say which query it's for.
- Add short comments explaining anything that isn't obvious, such as which checkpoint adds a later permission.

## Permissions

PostgreSQL's default public access is removed, so `finance_app` can only use what each migration grants.

- Grant only what the app needs now, for example `GRANT SELECT, INSERT ON source_records TO finance_app;`. Identity columns don't need a sequence grant.
- Don't grant `UPDATE`, `DELETE` or `TRUNCATE` until a feature needs them. If you only need a row lock, use `pg_advisory_xact_lock`, as `SELECT ... FOR UPDATE` needs `UPDATE` permission.
- Never grant anything to `PUBLIC`, and never make `finance_app` own objects.

## Queries and generated code

1. Add queries to the right file in `db/queries/`, using `sqlc.arg(name)` where it makes the generated names clearer.
2. Regenerate the code. Never edit `internal/postgres/db/` by hand.

   ```powershell
   docker run --rm -v "${PWD}:/src" -w /src sqlc/sqlc:1.31.1 generate
   ```

3. Apply it to the development database with `go run ./cmd/migrate up`, then check with `go run ./cmd/migrate status`. Only use the development database, never the real-data one.

## Tests

Database tests need the test server: `docker compose -f compose.test.yaml up -d --wait`.

- Run application queries as `postgrestest.New(t).App`, so a missing grant fails the test. Use `.Migrator` only to set up data the app can't create.
- **Constraints:** for each `CHECK` and unique constraint, test that a bad value fails with that constraint name. See `TestDatabaseRejectsInvalidAccounts` in [internal/ledger/accounts_test.go](../../../internal/ledger/accounts_test.go).
- **Permissions:** test that the app can't run any statement it wasn't granted, such as `UPDATE`, `DELETE` and `TRUNCATE`. Expect SQLSTATE `42501`. See `TestAppCantChangeAccounts` in the same file.
- Convert dates with `postgres.ToDate` and `postgres.FromDate`, and add money with `money.Add`.
- Use only synthetic data.

## Finish

- Run `.\scripts\check.ps1 -Backend`. It checks the formatting, the generated sqlc code and the tests.
- Update the data model in the design if it changed. Add new PostgreSQL concepts with a useful MySQL comparison to [docs/rails-to-go.md](../../../docs/rails-to-go.md).
