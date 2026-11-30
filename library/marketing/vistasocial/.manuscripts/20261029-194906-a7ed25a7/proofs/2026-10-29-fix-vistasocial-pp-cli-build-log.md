Manifest transcendence rows: 5 planned, 5 built. All five approved command paths are implemented.

## Generation
Official API2 typed endpoint commands and PP framework emitted. Generated Go1.26.9 vulnerability caught; go.mod now requires Go1.26.10 and scanner is rerunning. Local emitted descriptions and auth env variable were checked.

## Foundation slices
OAuth/MCP transport and scoped SQLite snapshot layer precede compound ops commands. Shared interfaces are documented in agent tasks.

## Priority1 review
Three random safe commands passed help, preview and JSON checks. CLI OAuth login completed and actual api call me + remote tools returned valid JSON. No production data writes. Go1.26.10 vulnerability scan reports0 reachable vulnerabilities. Foundation packages and snapshot commands build green; compound ops implementation begins next.

## Foundation slice: snapshots and sync
- Built `internal/snapshots/{store,normalize,capture}.go` and table-driven `snapshots_test.go`; preserved CLI files `vista_snapshot.go`, `vista_sync.go`, focused `vista_snapshot_test.go`.
- Snapshot history stores exact operation, canonical non-pagination scope, effective projection, fetch timestamp, completeness, normalized original rows and metadata. CLI stamps opaque `auth_scope`; default DB delegates to the account-scoped `vistaDefaultDBPath`.
- `snapshot capture/list/show` plus bounded `sync --resources`, `--param`, `--resource-param`, `--global-param`, `--max-pages`, `--latest-only`, `--full`, and documented inbox `--since`. Unsafe writes, unsupported incremental filters, unknown resources and unselected per-resource parameters fail before network/DB.
- Real upstream IDs only enter generic mirror; scalar reports remain in history without invented IDs. Snapshot commit precedes generic upserts, avoiding nested SQLite write transactions. Read-only loaders do not create a missing mirror.
- Completeness comes from explicit totals/has_more or observed empty terminal pages on documented offset/skip collections. Limit-only truncation, max-pages stops, nonzero initial offsets or changing totals remain partial.
- Acceptance: mock profile capture asserted POST /v2/profiles/search, q=Acme preserved, two offset requests to explicit empty page, observed=1, mirrored=1, complete=true, same upstream ID12345 in generic SQL mirror, exact opaque auth_scope, no pagination in selection.
- Fresh verification PASS: `GOTOOLCHAIN=go1.26.10 go test -race -count=1 -v ./internal/snapshots ./internal/cli -run TestNormalize|TestSelectionScope|TestCapture|TestStoreHistory|TestStableID|TestVistaSnapshot|TestVistaSync`; `go build ./...`; `go vet ./...`. Full raw test output: `snapshot-foundation-tests.log`.
- Next slice: Priority1 review gate, then compound ops checks consuming Snapshot/List/Get/Compatible; no compound features implemented by this foundation slice.

