# 0002: Store money as whole pence, GBP only

- **Status:** Accepted
- **Date:** 2026-11-30

## Context

Every figure depends on exact amounts. Floats can't represent many decimal amounts exactly. JavaScript's `number` type also can't represent every `int64` value exactly. The accounts planned for Phase 1 only need GBP.

## Decision

- Store amounts as whole pence, using PostgreSQL `bigint` and Go `int64`. Always store the currency code with the amount.
- Support only GBP in Phase 1 and reject other currencies.
- Return amounts from the API as strings of whole pence, with the currency code. For example, -£12.50 is `"-1250"` with `"GBP"`.
- Convert decimal text directly to pence, without using floats. Reject invalid amounts, fractions of a penny and values that are too large.
- Do financial calculations in the backend. The frontend only formats amounts, without converting them to a JavaScript `number`.

Statistical models can use floats internally, but must explicitly round results when converting them back to pence. Interest rates aren't money amounts and are stored as exact decimals.

## Alternatives

- **PostgreSQL `numeric`:** this is exact and easy to read in SQL, but Go has no built-in decimal type. It would need another library or extra conversions.
- **JSON numbers:** these are simpler to use, and personal finance amounts should normally be small enough to be safe. Strings avoid relying on that assumption.
- **Multiple currencies:** this would need exchange rates and rules for combining totals, which Phase 1 doesn't need.

## Consequences

- Adding and comparing amounts is exact, but calculations must check for `int64` overflow. Division and percentages need clear rounding rules.
- Amounts must be converted to pounds for display, and raw database values are in pence.
- Storing the currency makes it easier to support others later, but won't be enough on its own. Reconsider this decision if a non-GBP account is needed. Not all currencies have two decimal places.
