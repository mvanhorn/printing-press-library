# Greptile round 5 fixes: languagetool-pp-cli

| # | Finding | Fix | Regression test |
|---|---------|-----|-----------------|
| 1 | Quotes expose later code (a fence after a blockquote inside a list item was checked as prose) | The hand-written fence scanner and the inline code, HTML comment and HTML tag regexes are replaced by a goldmark v1.8.7 (MIT, CommonMark-compliant) AST walk. The byte ranges of FencedCodeBlock (fence lines included), CodeBlock, HTMLBlock, CodeSpan (backticks included) and RawHTML nodes are masked, and everything else is checked. | `TestFencedCodeSpansCommonMarkSpec`: the 34 existing CommonMark and earlier Greptile cases pass unchanged, plus 2 new list > quote > fence cases. `TestMarkdownSegmentsMaskCodeAndHTMLNodes` masks fenced, indented and inline code, HTML blocks, tags and comments, and keeps the surrounding prose and tag content. |

Offset note: goldmark records a fenced block's opening position and content lines but not its closing fence line. `fencedEnd` adds the line after the content when it is a closing fence, using the same character and at least the opening length once container markers are stripped. Otherwise the block closed implicitly, and the range ends after its content.

Dependency: github.com/yuin/goldmark v1.8.7 (released 2026-10-30, MIT). govulncheck: 0 vulnerabilities.

Live check against api.languagetool.org: the Greptile repro, followed by prose, inline code, an HTML tag and an indented code block. Only the prose on line 9 was flagged.

After the fix:
- go test: 1441 passed in 20 packages.
- shipcheck: 7/7 PASS, scorecard 93/100.
- Full live dogfood: 144/144 PASS, no hollow features, phase5-acceptance.json re-minted.
