# Security Policy

## Supported Versions

Only the latest release receives security fixes; please update instead of patching older versions.

## Reporting a Vulnerability

Do **not** report vulnerabilities in public issues, discussions or pull requests. Use GitHub's
private vulnerability reporting:
[Report a vulnerability](https://github.com/SchulteDev/Sse-BelMngr-Hermine/security/advisories/new)
(repository **Security** tab). If that is not available, open an issue that only asks for a private
way to get in touch, without details.

Include the affected version (`Sse-BelMngr-Hermine --version`), your operating system, the steps to
reproduce and the impact you expect. Never attach real BelegManager data, real invoices or Azure
keys; use made-up data.

Fixed vulnerabilities are published as GitHub security advisories with the release that fixes them.

## Security Notes for Users

- **Keep the Azure key off the command line**: `--di-key` shows up in the process list and shell
  history. Use `DI_KEY` in the environment or in `.env`, restrict access to `.env`, and rotate the
  key if it leaked.
- **Your invoices are sent to Azure**: choose the resource's region and tier accordingly.
- **Backups and CSV logs** in the data directory contain the same sensitive data as the database;
  store and delete them accordingly.
- **Verify downloads** as described in the [README](README.md#installation).
