-- +goose Up

-- An income, spending or savings category. Transactions get a category from
-- the user's choices, added in 2.2 and 2.3. See the design's Categorisation
-- section.
CREATE TABLE categories (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    -- Names are trimmed before saving. Length is counted in characters, which
    -- matches the Go validation.
    name text NOT NULL
        CONSTRAINT categories_name_valid CHECK (name = btrim(name) AND char_length(name) BETWEEN 1 AND 50),
    -- Savings is its own kind, so money moved to savings isn't spending. See
    -- decision 0004.
    kind text NOT NULL
        CONSTRAINT categories_kind_valid CHECK (kind IN ('income', 'spending', 'savings')),
    created_at timestamptz NOT NULL DEFAULT now()
);

-- Names are unique ignoring case, so "Groceries" and "groceries" can't both
-- exist. A unique index on an expression works like a unique constraint, and
-- its name is reported as the constraint name when a duplicate is rejected.
CREATE UNIQUE INDEX categories_name_unique ON categories (lower(name));

INSERT INTO categories (name, kind) VALUES
    ('Income', 'income'),
    ('Bills', 'spending'),
    ('Groceries', 'spending'),
    ('Transport', 'spending'),
    ('Holiday', 'spending'),
    ('Eating out', 'spending'),
    ('Clothes', 'spending'),
    ('Savings', 'savings');

-- Renaming and deleting categories aren't in slice 2, so the app gets no
-- UPDATE or DELETE.
GRANT SELECT, INSERT ON categories TO finance_app;
