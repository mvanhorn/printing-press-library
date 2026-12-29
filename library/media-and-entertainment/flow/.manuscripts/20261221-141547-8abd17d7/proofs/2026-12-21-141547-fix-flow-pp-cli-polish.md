# Polish (Phase 5.5): flow-pp-cli

The polish skill was run by hand as the mid-pipeline forked session through a subagent, with no standalone, publish or PR steps.

| Check | Before | After |
|---|---|---|
| Scorecard | 96/100 | 96/100 |
| Verify | 100% | 100% |
| Tools-audit | 0 pending | 0 pending |
| gosec (hand-written files) | 20 | 0 |
| pii-audit | 1 pending | 0 pending (1 accepted) |

Ship recommendation: **ship**. Further polish recommended: no.

## Fixes applied
- **gosec G104:** cleanup-path Close/Remove errors are now explicitly discarded in flow_local.go, flow_media_download.go and flow_queue.go.
- **gosec G301:** the media download output directory is created with mode 0o750.
- **Narrow `#nosec` with justification:**
  - G204: `flowOpenBrowser`, which opens a fixed Flow origin plus a UUID-validated project id.
  - G304: `loadQueueFile`, which reads an operator-chosen file and validates it.
  - G704: three lines in flowrpc/transport.go. Requests go only to intercepted https batchexecute calls to t.Host, and redirects only to Google hosts.
- **Output review:** `credits runway` no longer lists upscale steps (for example "2K" / upsample_2k) under free_models.
- **Help text:** the `queue` parent Short now describes add/estimate/handoff/collect.
- **pii-audit:** Google's published data-export address in the research brief is accepted as api_provider_data.

## Skipped (generator or spec-and-regen work)
- The generated dead helper `retainCLIQueryParams`.
- 97 gosec findings in generated files.
- The generic pm commands (load/orphans/stale).
- The `(rpcid xxxx)` suffixes in Shorts.
- MCP stdio-only transport (5/10), a deliberate choice for cookie auth.
- MCP Tool Design 7/10, which needs more intents.

Polish edited 9 hand-written .go files, so live dogfood was re-run after polish to re-mint phase5-acceptance.json.
