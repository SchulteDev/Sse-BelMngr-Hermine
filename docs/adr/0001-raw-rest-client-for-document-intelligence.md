# 1. Raw REST client instead of the Azure SDK

- Status: Accepted
- Date: 2026-12-01

## Context

Hermine calls exactly one Azure AI Document Intelligence operation: analyze a file with the
`prebuilt-invoice` model and poll the result (REST API `2024-11-30`, the v4.0 GA version). It
authenticates with a resource key. The Azure SDK for Go would bring `azcore`, its pipeline and
several transitive dependencies, and Entra ID authentication would add `azidentity`. A
modernization review in December 2026 rated the switch as low value.

## Decision

Keep a small hand-written REST client in `internal/docintel` (`net/http`, `encoding/json`): one
`POST …:analyze`, polling the `Operation-Location` URL, retries with exponential backoff and jitter
for transport errors, 408, 429 and 5xx, honoring `Retry-After`, and a per-document deadline
(`--di-timeout`). Only the response fields Hermine uses are modeled.

## Consequences

- Few dependencies and a small, readable client, tested with `httptest` fakes of the API.
- Retry and polling behavior is under our control and tailored to the F0 tier's low rate limits.
- API version upgrades and new response fields must be added by hand.
- Only key authentication; Entra ID / managed identities are not supported.
- A retried analyze `POST` whose first attempt actually reached Azure may be billed twice; accepted
  as rare and cheap.
