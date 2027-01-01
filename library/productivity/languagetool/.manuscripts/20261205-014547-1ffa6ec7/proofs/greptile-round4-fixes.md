# Greptile round 4 fixes: languagetool-pp-cli

| # | Finding | Fix | Regression test |
|---|---------|-----|-----------------|
| 1 | List fences hide later prose | `FencedCodeSpans` is now a container-aware block scanner. A fence (or HTML comment block) inside a list item or blockquote closes implicitly when its container ends: a non-blank line indented less than the item's content column, or a line with fewer `>` markers. Top-level unclosed fences still run to EOF. HTML comment blocks start only at the start of a line, per CommonMark 4.6. | `TestUnclosedListFenceKeepsLaterProse` (the exact repro plus top-level prose after an ordered item), and `TestFencedCodeSpansCommonMarkSpec`: 34 cases from CommonMark 0.31 sections 4.5 (examples 119-147), 5.1 and 5.2, covering fences in list items (blank-start, nested, ordered, after a blockquote), in blockquotes, lists inside blockquotes, unclosed fences, and fences in HTML comment blocks |
| 2 | Large checks lose structured matches | `check_create` takes the read-only path of the generated bounded-response helper, so a result over 60 KB keeps `language` and a truncated, structured `matches` array with `_pp_truncated` / `_pp_total_count` / `_pp_returned_count`. | `TestCheckCreateResultIsBounded` (3000 matches: result within `bound.MaxBytes`, parses as the check response, keeps matches in order with rule IDs, total 3000) |

Live check against api.languagetool.org: a file with an unclosed fence in a list item followed by a sibling item, and an unclosed fence in a blockquote followed by top-level prose. Only the two prose lines (4 and 9) were flagged; the code was not.

After the fixes:
- go test: 1438 passed in 20 packages. One generated test, `internal/client` `TestPlatformRateLimitRetriesSafeRequestAndRecordsMetadata`, timed out once in four full runs under machine load and passed on the other three; this round does not touch that package.
- shipcheck: 7/7 PASS, scorecard 93/100.
- Full live dogfood: 144/144 PASS, no hollow features, phase5-acceptance.json re-minted.
