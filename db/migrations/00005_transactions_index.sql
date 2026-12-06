-- +goose Up

-- For ListTransactions, filtered by account and sorted by date and ID, newest
-- first. PostgreSQL can read the index backwards, so it doesn't need DESC.
-- Listing every account sorts without an index, which is fine at personal
-- scale.
CREATE INDEX transactions_account_date ON transactions (account_id, date, id);
