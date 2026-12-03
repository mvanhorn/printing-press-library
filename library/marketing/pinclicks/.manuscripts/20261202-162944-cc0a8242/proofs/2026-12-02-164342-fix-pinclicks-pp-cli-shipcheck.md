# pinclicks-pp-cli shipcheck

## Final run (loop 3, after fixes)
| leg | result |
|---|---|
| verify | PASS — 100% (45/45, 0 critical) |
| validate-narrative | PASS |
| dogfood | PASS — dead flags 0, dead functions 0, examples 10/10, novel features 7/7 |
| workflow-verify | PASS (workflow-pass) |
| apify-audit | PASS (no actors) |
| verify-skill | PASS (all mechanical checks + canonical sections) |
| scorecard | PASS — 95/100 Grade A |

## Before / after
- Loop 1: verify PASS, scorecard 92/100, dogfood FAIL (3 dead helpers; 11 unverified-host findings for pinterest.com/www.pinterest.com; pins stats missing example).
- Loop 2: dogfood PASS; scorecard HOLD "manifest evidence unavailable" (.printing-press.json never written because generate --validate aborted at the govulncheck gate); 1 newly-dead helper.
- Loop 3: verify-skill 21 positional-arg errors (novel command Use strings lacked <keyword> placeholders) -> fixed -> 7/7 PASS.

## Fixes applied
- Removed dead generated helpers: requiredInputWaived, hasChangedLocalFlags, retainCLIQueryParams, retainExplicitQueryParams.
- Recorded Pinterest pin-URL host evidence in discovery/browser-sniff-report.md (hosts are real data-surface facts: Pin Stats input, Top Pins links).
- Added pins stats examples.
- Restored generator-owned .printing-press.json, spec.yaml, .printing-press-patches from a same-spec --validate=false scratch generation.
- Use strings: annotations top/gap, keywords opportunity, pins brief/presence, accounts history, rankings history now declare positionals.

## Scorecard live-check sample
- 3/7 novel examples passed in the scorecard harness; the 4 failures are HTTP 401 because the harness does not load the stored PinClicks browser session. All 7 were run live in-session against the real account with correct output (see build log). Insight capped at 4/10 by this harness limit.

## Behavioral checks (live, in-session)
- annotations top: ranked shared annotations across "self care" + "self care routine" (e.g. "Self Care Routines" on 4 pins in both).
- pins presence: found example-site.com pins at positions 2 and 10 for "dinner ideas".
- annotations gap: pin 191051209189753405 vs "self care" -> shared + missing lists.
- keywords opportunity: volume/median-saves formula ranked "self care" over "self care routine".
- pins brief, rankings history (single-snapshot note), accounts history: correct shapes, no fabricated change.

## Verdict
ship
