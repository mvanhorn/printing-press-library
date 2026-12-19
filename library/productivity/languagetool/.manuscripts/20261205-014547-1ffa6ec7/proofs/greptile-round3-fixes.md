# Greptile round 3 fixes: languagetool-pp-cli

| # | Finding | Fix | Regression test |
|---|---------|-----|-----------------|
| 1 | MCP calls reset pacing | `check_create` clients share one process-wide request limiter and byte window per public base URL (`sharedLTPacing`). The CLI has no cross-process pacing lock, so sharing is per MCP server process. Self-hosted servers stay unpaced. | `TestCheckCreateSharesPacingAcrossCalls` (4 concurrent calls share state; a 10 KB call after a 70 KB call waits about a minute) |
| 2 | Pacing cancels valid batches | `ltBoundCtx` no longer sets a whole-run deadline. `--timeout` bounds each HTTP request through the client, and limiter waits never count against it. | `TestBytePacingDoesNotCancelBatch` (five 18 KB files, `--timeout 1s`, about 60s of simulated byte pacing, all five succeed) |
| 3 | Nested code becomes prose | The fence scanner tracks the enclosing list item's content column, so fences indented under list items (including nested lists and `- ```` on the item line) are masked. A 4-space fence outside a list is still an indented code block. | `TestFencedCodeSpansInsideListItems` |
| 4 | Comments hide later prose | Fence-looking lines inside an HTML comment are ignored; `<!--` inside inline code does not open a comment. | `TestFencedCodeSpansIgnoreHTMLComments` |
| 5 | File aliases inflate baselines | `readLTInputs` dedupes arguments by the canonical (absolute, symlink-resolved) path, so a file is checked, fixed and counted once. | `TestBaselineDedupesFileAliases` (README.md, ./README.md, absolute path and a symlink: one request, 1 saved occurrence) |
| 6 | Check results bypass size limits | `check_create` results go through `mcpToolResultText`, the generated bounded-response helper. | `TestCheckCreateResultIsBounded` (3000-match response stays within `bound.MaxBytes`) |

Live checks against api.languagetool.org:
- A Markdown file with code inside a list item and a commented-out fence: only the real prose after the comment was flagged (line 12).
- `baseline save README.md ./README.md` checked one file and saved 2 occurrences for 2 matches; `baseline diff ./README.md` reported 0 new, 2 still present.

After the fixes:
- go test: 1402 passed.
- shipcheck: 7/7 PASS, scorecard 93/100.
- Full live dogfood: 144/144 PASS, no hollow features, phase5-acceptance.json re-minted.
