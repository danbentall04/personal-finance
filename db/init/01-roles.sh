#!/bin/sh
# Creates the database roles. Docker only runs this when the data directory is
# empty, so changing a password in .env later won't change the role's password.
set -eu

psql -v ON_ERROR_STOP=1 --username "$POSTGRES_USER" --dbname "$POSTGRES_DB" \
	-v db="$POSTGRES_DB" \
	-v migrator_password="$FINANCE_MIGRATOR_PASSWORD" \
	-v app_password="$FINANCE_APP_PASSWORD" <<'SQL'
CREATE ROLE finance_migrator LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE PASSWORD :'migrator_password';
CREATE ROLE finance_app LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE PASSWORD :'app_password';
ALTER DATABASE :"db" OWNER TO finance_migrator;
SQL
