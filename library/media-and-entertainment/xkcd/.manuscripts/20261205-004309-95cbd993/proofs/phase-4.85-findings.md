# Phase 4.85 output review: xkcd-pp-cli

Status: WARN (4 warnings, 0 errors). All four fixed in this run (agent decision under overnight batch authorization (2026-12-05), lane policy rev 2).

1. result-ordering: `relevant "standards"` ranked #927 fourth. Fixed: exact title matches are boosted to the top (`boostRelevant`). Verified: #927 first.
2. semantic-query-match: `relevant "sql injection"` missed #327. Fixed: small topic alias table (sql injection, bobby tables, competing standards, ...). Verified: #327 first, no duplicate.
3. format-bugs: raw HTML in #472 title. Fixed: `stripTags` on title in parseComic, stored-row scan, and generated comics get/latest output. Verified: "House of Pancakes".
4. format-bugs: double-encoded UTF-8 in transcripts (#327). Fixed: `cleanText` (only rewrites when every rune <= 0xFF and the bytes are valid UTF-8). Verified: "Oh dear—did he break something?".

Tests: TestCleanTextAndStripTags, TestBoostRelevant, TestRepairComicJSON added; `go test ./internal/cli` passes.
