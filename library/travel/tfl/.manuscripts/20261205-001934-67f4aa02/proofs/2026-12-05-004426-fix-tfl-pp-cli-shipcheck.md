# tfl-pp-cli shipcheck

Run 1: 6/7 legs PASS; verify-skill FAIL (8 positional-args findings: Cobra Use placeholders "[stop name or id]" and "[lat,lon or place name]" contained spaces, so the checker parsed 0 positionals).
Fix: Use strings changed to "next [stop]" and "near [origin]".
Run 2: 7/7 legs PASS (verify, validate-narrative, dogfood, workflow-verify, apify-audit, verify-skill, scorecard).

- verify: PASS, 99% (98/99, 0 critical). Mock-mode EXEC fails on live-only novel commands (next, disrupted, changed) and generated accident-stats/cabwise/mode are expected under mock fixtures; all novel commands pass live sampling.
- scorecard: 92/100 Grade A (before and after). Live sample output probe 6/6.
- workflow-verify: workflow-pass.
- Behavioral sample of every novel command against live TfL done in Phase 3 (see build log): next, disrupted --roads, bikes near (lat,lon and name), commute (names, ICS), changed (baseline then diff), reliability (data and empty store).

Verdict: ship
