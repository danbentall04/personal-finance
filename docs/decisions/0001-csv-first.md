# 0001: Start with CSV imports

- **Status:** Accepted (from the original brief)
- **Date recorded:** 2026-11-30

## Context

The app needs bank transactions before it can provide useful analysis. Open Banking providers differ in availability, pricing and onboarding requirements, and these can change. A free API might not include production access to real bank accounts. Starting there could mean spending most of the project on bank authentication before the app is useful.

## Decision

Use synthetic data and CSV statement imports in Phase 1. Add Open Banking in Phase 4, after checking the providers' current terms.

## Alternatives

- **Start with Open Banking:** this would provide automatic updates and OAuth experience sooner. However, it would delay useful features and make early progress depend on a provider.

## Consequences

- The app can become useful without access to an Open Banking provider.
- Users need to export and upload statements themselves, so data won't update automatically.
- CSV formats vary, and rows might not have reliable IDs. Imports need bank-specific parsing and careful deduplication.
- OAuth, consent, webhooks and automatic sync come later.
- The transaction model must not depend on CSV, so other sources can be added later.
