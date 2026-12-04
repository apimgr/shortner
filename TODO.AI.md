# TODO.AI.md

## AI.md alignment in progress

- [ ] Complete the remote libSQL local SQLite mirror contract: encrypted `app_secrets`, durable degraded-write journal, ordered conflict-aware replay, full-sync maintenance responses, health, audit, notifications, and recovery tests.
- [ ] Complete and validate source-preserving config writes for every server and CLI change path.
- [ ] Finish `docs/configuration.md` with the full settings reference catalogue required by AI.md PART 29.
- [ ] Audit server-rendered pages affected by configuration, branding, overlays, status, and maintenance behavior; update translations and accessibility coverage.
- [ ] Reconcile tests and documentation with all latest AI.md changes, including init-only environment variables, `server.d`, backup restore passwords, terminal output preferences, Unix socket cache URLs, and internal Tor controls.
- [ ] Run the full required test, lint, build, Docker, and CI gates; fix failures and commit the verified result on `main`.
