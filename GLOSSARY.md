# Hermine

Hermine turns local invoice files into Belege in the desktop app "SteuerSparErklärung BelegManager",
using Azure AI Document Intelligence to read them.

## BelegManager

**Beleg**:
A receipt in BelegManager: name, number, gross amount, VAT rate, date and comment.
_Avoid_: receipt, record

**Asset**:
A file stored in the data directory, known to BelegManager by its original file name.
_Avoid_: attachment, copy

**Unassigned asset**:
An asset that is linked to no Beleg.
_Avoid_: orphan, free asset

**Category**:
A name linked to Belege for grouping them; Hermine uses the vendor and the customer of an invoice.
_Avoid_: tag, label

**Data directory**:
The folder holding BelegManager's database and its assets.
_Avoid_: data folder, library

## Analysis

**Document**:
One document that Document Intelligence recognizes in a file; a file can hold several.
_Avoid_: page, result

**Invoice**:
A document of the invoice type, the only kind Hermine imports.
_Avoid_: bill

## Import

**Import**:
Turning the first invoice of a file into a Beleg linked to an asset and its categories, all or
nothing.
_Avoid_: upload, sync

**Imported file**:
A file whose name and content match an asset already linked to a Beleg, even a deleted one; it is
skipped.
_Avoid_: duplicate

**Run**:
One invocation of Hermine over a set of files, with one backup and one import log.
_Avoid_: job, batch

**Import log**:
The CSV file of a run with one outcome per document, or per file if it could not be analyzed.
_Avoid_: report
