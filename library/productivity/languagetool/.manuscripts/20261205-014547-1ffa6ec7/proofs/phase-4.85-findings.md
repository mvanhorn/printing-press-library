# Phase 4.85 agentic output review: languagetool-pp-cli

Run: 20261205-014547-1ffa6ec7. Reviewer: agentic output review over sampled live output from api.languagetool.org.

| # | Severity | Command | Finding | Resolution |
|---|----------|---------|---------|------------|
| 1 | warning | report --format github / sarif | For --text and stdin runs the pseudo-file `<text>` / `<stdin>` was emitted as `file=<text>` in GitHub annotations and as a SARIF artifactLocation uri, which GitHub cannot resolve. | Fixed: `lt.IsPseudoFile` omits `file=`/line/col in GitHub annotations and the SARIF `locations` array for pseudo files. Verified live: `::error title=LanguageTool THIS_NNS::...`. |
| 2 | warning | baseline diff (sampled novel-feature example) | Example `baseline diff README.md --fail-on-new` exits 1 by design when no baseline exists, so the live sample probe read it as a failure. | Fixed: the novel-feature example is now `baseline diff README.md`; `--fail-on-new` stays documented in the command help. Shipcheck probe 5/5. |

Remaining: none. Shipcheck after fixes: 7/7 legs PASS, scorecard 90/100 (A).

## Re-review after Phase 4.95 fixes
| 3 | warning | report --format github | A run with zero matches rendered as empty output. | Fixed: emits `::notice title=LanguageTool::No LanguageTool matches in this run`. |
| 4 | warning | changed | Outside a git work tree, `--end-of-options <rev>` made git fall into --no-index mode ("Could not access 'origin/main'"). | Fixed: detect the work tree with `git rev-parse --show-toplevel` first; outside one, return the JSON note and exit 0. |
