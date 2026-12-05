# Phase 4.95 local code review

- Review path chosen: direct subagent dispatch (one general-purpose reviewer covering correctness, security, maintainability) over the hand-written files and pp:patch edits.
- Autofix summary: 10 findings autofixed in-place in 1 round (exact-match confirmation incl. case-sensitive UCUM; error rows no longer counted as unknown and exit 5; per-code timeout; --agent keeps note/errors/error; live search maxList + boundCtx; ICD-9 undotted shape rules and crosswalk dotted normalization; total_capped only at exactly 10000; codeset window math and note; find table dedupe; CSV BOM, --column without --file, ICD-9 procedure name lookup, E-code rule tightened).
- Convergence outcome: findings cleared at round 2; round 2 was a targeted live reproduction of each round-1 finding against the rebuilt binary (all now behave correctly) plus go vet and go test.
- Template-shape retro candidates: generator emitted a live `search` that sends only `q` to a table search endpoint (400 upstream; fixed here as pp:patch live-search-terms); generator emitted 7 unused helpers in helpers.go (removed).
- Out-of-scope retro candidates: none.
- Surface-to-user findings: none.
