# Rails to Go and PostgreSQL

A learning guide that compares this project's Go and PostgreSQL code with the Ruby on Rails and MySQL tools you already know. Where possible, it uses examples from this repo, so you can see how each one is used.

Labels show which parts are in the code:

- **Used:** used in the code now
- **1.x:** planned for that checkpoint in the [Phase 1 plan](phase-1-plan.md)
- **Later:** expected in a later slice or phase

Comparisons are approximate. Where the tools work differently, the notes explain how.

## The main differences

| Rails habit | What changes here |
| --- | --- |
| Rails decides where code goes and how it connects | Go has no framework. `main` creates everything and passes it where it's needed, so you can follow the flow by reading the code. |
| Active Record models handle data, validation and saving | Plain structs hold data. SQL is written in `.sql` files, and sqlc turns it into Go functions. |
| Exceptions are raised and rescued further up | Functions return errors, and you check them straight away. `if err != nil` is normal Go. |
| Methods are added at runtime | Go doesn't add methods at runtime. If an IDE can't find where something is defined, it's probably generated code. |
| Rails migrations are written in Ruby | Migrations are plain SQL, and PostgreSQL can run them inside a transaction. |
| MySQL often accepts values that are slightly wrong | PostgreSQL rejects invalid values and is case-sensitive by default. |

## Project structure

| Rails | This project | Notes |
| --- | --- | --- |
| `bin/rails server` | [`cmd/api/main.go`](../cmd/api/main.go) | **Used.** Each folder in `cmd/` builds a separate program. |
| `bin/rails db:migrate` | [`cmd/migrate/main.go`](../cmd/migrate/main.go) | **Used.** Only supports `up` and `status`. |
| `app/controllers` | [`internal/httpapi`](../internal/httpapi) | **Used.** Handles HTTP only. Business logic lives in other packages. |
| `app/models` | [`internal/ledger`](../internal/ledger/accounts.go), then `internal/imports` and others | **Used** from 1.2. These are organised by area, not by type of code. |
| `app/services`, `lib/` | Other packages in `internal/` | Go has no separate service layer. Each package has its own purpose. |
| `config/` | [`internal/config`](../internal/config/config.go) and `.env` | **Used.** Reads environment variables. |
| `db/migrate/` | [`db/migrations/`](../db/migrations) | **Used.** |
| `db/schema.rb` | No equivalent | sqlc reads the migrations to understand the schema. PostgreSQL can describe the current tables. |
| `spec/` or `test/` | `*_test.go` files next to the code | **Used.** Tests are in the same package. |
| `spec/fixtures/files` | `testdata/` folders | **Used.** Go's build tools skip folders called `testdata`. See [`internal/bankcsv/testdata/synthetic`](../internal/bankcsv/testdata/synthetic). Git never changes their line endings, because tests depend on their exact bytes. |
| `Gemfile` and `Gemfile.lock` | [`go.mod`](../go.mod) and `go.sum` | **Used.** `go.sum` contains checksums, not exact versions. Exact versions are in `go.mod`. |
| `config/database.yml` | `DATABASE_URL` in `.env` | **Used.** |

`internal/` is a Go rule, not just a naming convention: other Go projects can't import packages inside it.

## Ruby to Go

