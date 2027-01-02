Acceptance Report: noaa-tides
  Level: Full Dogfood (binary-owned live matrix, keyless API)
  Tests: 220/220 passed (138 skipped by runner policy: framework commands without --dry-run, local-only profile/learnings/feedback positionals, pp:no-error-path-probe on datagetter products)
  Failures: none on final run
  Fixes applied: 9
    - CLI fix: 8 datagetter product fixtures pointed at stations without that sensor or at unpublished verified data (conductivity, salinity -> 8638610; humidity, visibility -> 8447412; water-temperature -> 8594900; high-low, hourly-height -> past 2025 range; daily-mean -> IGLD datum for Great Lakes). Spec updated and the 8 files regenerated.
    - CLI fix: 6 phase-4.95 review findings (conditions error classification, NOAA not-found wordings, metric unit label, terminal sanitizing, DST/local-date docs, --refresh cache bypass).
  Printing Press issues: 2
    - Spec has no per-endpoint fixture hint beyond happy_args; sensor availability per station is not discoverable by the generator, so example stations default to one station for every product.
    - generate is nondeterministic in sync.go (a product default literal changed between two generations of the same spec).
  Gate: PASS
