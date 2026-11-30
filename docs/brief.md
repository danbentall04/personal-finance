# Project Brief

The original product vision for this project. It explains what to build and why; [design.md](design.md) explains how.

This is copied from the combined "Personal Data & Optimisation Projects" brief. The nutrition-only sections (Project 1 and its roadmap) are left out, and heading levels are adjusted. The remaining text is unchanged, so shared sections still mention the companion nutrition project. Those parts don't apply here.

If this brief conflicts with an accepted [decision](decisions/README.md), follow the decision. Figures and transactions in this brief are illustrative examples.

## Context

I am an experienced software developer. My strongest existing skills are:

- Ruby on Rails
- MySQL
- Some JavaScript
- Some Python
- Some Terraform

I want to use two personal projects to both build genuinely useful software and deliberately expand my engineering skill set.

I **do not want to simply recreate existing products** such as WHOOP or a standard budgeting app. The goal is to build applications that use external data as inputs to provide higher-level analysis, prediction, personalisation and recommendations.

I also want to learn new languages and ecosystems rather than defaulting to Rails.

---

## Project 2: Personal Wealth / Budget / Spending Tracker

### Concept

Build a personal financial application that connects to bank transaction data and learns the user's spending and cash flow.

Do NOT simply recreate Mint/Monzo/YNAB.

The goal is a personal financial forecasting and decision engine.

The key question is:

> "Given my current finances and spending behaviour, where will I be financially in the future and what decisions could improve that?"

---

## Banking data

Investigate UK Open Banking APIs.

Potential providers include:

- TrueLayer
- GoCardless Bank Account Data
- Enable Banking
- Powens

However, provider availability, pricing and onboarding requirements change, so verify current terms before implementing.

For a personal prototype, start with:

1. Synthetic data or CSV bank statement import
2. Build the application
3. Add real Open Banking later

This avoids spending most of the project dealing with banking authentication before the application itself is useful.

Never assume that a "free API" supports free production access to real bank accounts.

---

## Transaction model

Normalise all bank transactions into a consistent schema.

Example:

```text
Transaction
- id
- account_id
- date
- amount
- currency
- merchant
- description
- category
- source
- external_id
- created_at
```

Support multiple accounts.

Potential accounts:

- Current account
- Savings
- Credit card
- ISA
- Investment account
- Pension
- Loans

---

## Automatic categorisation

Automatically categorise transactions.

Examples:

```text
TESCO STORES
→ Groceries

NETFLIX.COM
→ Subscription

TRAINLINE
→ Transport

DELIVEROO
→ Eating out / takeaway
```

Allow user corrections.

The system should learn from corrections.

Do not rely exclusively on an LLM for categorisation. Use deterministic rules/history where possible, with an LLM as a fallback for ambiguous merchants.

---

## Recurring payment detection

Detect:

- Rent
- Mortgage
- Subscriptions
- Insurance
- Phone
- Gym
- Utilities
- Regular transfers
- Salary

Show recurring monthly commitments.

Potential insight:

> "You have 14 recurring subscriptions. Three haven't had meaningful usage/spending activity recently."

---

## Spending analytics

Provide:

- Monthly spending
- Category breakdown
- Spending trends
- Comparison with historical averages
- Income vs expenditure
- Savings rate
- Discretionary vs fixed spending
- Recurring expenses
- Unusual spending

More useful than raw totals:

> "You've spent £137 more on eating out than your normal monthly average."

And:

> "You tend to spend significantly more on food delivery on weeks when you work from the office."

---

## Cash-flow forecasting

This is a major feature.

Predict future balances based on:

- Current balance
- Salary/income
- Recurring expenses
- Historical spending
- Upcoming known expenses
- Planned purchases
- Savings goals

Example:

```text
Income
- Fixed expenses
- Expected variable expenses
- Planned purchases
= Projected cash flow
```

Forecast multiple scenarios:

```text
Current trajectory
Conservative
Optimistic
```

Represent uncertainty rather than pretending the forecast is exact.

Example:

> "There is an estimated 80% probability that your December balance will be between £4,100 and £4,650."

---

## Savings goals

Allow goals such as:

- Emergency fund
- House deposit
- Holiday
- Car
- General savings

Example:

```text
Goal: £30,000
Current: £18,420
Current savings rate: £850/month
Estimated target: June 2027
```

Allow scenario simulations:

> Reduce spending by £100/month.

