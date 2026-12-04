-- +goose Up

-- One saved statement file. Rows are added in 1.5, when saving is built. In
-- 1.4, the preview only reads this table to find repeated and overlapping
-- files.
CREATE TABLE imports (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    account_id bigint NOT NULL REFERENCES accounts (id),
    profile text NOT NULL
        CONSTRAINT imports_profile_valid CHECK (profile <> ''),
    profile_version integer NOT NULL
        CONSTRAINT imports_profile_version_valid CHECK (profile_version > 0),
    -- SHA-256 of the file's exact bytes. It identifies the file without
    -- storing it. See decision 0003.
    file_hash bytea NOT NULL
        CONSTRAINT imports_file_hash_valid CHECK (octet_length(file_hash) = 32),
    -- The stored column headings, without excluded columns.
    header text[] NOT NULL,
    first_date date NOT NULL,
    last_date date NOT NULL,
    row_count integer NOT NULL
        CONSTRAINT imports_row_count_valid CHECK (row_count BETWEEN 1 AND 10000),
    created_at timestamptz NOT NULL DEFAULT now(),

    CONSTRAINT imports_dates_ordered CHECK (first_date <= last_date),
    CONSTRAINT imports_file_unique UNIQUE (account_id, file_hash)
);

-- Finds imports with overlapping dates for an account.
CREATE INDEX imports_account_dates ON imports (account_id, first_date, last_date);

-- 1.5 adds INSERT when saving is built.
GRANT SELECT ON imports TO finance_app;
