Acceptance Report: languagetool
  Level: Full Dogfood (cli-printing-press dogfood --live --allow-destructive --level full)
  Tests: 144/144 passed (88 skipped as not applicable: generated endpoint rows without positionals, dry-run-only generated mutators)
  Failures: none
  Fixes applied: 3
    - CLI fix: pp:happy-args file=CHANGELOG.md on baseline save/diff (positional fixture)
    - CLI fix: words add marked pp:live-happy-path (local word-list write only; agent decision under overnight batch authorization 2026-12-05, lane policy rev 2); test words removed afterwards
    - CLI fix: README troubleshooting for the public server's 20s per-check limit
  Printing Press issues: 2
    - which.go emitted non-gofmt (trailing-comment alignment) after every shipcheck/dogfood sync
    - boundCtx wraps paced multi-request loops in a single --timeout (worked around with ltBoundCtx)
  Upstream note: api.languagetool.org returned HTTP 503 for every endpoint around 02:29-02:32 PST and was slow afterwards; the live matrix ran after recovery.
  Gate: PASS
  Marker: phase5-acceptance.json status pass
