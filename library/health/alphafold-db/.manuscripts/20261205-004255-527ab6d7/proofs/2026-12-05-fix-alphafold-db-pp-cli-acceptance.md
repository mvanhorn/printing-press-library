Acceptance Report: alphafold-db
  Level: Full Dogfood (live, keyless public API)
  Tests: 124/124 passed, 0 failed (verdict PASS); novel features checked: 5
  Failures: none
  Fixes applied since preliminary run (122/124): 2
    - complex: spec example switched from Q5VSL9 (no complex model, 404) to P69905
    - 9 local code-review fixes (FASTA panic, file-origin override, safe download names, PAE zero pairs, strict file accessions, all-failed exit code, TLS/size limits, missense reference check, version-check counters)
  Printing Press issues: 3
    - category enum lacks "education" (generate/publish reject --category education)
    - README/SKILL templates assume a local SQLite store and a `list` command on lookup-only, live-only CLIs
    - x-resource-id on lookup-only endpoints yields "no extractable ID field" read-through warnings
  Gate: PASS
Report JSON: phase5-dogfood-report.json; marker: phase5-acceptance.json (runner-written)
