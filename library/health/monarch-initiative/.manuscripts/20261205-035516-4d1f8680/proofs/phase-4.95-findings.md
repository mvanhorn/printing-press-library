# Phase 4.95 local code review
- Review path: direct subagent dispatch (one general-purpose reviewer covering correctness, security, maintainability) over the hand-written novel files.
- Autofix: 9 findings (3 medium, 6 low) fixed in-place in 1 round: termset path escaping + stricter CURIE validation (differential, explain-match), explain-match patient category routing, gene-panel unknown-ID 404 instead of empty success, dossier truncated flag, crosswalk paging/truncated flag and exact-match upgrade, gene-panel deterministic tie-break, scrub drops bidi/line-separator code points. Tests added.
- Template-shape retro candidates:
  - internal/cli/helpers.go classifyAPIError 404 hint says "Run the 'list' command" even when the CLI has no list command (generator template).
  - internal/cli/which.go emitted with trailing-comment alignment that gofmt rewrites (first generate); generated summaries from FastAPI docstrings (<b>Args:</b>) flow into Shorts unchanged.
- Convergence: findings cleared at round 1.
