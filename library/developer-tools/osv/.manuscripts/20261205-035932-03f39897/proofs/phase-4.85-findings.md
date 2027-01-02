# Phase 4.85 output review: WARN (3), all addressed
1. Duplicate GO-/GHSA- records for one CVE counted twice -> per-package alias collapse (collapseAliases).
2. Unrated advisories silently below threshold -> gate warns on stderr and documents --fail-on unknown.
3. matched_ids uppercase / Go fixed_in missing v -> canonical casing kept; Go fixed_in gets v prefix.
