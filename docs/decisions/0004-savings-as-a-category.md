# 0004: Record money moved to savings with a category

- **Status:** Accepted
- **Date:** 2026-12-06

## Context

The monthly figures must show how much was saved, split into money moved to savings and money left over. The user's savings accounts don't have imported statements, so every move to or from savings appears only in an imported account, such as the current account.

The design proposed manual savings accounts, savings transfers that the user marks or confirms with rules, and a breakdown for each savings account. That needs its own accounts, matching rules, previews and conflict checks.

## Decision

- Categories have a third kind, **savings**, alongside income and spending. A default category called Savings is created with the database, and the user can create more, such as one for each savings account.
- Money out in a savings category is money moved to savings. Money back in from it is a withdrawal. Neither is income or spending.
- Manual savings accounts, savings transfers and savings transfer rules are removed from Phase 1.
- Transfers between two imported accounts are still transfers, not categories.

The developer chose this on 2026-12-06, when moving categories before real data.

## Alternatives

- **Manual savings accounts and savings transfers:** the original design. It gives each savings account its own record and breakdown, but needs much more work and largely repeats what categories already do.
- **Savings as an ordinary spending category:** simpler, but total saved would be wrong, as money moved to savings would count as spending.

## Consequences

- Savings use the same payment types, rules and overrides as other categories, so there's less to build and learn.
- The breakdown is by savings category, not by account. The user gets a breakdown for each account by creating a savings category for each one.
- Uncategorised money moved to savings counts as spending until it's categorised. The dashboard already marks months with uncategorised spending as needing review.
- There's nowhere to record savings balances or interest. Reconsider this when Phase 2 adds savings balances and forecasts, or if a savings account's statements are imported.
