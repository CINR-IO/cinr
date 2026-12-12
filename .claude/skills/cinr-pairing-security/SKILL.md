---
name: cinr-pairing-security
description: Use when building or reviewing TV pairing (QR or code), device tokens, stored playlist links and server logins, or any server code that fetches a user-supplied address.
---

# Cinr pairing and security

## Pairing flow

Follow the OAuth device authorization grant (RFC 8628):

1. TV asks to start. Server returns `device_code` (secret), `user_code`, `verification_uri`,
   `verification_uri_complete` (the QR content), `expires_in`, `interval`.
2. The person scans or types the address, signs in, checks the device name, and approves.
3. TV polls: `authorization_pending`, `slow_down` (add 5 seconds), `access_denied`, `expired_token`.
4. On approval the token is returned once.

Rules:

- `device_code`: at least 128 random bits. Store only its digest.
- `user_code`: short, no look-alike characters, about 10 minutes, single use.
- Rate limit start, poll and code entry. CINR has no rate limiting in `auth.go` or `server.go` today.
- Never approve from the link alone. The person must press Approve.
- The address in the QR code must be reachable from a phone, including on a home network.

## Fitting CINR as it is

- `auth.go` expects the `cinr_session` cookie and an `X-CINR-Action` header on changes.
  TV endpoints need their own middleware; do not weaken the existing one.
- Viewer accounts cannot make changes today. Decide explicitly whether a viewer may approve a TV.
- TV tokens are scoped to reading that device's settings. They never reach indexer, download,
  backup or user routes.
- Each device can be listed, renamed and revoked.
- Passwords use bcrypt cost 12, matching `server.go`.

## Stored secrets

- Playlist links and server logins are secrets. Encrypt them at rest with a key kept outside the database.
- Keep them out of logs, errors, audit entries and diagnostics.
- CINR's backups can contain integration credentials; say so wherever a backup is offered.

## Fetching user-supplied addresses

- Self-hosted: home network addresses are normal. Allow `http` and `https` only.
- Hosted cinr.io: block loopback, private, link-local and metadata addresses, checked after DNS
  resolution and on every redirect.
- Both: set timeouts and size limits.

## Review checklist

- Can an expired, used or guessed code pair a TV?
- Can a TV token reach an admin route?
- Does any log line contain a URL with a password in it?
- Is there a test for each of the above?