| Ruby | Go | Notes |
| --- | --- | --- |
| `class Account` | `type Account struct { ... }` | Structs only hold data. Methods are defined separately. |
| `def balance` | `func (a Account) Balance() int64` | `(a Account)` is the receiver, like `self`. A pointer receiver, `(a *Account)`, can change the struct. |
| `attr_reader`, `public`, `private` | Names starting with a capital letter are exported | `Addr` can be used from other packages, but `loopback` can't. See [`config.go`](../internal/config/config.go). |
| Duck typing | Interfaces | **Used.** Types don't declare which interfaces they implement. Any type with the right methods works, which Go checks when compiling. |
| `include SomeModule` | Embedding a type in a struct | **Used.** `statusRecorder` embeds `http.ResponseWriter` to get its methods. See [`middleware.go`](../internal/httpapi/middleware.go). |
| `raise` / `rescue` | Return an `error` and check it | **Used.** Go has `panic`, but it's only for bugs. The API recovers from panics so it can return a JSON error. |
| `rescue SomeError => e` | `errors.As(err, &target)` | **Used.** Checks the error and any errors wrapped inside it. See [`errors.go`](../internal/postgres/errors.go). |
| `raise Wrapper` with `cause` | `fmt.Errorf("save: %w", err)` | **Used.** `%w` wraps an error so `errors.Is` and `errors.As` can still find it. |
| `ensure` | `defer` | **Used.** Runs when the function returns, not when a block ends. |
| `nil` | `nil` and zero values | Unset strings are `""`, numbers are `0` and booleans are `false`, rather than `nil`. |
| Hash with symbol keys | Struct, or `map[string]T` | Use a struct when the fields are known, which also lets Go check them. |
| Blocks and lambdas | Function values and closures | **Used.** Middleware takes a handler and returns a new one. |
| `Thread.new` | `go fn()` | **Used.** Goroutines are much cheaper than threads. `main.go` runs the server in one. |
| `Queue` between threads | Channels | **Used.** `serveErr` in `main.go` passes the server's error back to `main`. |
| `BigDecimal("12.50")` | `money.ParseDecimal("12.50")` returns 1250 pence | **Used.** See [`money.go`](../internal/money/money.go) and [decision 0002](decisions/0002-store-money-as-whole-pence.md). `money.Add` checks for overflow, which plain `+` doesn't. |
| `CSV.parse(data, headers: true)` | `csv.NewReader` from `encoding/csv` | **Used.** Strict by default, like Ruby's `liberal_parsing: false`. `FieldPos` gives the line where a row starts. See [`parse.go`](../internal/bankcsv/parse.go). |
| `Digest::SHA256.hexdigest(data)` | `sha256.Sum256(data)`, then `hex.EncodeToString` | **Used.** `Sum256` returns a fixed-size `[32]byte` array, not a string. `[:]` turns it into a slice for functions that need one. See [`importer.go`](../internal/imports/importer.go). |
| `rescue` that collects `errors.full_messages` | A slice of `Problem` values | **Used.** `bankcsv.Parse` checks every row, then returns all problems together in an `*InvalidFileError`. |
| `Date.strptime(s, "%d/%m/%Y")` | `civil.Parse("02/01/2006", s)` | **Used.** Go has no date type without a time, so [`civil.Date`](../internal/civil/date.go) adds one. Go layouts show an example date, 2 January 2006, instead of codes like `%d`. |
| `Time.zone` | `time.Time` with a location | A `time.Time` always has a time zone, so midnight can become the previous day in another zone. Use `civil.Date` for statement dates. |

### Errors

Ruby raises an error and handles it somewhere further up:

```ruby
def health
  Database.check!
  render json: { status: "ok" }
rescue Database::Error => e
  Rails.logger.error(e.message)
  render json: { error: "unavailable" }, status: :service_unavailable
end
```

Go returns errors as values, and the caller deals with them straight away. This is a simplified version of [`api.go`](../internal/httpapi/api.go):

```go
if _, err := a.health.HealthCheck(ctx); err != nil {
	a.logger.ErrorContext(ctx, "health check failed", postgres.ErrorAttr(err))
	writeError(w, http.StatusServiceUnavailable, "database_unavailable", "The database is unavailable.")
	return
}
writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
```

This also shows a difference from Rails: logging `e.message` isn't safe here because database errors can include values from rows, such as transaction descriptions. `postgres.ErrorAttr` only logs the error code and constraint name.

## HTTP

