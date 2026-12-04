# TODO.AI.md

## AI.md alignment in progress

- [ ] Complete the remote libSQL local SQLite mirror contract: encrypted `app_secrets`, durable degraded-write journal, ordered conflict-aware replay, full-sync maintenance responses, health, audit, notifications, and recovery tests.
- [ ] Implement SQLite URL/path resolution and failure-safe transaction rollback, including file-URL identity and query rejection tests.
- [ ] Drop root-run maintenance commands to the service identity after required directory creation and ownership/mode repair, before database access or app-file writes.
- [ ] Complete and validate source-preserving config writes for every server and CLI change path.
- [ ] Complete the server-rendered page, translation, and accessibility audit for configuration, branding, overlays, status, and maintenance behavior.
- [ ] Complete the PART 16 CSS architecture and lint contract, including palette parity, tokens, logical properties, component placement, and template class coverage.
- [ ] Reconcile remaining tests with the latest AI.md contracts, including config layering, backup restore passwords, terminal output preferences, Unix socket cache URLs, and internal Tor controls.
- [ ] Run the full required test, lint, build, Docker, and CI gates; fix failures and commit the verified result on `main`.
