# Phase 16: agentic output review

status: WARN (2 warnings, both fixed)
- radar ordering: followed users' years-old high-score posts crowded out current items. Fix: radar now defaults to --since 30d ('all' disables).
- dossier first_story_at was only the oldest of the scanned pages. Fix: renamed oldest_scanned_story_at and added scan_complete.
Re-verified live: dossier jcs, radar --tags go,rust --users jcs.
Decision: agent decision under overnight batch authorization (2026-12-05), lane policy rev 2.