| Rails | Go | Notes |
| --- | --- | --- |
| Puma | `http.Server` | **Used.** The server is built into Go's standard library. |
| `config/routes.rb` | `mux.HandleFunc("GET /api/health", ...)` | **Used.** The method and path are in one pattern. |
| `params[:id]` | `r.PathValue("id")` | **Used.** Comes from patterns like `GET /api/imports/{id}`. It's always a string, so `getImport` in [`imports.go`](../internal/httpapi/imports.go) parses and checks it. |
| Query string `params` | `r.URL.Query().Get("account_id")` | **Used.** Returns `""` when the parameter is missing. See `listImports` in [`imports.go`](../internal/httpapi/imports.go). |
| `params[:file]` (`ActionDispatch::Http::UploadedFile`) | `r.MultipartReader()` | **Used.** Rails saves uploads to a temporary file. `readUpload` in [`imports.go`](../internal/httpapi/imports.go) reads each part as it arrives, with its own size limit, so nothing is written to disk. The uploaded file's name is never used. |
| JSON request `params` | `json.NewDecoder(r.Body).Decode(&req)` | **Used.** Decodes into a struct. There are no strong parameters, so the struct decides what's accepted. `readJSON` in [`respond.go`](../internal/httpapi/respond.go) also rejects unknown fields, which Go ignores by default. |
| `render json:` | `writeJSON` | **Used.** See [`respond.go`](../internal/httpapi/respond.go). |
| Controller action | A function that takes `w http.ResponseWriter` and `r *http.Request` | **Used.** |
| `before_action`, Rack middleware | A function that wraps a handler | **Used.** See `requireHost` and `requireOrigin`. |
| `rescue_from` | `writeError`, and `recoverPanics` for panics | **Used.** All errors use the same JSON format. |
| `config.hosts` | `requireHost` | **Used.** Both reject unexpected `Host` headers. |
| `protect_from_forgery` | `requireOrigin` | **Used.** Rails checks a CSRF token. This checks the `Origin` header, as the API has no sessions. |
| Rack::Timeout | `context.Context` with a timeout | **Used.** A request's context is cancelled when it times out or the client disconnects. Passing it on stops database queries too. |
| `Rails.logger` | `log/slog` | **Used.** Logs are structured data, not text with values inserted. |
| `filter_parameters` | Only logging known-safe values | **Used.** Request logs include the route pattern, but not the URL. |

### Middleware

Rails runs code before an action like this:

```ruby
before_action :check_origin

def check_origin
  head :forbidden unless request.origin == ALLOWED_ORIGIN
end
```

Go middleware is a function that receives the next handler and returns a new one. This is a simplified version of [`middleware.go`](../internal/httpapi/middleware.go):

```go
func requireOrigin(origin string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Origin") != origin {
			writeError(w, http.StatusForbidden, "invalid_origin", "This origin isn't allowed.")
			return // Like halting a before_action
		}
		next.ServeHTTP(w, r)
	})
}
```

The real version also allows `GET` and `HEAD`, and checks for multiple `Origin` headers. `protect` in [`api.go`](../internal/httpapi/api.go) wraps the handlers in order. The last wrapper added runs first.

## Database access

