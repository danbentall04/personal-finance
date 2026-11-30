-- +goose Up

-- Remove PostgreSQL's default access, so finance_app only gets permissions that
-- are granted explicitly. Each later migration must grant the access it needs.
-- The database name is looked up because each test uses a different one.
-- +goose StatementBegin
DO $$
BEGIN
    EXECUTE format('REVOKE ALL ON DATABASE %I FROM PUBLIC', current_database());
    EXECUTE format('GRANT CONNECT ON DATABASE %I TO finance_app', current_database());
END
$$;
-- +goose StatementEnd

REVOKE ALL ON SCHEMA public FROM PUBLIC;
GRANT USAGE ON SCHEMA public TO finance_app;
