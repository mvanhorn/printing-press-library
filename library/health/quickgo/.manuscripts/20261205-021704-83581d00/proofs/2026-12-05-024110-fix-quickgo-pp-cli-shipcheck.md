# quickgo-pp-cli shipcheck

Run 1: 7/7 legs PASS, scorecard 95/100 Grade A; sample output probe 5/6 (term genes rows did not echo the queried GO ID).
Fix: term genes rows now carry `term` (the queried GO ID).
Run 2: 7/7 legs PASS (verify, validate-narrative, dogfood, workflow-verify, apify-audit, verify-skill, scorecard), scorecard 95/100 Grade A, sample output probe 6/6, workflow-verify workflow-pass.
All 7 novel commands plus annotation download were sampled live during build (see build log).

Verdict: ship

Run 3 (final tree after review fixes, spec example fixes, two permissive endpoints dropped): see shipcheck-run3.txt. Live dogfood full: 221 passed, 0 failed.