> Increase savings by £250/month.

> Add £200/month of income.

Then calculate how the goal date changes.

---

## "Can I afford this?"

This should be a major conversational feature.

Example:

> "Can I afford a £1,200 holiday in October?"

The system considers:

- Current balance
- Income
- Known expenses
- Historical discretionary spending
- Existing goals
- Future projected balance
- Minimum cash buffer

Then answer with reasoning:

> "Probably. If you book it now, you're projected to have £4,320 remaining in December instead of £5,410. You'll still remain above your £3,000 emergency-fund target."

This should be based on deterministic calculations with the LLM explaining the result.

---

## What-if simulations

Support questions such as:

- What if I buy a £30k car?
- What if I move house?
- What if I increase pension contributions?
- What if I take a £2k holiday?
- What if I save 20% of my salary?
- What if I reduce eating out by £100/month?

The financial engine should run simulations and return structured results.

---

## Net worth

Eventually track:

- Cash
- Savings
- Investments
- ISAs
- Pensions
- Property
- Credit cards
- Loans

Calculate:

```text
Assets - Liabilities = Net Worth
```

Show changes over time and explain what caused the changes.

---

## LLM interface

The user should eventually be able to ask:

> "How am I doing?"

> "Why was this month so expensive?"

> "Where am I wasting money?"

> "Can I afford this?"

> "When will I hit £25,000?"

> "What would happen if I saved another £200 a month?"

> "What changed compared with last year?"

The LLM should query structured financial data and explain the results.

It should NOT independently invent or calculate financial numbers.

---

## Project 2 recommended stack

Use this project to learn **Go**.

#### Backend

- Go
- Standard library where practical
- `net/http`
- `context`
- `encoding/json`
- `database/sql`
- `log/slog`
- Chi for routing if needed
- pgx for PostgreSQL
- sqlc for type-safe SQL

Avoid a Rails-like heavyweight framework. The goal is to learn Go itself.

This project should expose you to:

- HTTP APIs
- OAuth
- webhooks
- concurrency
- background workers
- retries
- idempotency
- external API failures
- scheduling

#### Database

PostgreSQL.

#### Frontend

- TypeScript
- Next.js
- React

---

## Shared frontend

Both applications can use the same frontend technologies:

```text
Next.js
React
TypeScript
```

Do not necessarily share application code initially. Keep the projects independently deployable.

---

## Infrastructure / Cloud

The projects are personal projects and should be inexpensive.

Target roughly:

**£0–£10/month initially**

A cheap VPS is preferred because it provides useful infrastructure learning.

Potential architecture:

```text
                         Internet
                             │
                             ▼
                         Cloudflare
                      DNS / TLS / WAF
                             │
                             ▼
                       Cheap VPS
                             │
          ┌──────────────────┼──────────────────┐
          ▼                  ▼                  ▼
   Nutrition API        Finance API         Nginx
          │                  │
          └──────────┬───────┘
                     ▼
                 PostgreSQL
                (not public)
```

Potential provider:

- Hetzner Cloud

Cloudflare can provide:

- DNS
- TLS
- CDN
- DDoS protection
- WAF/proxy functionality

Cloudflare Pages can be considered for frontend hosting.

Other possible platforms include Fly.io, AWS or other cloud providers, but do not over-engineer the initial deployment.

---

## Security requirements

These applications contain sensitive personal data.

The finance application contains financial transaction data.

The WHOOP application contains sensitive health/fitness information.

Treat both as if they were production applications.

Minimum requirements:

- HTTPS everywhere
- PostgreSQL not publicly accessible
- Strong authentication
- Secure session handling
- Secrets never committed to Git
- Environment-specific secrets
- Database backups
- Encrypted backups where possible
- Least-privilege database users
- Firewall rules
- Dependency updates
- Audit/logging where appropriate
- Avoid storing unnecessary personal data
- Clearly separate raw external data from derived data
- Validate external API input
- Rate-limit public endpoints
- Protect OAuth credentials/tokens carefully

Use GitHub Secrets or an appropriate secret-management solution for deployment.

---

## Backup strategy

PostgreSQL should have automated backups.

Initial approach:

```text
PostgreSQL
    ↓
Nightly pg_dump
    ↓
Encrypted object storage
```

Cloudflare R2 is one possible low-cost backup destination.

Test restoring backups periodically.

A backup that has never been restored should not be considered fully trustworthy.

