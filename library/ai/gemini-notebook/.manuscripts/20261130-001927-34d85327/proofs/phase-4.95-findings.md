# Local code review

Three reviewers checked correctness, security, and maintainability. Findings were resolved across two fix rounds and independently rechecked.

- ADC uses a dedicated store and compares its store scope to the exact credential file snapshot used for auth. The tests exercise replaced credentials and pre-existing unscoped data.
- Notebook writes refuse redirects. A local contract test returns a 503 for a confirmed MCP upload and asserts a single request.
- File uploads honor explicit timeouts and allow transfer time for large files with default settings. Agent output retains changes and sparse source error details.
- Authentication commands recognize local ADC. Doctor distinguishes setup errors from connectivity and verifies against notebooks.list.

All reviewers cleared the last round. The generator emitted a raw-upload replay-safe override despite the spec opt-out. This CLI carries the fix and a regression check.
