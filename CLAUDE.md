# Personal Finance

A personal financial forecasting and decision engine, not a Mint/Monzo/YNAB clone. The question it exists to answer:

> "Given my current finances and spending behaviour, where will I be financially in the future and what decisions could improve that?"

Single-user and UK-focused. This is a learning project with real utility, not a commercial fintech product, but it holds real financial data, so treat its security as production-grade.

## Status

**Slice 1 (first import) is in progress.** Checkpoints 1.1 (project foundations) to 1.5 (confirm and save) are finished and merged. Checkpoint 1.6 (transactions) is on the `phase-1/transactions` branch, waiting to be merged. Checkpoint 1.7 (finish the slice) is built on `phase-1/finish-slice-1`, which is stacked on 1.6, and needs its pull request and CI. The plan now has categories as slice 2, before real data. See the [Phase 1 plan](docs/phase-1-plan.md). Keep this section and the commands below up to date.

## Commands

Run these in PowerShell from the repo root, or from `web/` for frontend commands. See [README.md](README.md) for first-time setup.

| Task | Command |
| --- | --- |
| Start the development database | `docker compose up -d --wait` |
| Run or check migrations | `go run ./cmd/migrate up` or `go run ./cmd/migrate status` |
| Start the API | `go run ./cmd/api` |
| Start the frontend (from `web/`) | `npm.cmd run dev`, or `npm.cmd run build` then `npm.cmd start` |
| Start the test database server (needed for tests) | `docker compose -f compose.test.yaml up -d --wait` |
| Run all the CI checks locally (except the race detector and browser test) | `.\scripts\check.ps1`, or add `-Backend` or `-Frontend` |
| Run the browser test (from `web/`, needs the development database) | `npm.cmd run test:e2e` |
| Run all Go tests | `go test ./...` |
| Run one Go test | `go test ./internal/httpapi -run TestOriginCheck` |
| Fuzz a parser | `go test ./internal/bankcsv -run '^$' -fuzz '^FuzzParse$' -fuzztime 60s` (also `FuzzParseDecimal` in `internal/money`) |
| Check Go code | `gofmt -l .`, `go vet ./...`, `go mod tidy -diff` and `go tool govulncheck ./...` |
| Check the frontend (from `web/`) | `npm.cmd test`, `npm.cmd run lint`, `npm.cmd run typecheck` and `npm.cmd run build` |
| Update sqlc code | `docker run --rm -v "${PWD}:/src" -w /src sqlc/sqlc:1.31.1 generate` (use `diff` to only check it) |

- Use the repo's skills: `checkpoint` to start or finish a plan checkpoint, and `add-migration` for any schema change or new sqlc query.
- **Never run `docker compose down -v` without the developer's approval.** It deletes the development database.
- Don't edit `internal/postgres/db/`, as sqlc generates it. Don't change migrations that have been applied. Add a new one instead.
- Each migration must give `finance_app` only the permissions it needs. Test application queries using `postgrestest.New(t).App`, so missing permissions cause the test to fail.
- Log database errors using `postgres.ErrorAttr`, never directly. Return API errors using `writeError`.
- `GET` and `HEAD` handlers must never change data, as they skip the `Origin` check.
- Use `money.Pence` for amounts and `money.Add` to add them, never plain `+`. Use `civil.Date` for statement dates, not `time.Time`. Convert dates for the database with `postgres.ToDate` and `postgres.FromDate`.
- Don't change global settings such as `time.Local` in tests that use database pools or other background goroutines, as the race detector will fail in CI.
- Errors and `bankcsv.Problem` reasons must never include values from imported files.
- Only put synthetic CSV files in `testdata/`. Create fixtures with exact bytes, for example with `printf`, as tests depend on their line endings and BOM.
- If fuzzing finds a failure, Go saves the input in `testdata/fuzz/`. Fix the bug, then commit that file so the test keeps checking it.
- Use `127.0.0.1`, not `localhost`.
- When starting servers for testing, stop only their own process IDs. Never stop processes by name, such as `node.exe`, as that can stop Claude Code and the developer's other programs.

### Frontend

- **Before writing Next.js code, read [web/AGENTS.md](web/AGENTS.md) and the relevant guide in `web/node_modules/next/dist/docs/`.** This Next.js version differs from older versions, such as Middleware being renamed to `proxy.ts`.
- Next.js only displays data and forwards requests. Calculations, validation and database access belong in Go.
- The browser must only call `/api/...` on Next.js, never Go directly. Server Components call Go using [`api-server.ts`](web/src/lib/api-server.ts), which must not be imported by browser code.
- Never use `"use cache"` or other Next.js caching for financial data. Load live data inside `<Suspense>`.
- `proxy.ts` must not run for `/api/...`. Next.js would store request bodies in memory and silently cut off large uploads. The API Route Handler does the same checks itself.
- Next.js keeps earlier pages in the document, hidden, so element IDs must be unique across all pages, not just one. In Playwright tests, find elements by role, which skips hidden elements, rather than by label or text.
- Check data from the API before using it, as [`accounts.ts`](web/src/lib/accounts.ts) does. Treat API IDs and amounts as strings, never JavaScript numbers.
- Put request checks and other logic in `web/src/lib/` as plain TypeScript, so `node:test` can test it without Next.js. Import other `lib/` files with their `.ts` extension.
- Before adding a frontend package, check whether it's really needed. Avoid versions released in the last few days.

## Documentation

Read these when they're relevant, not at the start of every session:

