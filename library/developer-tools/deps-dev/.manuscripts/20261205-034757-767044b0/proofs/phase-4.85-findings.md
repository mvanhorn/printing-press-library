# Phase 4.85 output review: deps-dev-pp-cli

status: WARN (3 warnings, all fixed in place)

- audit listed OSV records that alias each other as separate advisories on one node. Fixed: per-node alias dedupe.
- audit printed cvss3_score 0 when no CVSS v3 vector exists. Fixed: cvss3_score is null when missing.
- scorecard sorted inconclusive (-1) checks first. Fixed: -1 checks sort last and never count toward --below.
