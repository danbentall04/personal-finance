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
