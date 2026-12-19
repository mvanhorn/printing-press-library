# Figshare CLI Brief

## API Identity
- Domain: open research repository (datasets, figures, preprints, posters, code, theses) with DOIs, run by Digital Science.
- Users: researchers, research data librarians, meta-scientists, data engineers and agents looking for citable datasets.
- Data profile: public read-only catalog. Articles (items) have versions, files (name, size, md5, mimetype, download_url), authors, categories, tags, license, DOI. Collections and projects group articles. Categories (~2,180 taxonomy nodes), licenses (7), item types (12) are small reference lists.
- Homepage: https://figshare.com (docs at https://docs.figshare.com/, OpenAPI 3.0.3 at https://docs.figshare.com/swagger.json)
- Data sources: none (single-service CLI)

## Reachability Risk
- None. `GET https://api.figshare.com/v2/articles?page_size=2` returns 200 JSON keyless; POST /articles/search returns 200 keyless. No bot protection observed.
- Probe-safe endpoint used: GET /licenses

## Spec decisions
- Official OpenAPI 3.0.3 (111 paths). Kept 23 public operations: articles list/search/get/versions/version/version files/embargo/confidentiality/files/file; collections list/search/get/versions/version/articles; projects list/search/get/articles; categories; licenses; item_types.
- Dropped: every /account/* path (OAuth), /token, /institution/hrfeed/upload, /symplectic/* (OAuth), /institutions/{id}/articles/filter-by (needs institution custom-field config), /altmetric/institutions (institution admin feature), and all download endpoints (/articles/{id}/download, version download, /file/download/{id}) per the brief: file metadata only, no bulk download.
- Search endpoints are POST with a JSON body but are read-only queries; treat as read-only in MCP.
- Search results embed HTML highlight tags (`<b>`) in titles: strip/sanitize before terminal output.

## Top Workflows
1. Find datasets on a topic: `search "soil nitrogen" --item-type dataset --published-since 2025-01-01`.
2. Resolve a DOI to its Figshare record and list its files with sizes and md5s (citation + reproducibility check).
3. Inspect a collection or project: every article inside, total file count and bytes.
4. Track what changed between versions of an article (files added/removed, metadata changes).
5. Browse the category taxonomy and license list to build filtered searches.

## Table Stakes
- Search with filters (item type, institution, group, published/modified since, order).
- Get article/collection/project detail, versions, files.
- List categories, licenses, item types.
- JSON output, pagination (page/page_size and offset/limit).

## Competitors
- rOpenSci rfigshare (R, account/upload-centric, archived). Figshare's own Python examples in docs. No maintained keyless CLI or MCP server for public browsing found.

## Data Layer
- Primary entities: articles, collections, projects, files (per article), categories, licenses.
- Sync cursor: `modified_since` on /articles; page-based paging.
- FTS/search: local FTS over article title, description, tags, authors for offline search of synced results. Local "not found" answers only after a complete unfiltered sync of that resource (track completeness per resource+filters).

## Product Thesis
- Name: figshare-pp-cli
- Why it should exist: keyless, agent-friendly reads of the Figshare public catalog with DOI resolution, file manifests (size/md5) and version diffs that the web UI and API do not give in one call.

## Build Priorities
1. Clean generated commands for the 23 public operations with sane flag names and examples using real fixture IDs (article 35232034).
2. `doi` resolve command, `manifest` (files across an article/collection/project with totals), `diff-versions`.
3. Local sync + FTS search with completeness tracking.
