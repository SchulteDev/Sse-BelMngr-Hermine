# 5. Re-import detection by content hash, before the analysis

- Status: Accepted
- Date: 2026-12-01

## Context

Users run Hermine repeatedly on the same import folder. Comparing file name and size treated
different invoices with equal name and size as the same file, missed copies stored with a time
suffix, and failed on documents BelegManager holds without a Beleg. Re-analyzing an unchanged file
costs Azure calls, and overwriting its Beleg would lose edits made in BelegManager.

## Decision

Before the analysis, `Store.FindImported` looks for non-deleted assets whose `name` or `internalPath`
equals the file's base name and whose stored file has the same size and SHA-256, oldest first.

- One of them is linked to a Beleg (even a deleted one): skip the file; the Beleg is not touched.
- Otherwise: analyze the file and link the new Beleg to the oldest match, unless the transaction
  finds it linked in the meantime (by an identical file earlier in the run); then copy the file as a
  new asset.
- No match: copy the file and create a new asset, Beleg and link.

A file is one asset with one Beleg: only its first invoice is imported, further ones fail with
`ErrMultipleInvoices`.

## Consequences

- Unchanged re-imports cost nothing and keep manual edits; a Beleg deleted by the user is not
  recreated.
- No false matches between different files with equal name and size; renamed copies are found.
- Hashing reads both files (after a size check), negligible for invoices.
- Identical content under another file name is not detected and creates a new Beleg.
- Identical files in one run are deduplicated only if one is imported before the other is looked up.
