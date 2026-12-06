# personal-finance

A personal financial forecasting and decision engine. It uses bank transactions to learn about spending and cash flow, and isn't meant to be another Mint, Monzo or YNAB.

See the [brief](docs/brief.md), [design](docs/design.md) and [Phase 1 plan](docs/phase-1-plan.md) for more details.

**Only use synthetic data for now.** Don't import real bank data until the checks in slice 3B of the plan are finished.

## Set up

You need Go (the version in `go.mod` or newer), Node.js 26 or newer, and Docker Desktop, which must be running. Run all commands in PowerShell from the repo folder unless a step says otherwise.

1. Create `.env` with random passwords. This won't replace an existing file:

   ```powershell
   if (Test-Path .env) { Write-Warning ".env already exists, so it wasn't changed." } else { Get-Content .env.example | ForEach-Object { if ($_ -match '_PASSWORD=$') { $_ + [guid]::NewGuid().ToString('N') } else { $_ } } | Set-Content .env -Encoding ascii }
   ```

2. Start the database and run the migrations:

   ```powershell
   docker compose up -d --wait
   go run ./cmd/migrate up
   ```

3. Start the API. Press Ctrl+C to stop it:

   ```powershell
   go run ./cmd/api
   ```

4. In another terminal, install the frontend packages and start it:

   ```powershell
   cd web
   npm.cmd ci
   npm.cmd run dev
   ```

5. Open <http://127.0.0.1:3000>.

Use `127.0.0.1`, not `localhost`. The API and frontend both reject any other host. PowerShell can block `npm` itself, so these commands use `npm.cmd`.

The frontend's `npm` scripts turn off Next.js telemetry before running. To run a production build instead of the development server, use `npm.cmd run build`, then `npm.cmd start`.

## Development database

| Task | Command |
| --- | --- |
| Start | `docker compose up -d --wait` |
| Stop and keep the data | `docker compose down` |
| Show migration status | `go run ./cmd/migrate status` |
| Run new migrations | `go run ./cmd/migrate up` |

> [!WARNING]
> `docker compose down -v` **permanently deletes the development database**. Only use it while the database contains nothing but synthetic data.

Docker only runs `db/init/` when it creates the database volume. If you change a password in `.env` later, the database will still use the old one. Either change the password in PostgreSQL too or, if there's only synthetic data, delete the volume and set it up again.

There's no rollback command because it could delete data. To fix a migration that has already been applied, add a new one.

## Tests and checks

To run all the checks below in one go, run `.\scripts\check.ps1` from the repo root. Add `-Backend` or `-Frontend` to run only one part. It keeps going after a failure, then lists everything that failed. It starts the test database server if it isn't running.

### Backend

Tests use a separate, temporary database server on port 5433. It doesn't share any data with the development database. Each database test creates its own database and deletes it afterwards. If the server isn't running, these tests fail.

```powershell
docker compose -f compose.test.yaml up -d --wait
go test ./...
```

To stop the test server and delete its data, run `docker compose -f compose.test.yaml down`.

Before pushing, also run:

```powershell
gofmt -l .
go mod tidy -diff
go vet ./...
docker run --rm -v "${PWD}:/src" -w /src sqlc/sqlc:1.31.1 diff
go tool govulncheck ./...
```

`gofmt -l .` lists any files that need formatting, so it shouldn't show anything.

### Frontend

Run these from `web/`. The tests don't need the API or database:

```powershell
npm.cmd test
npm.cmd run lint
npm.cmd run typecheck
npm.cmd run build
```

### Browser test

One Playwright test goes through slice 1 in a real browser: it creates an account, then previews, confirms and views an import. It uses the development database, so set that up first, as described above. It starts its own API and frontend on ports 8180 and 3100, so it doesn't clash with servers you already have running. Each run adds a new synthetic account.

Install Chromium for Playwright once, then build the frontend and run the test from `web/`:

```powershell
npx.cmd playwright install chromium
npm.cmd run test:e2e
```

If it fails, `npx.cmd playwright show-trace` opens the trace listed in the output, with a screenshot of each step.

CI runs all these checks and tests on every push. It also uses Go's race detector, which needs extra C tools on Windows, and checks the frontend's packages for known vulnerabilities.

## Database changes

Add migrations to `db/migrations/` and queries to `db/queries/`. Each migration must give `finance_app` only the permissions it needs. Then update the generated Go code and commit it:

```powershell
docker run --rm -v "${PWD}:/src" -w /src sqlc/sqlc:1.31.1 generate
```

Don't edit the files in `internal/postgres/db/` yourself, as sqlc will replace them.
