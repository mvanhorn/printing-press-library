# capturekit-pp-cli phase 18, fix loop 1 (after the 2026-12-07 10:13 live run)

Live run: proofs/2026-12-07-101337-dogfood-results.json, FAIL 138/142, hollow diff + page-diff.
Source edits since that run void its marker; the user reruns the full matrix.

| Failure | Tag | Fix |
|---|---|---|
| analyze happy_path + json_fidelity: GET /v1/analyze for https://tailwindcss.com -> HTTP 500 {"error":"Failed to process content"} | CLI fix (example) / API-side for that page | Example and happy-path URL now https://capturekit.dev (spec parameter example + x-pp-example in both spec copies, promoted_analyze.go, README, SKILL, research.json; manifest spec_checksum updated). 5xx already maps to exit 5 with a JSON error envelope; new test analyze_5xx_test.go. |
| history error_path: `history __printing_press_invalid__` printed [] exit 0 | CLI fix | historyTarget accepts only an http(s) URL or dotted host (validTargetURL); anything else is a usage error, exit 2. Test in history_test.go. |
| leads dry_run_json: `leads --since 30d --csv --dry-run` printed prose | CLI fix + Printing Press issue | writeDryRun emits the JSON report for --csv as well as --json. Test in leads_test.go. |
| hollow diff, page-diff (happy path only ran with --dry-run) | CLI fix | pp:live-happy-path=true on both (as on shot, markdown, matrix); with --allow-destructive each runs once for real (1 credit each). |

Patch records: .printing-press-patches/capturekit-analyze-example-url.json, capturekit-dry-run-csv-json.json.

Printing Press issues for retro:
- The live runner's dry_run_json keeps --csv from the Example, adds no --json, then requires JSON; the generated writeDryRun only checked --json.
- The generated client retries a 5xx three times (1 s, 2 s, 4 s) even on paid endpoints whose 500 is deterministic ("Failed to process content").
- Vendor-doc example URLs feed happy-path args without a live check; tailwindcss.com fails on /v1/analyze.

Checks after the edits: go build, go vet, go test ./... pass; shipcheck 7/7 PASS (verify 100%, 40/40), scorecard 86/100 A; build/stage/bin rebuilt.
