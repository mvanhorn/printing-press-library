# openbrewerydb-pp-cli shipcheck

Command: cli-printing-press shipcheck --dir <cli> --spec <spec> --research-dir <run>
Legs: verify PASS, validate-narrative PASS, dogfood PASS, workflow-verify PASS, apify-audit PASS, verify-skill PASS, scorecard PASS (7/7).
Scorecard: 95/100 Grade A. Sample output probe 6/6 novel commands pass.
Known non-blocking: Dead Code 3/5 from two generator-emitted helpers (hasChangedLocalFlags, requiredInputWaived), not hand-written code.
Behavioral samples: every novel command run live or against a fully synced store (see build log).
Verdict: ship
