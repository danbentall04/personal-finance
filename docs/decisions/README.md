# Decisions

Short notes explaining important technical and product decisions. [design.md](../design.md) describes the current design; these notes explain the reasons behind it.

Add a note when a choice would be costly to reverse or the reasons wouldn't be clear later. Don't add one for routine implementation details.

## How to add a decision

1. Copy the template below to `NNNN-short-title.md`, using the next available number.
2. Use **Proposed** until the developer agrees, then change it to **Accepted**. Claude must not accept a decision on the developer's behalf.
3. Once it's accepted, add it to the list below and update `design.md`, plus `CLAUDE.md` if its rules, stack or roadmap change.
4. If an accepted decision changes, write a new note. In the old note, only change the status to **Superseded** and link to the new one. Update the list too.

## Accepted and superseded decisions

| # | Decision | Status |
| --- | --- | --- |
| [0001](0001-csv-first.md) | Start with CSV imports | Accepted |
| [0002](0002-store-money-as-whole-pence.md) | Store money as whole pence, GBP only | Accepted |
| [0003](0003-store-parsed-csv-rows.md) | Store parsed CSV rows, not original files | Accepted |
| [0004](0004-savings-as-a-category.md) | Record money moved to savings with a category | Accepted |

## Template

```markdown
# NNNN: Title

- **Status:** Proposed
- **Date:** YYYY-MM-DD

## Context

What problem are we solving, and what affects the choice?

## Decision

What have we chosen?

## Alternatives

What else did we consider, and why didn't we choose it?

## Consequences

What does this make easier or harder? When should we reconsider it?
```
