# Phase 4.85 agentic output review: bluesky-pp-cli

status: WARN (1 finding, fixed)

- ranking, warning: `post amplifiers` ranked 167 of about 10,300 reposters/quoters (default --max-pages 1) with no truncation signal.
  Fixed: output now carries `complete` (true only when reposts, quotes, and likes if requested were all read without fetch failures) and a `note` telling the caller to raise --max-pages. Verified live: complete=false, note present.

Sampled and fine: post flatten --author-only, activity, graph overlap, starterpack members.
Skipped by the reviewer (write local state): graph diff, fresh. Both are covered by the Phase 5 live matrix.