## OAuth/MCP foundation slice (agent vista_oauth_runtime)
- Files: internal/vista catalog/auth/runtime/transport plus embedded official OpenAPI and operation mapping, focused tests, internal/cli/vista_auth.go, vista_client.go, vista_auth_test.go. No generated Go source modified.
- All93 official operations map to capability names and validate required/types/enums/additional fields using resolved request schemas; json.Number/integer inputs preserve precision.
- OAuth PKCE S256/state, loopback callback, independent callback/token timeouts, dynamic public registration or existingclient, no redirect replay, private atomic storage with ownership/ACL read checks; status never emits tokens.
- OAuth SessionID and ScopeKey partition local observations without revealing credential material; refresh preserves session identity.
- MCP initialize/notification/tool pagination/call supports JSON and streaming SSE, request-ID matching, typed rate-limit/protocol/isError failures, no hidden retry of mutations.
- Generated-client hook converts exact API2 HTTPS requests to official MCP when REST auth is absent; API keys and verifier origins stay on their original transport. GET/HEAD root health probe is credential-free pass-through.
- auth setup/login/status/logout and doctor/agent-context overlays preserve truthful OAuth presence/verification and optional REST metadata. Doctor verifies whoami only outside harness; all other generated diagnostics remain present.
- Behavioral acceptance: focused tests passed with race detector across schema mapping, PKCE/state rejection before exchange,0600 persistence, metadata/refresh/sessionidentity, redirect nonreplay, independent deadlines, JSON/SSE, pagination, tool errors401/429, unknowninput/path refusal, passthrough, harness no-launch, sanitized status and preserved doctor/context metadata. Raw output: pipeline/vista-runtime-tests.log.
- GOTOOLCHAIN=go1.26.10 go build ./... and go vet ./... passed. Parent separately owns live OAuth consent/read dogfood and final patch-manifest records.

## Custom thumbnail acceptance (existing approved media/post operations)
- Added internal/vista/thumbnails.go domain validation, called from ValidateInput and direct known-tool Runtime.Call. Existing commands and feature counts are unchanged.
- mediaCreate requires type=video for an explicit thumbnail; cover URL and frameoffset are exclusive;0seconds is retained as a valid explicit choice. mediaUpdate/postsSave also reject conflicting image/frame choices instead of silently choosing. Negative offsets and local/file URLs are rejected. Explicit postsSave customization.video_processing=false is rejected with a thumbnail; unspecified preferences are never modified.
-19 table cases validate choice semantics;6 mocked MCP tools/call cases assert exact customimage URL/frame fields and numeric0/2.75seconds survive the actual protocol request.5 invalid Transport cases assert zero network requests. Focal-race proof: pipeline/vista-thumbnails-tests.log. No live media upload, edit or publication ran.
- Limitations: URL syntax is not image MIME/reachability/size/aspectratio proof. mediaUpdate needs an image URL actually returned by findMedia; no fabricated hostname allowlist is used. The schema has no reliable Shorts/assetdimensions/byte-size context, so YouTube's under2MB rule, matching video aspectratio and Shorts restriction remain documented provider/asset checks.
- Official references inspected: https://support.vistasocial.com/hc/en-us/articles/11511396179995-How-to-customize-your-video-thumbnail-or-cover and https://support.vistasocial.com/hc/en-us/articles/5574842677659-How-to-publish-YouTube-Shorts-using-Vista-Social.

## Generator metadata repair
Initial generate failed at the hardcoded Go1.26.9 security gate before writing final metadata. The actual working module was corrected to Go1.26.10 and passed the fresh vulnerability scan. A separate metadata-only emission with --validate=false supplied canonical .printing-press.json/spec.json/manifest.json/tools-manifest.json without rewriting the implemented CLI. Working sources remain subject to fresh tests, vet, shipcheck and live dogfood; no validation result was fabricated.

## Phase3 completion
All102 absorbed paths and5 approved local checks resolve to exact Cobra leaves. Structural dogfood PASS:5planned/5found,0deadhelpers, test presence5packages, no issues. Removed7 unconsumed generated endpoint helpers (this API has only JSON POST routes and no path/query bindings). Source artifacts now include a documented-urls sidecar listing the actual official OAuth/MCP URLs already inspected, so host provenance is machine discoverable. No feature or body field intentionally deferred. Thumbnail writes remain protocol-mocked because live tests are read-only.

## Shipcheck fixes
The static verifier could not resolve children added through root.Find; attach the typed api call/operations children directly in newAPICmd and preserve the legacy api interface mode. CLI behavior tests cover both. The all-POST API cannot use the generator hidden GET tail scaffold, which had an empty resource list; remove that unsupported unit rather than inventing GET paths. Focused CLI tests/build pass. Standalone verify after cleanup:63/63,PASS,0critical.
