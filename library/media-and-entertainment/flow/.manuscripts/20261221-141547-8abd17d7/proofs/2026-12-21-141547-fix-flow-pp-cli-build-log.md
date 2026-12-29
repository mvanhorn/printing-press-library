Manifest transcendence rows: 7 planned, 7 built. Phase 3 gate passed.

## Slice 1: foundation (done, main session)
- internal/flowrpc/: batchexecute frames, args per rpcid, normalizers, Transport (RoundTripper).
  Generated endpoints keep their JSON body; spec paths carry `?rpcids=<id>[&pp_op=<op>]`; the transport
  rewrites POSTs to flow.google.com into f.req + `at` (scraped from the app shell, following Google's
  OSID sign-in redirect through the client's cookie jar) and returns plain JSON. RPC codes map to HTTP
  statuses (3->400, 5->404, 7->403, 8->429, 16->401) so generated typed exits apply.
- internal/cli/flow_transport_hook.go: registerClientHook installs the transport (CLI and MCP).
- internal/cli/flow_local.go: OnResult recorder: credit_snapshots, media upserts, media_status_history, projects.
- internal/cli/flow_queue.go: queue file format v1.
- Live-verified read-only: credits, projects list/get, media list, sessions, models list/entitlements, tools, styles, as29s 404 path.
- Generator limitation: `generate --force` deletes hand-written files outside scaffolds (internal/flowrpc, flow_*.go); backup in $API_RUN_DIR/handwritten-backup. Must be recorded as patches before promote.

## Slice 2: absorbed (agent A)
- media download (flow_media_download.go), sync media fan-out (flow_sync_media.go wraps generated sync RunE; --media, --max-projects), queue add/handoff (flow_queue_cmds.go), flowrpc unit tests (22).
- Fixed: wrb.fr error frame with null [5] decoded as code 0 (frames.go).
- Deferred: GIF export (QZasKb) for media download.

## Slice 3: transcendence (agent B)
- credits runway, queue estimate, queue collect, watch, reconcile, pace, spend + flow_pricing.go, flow_novel_helpers.go, testdata/dogfood-fixtures/queue-sample.json.
- Added local catalog cache (generic resource model_catalog/latest) written on live HTrJv reads.

## Main session after slices
- flowrpc.Transport got cliutil.AdaptiveLimiter + RateLimitError on shell 429 (dogfood source_client_check).
- Manifest rows 19/20 renamed: MCP is the generated `flow-pp-mcp` binary and global flags, not `flow-pp-cli mcp`/`root` commands (naming fix, no scope change).
- Completion gate: every approved command path resolves as a Cobra leaf; dogfood novel_features_check planned 7 found 7; remaining dogfood WARN = generated dead helper retainCLIQueryParams.
- Not live-verified (account has one empty project): media download, watch, queue collect, reconcile, spend against real media; covered by fake-server tests.
- No live writes were sent (jHPbke, pGCYOe never called live).
