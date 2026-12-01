# 5. Re-import detection by content hash

- Status: Accepted
- Date: 2026-12-01

## Context

Users run Hermine repeatedly on the same import folder, so a file may be imported again. A
re-import should update the existing Beleg rather than create a duplicate. Detection used to
compare file name and size, which treats two different invoices with the same name and size as the
same file. Copies stored with a time suffix (because the name was taken) were not found at all, and
documents that BelegManager holds without a Beleg made the import fail.

## Decision

A file counts as already imported if a non-deleted `BmDoc_Asset` whose `name` or `internalPath`
equals the file's base name refers to a file in the data directory with the same size and SHA-256.
Candidates are checked oldest first.

- Match with a linked Beleg: update that Beleg with the new analysis.
- Match without a Beleg (an unassigned asset): create a Beleg and link it to that asset.
- No match: copy the file and create a new asset, Beleg and link.

A file is one asset with one Beleg, so only the first invoice of a multi-invoice file is imported;
further invoices are reported (`ErrMultipleInvoices`) instead of overwriting the first Beleg.

## Consequences

- No false matches between different files with equal name and size; renamed copies are found.
- Hashing reads both files, which is negligible for invoice-sized files (sizes are compared first).
- A re-import overwrites the Beleg's name, number, dates, amount, VAT and comment, including manual
  edits made in BelegManager.
- Identical content under a different file name is not detected and creates a new Beleg.

## Update 2026-12

The match is now checked once, before the analysis (`Store.FindImported`): if any matching asset
(not only the oldest) is linked to a Beleg, the file is skipped and not sent to Azure again, and
that Beleg is not touched, even if it is marked deleted. Unchanged re-imports therefore cost nothing
and no longer overwrite manual edits made in BelegManager. The update path above is gone; an
unassigned match is passed to `Tx.CreateBeleg`. The lookup is not repeated inside the transaction,
so two identical files in one run (same name, e.g. in different folders) each get a Beleg.
