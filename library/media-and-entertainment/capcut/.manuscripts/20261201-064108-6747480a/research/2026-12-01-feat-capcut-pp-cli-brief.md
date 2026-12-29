# CapCut Creation CLI

## API Identity

- Domain: [CapCut Creation MCP](https://www.capcut.com/api/external_mcp), the server shipped in CapCut's official Codex plugin 0.3.3.
- Product: [CapCut in ChatGPT](https://www.capcut.com/mcp/chatgpt) and [CapCut × Codex](https://www.capcut.com/tools/capcut-x-codex). The announcement [on X](https://x.com/capcutapp/status/2127465785681658295) points to the integration. X returned 403 to the initial fetch. The official X oEmbed service confirmed the source post from CapCut dated 2026-11-30 and its plug-in availability announcement. CapCut's newsroom independently confirms availability.
- Users: social editors repeatedly search for short-form templates and music/effects to prepare a pitch or a cut. Video producers turn supplied clips into rough cuts and hand the editable result to an editor. Producers budgeting AI assets need to check quoted credit use before commissioning variants.
- Data: template searches return a server-side search ID, and the catalog exposes an explicit polling tool. Asset transfer, AI editing, generation, and draft reads use their own IDs and contracts. The server inventory contains 36 tools as of 2026-12-01.

## Reachability Risk

- `initialize` and `tools/list` return HTTP 200 SSE without a token. The initialized notification returns HTTP 202. The server identified itself as `capcut_creation` v1.15.17 and negotiated MCP 2025-06-18.
- Profile, material search, template search, and generation estimates returned HTTP 200 containing MCP `isError=true` plus an OAuth challenge without account authorization. Inspect JSON-RPC and MCP semantics independently of HTTP status.
- The official protected-resource and authorization metadata both return HTTP 200. OAuth scope `capcut:mcp`, public client registration, S256 PKCE, and refresh are advertised. A fresh loopback public-client registration returned HTTP 201 and its authorizer redirected to the CapCut login page with HTTP 302. The probe stopped before login. No account tokens were captured and no authenticated tool results were verified.
- CapCut [documents platform and regional variation](https://www.capcut.com/resource/how-to-use-capcut-in-chatgpt). The in-product directory install is documented as US only. This does not establish eligibility in Mexico for the direct OAuth client.
- Some tool parameters select a supported product host. The standalone client must pass truthful context and handle any unsupported-host response. Some editing/generation operations depend on interactive cards and exact pending server state.
- Targeted GitHub issue searches for 403, blocked, broken, deprecated and rate limit surfaced no matching issues in the two community comparator repos. This is not evidence for availability of this MCP service.

## Top Workflows

1. Before assembling a vertical content batch, an editor searches text-based template inspiration, polls the search, and selects a template with an editor link.
2. Before handing off a cut, an editor searches CapCut's catalog for matching music, transitions, filters, effects, and other assets to build a shortlist.
3. A producer starts from three uploaded clips, gives a duration and story brief, reviews the pending editing plan, and returns a working editable draft for desktop refinement.
4. A producer estimates credits and reviews generation parameters for image or video variants before any paid operation.
5. An automation operator checks account connectivity and tool availability before a workflow consumes credits or uploads footage.

Source for the workflows: CapCut's official [plugin package](https://sf16-sg.tiktokcdn.com/obj/eden-sg/962370eh7nupenuhbo/capcut_codex_plugin/plugins_v33.zip) review cases and the live MCP tool schema in this run.

## Table Stakes

- Official plugin: template exploration, material search, edit planning, media upload, draft snapshots, generation and captions. CapCut documents editing and generation functionality that varies by host. Some actions require credits or subscription.
- [Community capcut-cli](https://github.com/renezander030/capcut-cli) manipulates local desktop draft JSON and provides timeline authoring and inspection. It is a comparator for editability and local ergonomics.
- [Community capcut-sdk](https://github.com/clipcraft-labs/capcut-sdk) describes a different desktop API surface for catalog queries; its README cautions about authenticated endpoints.
- [mcporter](https://github.com/steipete/mcporter) is installed locally and already supports generic MCP list, call and OAuth. A dedicated Go CLI should earn its place by handling CapCut-specific search lifecycle, making scoped outputs stable for scripting, and validating workflow inputs.

## Data Layer

- Search results, explicitly retained shortlists, and opaque vendor task/draft IDs may be persisted with retrieval time. Account tokens belong in a protected credential store. Search caches should be scoped to an account when used.
- No paginated account-wide list or trustworthy incremental cursor was demonstrated for templates, drafts, or generation. A cache can cover executed queries and user-approved snapshots. Temporary URLs, capability tokens and upload credentials are excluded from persistence.
- FTS or SQLite is valuable for saved shortlists if stable display fields are confirmed after OAuth.

## Codebase Intelligence

- Live transport is Streamable HTTP using JSON-RPC and SSE. One POST URI handles discovery and calls, so an OpenAPI operation-per-tool wrapper would misrepresent the wire protocol. Use the live MCP JSON Schema contracts and a Go MCP transport.
- Public OAuth metadata supplies the real resource, issuer, scope and registration endpoints. Registration and authorize entry were tested. Token exchange, refresh, authenticated platform selection, business responses, and credits remain to be verified.
- The catalog has 36 tools across profile, template/material search, assets, AI editing, captions, draft sync, image/video generation, billing, interactive cards and previews. Tool annotations alone do not authorize state-changing operations.

## Product Thesis

- Name: capcut-pp-cli.
- A terminal client for the official CapCut Creation service, with repeatable CapCut-specific workflows and an auditable boundary before uploads, draft writes and credit spends.

## Build Priorities

1. Direct OAuth PKCE login, account status, MCP discovery and robust transport.
2. Template and material search, draft snapshot reads, and generation quotes after authenticated response verification.
3. Evaluate rough-cut handoff against approved test footage and the original plan approval flow. Any stateful or billable action needs explicit authorization for live testing.

## Comparator Notes

- The open-source [mcp-cut server implementation](https://github.com/drhema/mcp-cut/blob/main/src/mcp_cut/server.py) calls local draft functions directly. Its draft file editing tools do not extend the documented remote MCP catalog.
- The [CapCut OAuth report #58808](https://github.com/openai/codex/issues/58808) and [OAuth discovery report #47756](https://github.com/openai/codex/issues/47756) describe prior Windows Codex failures with the official MCP. These demonstrate OAuth-client interoperability risk, not observed failures in this macOS lifecycle probe. Avoid duplicating the OAuth resource parameter.
- Two comparator provenance routes were tried. DeepWiki returned HTTP 429 for mcp-cut. Direct source was read instead.
