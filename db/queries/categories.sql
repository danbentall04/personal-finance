-- name: CreateCategory :one
INSERT INTO categories (name, kind)
VALUES ($1, $2)
RETURNING id, name, kind, created_at;

-- Grouped by kind, in the order income, spending, savings, then sorted by
-- name.
-- name: ListCategories :many
SELECT id, name, kind, created_at
FROM categories
ORDER BY array_position(ARRAY['income', 'spending', 'savings'], kind), lower(name), id;
