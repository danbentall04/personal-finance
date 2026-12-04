-- name: FindImportByHash :one
SELECT id, first_date, last_date, created_at
FROM imports
WHERE account_id = $1 AND file_hash = $2;

-- Dates are inclusive, so imports that share a first or last date overlap.
-- name: FindOverlappingImport :one
SELECT id, first_date, last_date, created_at
FROM imports
WHERE account_id = sqlc.arg(account_id)
  AND first_date <= sqlc.arg(last_date)
  AND last_date >= sqlc.arg(first_date)
ORDER BY first_date, id
LIMIT 1;

-- name: GetImport :one
SELECT id, account_id, profile, profile_version, file_hash, header, first_date, last_date, row_count, created_at
FROM imports
WHERE id = $1;

-- Newest first. A null account_id lists imports for every account. There are
-- only a few dozen imports, so the list isn't paginated.
-- name: ListImports :many
SELECT id, account_id, profile, profile_version, file_hash, header, first_date, last_date, row_count, created_at
FROM imports
WHERE sqlc.narg(account_id)::bigint IS NULL OR account_id = sqlc.narg(account_id)
ORDER BY created_at DESC, id DESC;

-- Waits until no other transaction holds the account's lock. It's released
-- when the transaction ends. It's the only advisory lock in the app, so the
-- account ID is the key.
-- name: LockAccount :exec
SELECT pg_advisory_xact_lock(sqlc.arg(account_id)::bigint);

-- name: CreateImport :one
INSERT INTO imports (account_id, profile, profile_version, file_hash, header, first_date, last_date, row_count)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
RETURNING id, created_at;

-- Saves one row: its source record, its transaction and the link between
-- them. COPY would be faster, but it can't return the IDs the link needs.
-- name: InsertImportRow :batchexec
WITH source AS (
    INSERT INTO source_records (import_id, line, cells)
    VALUES (sqlc.arg(import_id), sqlc.arg(line), sqlc.arg(cells))
    RETURNING id
), txn AS (
    INSERT INTO transactions (account_id, date, description, amount_pence)
    VALUES (sqlc.arg(account_id), sqlc.arg(date), sqlc.arg(description), sqlc.arg(amount_pence))
    RETURNING id
)
INSERT INTO transaction_sources (transaction_id, source_record_id)
SELECT txn.id, source.id
FROM txn, source;