| Active Record | This project | Notes |
| --- | --- | --- |
| Active Record models | SQL in [`db/queries/`](../db/queries), with Go code generated by sqlc | **Used.** You write the SQL, and sqlc creates typed Go functions. |
| `Account.create!`, `Account.order(:name)` | `queries.CreateAccount(ctx, params)`, `queries.ListAccounts(ctx)` | **Used.** sqlc creates these methods from named queries in [`accounts.sql`](../db/queries/accounts.sql). |
| `find_by_sql` | Every query | sqlc checks the SQL against the schema when generating code. |
| Validations | Go code and database constraints | **Used.** `validate` in [`accounts.go`](../internal/ledger/accounts.go) returns a `ValidationError`, like `errors.add`. `CHECK` constraints in the migration enforce the same rules if the Go code is wrong. |
| `ActiveRecord::Base.transaction` | `tx, err := pool.Begin(ctx)`, `defer tx.Rollback(ctx)`, then `tx.Commit(ctx)` | **Used.** `Confirm` in [`importer.go`](../internal/imports/importer.go). Rails commits when the block ends and rolls back on an exception. Here, every early `return` rolls back through the `defer`, and `Rollback` does nothing after a successful `Commit`. `queries.WithTx(tx)` runs sqlc queries inside the transaction. |
| `account.lock!` or `with_lock` | `SELECT pg_advisory_xact_lock($1)` | **Used.** `LockAccount` in [`imports.sql`](../db/queries/imports.sql) stops simultaneous imports for one account. `lock!` runs `SELECT ... FOR UPDATE`, which PostgreSQL only allows with `UPDATE` permission, and `finance_app` doesn't have it. An advisory lock locks a number rather than a row, needs no permission, and is released when the transaction ends. |
| `insert_all` | sqlc's `:batchexec`, which sends a `pgx.Batch` | **Used.** `InsertImportRow` in [`imports.sql`](../db/queries/imports.sql). `insert_all` builds one multi-row `INSERT`. A batch sends many separate statements in one round trip, so each can return IDs to the next part of the same statement. Like `insert_all`, nothing runs per row in Ruby or Go, but database constraints still apply. |
| Kaminari's `.page(2).per(100)` | Keyset pagination with a cursor | **Used.** `ListTransactions` in [`transactions.go`](../internal/ledger/transactions.go). Kaminari uses `OFFSET`, so a new import between requests shifts every later page and can repeat or skip rows. Here each page starts after the last row of the previous one, using its date and ID, so new rows can't move the pages. There's no page count or Previous link. |
| `where(account_id: params[:account_id]) if params[:account_id]` | `sqlc.narg(account_id)::bigint IS NULL OR account_id = sqlc.narg(account_id)` | **Used.** sqlc can't build queries conditionally like Active Record scopes, so optional filters are written in SQL. `NULL` means "don't filter". See [`transactions.sql`](../db/queries/transactions.sql). |
| Connection pool | `pgxpool.Pool` | **Used.** See [`postgres.go`](../internal/postgres/postgres.go). |
| `has_many`, `includes` | `JOIN`s in SQL | There are no associations, so N+1 queries only happen if you write a query inside a loop. |
| Callbacks | Code you call directly | Saving data never runs hidden code. |
| `rails db:rollback` | No equivalent | Rollbacks could delete financial data, so fix mistakes with a new migration. |
| Transactional fixtures | A temporary database for each test | **Used.** See [`postgrestest.go`](../internal/postgres/postgrestest/postgrestest.go). Rollbacks can't test simultaneous imports or saved data. |

### Queries

Active Record writes the SQL for you:

```ruby
Account.order(Arel.sql("lower(name)"), :id)
```

With sqlc, you write SQL in [`db/queries/`](../db/queries), and a comment names the function and how many rows it returns. This is from [`accounts.sql`](../db/queries/accounts.sql):

```sql
-- name: ListAccounts :many
SELECT id, name, type, currency, created_at
FROM accounts
ORDER BY lower(name), id;
```

Then generate the Go code:

```powershell
docker run --rm -v "${PWD}:/src" -w /src sqlc/sqlc:1.31.1 generate
```

This creates `queries.ListAccounts(ctx)`, which returns `[]db.Account` and an error. If the SQL refers to a missing column, generation fails, so you find the mistake before running the app. [`accounts.sql.go`](../internal/postgres/db/accounts.sql.go) shows what sqlc generates.

`ledger.Account` has the same fields as the generated `db.Account`, so [`accounts.go`](../internal/ledger/accounts.go) converts between them with `Account(row)`. This keeps generated types out of the rest of the code without copying each field by hand.

### Migrations

A Rails migration:

```ruby
class CreateAccounts < ActiveRecord::Migration[8.0]
  def change
    create_table :accounts do |t|
      t.string :name, null: false
      t.timestamps
    end
  end
end
```

The Goose version uses plain SQL. This is a shorter version of [`00002_accounts.sql`](../db/migrations/00002_accounts.sql):

