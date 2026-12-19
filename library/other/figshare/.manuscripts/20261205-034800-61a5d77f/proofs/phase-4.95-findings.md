# Phase 4.95 local code review: figshare-pp-cli

Reviewers: correctness, security, maintainability (subagent dispatch), 2 rounds.

Autofix summary: 14 round-1 findings and 4 round-2 findings autofixed in place (DOI exact-match lookup, category AND clause, reuse-check/manifest failed-fetch gating, URL path parsing, link_only verify status, versioned reuse-check, cite formatting, --order validation, portal versioned DOIs, any-prefix collection DOIs, RIS/BibTeX line-injection hardening).

Accepted, not changed (agent decision under overnight batch authorization (2026-12-05), lane policy rev 2):
- figshare_common.go isFigshareHost: URLs from institutional portal domains (e.g. agdatacommons.nal.usda.gov) are rejected; pass the numeric id instead. Strict host check kept to avoid misreading non-Figshare /articles/ URLs.
- diff-versions matches files by name; duplicate names within one version collapse (rare).
- BibTeX corporate-author brace protection not implemented.
- Bare find lists newest items (documented behavior).

Convergence: in-scope medium+ findings cleared at round 2.
