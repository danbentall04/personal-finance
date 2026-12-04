-- +goose Up

CREATE TABLE accounts (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    -- Names are trimmed before saving. Length is counted in characters, which
    -- matches the Go validation.
    name text NOT NULL
        CONSTRAINT accounts_name_valid CHECK (name = btrim(name) AND char_length(name) BETWEEN 1 AND 100),
    -- Manual savings accounts are added in slice 4.
    type text NOT NULL
        CONSTRAINT accounts_type_valid CHECK (type IN ('current', 'credit_card')),
    -- Phase 1 only supports GBP. See decision 0002.
    currency text NOT NULL DEFAULT 'GBP'
        CONSTRAINT accounts_currency_valid CHECK (currency = 'GBP'),
    created_at timestamptz NOT NULL DEFAULT now()
);

-- Updating accounts is added in slice 4. Identity columns don't need a
-- separate permission for their sequence.
GRANT SELECT, INSERT ON accounts TO finance_app;
