# figshare-pp-cli shipcheck

## Loop 1 (exit 3, 5/7 legs)
- validate-narrative FAIL: stale staged binary (built at generate time, before novel flags existed) rejected `find --limit` and `diff-versions --from`. Fixed by rebuilding; re-validated 8/8 examples.
- dogfood FAIL: 2 dead generated helpers (requiredInputWaived, hasChangedLocalFlags) never called in this keyless CLI; removed from helpers.go. Novel-host gate flagged doi.org/dx.doi.org string literals (DOI prefix stripping and citation URLs, no requests sent); documented in discovery/documented-urls.txt.
- scorecard live sample: verify example used --dir ./data (absent); changed to --dir .
- Scorecard 93/100 A.

## Loop 2 (exit 0, 7/7 legs)
- verify 100% (54/54), validate-narrative PASS, dogfood PASS, workflow-verify PASS, verify-skill PASS, scorecard 96/100 Grade A, live sample review pass.
- Follow-up: bare `find` now lists the newest public items instead of a usage error (mock-exec probe). Loop 3 re-run: 7/7 PASS, 96/100.
- Remaining note: verify mock EXEC cell for `find` stays FAIL (mock search response is not a JSON array); live search verified manually and in dogfood. Non-critical; verify verdict PASS.

## Novel command live samples (manual)
- doi 10.6084/m9.figshare.33458047.v1 -> article 33458047 v1, 1 file, 191699469 bytes
- manifest collection 8887554 -> 5 articles, 5 files, CSV rows with md5
- diff-versions 33458047 -> v1->v4, 1 added, 1 removed, title changed
- verify 33458047 --dir . -> ok=false, missing_local=1, extra_local listed; --fail-on-mismatch exits 6
- find climate --item-type dataset -> 3 datasets, highlight HTML stripped; ambiguous --category soil exits 2 with candidates
- reuse-check collection 8887554 --require "CC BY 4.0,CC0" -> 5 checked, 5 flagged (CC BY-NC 4.0)
- cite (bibtex, ris, apa, csl-json) -> valid output; unknown DOI exits 3

Verdict: ship
