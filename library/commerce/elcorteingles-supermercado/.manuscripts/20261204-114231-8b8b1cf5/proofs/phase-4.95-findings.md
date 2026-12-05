# Phase 4.95 local code review

- Review path: direct subagent dispatch (combined correctness + security + maintainability persona), 2 rounds over hand-written files (eci_*.go, novel command files, auth.go patch region, store/extras.go).
- Autofix summary: 16 findings round 1 + 3 low round 2 autofixed in place (no git repo; working dir edits). Notable: swap deleted by stale positional line id; products match --limit 0 panic; product-id qty dropped; empty sales-ref matched arbitrary product; fuzzy cart-line match could delete the wrong line (now ambiguity error); partial add-list failures unreported; usual --to-cart now requires --yes; Chrome Network/Cookies path; host_key suffix spoofing; non-transitive ranking sort.
- Template-shape retro candidates: none.
- Out-of-scope retro candidates: none.
- Surface-to-user findings: none.
- Convergence: findings cleared after round 2 fixes (round-2 items were low and mechanical; verified by build, tests and live checks).
- /simplify: not run (not available in this harness skill list).
