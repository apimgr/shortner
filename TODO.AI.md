# TODO

- [ ] Complete the final AI.md alignment audit across code, server pages, docs, route contracts, provider workflows, and the latest FINAL CHECKPOINT; fix any remaining findings.
- [ ] Finish config migration semantics: effective-value verification for ordinary and secret paths, encrypted DNS credential conversion with degraded health on failure, and migration tests.
- [ ] Implement and verify GeoIP content restrictions using declared resource IDs and trusted Tor/country classification.
- [ ] Complete restore and update edge cases from AI.md, including restore-time token disclosure, detected service start instructions, and safe user-owned binary updates.
- [ ] Complete maintenance recovery notification wiring and schema-migration degraded maintenance behavior; update related docs and tests.
- [ ] Run the remaining serialized Make gates (`make test`, `make build`, `make release`, `make docker`), then verify the built image with `docker/verify-image.sh`; fix every failure.
- [ ] Review all provider CI results after committing and pushing the completed project changes.
