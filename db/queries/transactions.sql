-- Newest first, sorted by date and then ID, so transactions on the same date
-- keep a fixed order. Each filter is optional: a null value doesn't filter.
-- The next page starts after the last row of the previous one, using a row
-- comparison, so imports added between requests don't shift the pages.
-- name: ListTransactions :many
SELECT t.id, t.account_id, t.date, t.description, t.amount_pence, t.currency
FROM transactions t
WHERE (sqlc.narg(account_id)::bigint IS NULL OR t.account_id = sqlc.narg(account_id))
  AND (sqlc.narg(import_id)::bigint IS NULL OR EXISTS (
        SELECT 1
        FROM transaction_sources ts
        JOIN source_records sr ON sr.id = ts.source_record_id
        WHERE ts.transaction_id = t.id AND sr.import_id = sqlc.narg(import_id)
      ))
  AND (sqlc.narg(before_date)::date IS NULL
       OR (t.date, t.id) < (sqlc.narg(before_date)::date, sqlc.narg(before_id)::bigint))
ORDER BY t.date DESC, t.id DESC
LIMIT sqlc.arg(row_limit);

-- name: GetTransaction :one
SELECT id, account_id, date, description, amount_pence, currency
FROM transactions
WHERE id = $1;

-- The source records a transaction came from, oldest import first.
-- name: ListTransactionSources :many
SELECT sr.import_id, sr.line, sr.cells, i.header, i.created_at AS imported_at
FROM transaction_sources ts
JOIN source_records sr ON sr.id = ts.source_record_id
JOIN imports i ON i.id = sr.import_id
WHERE ts.transaction_id = $1
ORDER BY i.created_at, sr.id;