```sql
-- +goose Up
CREATE TABLE accounts (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    name text NOT NULL
        CONSTRAINT accounts_name_valid CHECK (name = btrim(name) AND char_length(name) BETWEEN 1 AND 100),
    type text NOT NULL
        CONSTRAINT accounts_type_valid CHECK (type IN ('current', 'credit_card')),
    created_at timestamptz NOT NULL DEFAULT now()
);

GRANT SELECT, INSERT ON accounts TO finance_app;
```

- Every table needs a `GRANT` for `finance_app`, or the app can't use it. Rails apps usually connect as a user who can do anything. Here, the app can't update or delete accounts yet.
- Naming constraints lets the app recognise them in errors, similar to a validation's attribute name. `postgres.ErrorAttr` logs the constraint name.
- `char_length` counts characters, while MySQL's `LENGTH` counts bytes. Go's `utf8.RuneCountInString` also counts characters, so both checks agree for names like `Café`.
- There's no `updated_at` unless we add it. PostgreSQL won't update it automatically, unlike MySQL's `ON UPDATE CURRENT_TIMESTAMP`.
- [`00001_permissions.sql`](../db/migrations/00001_permissions.sql) removes PostgreSQL's default access. That's why each table needs its own `GRANT`.

## MySQL to PostgreSQL

### Data types

| MySQL | PostgreSQL | Notes |
| --- | --- | --- |
| `INT AUTO_INCREMENT` | `bigint GENERATED ALWAYS AS IDENTITY` | **Used.** `ALWAYS` rejects IDs set by hand, unless the insert adds `OVERRIDING SYSTEM VALUE`. Avoid `serial`, the older approach. |
| `VARCHAR(255)` | `text` | Both perform the same in PostgreSQL. Use a `CHECK` constraint if you need a maximum length. |
| `DECIMAL(10,2)` | `numeric(10,2)` | This project uses `bigint` pence instead. |
| `TINYINT(1)` | `boolean` | |
| `DATETIME` / `TIMESTAMP` | `timestamptz` | **Used.** Stores a point in time, and shows it in the session's time zone. Avoid `timestamp` without a time zone. |
| `DATE` | `date` | **Used** in `imports`. [`postgres.ToDate`](../internal/postgres/dates.go) converts `civil.Date` values into and out of the database. |
| `ENUM(...)` | `text` with a `CHECK` constraint | **Used** for account types. Easier to change than PostgreSQL's `ENUM` types. |
| `JSON` | `jsonb` | Use `jsonb`, which stores data in a format that can be indexed. |
| No equivalent | Arrays, such as `text[]` | **Used.** `source_records.cells` stores each CSV row's cells in order, and `imports.header` the headings. pgx converts them to and from Go `[]string`. |
| `BINARY(32)` | `bytea` | **Used** for file hashes in [`00003_imports.sql`](../db/migrations/00003_imports.sql). A `CHECK` makes sure each one is 32 bytes. |

### SQL

