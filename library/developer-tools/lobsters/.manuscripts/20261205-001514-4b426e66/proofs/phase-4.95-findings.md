# Phase 17: local code review (hand-written code)

Independent reviewer. No high-severity bugs. Fixed:
- rising: per-hour rates inflated by tiny gaps -> --min-interval (default 10m) excludes snapshots newer than the gap.
- trends: store coverage shorter than 2x window -> note on stdout JSON and stderr that deltas overstate growth; rows sort by absolute stories change so drops are visible.
- snapshot observed_at string ordering -> fixed-width UTC nanosecond layout (with RFC3339Nano read fallback); test covers two snapshots in one second.
- FilterAuthor / PruneDepth subtree_size and subtree_score now recomputed on the output forest.
- radar: all-feeds-failed path goes through classifyAPIError (typed exit codes); warnings use cmd.ErrOrStderr; --since must be positive; leading ~ stripped from usernames.
- thread accepts a pasted story URL.
- BuildThread promotes parent-cycle comments to roots instead of dropping them.
- round2 uses math.Round (correct for negatives).
- New tests: commaPathTransport, snapshot ordering, storyIDFromArg, cycle handling, subtree recompute.
Not changed (low, documented): seen/snapshot tables are append-only with no pruning; unseen/rising local writes use their own transactions; mcp:read-only refers to the remote API.
Decision: agent decision under overnight batch authorization (2026-12-05), lane policy rev 2.
