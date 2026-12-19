# Polish (Phase 5.5): languagetool-pp-cli
Invoked via Skill cli-printing-press:printing-press-polish (forked) with CLI_WORK_DIR and the Phase 3 bundle (6/6 transcendence rows built).

Polish pass:
  Verify:      100% -> 100%
  Scorecard:   90 -> 93 (+3)
  Tools-audit: 0 -> 0 pending findings
  gosec (hand-written): 8 -> 0
  Fixed: Markdown masking false positives (link brackets, inline code at sentence start, list continuation indentation, HTML comments, placeholders), line-boundary chunking, stats sample consistency and per-file ratio, "(remove)" for deletion suggestions, gosec annotations/discards, 2 dead helpers removed, 6 regression tests.
  Skipped: 47 gosec findings in generator-emitted files (retro); which.go gofmt drift after sync (retro); structural score dims for a 2-endpoint keyless API.
  ship_recommendation: ship
