# Acceptance Report: cheapshark

Level: Full Dogfood, final run on the promoted library tree after polish and termSafe fix; (live, keyless CheapShark API, paced by the client limiter; no 429s observed)
Tests: 131/131 passed (115 matrix cells skipped as not applicable: help-only, local mutating commands without --allow-destructive, dry-run JSON shape, no positional args)
Novel features checked: 5/5 (price, compare, verdict, watch, deals list --store)
Failures: none
Fixes applied before this run: 15
  - sync defaults to stores only (no bulk deals copy)
  - deals list --agent compact keeps price, store and IDs
  - compare excludes games with no current deals from totals; skips lookups when nothing resolved; deterministic store order
  - price skips unparseable prices
  - verdict NaN/free-low labels, 404 not-found exit 3, raw '+' in redirect URLs
  - watch add 404 not-found exit 3
  - CHEAPSHARK_USER_AGENT override now honored
  - watch.go gosec G104 Close() handling (polish)
  - human output strips control/ANSI/bidi characters from API strings (termSafe)
  - docs: narrative, sinks table, off-domain alias examples, credential wording, games list example, dry-run --store note
Printing Press issues: 3
  - dealIDs that arrive pre-encoded are encoded again by the query builder
  - required_headers User-Agent is baked with a literal version instead of the build version
  - generated compact allowlist for list endpoints ignores the domain's price/ID fields
Gate: PASS

## Review round 1 (Greptile on PR 2566)

Fixes: pctAboveLow is null with previouslyFree=true when the all-time low was $0 (price, compare, verdict); compare and watch check report games whose deals carry no usable price in fetch_failures instead of $0 rows. Unit tests added. Full live dogfood re-run on the final tree: 131/131 passed, 0 failed (an earlier attempt hit CheapShark 429s and was discarded; the run was repeated after the throttle cleared).

## Review round 2 (Greptile on PR 2566)

Fix: compare --by-store now builds per-store totals only from games that produced a usable row, so games rejected into fetch_failures no longer show up as blank entries in a store's missing list. Covered by TestAssembleCompareByStoreSkipsRejectedGames. Full live dogfood re-run on the final tree, about 10 minutes after the previous run: 131/131 passed, 0 failed, no 429s.
