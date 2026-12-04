-- +goose Up

-- One parsed row from an imported file. It never changes after it's saved.
-- Excluded columns, such as account numbers, are removed before saving. See
-- decision 0003.
CREATE TABLE source_records (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    import_id bigint NOT NULL REFERENCES imports (id),
    -- The line where the row starts in the file.
    line integer NOT NULL
        CONSTRAINT source_records_line_valid CHECK (line > 0),
    -- Cell values exactly as parsed, in the same order as imports.header.
    cells text[] NOT NULL
        CONSTRAINT source_records_cells_valid CHECK (cardinality(cells) > 0),

    CONSTRAINT source_records_line_unique UNIQUE (import_id, line)
);

-- A normalised transaction. It has no import ID, because from slice 2 one
-- transaction can come from several overlapping files. It links to imports
-- through transaction_sources and source_records.
CREATE TABLE transactions (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    account_id bigint NOT NULL REFERENCES accounts (id),
    date date NOT NULL,
    -- The original description, with spaces trimmed from both ends.
    description text NOT NULL
        CONSTRAINT transactions_description_valid CHECK (description <> ''),
    -- Whole pence: negative for money out, positive for money in. See
    -- decision 0002.
    amount_pence bigint NOT NULL
        CONSTRAINT transactions_amount_valid CHECK (amount_pence <> 0),
    currency text NOT NULL DEFAULT 'GBP'
        CONSTRAINT transactions_currency_valid CHECK (currency = 'GBP'),
    created_at timestamptz NOT NULL DEFAULT now()
);

-- Links each transaction to the source records that contain it. In slice 1
-- each transaction has exactly one.
CREATE TABLE transaction_sources (
    transaction_id bigint NOT NULL REFERENCES transactions (id),
    source_record_id bigint NOT NULL REFERENCES source_records (id),

    PRIMARY KEY (transaction_id, source_record_id),
    -- A source record can only belong to one transaction.
    CONSTRAINT transaction_sources_source_unique UNIQUE (source_record_id)
);

-- The index for listing transactions is added in 1.6 with its query.

-- Saved rows never change, so the app gets no UPDATE or DELETE.
GRANT SELECT, INSERT ON source_records, transactions, transaction_sources TO finance_app;
GRANT INSERT ON imports TO finance_app;
