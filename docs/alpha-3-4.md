# Foundation acceptance criteria

This document records the persistence and security requirements for the alpha
foundation. It is not a release-status announcement; see
[implementation status](ALPHA_IMPLEMENTATION.md) for current coverage.

- Persistent SQLite state for accounts, sessions, settings, jobs and catalogue entities.
- Durable transitions and restart recovery for background operations.
- Hashed passwords, opaque expiring sessions, role checks and request protections.
- Secure cookies when accessing through HTTPS.
- Administrator-authenticated setup and configuration.
- Library roots constrained to configured storage, with symlinks rejected.
- Missing-file handling that preserves data and supports review of inaccessible paths.
- No inferred permission to delete unrecognised media.

Acceptance checks include persistence after restart, concurrent-operation exclusion,
session expiry, migration rollback, setup validation and catalogue reconciliation.
