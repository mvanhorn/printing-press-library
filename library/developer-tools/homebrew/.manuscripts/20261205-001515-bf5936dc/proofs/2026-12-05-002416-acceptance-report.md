Acceptance Report: homebrew
  Level: Full Dogfood (live, --timeout 120s per command: the formula and cask catalogs are 33 MB and 20 MB)
  Tests: 151/151 passed (107 skipped by the runner: inapplicable checks such as write read-back on a read-only CLI)
  Failures: none on the final run
  Fixes applied: 3
    - CLI fix: catalog commands (audit, deprecated, impact, versions, deps, uses) now download the catalog in memory when the store is unsynced (--data-source auto), so they work on a fresh machine; --data-source local still requires sync
    - CLI fix: audit Example leads with positional names; compare/audit pp:happy-args use name=<value>
    - Run fix: per-command timeout raised to 120s for 30 MB catalog list commands
  Printing Press issues: 4 (retro)
    - validate gate's shared GOCACHE wipe is guarded by an in-process mutex only; parallel generate processes race ("unlinkat ... directory not empty")
    - README config path derived from the spec title slug (homebrew-formulae-pp-cli) instead of the final CLI name
    - FTS index stores the full JSON blob: a 16.6k-record catalog sync is ~390 MiB (238 MiB FTS), which then trips the 256 MiB sample-store limit in output review and scorecard sample probes
    - x-cache auto-refresh fires a full bulk sync before a single-item `get` (42 s for one formula)
  Gate: PASS
