# Acceptance Report: veille

Level: Full Dogfood (binary-owned live matrix, run by the user with their own key)

## Run 1: 2026-12-07 10:13 (report 2026-12-07-101302-dogfood-results.json)
Tests: 131/144 passed, 13 failed. Credits used: 8.
Failures:
- batch happy_path, json_fidelity: first example passed two VAT numbers with a 1-credit cap (exit 2).
- clean, kyb, preflight happy_path, json_fidelity: first example read a CSV file absent from the test dir (exit 2, hollow).
- recheck dry_run_json: dry run with nothing due printed no planned action.
- stats, vat iban happy_path: per-second rate limit; the client did no retry under the matrix (exit 7).
- vat vat happy_path: the API answered HTTP 500 for FR40303265045 (API/VIES side; CLI mapped it to exit 5 correctly).

Fixes applied: 5
- CLI fix: batch example and happy args use two values with --max-credits 2.
- CLI fix: clean, kyb, preflight first examples use inline values (no file); file examples kept further down.
- CLI fix: recheck --dry-run always reports success, action and a would sentence.
- CLI fix (generated client, patch recorded): two bounded retries under the dogfood matrix, honoring Retry-After.
- CLI fix (generated example, patch recorded): vat vat example and kyb/batch happy args use IE6388047V; the API failure for
  FR40303265045 is unchanged and still surfaces as exit 5.

Printing Press issues: 2
- clientMaxRetries returns 0 under the live dogfood matrix, so APIs with per-second limits fail rows on short bursts.
- The live matrix builds happy paths from the first Example line, so a file-reading first example makes a novel feature
  hollow even when pp:happy-args carries inline values.

## Run 2: 2026-12-07 10:19 (report 2026-12-07-101937-dogfood-results.json)
Tests: 142/142 passed, 0 failed. Credits used: 10.

Gate: PASS (phase5-acceptance.json status pass, level full, matrix 142, passed 142)