- [docs/brief.md](docs/brief.md): the full product vision, with feature details and examples. Read it when planning a feature or phase.
- [docs/design.md](docs/design.md): the current design, build order and open questions. Read the relevant sections before planning or building a feature, and before changing imports, the data model, categorisation, transfers, reporting or the API.
- [docs/phase-1-plan.md](docs/phase-1-plan.md): Phase 1 tasks, checkpoints and "done when" checks. Read the current slice before working on it. Only tick off tasks once they're finished and checked, and don't start the next slice without the developer's agreement.
- [docs/rails-to-go.md](docs/rails-to-go.md): a learning guide comparing this project's Go and PostgreSQL code with Rails and MySQL. When a change adds a concept with a useful Rails or MySQL equivalent, add it to the guide or update its label. Use repo links and only include accurate comparisons.
- [docs/decisions/](docs/decisions/README.md): the reasons behind important decisions. Check these before changing a major design choice, and follow the README when adding one.

**Proposals in the design aren't final.** Before building a slice, confirm its proposals and open questions with the developer. If a change affects the design, update `docs/design.md` as part of the same change.

If documents conflict, accepted decisions take priority over the design, and the design takes priority over the brief. None of them override the rules in this file. Point out any conflict and ask the developer before continuing.

## Working with the developer

- They are an experienced developer, strongest in Rails and MySQL, with some JavaScript, Python and Terraform. Don't explain general programming concepts.
- **The main learning goal is Go**, followed by PostgreSQL, TypeScript/React and infrastructure. Write idiomatic Go and briefly explain non-obvious Go idioms and trade-offs. Rails or MySQL comparisons are useful where they clarify a difference.
- Don't carry Rails patterns into Go: no heavyweight frameworks, ORMs or hidden magic.
- Work in small vertical slices. Don't build ahead of the current phase or add speculative abstractions.

## Stack

| Area | Choice |
| --- | --- |
| Backend | Go, using the standard library where practical: `net/http`, `context`, `encoding/json`, `log/slog` |
| Routing | `net/http`; Chi only if needed |
| Database | PostgreSQL, with pgx and sqlc (`database/sql` where it fits) |
| Frontend | TypeScript, Next.js, React |
| Infrastructure | Docker, GitHub Actions, Terraform where it adds value, Cloudflare, a cheap VPS (Hetzner is a candidate) |

- Hosting should initially cost about £0–£10/month. Don't propose complex AWS or other cloud architectures.
- The companion nutrition project uses a different backend stack (Python). It may eventually share a VPS with this one, but keep the projects independently deployable and don't share application code initially.

## Architecture

Build a **modular monolith** with separate API, domain logic and integration layers on top of PostgreSQL. Only split out a service for a concrete reason.

### Core rules

1. **Deterministic code produces the numbers.** Data flows from database → calculation engine → structured result → LLM explanation. The LLM can query structured data and explain results, but must never calculate or invent financial figures. This includes forecasts, affordability checks and what-if simulations. Categorisation uses deterministic rules and history first. From Phase 3, an LLM can be a fallback for ambiguous merchants.
2. **Keep raw data separate from derived data.** Retain original imported bank data where appropriate, and derive normalised and analytical data from it so it can be reprocessed. For CSV imports, store the parsed rows and file hash, not the original file. Avoid storing unnecessary personal data.
3. **Make ingestion idempotent.** Importing the same data again must not create duplicates. Use external IDs and uniqueness constraints. CSV rows may have no external ID, and two identical-looking rows can both be genuine transactions, so deduplication must handle both cases.
4. **Represent uncertainty.** Forecasts use ranges, probabilities and scenarios (current trajectory, conservative, optimistic), not falsely precise single values.
5. **Never use floating point for stored or ledger amounts.** Store whole pence (`bigint` in PostgreSQL, `int64` in Go), always keep the currency with the amount, and return amounts from the API as strings. Phase 1 supports only GBP. Statistical models may use floats internally, with explicit conversion and rounding at the boundary.
6. **Treat external input as untrusted.** Validate uploaded files and API responses, and design integrations to handle failures and retries.

## Roadmap

1. **CSV first:** CSV bank statement import, transaction normalisation, PostgreSQL, categorisation, monthly spending, income, savings and a basic dashboard. Use synthetic data or CSV files, not Open Banking.
2. **Financial intelligence:** recurring payment detection, spending trends, savings goals, cash-flow forecasting, net worth and what-if simulations.
3. **LLM interface:** natural-language questions answered from structured results. The brief lists the OpenAI API, structured outputs and tool calling as learning goals.
4. **Open Banking:** OAuth/consent and re-consent, account discovery, transaction sync, webhooks where supported, deduplication and idempotent ingestion. Candidates are TrueLayer, Enable Banking, GoCardless Bank Account Data and Powens. Before choosing one, verify its current pricing, availability, onboarding and regulatory requirements. Never assume a free API includes production access to real bank accounts.

## Security and privacy

- **Never commit secrets or real financial data**, including statements, database dumps and screenshots. Keep secrets environment-specific, and use GitHub Secrets or an appropriate secret manager for deployment.
- **Use only synthetic data in tests, fixtures, examples and docs.** Put Go fixtures in `testdata/`. `.gitignore` allows CSV files there, so check that they're synthetic before committing. Don't anonymise real statements to create fixtures.
- `.gitignore` is only a safety net. Review staged files before every commit, and keep real statements outside the repository where possible.
- Never log credentials, tokens, full account details or raw transaction data. Add audit logging where appropriate.
- Don't send real financial data to an external service, including an LLM provider, without the developer's explicit approval. Send only the data needed.
- Any deployed environment needs HTTPS, strong authentication, secure sessions, rate limits on public endpoints, firewall rules and a PostgreSQL instance that isn't publicly accessible. Use least-privilege database users, protect OAuth tokens carefully and keep dependencies updated.
- Before relying on a deployment for real data, set up automated PostgreSQL backups: nightly `pg_dump` to encrypted object storage (Cloudflare R2 is a candidate). Test restores periodically; don't fully trust a backup that has never been restored.