| MySQL | PostgreSQL | Notes |
| --- | --- | --- |
| `` `table` `` | `"table"` | Usually you don't need quotes. Unquoted names are lowercase. |
| `INSERT ... ON DUPLICATE KEY UPDATE` | `INSERT ... ON CONFLICT (...) DO UPDATE` or `DO NOTHING` | You choose which constraint causes the conflict. |
| `LAST_INSERT_ID()` | `INSERT ... RETURNING id` | **Used.** `RETURNING` works with `INSERT`, `UPDATE` and `DELETE`. |
| `?` placeholders | `$1`, `$2` | **Used.** |
| `IFNULL` | `COALESCE` | `COALESCE` also works in MySQL. |
| `GROUP_CONCAT` | `string_agg` or `array_agg` | |
| Case-insensitive comparisons by default | Case-sensitive comparisons | `'Tesco' = 'TESCO'` is false. Use `lower()` or `ILIKE` if needed. This matters when matching merchant names. |
| `UNIQUE (name)`, which ignores case with the default collation | `CREATE UNIQUE INDEX ... ON categories (lower(name))` | **Used** in [`00006_categories.sql`](../db/migrations/00006_categories.sql). A plain `UNIQUE` in PostgreSQL would allow both `Groceries` and `groceries`. The index's name is reported as the constraint name, so [`categories.go`](../internal/categories/categories.go) can spot a duplicate. Like `validates :name, uniqueness: { case_sensitive: false }` in Rails, but the database enforces it, so two requests at once can't both succeed. |
| Silently changes invalid values without strict mode | Rejects invalid values | For example, PostgreSQL never stores `0000-00-00` as a date. |
| Most schema changes commit automatically | Schema changes can be inside a transaction | A failed migration doesn't leave half its changes applied. |
| Error numbers, such as `1062` | SQLSTATE codes, such as `23505` | **Used.** `23505` means a unique constraint failed. `ErrorAttr` logs these codes. |
| `(a, b) < (x, y)` | The same | **Used.** Compares the values in order, like `a < x OR (a = x AND b < y)`. The transaction list uses it for its cursor. MySQL supports it too, but older versions couldn't use an index for it. |
| `EXPLAIN` | `EXPLAIN ANALYZE` | `ANALYZE` actually runs the query. Wrap it in a transaction and roll back if it changes data. |
| `SELECT ... FOR UPDATE` | The same, but it needs `UPDATE` permission | Not used. See advisory locks below. |
| `GET_LOCK('name', timeout)` | `pg_advisory_xact_lock(key)` | **Used.** MySQL's lock lasts until it's released or the session ends. The `_xact_` version ends with the transaction, so it can't be left locked by mistake. The key is a `bigint`, not a name. |
| CTEs only for `SELECT` | `WITH a AS (INSERT ... RETURNING id) INSERT ...` | **Used.** PostgreSQL allows `INSERT` inside `WITH`, so one statement saves a source record, a transaction and the link between them. MySQL has no equivalent. See `InsertImportRow`. |

### Databases, schemas and users

| MySQL | PostgreSQL | Notes |
| --- | --- | --- |
| Database | Database, which contains schemas | A MySQL database is similar to a PostgreSQL schema. This project only uses the `public` schema. |
| `'user'@'host'` | Role | Roles can log in, hold permissions and belong to other roles. `pg_hba.conf` controls where they can connect from. |
| `GRANT ... ON db.*` | Separate grants for the database, schema and tables | **Used.** `finance_app` needs `CONNECT`, `USAGE` on the schema and access to each table. |
| `root` | `postgres` superuser | Only used to set up the server and tests. |
| `utf8mb4` | `UTF8` | PostgreSQL's UTF-8 supports all characters, including emoji. |

### Command-line tools

Open `psql` in the development database:

```powershell
docker compose exec postgres psql -U finance_migrator -d finance
```

This connects without a password because it runs inside the container. Once you've imported real data, be careful running queries that change it.

| MySQL | psql | Does |
| --- | --- | --- |
| `SHOW DATABASES;` | `\l` | Lists databases |
| `USE finance;` | `\c finance` | Connects to a database |
| `SHOW TABLES;` | `\dt` | Lists tables |
| `DESCRIBE accounts;` | `\d accounts` | Shows a table's columns, indexes and constraints |
| `SELECT user FROM mysql.user;` | `\du` | Lists roles |
| `SHOW GRANTS FOR ...;` | `\dp accounts` | Shows a table's permissions |
| `\G` at the end of a query | `\x` before a query | Shows each column on its own line |
| `exit` | `\q` | Quits |

Type `\?` to see all psql commands.

## Next.js and React

The frontend is in [`web/`](../web). It only displays data: Go calculates every figure.

