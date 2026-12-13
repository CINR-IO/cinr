# Security

CINR is in alpha. Try it on separate storage and services, and do not expose it
directly to the internet.

Stored app credentials, indexer keys, playlist addresses and VPN files are
encrypted with `CINR_SECRET_KEY` or `/config/secret.key`. Keep that key private,
restrict access to the config folder and backups, and keep a separate copy. Use
secure cookies over HTTPS. Never commit `.env` files, passwords, keys or real
deployment details.

Report vulnerabilities through GitHub private vulnerability reporting. If it is
unavailable, ask for a private channel without publishing exploit details. Do not
put credentials or unredacted configuration in public issues.
