# Phase 5 acceptance: lemmy-pp-cli

Level: Full dogfood (live, against https://lemmy.world/api/v3, no auth)
Runner: cli-printing-press dogfood --live --level full --research-dir $API_RUN_DIR
Verdict: PASS. Matrix 160 run, 160 passed, 0 failed; 113 skipped by the runner (framework commands without positional fixtures, mutating local framework commands, generated read commands whose --dry-run emits no JSON envelope, learnings confirm/reject needing a prior learning id). Novel features checked: 8/8.
Machine marker: phase5-acceptance.json (written by the runner).
Fixes applied before this run: phase 4.85 thread --agent content, phase 4.95 code review fixes, couldnt_find -> exit 3.
Gate: PASS. Cleanup: none needed (read-only API, no writes).