| Rails | Next.js | Notes |
| --- | --- | --- |
| `config/routes.rb` | Folders in `web/src/app/` | **Used.** `app/accounts/page.tsx` handles `/accounts`. |
| `application.html.erb` | `layout.tsx` | **Used.** See [`layout.tsx`](../web/src/app/layout.tsx). |
| View rendered on the server | Server Component | **Used.** Components are server-rendered by default and can `await` data, like a controller and view together. |
| Stimulus controller | Client Component (`"use client"`) | **Used.** Runs in the browser. See [`create-account-form.tsx`](../web/src/app/accounts/create-account-form.tsx). |
| Turbo Frame with `loading: :lazy` | `<Suspense>` | **Used.** Shows a fallback, then replaces it with the data when it arrives. |
| `render json:` in a controller | Route Handler (`route.ts`) | **Used** only to forward requests to Go. See [`route.ts`](../web/src/app/api/%5B...path%5D/route.ts). |
| Rack middleware | `proxy.ts` | **Used.** Checks `Host` before every page request. See [`proxy.ts`](../web/src/proxy.ts). |
| `redirect_to` | `redirect()` | **Used** on the home page. |
| `params[:id]` in a view | `params` prop, such as `PageProps<"/imports/[id]">` | **Used.** It's a `Promise`, because the value is only known when the page is requested. Read it inside `<Suspense>`. See [`transactions/[id]/page.tsx`](../web/src/app/transactions/%5Bid%5D/page.tsx). |
| `params[:account_id]` from the query string | `searchParams` prop | **Used.** Also a `Promise`. A name given twice becomes an array, so [`readListQuery`](../web/src/lib/transactions.ts) ignores those. Build links with `URLSearchParams`, which encodes values, like `url_for`. |
| `form_with url:, method: :get` | A plain `<form action="/transactions">` | **Used.** The transaction filter works without browser JavaScript. See [`transactions/page.tsx`](../web/src/app/transactions/page.tsx). |
| ERB's `<%= %>` escaping | React's JSX escaping | **Used.** Text is escaped automatically. Never use `dangerouslySetInnerHTML` for imported data. |
| `Rails.cache` | `"use cache"` | **Not used.** Without it, nothing is cached, which is what we want for financial data. |
| `rails assets:precompile` | `npm run build` | Builds the whole app. Shows which pages are built ahead of time and which load data on each request. |

The browser never calls Go directly. Client Components call `/api/...` on Next.js, which forwards the request. Server Components call Go themselves, through [`api-server.ts`](../web/src/lib/api-server.ts). `import "server-only"` stops that file being included in browser code by mistake.

## Testing

| RSpec or Minitest | Go | Notes |
| --- | --- | --- |
| `describe` / `context` | `t.Run("name", ...)` | **Used.** Creates subtests. |
| Several `it` examples with different inputs | Table-driven tests | **Used.** See `TestLoadAPI` in [`config_test.go`](../internal/config/config_test.go). Each row is one case. |
| `let`, `before` | Plain helper functions | **Used.** `t.Helper()` makes failures point to the line in the test. |
| `after` | `t.Cleanup(fn)` | **Used.** Cleanup functions run in reverse order. |
| `expect(x).to eq(y)` | `if got != want { t.Errorf(...) }` | **Used.** Go doesn't need an assertion library. |
| Minitest for JavaScript | `node:test` and `node:assert` | **Used** for the frontend. Node runs the TypeScript test files directly. See [`api-proxy.test.ts`](../web/src/lib/api-proxy.test.ts). |
| Request specs | `httptest.NewRecorder()` and `httptest.NewRequest()` | **Used.** See [`api_test.go`](../internal/httpapi/api_test.go). These run without a real server. |
| FactoryBot | Plain helper functions | **Used.** `newAccountsAPI` in [`accounts_test.go`](../internal/httpapi/accounts_test.go) sets up an API with a real test database. |
| System tests with Capybara | Playwright | **Used.** [`first-import.spec.ts`](../web/e2e/first-import.spec.ts) drives Chromium through slice 1. Like Capybara, it waits for elements instead of sleeping. `getByRole` is like `click_button` or `select ... from:`, but it skips hidden elements, which matters because Next.js keeps earlier pages in the document, hidden. |
| `bundle exec rspec` | `go test ./...` | **Used.** `-run TestName` runs matching tests only. |
| `parallel_tests` | `t.Parallel()` | **Used.** Each database test uses its own database, so tests can run together. |
| No equivalent | Fuzz tests | **Used.** Go generates inputs to find crashes and broken rules. `go test` only runs the saved examples. Add `-fuzz FuzzParse -fuzztime 60s` to search for new problems. See `FuzzParse` in [`parse_test.go`](../internal/bankcsv/parse_test.go). |
| No equivalent | `go test -race` | **Used** in CI. Finds goroutines changing the same data without synchronisation. |
| `allow(obj).to receive(:save).and_raise(...)` | A function field set by the test | **Used.** `Importer.failAfter` in [`importer.go`](../internal/imports/importer.go) is nil in production. Tests in the same package set it to fail after each step and check nothing was saved. Go can't replace methods at runtime, so code only has hooks like this where it adds them. Tests in a separate `_test` package would need an `export_test.go` file to reach the field, but these tests are in the same package. |
| No equivalent | An external test package, such as `package ledger_test` | **Used.** [`transactions_test.go`](../internal/ledger/transactions_test.go) can only use exported names, like code in another package. It's needed there because the tests save data with `imports`, which imports `ledger`. A test inside `package ledger` importing it back would be an import cycle, which Go doesn't allow. |
| Threads in a spec | Goroutines and `sync.WaitGroup` | **Used.** `TestConfirmSameFileAtOnce` in [`confirm_test.go`](../internal/imports/confirm_test.go) runs confirmations at the same time. `wg.Go(fn)` starts a goroutine, and `wg.Wait()` waits for them all. |

