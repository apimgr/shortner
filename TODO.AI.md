# TODO

- [ ] Implement the updated runtime/configuration contracts: CPU-scaled configurable active-request limit and graceful reload, system audit-log group permissions, Windows config path, URL startup resolver, privileged-port behavior, dev rate limits, retained-key normalization, and configurable public-IP refresh.
- [ ] Implement the updated data/API contracts: homepage JSON route and shared server data, health and GraphQL status/cache rules, canonical GeoIP sources and attribution, and persisted researcher language for acknowledgments and status emails.
- [ ] Implement email availability and delivery behavior from the current SMTP transport state; remove any global email-enabled gate and queue/retry behavior that conflicts with AI.md.
- [ ] Implement typed CLI version comparison, validation/omission of invalid `cli_min_version`, protected persisted updater rollback, and restore behavior when no service manager is detected.
- [ ] Update affected server-rendered pages, API snapshots, docs, help, translations, and platform/service examples; finish the all-language accuracy and localized configuration-diagnostic audits.
- [ ] Complete the final AI.md alignment audit across code, server-rendered pages, docs, route contracts, provider workflows, and the latest FINAL CHECKPOINT; fix remaining findings.
- [ ] Run the separate 500,000-connection HTTP health-capacity check for an explicitly selected duration, then run the separately started 24-hour memory/goroutine soak; verify every connection remains established and receives valid health responses during capacity checking.
- [ ] Replace generic localized configuration warning summaries with specific localized diagnostics, translate remaining native/system error text, and verify missing-key fallback behavior.
- [ ] Run the complete build, test, lint, docs, platform, image, and provider-workflow gates; resolve all failures and review all diffs before preparing the commit.
- [ ] Review all provider CI results after committing and pushing the completed project changes.
