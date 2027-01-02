# Phase 4.85 output review findings (chembl)

Reviewer: printing-press-output-review skill. Verdict: WARN (3 warnings, 0 errors). Decision recorded as: agent decision under overnight batch authorization (2026-12-05), lane policy rev 2. All three fixed in-place (local commit 5460e5c).

1. drug for-indication: substring matching on efo_term pulled ocular hypertension and pulmonary arterial hypertension drugs into 'hypertension'. Fix: exact case-insensitive match by default (match_mode "exact"), --fuzzy for substring, automatic substring fallback when an exact query finds nothing (match_mode "substring-fallback", with a note).
2. molecule targets: ranked by best_pchembl, so single-measurement outliers led (ABL1 n=87 was 6th for imatinib). Fix: replicated targets (n >= 2) rank first, then median pChEMBL, then n; selectivity_gap uses medians; --min-measurements flag added. Verified live: imatinib now leads with ABL2 (median 7.89, n=11), DDR1, NQO2, PDGFR.
3. molecule targets: cell-line targets mixed in with proteins. Fix: target_type fetched via /target/set in ranked batches of 50; non-protein types dropped by default, --all-target-types to keep them. molecule profile uses the same filter.
