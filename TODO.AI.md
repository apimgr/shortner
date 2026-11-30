# TODO

- [ ] Complete the final AI.md alignment audit across code, server-rendered pages, docs, route contracts, provider workflows, and the latest FINAL CHECKPOINT; fix remaining findings.
- [ ] Add and run an isolated performance verification for 500,000 concurrently open idle-capable connections and a 24-hour memory/goroutine soak; keep active request work bounded by available CPU cores and verify stable resource use.
- [ ] Replace generic localized configuration warning summaries with specific localized diagnostics, translate remaining native/system error text, and verify missing-key fallback behavior.
- [ ] Finish the accuracy audit for every command, help page, TUI, client output, and built-in email catalog in all supported languages; add any missing translations and regression checks.
- [ ] Run the final all-platform debug/release builds for the staged updater implementation.
- [ ] Run the remaining Make gates one at a time within this project
  (`make test`, `make build`, `make release`, `make docker`); independent
  repositories may run their own gates concurrently. Then verify the built image
  with `docker/verify-image.sh` and fix every failure.
- [ ] Review all provider CI results after committing and pushing the completed project changes.