## Tools

| Ruby | Go | Notes |
| --- | --- | --- |
| `bundle install` | `go mod download` | Usually not needed, because `go build` and `go test` download dependencies automatically. |
| `bundle add` | `go get module@version` | |
| `bundle exec tool` | `go tool govulncheck` | **Used.** `go.mod` fixes the tool's version. |
| `bundle audit` | `go tool govulncheck ./...` | **Used.** Focuses on vulnerabilities in code the project actually calls. |
| RuboCop formatting | `gofmt` | **Used.** There's one standard style, with no settings. |
| RuboCop checks | `go vet` | **Used.** Finds likely bugs, such as incorrect `Printf` arguments. |
| `rails console` | No equivalent | Use tests, `psql` or a small program in `cmd/`. |
| Deploying Ruby code and gems | `go build` | Builds one executable that includes its dependencies. |

## Common surprises

1. **Unused imports and variables don't compile.** Go reports them as errors.
2. **`defer` runs when the function returns.** A `defer` inside a loop only runs after the whole loop, not at the end of each iteration.
3. **A nil map can't be written to.** Create one with `make(map[string]int)`.
4. **When `main` returns, the program exits.** It doesn't wait for other goroutines to finish, so `main.go` waits for the server to shut down first.
5. **Interface values can be non-nil when their contents are nil.** If a function returns an `error`, return `nil` directly rather than a nil pointer of a specific error type.
6. **Pass `context.Context` as the first argument.** Using the request's context lets Go stop database work when the request is cancelled.
7. **PostgreSQL compares text case-sensitively.** MySQL's default settings don't.
8. **Use `$1` placeholders in PostgreSQL.** MySQL uses `?`.
9. **Without `ORDER BY`, PostgreSQL returns rows in any order.** MySQL often returns them in primary key order, so code can accidentally rely on that.

## Further reading

- [A Tour of Go](https://go.dev/tour/): an interactive introduction to the language
- [Effective Go](https://go.dev/doc/effective_go): how to write idiomatic Go
- [Go by Example](https://gobyexample.com/): short, practical examples
- [PostgreSQL documentation](https://www.postgresql.org/docs/18/): the version used here
- [sqlc documentation](https://docs.sqlc.dev/)
- [pgx documentation](https://pkg.go.dev/github.com/jackc/pgx/v5)

## Updating this guide

When a slice adds a Go or PostgreSQL concept that has a useful Rails or MySQL equivalent, add it here. Once that part is built, change its label to **Used** and link to the code.
