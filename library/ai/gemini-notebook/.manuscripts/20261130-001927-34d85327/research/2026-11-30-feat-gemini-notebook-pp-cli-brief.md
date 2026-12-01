# Gemini Notebook CLI brief

## API identity

- Product: [Gemini Notebook](https://notebook.google/). Official API: [Gemini Notebook API v1](https://developers.google.com/notebook/docs), public preview.
- Users: Researchers who keep a notebook of public references for a recurring briefing. They add URLs each week and verify which ones finished ingesting. Documentation maintainers who add Markdown and PDF revisions to a project notebook and check which material is already present. Automation operators who prepare and inventory notebooks across repeat runs and need stable results for downstream scripts.
- Data profile: notebooks with named source collections. Source state changes asynchronously. File media flows over HTTP and is meaningful only once processing completes.
- Contract: [Google Discovery v1](https://notebook.googleapis.com/$discovery/rest?version=v1), HTTP 200, covers eight methods. [REST reference](https://developers.google.com/notebook/reference/rest) confirms the surface. Standard HTTPS.
- Data sources: one service.

## Top workflows

1. Prepare a recurring research notebook, add a public URL or video, and verify ingestion before using it in Gemini Notebook.
2. Load a team's publishable Markdown or PDF reference and check processing outcomes without inspecting each source manually.
3. Inventory notebook and source metadata, narrowing the notebook collection by ownership and preserving pagination.
4. Resolve OAuth, quota project and preview-account issues before sending write requests.

## Reachability and auth

- [Authentication](https://developers.google.com/notebook/docs/authentication) requires Google OAuth and a consumer account during preview. ADC requests require the quota-project header. Read-only and read/write scopes are distinct.
- Local credential refresh returned a reauthentication error for both Cloud CLI and ADC. Project authorization requested separately. Source uploads and create/rename mutate data. The [roadmap](https://developers.google.com/notebook/docs/roadmap) lists deletion and retrieval from a notebook as future work.
- Use short-lived, memory-only bearer tokens from ADC, with an explicit token override for callers with their own OAuth flow. No browser session import. No secret material in proofs.
- [Sources](https://developers.google.com/notebook/docs/sources) documents raw simple uploads and the two-step resumable protocol. It flags client-library multipart uploads as unsupported. Sources are processed asynchronously.
- [Quotas](https://developers.google.com/notebook/docs/rate-limits) apply per user and project. Use bounded polling and preserve structured upstream errors.

## Table stakes and alternatives

- The [Google remote MCP](https://developers.google.com/notebook/docs/mcp) offers official notebook and source tools under the same auth. The [Google Python client](https://github.com/googleapis/google-api-python-client) builds from Discovery and can perform a simple media upload.
- [notebooklm-py](https://github.com/teng-lin/notebooklm-py) and [gemini-notebook-mcp-cli](https://github.com/jacob-bd/gemini-notebook-mcp-cli) show source addition, wait, and notebook management workflows. Their browser-RPC auth has had migration breakage ([Python issue](https://github.com/teng-lin/notebooklm-py/issues/1977), [MCP CLI issue](https://github.com/jacob-bd/gemini-notebook-mcp-cli/issues/269)).
- The [Printing Press catalog CLI](https://github.com/mvanhorn/printing-press-library/tree/main/library/ai/notebooklm) uses browser RPC and Chrome-session auth. This run uses the official API linked in the brief. Browser-only chat, Studio, and deletion cannot be ported to this endpoint family.

## Data layer

- Notebooks and sources, keyed by full resource names. A source's parent comes from its resource name. Pagination uses opaque page tokens and source pages are parent-specific. Clear local ownership/identity is required before offering cross-run stored inventory. Avoid capturing source bodies or private credentials.
- Pain points are fresh-token and quota setup, asynchronous ingestion, and repeated pagination or per-source checks across a notebook.

## Product thesis

- Name: Gemini Notebook `gemini-notebook-pp-cli`.
- Cover the official REST contract in scripts and agent workflows, including usable upload transport and source processing checks. Prefer a bounded, verifiable local workflow to undocumented browser functionality.

## Build priorities

1. Eight methods from Discovery with JSON and agent output, split into notebook and source commands.
2. OAuth and quota project wiring, structured errors, path and pagination correctness.
3. File upload support and a small set of repeatable workflow commands supported by the manifest.

The [Google Gemini API guide](https://ai.google.dev/gemini-api/docs) is a public example source used in the Gemini Notebook documentation.
