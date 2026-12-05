Manifest transcendence rows: 6 planned, 6 built. Phase 3 will not pass until all 6 ship.

# Build log: languagetool-pp-cli
- Built internal/lt: form-encoded /v2 client (AdaptiveLimiter pacing, 20 req/min default on the public host, unpaced for self-hosted, 429 retry then RateLimitError), chunker (<=18000 bytes/request, paragraph/line/word boundaries), Markdown annotation via `data` (fences, inline code, link targets, URLs, HTML, heading/list/bold markers), UTF-16 offset to byte/line/col mapping, filters + word list, ApplyFixes, CI renderers (github/sarif/junit/checkstyle/lint), budget planner, git diff hunk parser, SQLite history (lt_runs, lt_matches, lt_words, lt_baseline). Table-driven tests in internal/lt/lt_test.go.
- Absorbed: check (files/stdin/--text/--data, filters, --fail-on-match), fix, languages (generated), doctor (generated), base URL via LANGUAGETOOL_BASE_URL/config.
- Transcendence: words add/list/remove, stats, baseline save/diff, report, budget, changed.
- Replaced generated `check` (registered via registerNovelCommand hook) because the generated client JSON-encodes POST bodies and /check requires application/x-www-form-urlencoded (generator limitation: Swagger 2.0 formData params lose their form encoding).
- Deferred: none. Dropped (premium): /words*, username/apiKey, dicts.