---

## Deployment / DevOps learning

Use:

- Docker
- GitHub Actions
- Terraform
- Cloudflare
- Linux
- PostgreSQL
- CI/CD

Do not immediately build a complex AWS architecture.

The objective is to learn:

- Docker images
- container networking
- reverse proxies
- TLS
- Linux administration
- CI/CD
- database backups
- infrastructure as code
- monitoring
- deployment automation

Terraform should be used where it adds value rather than for every tiny local configuration.

---

## Suggested development order

## Wealth tracker

#### Phase 1 — CSV-first

Do NOT start with Open Banking.

Allow bank statement uploads.

Build:

- CSV import
- Transaction normalisation
- PostgreSQL
- Categorisation
- Monthly spending
- Income
- Savings
- Basic dashboard

#### Phase 2 — Financial intelligence

Add:

- Recurring transaction detection
- Spending trends
- Savings goals
- Cash-flow forecasting
- Net worth
- What-if simulations

#### Phase 3 — LLM

Add:

- "How am I doing?"
- "Why was this month expensive?"
- "Can I afford this?"
- "When will I reach my goal?"
- "Where are my biggest money leaks?"

#### Phase 4 — Open Banking

Investigate current UK providers and production requirements.

Potential providers:

- TrueLayer
- Enable Banking
- GoCardless Bank Account Data
- Powens

Verify current pricing, availability and regulatory requirements before committing to a provider.

Implement:

- OAuth/consent
- Account discovery
- Transaction synchronisation
- Refresh/re-consent
- Webhooks where supported
- Deduplication
- Idempotent ingestion

---

## General engineering principles

### 1. Prefer deterministic calculations over LLM calculations

For example:

```text
Database
    ↓
Financial/nutrition calculation engine
    ↓
Structured result
    ↓
LLM explanation
```

Never rely on an LLM to calculate critical financial/nutritional figures when deterministic code can do it.

### 2. Store raw data

Keep original WHOOP/bank data where appropriate.

Then derive normalised/analytical data from it.

This makes the system easier to debug and reprocess.

### 3. Make ingestion idempotent

External APIs may return the same data multiple times.

Use external IDs and appropriate uniqueness constraints.

### 4. Build for uncertainty

Both projects involve inherently uncertain measurements.

Examples:

- WHOOP calorie expenditure
- Estimated portion sizes
- Future spending
- Future weight
- Investment values

Represent confidence/ranges rather than false precision.

### 5. Don't over-engineer initially

Start with a modular monolith rather than microservices.

For example:

```text
                    Application
                         │
        ┌────────────────┼────────────────┐
        ▼                ▼                ▼
    API layer       Domain logic      Integrations
                         │
                         ▼
                    PostgreSQL
```

Only split services when there is a concrete reason.

---

## Desired learning outcomes

By the end of these projects I want experience with:

#### Languages

- Python
- Go
- TypeScript

#### Backend

- FastAPI
- Go HTTP services
- REST APIs
- OAuth 2.0
- Webhooks
- Background jobs
- External API integrations
- Concurrency
- Error handling
- Retries/idempotency

#### Data

- PostgreSQL
- TimescaleDB
- SQL
- Time-series data
- Statistical analysis
- Forecasting
- Data modelling
- Potentially basic ML

#### Frontend

- React
- Next.js
- TypeScript
- Data visualisation

#### Infrastructure

- Docker
- Linux
- Cloudflare
- VPS hosting
- GitHub Actions
- Terraform
- TLS
- Networking
- Backups
- Monitoring

#### AI

- OpenAI API
- Structured LLM outputs
- Tool/function calling
- Retrieval from structured application data
- Using LLMs as an interface rather than as the source of truth

---

## Overall philosophy

These should be **learning projects with real utility**, not production fintech/healthcare products.

Prioritise:

1. Interesting engineering problems
2. Learning new technologies
3. Useful personal functionality
4. Good security practices
5. Simple architecture
6. Incremental complexity

Do not attempt to build the complete vision immediately.

Build a small working vertical slice, then progressively introduce external APIs, analytics, forecasting and AI.

The two projects should deliberately teach different things:

**Nutrition/WHOOP = Python + data + statistics + personal modelling**

**Wealth tracker = Go + APIs + OAuth + integrations + financial forecasting**

Together they should expand my existing Rails/MySQL skillset into a broader modern full-stack/cloud/data engineering skillset.
