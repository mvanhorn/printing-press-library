# Greptile round 6 fixes: languagetool-pp-cli

| # | Finding | Fix | Regression test |
|---|---------|-----|-----------------|
| 1 | Adjacent blocks expose code (a new fence right after a blockquote's fence was taken as that block's closer, so the overlapping second block was dropped and its content checked) | `fencedEnd` uses goldmark's own structure. Every fenced block's opening line is collected from the AST, and a line where goldmark opened a new fenced block is never treated as the previous block's closing fence. | `TestFencedCodeSpansCommonMarkSpec` gains Greptile's example plus list-item and nested-quote variants (39 cases, all earlier cases unchanged). `TestAdjacentFenceBlocksStayMasked` asserts two non-overlapping blocks, no code in the prose, and the following prose still checked. |

Live check against api.languagetool.org: Greptile's example followed by "This are wrong." Only the prose line was flagged; `teh code` in the second block was not.

After the fix:
- go test: 1445 passed in 20 packages.
- shipcheck: 7/7 PASS, scorecard 93/100.
- Full live dogfood: 144/144 PASS, no hollow features, phase5-acceptance.json re-minted.
