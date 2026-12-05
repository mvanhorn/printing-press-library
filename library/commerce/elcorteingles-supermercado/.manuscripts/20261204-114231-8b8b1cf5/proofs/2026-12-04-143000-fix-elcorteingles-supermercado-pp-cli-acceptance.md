Acceptance Report: elcorteingles-supermercado
  Level: Full Dogfood (operator approved live writes on own account; cleaned up)
  Auth: cookie session injected via ELCORTEINGLES_SUPERMERCADO_CONFIG override (session file 0600 outside proofs)
  Tests: 142/142 passed (173 skipped by runner policy: mutating error paths, destructive probes)
  Proof-covered (real write lifecycle, account returned to empty): cart swap, lists add-text, usual
  Failures (first run): products match error_path - exited 0 for a query with no matches
  Fixes applied: 3
    - products match exits not-found (3) when no line matches, after printing JSON (CLI fix)
    - pp:happy-args for cart swap / lists add-text (label=value format) (CLI fix)
    - lifecycle proofs for state-dependent writes (CLI fix)
  Printing Press issues: 1
    - Bare positional tokens in pp:happy-args are silently ignored; runner could warn when an annotation yields no positionals.
  Gate: PASS
