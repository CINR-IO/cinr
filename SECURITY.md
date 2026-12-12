# Security

CINR is under alpha development. Evaluate it with isolated storage and services;
do not expose the development deployment directly to the internet or mount an
established media library writable during initial testing.

Stored app credentials and playlist addresses are encrypted; keep
`/config/secret.key` private. Use unique credentials, restrict access to configuration and backups, and retain
independent recovery copies. Database snapshots can contain integration credentials.
Use secure cookies when accessing CINR through HTTPS. Never commit `.env` files,
passwords, API keys or real deployment details to the repository.

Report vulnerabilities through GitHub private vulnerability reporting when available.
If it is unavailable, request a private reporting channel without publishing exploit
details. Do not include credentials or unredacted configuration dumps in public issues.
