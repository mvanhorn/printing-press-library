# ban-adresse-pp-cli shipcheck

## Runs
- Run 1: HOLD. 6/7 legs pass; scorecard held on `validate_gate_failure: go test ./...` persisted by an intermediate `generate --force` whose validate gate ran my multipart test against the regenerated (unpatched) client. Not a real test failure: `go test ./...` passed (1364 tests).
- Fix: regenerated cleanly (validate gate passes), re-applied the documented client/CSV-flag patches, made dedupe tolerate a non-CSV geocoder response (warning on stderr, zero groups).
- Run 2: PASS, 7/7 legs (verify, validate-narrative, dogfood, workflow-verify, apify-audit, verify-skill, scorecard). Scorecard 92/100 Grade A. Sample output probe 4/4 novel commands pass live.

## Remaining warnings (not blockers)
- verify mock EXEC for `triage` and `dedupe` shows FAIL when shipcheck runs from outside the CLI dir: their `pp:happy-args` use the bundled relative fixtures `examples/*.csv`, and verify's mock exec runs with the caller's cwd while live dogfood runs with cwd = CLI dir. Running verify from the CLI dir passes triage. Generator inconsistency, recorded for retro.
- Dead code 2/5: generator-emitted partial-failure helpers (`allowPartialFailure`, `detectPartialFailure`, `partialFailureErr`, `endpointPositionalArgs`) unused by this API.
- sync is a runtime no-op (query-only API, no list endpoints); no novel command depends on the store.

## Behavioral checks (live, data.geopf.fr)
- validate "8 bd du port 44380 Pornichet" -> low_score with runner-up gap reason; "rue de la gare" -> ambiguous (Orléans vs Saint-Denis, gap 0.0001).
- crosscheck "20 avenue de Segur 75007 Paris" 48.8507,2.3086 -> ok, 2.1 m.
- batch geocode examples/sample-addresses.csv (chunk-size 2 and default) -> 5 rows merged, statuses ok 4 / not-found 1.
- triage examples/sample-geocoded.csv -> ok 2, low 1, ambiguous 1, not_found 1; --out-dir writes bucket CSVs.
- dedupe examples/sample-addresses.csv -> 1 group (two spellings of 8 Boulevard du Port, Pornichet).

## Verdict: ship
