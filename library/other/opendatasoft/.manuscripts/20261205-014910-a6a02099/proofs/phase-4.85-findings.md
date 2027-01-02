# Phase 4.85 output review findings (opendatasoft)

status: WARN (1 finding), reviewed samples: check, shape, across, changed, near; has-field sample skipped by the live-check query-token filter.

1. changed: rows were flagged new_since_sync=true whenever the dataset was missing from the local mirror, which is wrong after a partial sync. Fixed: field renamed to not_in_mirror (table shows "not synced"); the CLI no longer claims a dataset is new.

Agent decision under overnight batch authorization (2026-12-05), lane policy rev 2.
