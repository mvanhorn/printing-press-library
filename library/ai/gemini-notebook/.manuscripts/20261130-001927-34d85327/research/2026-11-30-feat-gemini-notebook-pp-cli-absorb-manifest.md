# Gemini Notebook CLI scope

## Sources reviewed

- [Google Discovery](https://notebook.googleapis.com/$discovery/rest?version=v1) and [REST reference](https://developers.google.com/notebook/reference/rest) establish the eight official methods.
- [Google sources guide](https://developers.google.com/notebook/docs/sources) establishes upload and polling.
- [Google MCP](https://developers.google.com/notebook/docs/mcp) establishes the official agent entry point.
- [notebooklm-py](https://github.com/teng-lin/notebooklm-py) and [gemini-notebook-mcp-cli](https://github.com/jacob-bd/gemini-notebook-mcp-cli) establish the source wait workflow.

## Absorbed features

| # | Feature | Source | Our Implementation |
|---|---|---|---|
| 1 | Notebook list, pagination and ownership filter | Discovery, official MCP | (generated endpoint) notebooks list |
| 2 | Notebook get | Discovery, official MCP | (generated endpoint) notebooks get |
| 3 | Notebook create | Discovery, official MCP | (generated endpoint) notebooks create |
| 4 | Notebook update title | Discovery, official MCP | (generated endpoint) notebooks patch |
| 5 | Source list with per-parent pagination | Discovery, official MCP | (generated endpoint) sources list |
| 6 | Source get | Discovery, official MCP | (generated endpoint) sources get |
| 7 | Add URL, YouTube URL or inline text/Markdown | Discovery, official sources guide | (generated endpoint) sources create |
| 8 | Upload by simple HTTP or documented two-step protocol | Discovery, official sources guide | gemini-notebook-pp-cli sources upload |
| 9 | Bounded source processing wait | Official sources guide, notebooklm-py | gemini-notebook-pp-cli sources wait |

CLI output supports JSON and agent mode. OAuth uses Google ADC with a quota project or a caller-supplied short-lived token. Local MCP uses the generated command tree. Live testing is read-only. Mutations use a mock because the preview API does not provide deletion.

### Transcendence (only possible with our approach)

| # | Feature | Command | Score | Buildability | Why Only We Can Do This | Long Description |
|---|---|---|---|---|---|---|
| 1 | Source readiness | sources readiness | 9/10 | hand-code | Join source states across every page and report blockers for a briefing handoff. | Check processing across a notebook. Use sources reconcile to check an expected URL list. |
| 2 | Expected URL reconciliation | sources reconcile | 8/10 | hand-code | Cross-check a weekly URL manifest against all listed original URLs and report missing entries and duplicates. | Compare an expected URL list against one notebook. Use sources readiness to review its processing states. |
| 3 | Notebook inventory | notebooks inventory | 8/10 | hand-code | Join bounded notebook and source listings into a portable metadata snapshot. | Fetch selected notebooks and their sources. Use notebooks inventory-diff to compare saved scans. |
| 4 | Inventory comparison | notebooks inventory-diff | 7/10 | hand-code | Compare two complete snapshots by full ID for additions, removals, renames and state changes. | Compare two saved scans. Use notebooks inventory to capture current metadata. |
| 5 | Upload file inspection | sources inspect-file | 7/10 | hand-code | Use upload's documented size and MIME validation to check a file locally before ingestion. | none |

No stubs are proposed. Chat, Studio artifacts, and deletion are beyond the current documented preview methods.
