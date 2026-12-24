Acceptance Report: nlm-clinical-tables
  Level: Full Dogfood (live, keyless)
  Tests: 198/198 mandatory passed (148 rows skipped/unverified by runner rules: no positional on flag-only table commands, generic framework commands that do not honour --dry-run, mutating framework commands)
  Novel features checked: 8/8
  Failures (first live pass, 5/198):
    - crosswalk/find/loinc expand/rxterms expand error_path: free-text search commands exited 0 on an unmatched sentinel; runner treats them as non-search because the positional was not named <query>
    - identify error_path: unrecognized code exited 0
  Fixes applied: 2
    - CLI fix: renamed the free-text positional to <query> on find, crosswalk, loinc expand, rxterms expand (and pp:happy-args keys); empty search results remain exit 0
    - CLI fix: identify exits 3 (not found) when no input matched any code system; partial matches stay exit 0; lookup failures exit 5
  Printing Press issues: 1
    - live dogfood classifies search-ness only by a positional literally named <query>; a <terms> positional on a search command is probed as a lookup and fails on empty results
  Gate: PASS

Review round 1 fixes (re-verified with full live dogfood, 198/198):
  - crosswalk: ICD-9 lookups use the dotted diagnosis form for both source tables (their term_icd9_code holds diagnosis codes); procedure-shaped input (4513 -> 45.13) is reported in icd9_procedure instead of being silently mapped
  - codeset: --prefix matching is case-sensitive for UCUM (mg vs Mg)
  - loinc expand: failed or undecodable answer lookups are reported per row and exit 5
  - endpoint commands: human tables, counts and CSV use the normalized items array

Review round 2 fix (re-verified with full live dogfood):
  - csv/plain: items.* --select paths map to row fields so the same selectors work across output formats
