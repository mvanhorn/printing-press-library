# Phase 4.85 output review
status: WARN (1 finding)
- silent-empty-results (warning): with no local mirror, rank/near/audit-codes returned empty JSON with the sync hint on stderr only; audit-codes dropped input codes.
  Fix applied: audit-codes now echoes each input code with status "unverified" when no mirror exists. rank/near keep the documented empty-array contract plus stderr sync hint (matches the skill's missing-mirror template).
Samples: resolve, postcode-check (live) and rank/near/rollup/audit-codes (local) were plausible and correctly ordered.
