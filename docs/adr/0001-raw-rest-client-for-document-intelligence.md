# 1. Raw REST client instead of the Azure SDK

- Status: Accepted
- Date: 2026-12-01

## Context

Hermine calls one Azure AI Document Intelligence operation: analyze a file with the
`prebuilt-invoice` model and poll for the result, authenticated with a resource key. The Azure SDK
for Go would add `azcore`, its pipeline and transitive dependencies (and `azidentity` for Entra ID).

## Decision

Keep a small hand-written REST client in `internal/docintel` (`net/http`, `encoding/json`): one
analyze `POST`, polling the `Operation-Location` URL, retries of transient failures with exponential
backoff, jitter and `Retry-After`, and a per-document deadline (`--di-timeout`). Only the response
fields Hermine uses are modeled.

## Consequences

- Few dependencies; the client is tested with `httptest` fakes of the API.
- Retry and polling are under our control and tolerate the F0 tier's low rate limits.
- API version upgrades and new response fields are added by hand.
- Only key authentication; no Entra ID or managed identities.
- A retried analyze `POST` whose first attempt reached Azure may be billed twice; accepted as rare
  and cheap.
