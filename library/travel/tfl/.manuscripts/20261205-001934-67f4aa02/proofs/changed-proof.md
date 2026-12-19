# Proof: changed (local snapshot write lifecycle)

Sandbox: a disposable SQLite file in a fresh temp directory (passed with --db); no account data, keyless TfL API.

## Run 1
```
$ tfl-pp-cli changed --modes tube --db <tmpdir>/snap.db --json --select baseline,lines_checked,note,changes
{
  "baseline": true,
  "changes": [],
  "lines_checked": 11,
  "note": "first snapshot for these lines recorded; run again later to see changes"
}
exit code: 0
```
## Run 2
```
$ tfl-pp-cli changed --modes tube --db <tmpdir>/snap.db --json --select baseline,lines_checked,note,changes
{
  "baseline": false,
  "changes": [],
  "lines_checked": 11
}
exit code: 0
```
## Verification read
```
$ tfl-pp-cli reliability --since 1h --db <tmpdir>/snap.db --json
{
  "since": "1h",
  "snapshots": 2,
  "lines": [
    {
      "line_id": "northern",
      "name": "Northern",
      "mode": "tube",
      "samples": 2,
      "disrupted_share": 1,
      "worst_severity": 6,
      "worst_status": "Severe Delays",
      "episodes": 1
    },
    {
      "line_id": "waterloo-city",
      "name": "Waterloo \u0026 City",
      "mode": "tube",
      "samples": 2,
      "disrupted_share": 1,
      "worst_severity": 4,
      "worst_status": "Planned Closure",
      "episodes": 1
    },
    {
      "line_id": "bakerloo",
      "name": "Bakerloo",
      "mode": "tube",

exit code: 0
```
## Cleanup
Removed the temp directory and its snapshot database (rm -rf); result: ok.
