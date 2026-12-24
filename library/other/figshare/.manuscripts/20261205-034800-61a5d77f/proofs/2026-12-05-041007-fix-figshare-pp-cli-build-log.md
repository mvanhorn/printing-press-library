Manifest transcendence rows: 7 planned, 7 built. Phase 3 will not pass until all 7 ship.

# figshare-pp-cli build log

## Built
- Generated: 23 public read-only endpoints (articles list/search/details/versions/files/embargo/confidentiality; collections list/search/details/versions/articles; projects list/search/details/articles; categories; licenses; item-types). Search POSTs marked x-pp-mutation: false so they are read-only in MCP.
- Novel (hand-code, all live, mcp:read-only): doi, manifest, diff-versions, verify, find, reuse-check, cite. Shared helpers in internal/cli/figshare_common.go (ref parsing for ids/DOIs/figshare URLs, DOI lookup via doi/resource_doi filters, paginated file and container listing, highlight-HTML stripping, terminal scrubbing).
- Tests: internal/cli/figshare_novel_test.go (ref parsing, HTML cleaning, version diff incl. empty-diff [] marshaling, reuse policy, citation formats, item-type/category resolution, local md5 verify, target arg parsing).

## Decisions / deviations
- find: no --license flag. Figshare's public search has no license filter and the public detail endpoint returns null license for many items, so a license filter could not be verified. reuse-check covers license policy instead and reports missing licenses as "unknown".
- reuse-check uses article detail is_embargoed/is_confidential flags rather than per-version embargo/confidentiality endpoints (same data, one call per item).
- verify and reuse-check exit 0 by default; --fail-on-mismatch / --fail opt into exit 6 (documented with pp:typed-exit-codes "0,6").
- Fan-out commands cap container scans with --max-articles (200 default, 10 under dogfood) and report truncated + fetch_failures.

## Deferred
- None of the approved rows. Local-store analytics candidates (author, trends) were killed at the absorb gate.

## Generator limitations seen
- Warning: dependent sync on articles_files (/articles/{article_id}/versions/{version_id}/files) has 2 placeholders, 1 bindable; generator asks for x-pp-sync-walker key_param.
- Path-derived subcommand names are awkward (articles files article, articles versions article-details).
- Upstream: Figshare public API returns license {value:null} and empty categories for many articles.
