# Phase 4.85 agentic output review

status: WARN (Wave B, 6/6 passing samples assessed)
- aggregation-shows-all-sources (warning): compare failed the whole command when one input was unknown. FIXED: compare now returns per-input unknown-product/unknown-cycle rows and exits 3 only when every input fails (verified: compare postgresql@16 bogus@1 python@9.9 -> ok/unknown-product/unknown-cycle, exit 0; compare bogus@1 nope@2 -> exit 3).
No other findings: upcoming/fresh filters and ordering correct, upgrade-path ranking correct, resolve matches source data, no format bugs.
