Acceptance Report: monarch-initiative
  Level: Full Dogfood (live, keyless)
  Tests: 166/166 passed (130 skipped by runner rules: framework/local-only/no-fixture rows)
  Failures (first run, all fixed): 10/186
    - entity case/disease/ortholog-phenotype-grid get: upstream routes these paths to the generic /entity/{id}/{category} handler (HTTP 422 "Unknown association-type section key"); endpoints dropped from the spec as unreachable.
    - annotate annotate: GET /v3/api/annotate returns HTML spans labeled application/json; dropped (structured /annotate/entities ships as `annotate`).
    - annotate/ground: no example text; added --text happy-args + examples.
    - histopheno error_path: API returns 200 with zero bins for unknown IDs; annotated pp:no-error-path-probe.
    - gene-panel dry_run_json: first example used --csv; example reordered to --agent.
  Fixes applied: 5 (CLI fixes)
  Printing Press issues: 3
    - dogfood which.go sync emits non-gofmt trailing-comment alignment (repro: any promoted command + dogfood --research-dir, then gofmt -l internal/cli/which.go).
    - classifyAPIError 404 hint says "Run the 'list' command" for CLIs without one.
    - validate_gate_failure persisted from a generate-time go-test timeout under heavy load blocks scorecard until regen; no command re-runs the gate.
  Gate: PASS
