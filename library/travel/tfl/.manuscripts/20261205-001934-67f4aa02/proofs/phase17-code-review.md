# Phase 17 local code review (tfl-pp-cli novel commands)

No high findings. Fixed all medium/low:
1. Severity codes above 10 (11, 16, 18, 19, 20) mis-ranked -> severityRank/isDisruptedSeverity used in parse, commute, changed, disrupted, reliability; overnight Service Closed excluded from reliability. Tests added.
2. RFC3339Nano string ordering -> fixed-width snapshotTimeLayout.
3. changed marked mcp:read-only while writing SQLite -> annotation removed.
4. bikes near --docks skipped empty docks -> --min-bikes defaults to 0 when --docks set.
5. Installed/Locked dock properties ignored -> unusable docks skipped.
6. next sorted by rounded minutes -> sorts by seconds.
7. Road parse failure aborted command -> soft failure in fetch_failures.
8. Hub without station children returned silent empty -> notFoundErr with hint.
9. "." / ".." stop input -> rejected.
10. gofmt applied.
Decision: agent decision under overnight batch authorization (2026-12-05), lane policy rev 2.
