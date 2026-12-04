-- name: CreateAccount :one
INSERT INTO accounts (name, type)
VALUES ($1, $2)
RETURNING id, name, type, currency, created_at;

-- name: GetAccount :one
SELECT id, name, type, currency, created_at
FROM accounts
WHERE id = $1;

-- name: ListAccounts :many
SELECT id, name, type, currency, created_at
FROM accounts
ORDER BY lower(name), id;
