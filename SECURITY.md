# Security Policy

## Supported Versions

Only the latest release receives security fixes. Fixes are published as a new release; please
update instead of patching older versions.

## Reporting a Vulnerability

Please **do not** report vulnerabilities in public issues, discussions or pull requests.

Report them privately through GitHub's private vulnerability reporting: open the repository's
[Security tab](https://github.com/SchulteDev/Sse-BelMngr-Hermine/security) and choose
**Report a vulnerability**
([direct link](https://github.com/SchulteDev/Sse-BelMngr-Hermine/security/advisories/new)).
If that option is not available, open an issue that only asks for a private way to get in touch,
without any details.

Please include the affected version (`Sse-BelMngr-Hermine --version`), your operating system, the
steps to reproduce and the impact you expect. Never attach real BelegManager data, real invoices or
Azure keys; use made-up data instead.

You will get a first response as soon as possible. Fixed vulnerabilities are published as GitHub
security advisories together with the release that fixes them.

## Security Notes for Users

- **Azure key.** Pass the Document Intelligence key via the `DI_KEY` environment variable or a
  `.env` file in the working directory, not via `--di-key`: command-line arguments are visible to
  other processes and end up in shell history. Restrict access to the `.env` file, and rotate the key
  in the Azure portal if it may have leaked. The key is only sent to the configured endpoint.
- **Your documents leave your machine.** The files to import are uploaded to the Azure AI Document
  Intelligence resource you configure. Choose its region and tier according to your privacy
  requirements.
- **Hermine writes into your local BelegManager database** and copies files into its data
  directory. It refuses unknown schema versions, takes a `VACUUM INTO` backup
  (`BelegManager-schultedevbackup-<timestamp>.db4`) before every run and keeps all backups unless
  `--keep-backups` is set. Close BelegManager before running Hermine. Backups contain the same
  sensitive data as the database itself; store and delete them accordingly.
- **Verify downloads.** Release archives come with SHA-256 checksums, SBOMs and a build provenance
  attestation: `gh attestation verify <file> --repo SchulteDev/Sse-BelMngr-Hermine`.
