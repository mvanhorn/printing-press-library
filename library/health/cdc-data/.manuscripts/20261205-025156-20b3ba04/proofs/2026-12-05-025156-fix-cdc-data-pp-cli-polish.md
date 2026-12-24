# cdc-data polish (forked printing-press-polish)
Scorecard 95 -> 95; verify 97.5% -> 97.5%; gosec 3 -> 0; tools-audit 0 pending; live matrix exercised 7/7.
Fixes: values Long help rewritten; datasets with-column rows.Close errors surfaced via scanDatasetBlobs helper (G104 x3); overdose labels NY as "New York (excl. NYC)" and documents the NY/YC split; gofmt.
Skipped: mock-harness limits in verify (values rejects "mock-query", SODA-shaped execute steps), generator-owned dead helper and gosec findings in generated files.
ship_recommendation: ship
