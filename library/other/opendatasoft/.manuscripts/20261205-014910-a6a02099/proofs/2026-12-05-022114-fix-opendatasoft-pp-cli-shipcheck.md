# opendatasoft-pp-cli shipcheck

## Run 1
- Umbrella: PASS (7/7 legs). verify 100% (46/46, 0 critical), validate-narrative OK, dogfood PASS, workflow-verify pass (no manifest), verify-skill PASS, scorecard 93/100 Grade A.
- Live sample probe: 4/6. Blockers:
  - has-field returned empty with no synced mirror (sample probe has no store).
  - shape timed out at 10s (default 15 fields, auto rate pacer serialized the fan-out).

## Fixes
- has-field: `pp:data-source auto`; with no synced catalog it scans live catalog pages bounded by `--max-scan-pages` (default 5, dogfood 2). `--data-source local` keeps the strict offline behavior.
- shape: default `--max-fields` 8, fan-out concurrency 8, auto pacer bypassed unless `--rate-limit` is set explicitly (uncached run 9.9s -> 1.9s).

## Run 2
- Umbrella: PASS (7/7 legs). verify 100% (46/46, 0 critical). Scorecard 93/100 Grade A (before 93, after 93). Live sample probe 6/6.
- Remaining warnings: 2 generator-emitted dead helpers (hasChangedLocalFlags, requiredInputWaived) in generated code, not hand-written.

## Behavioral samples (live, public.opendatasoft.com)
- check --where "popultion > 1000000" -> valid:false, suggestion population; valid group_by query -> valid:true; unknown dataset -> exit 3.
- has-field population --type int -> population columns across 3+ datasets; zzqqxx -> [].
- shape geonames-all-cities-with-a-population-1000 -> 171818 records, null_pct per field (country_code_2 99.9%), min/max for int/date.
- across --portals public.opendatasoft.com,opendata.paris.fr,nonexistent.invalid velo -> merged rows, failing portal under fetch_failures.
- changed --since 7d -> 85 datasets, deltas vs synced mirror.
- near ... --lat 48.85 --lon 2.35 --radius 20km -> Paris first, 250 within radius.

Verdict: ship
