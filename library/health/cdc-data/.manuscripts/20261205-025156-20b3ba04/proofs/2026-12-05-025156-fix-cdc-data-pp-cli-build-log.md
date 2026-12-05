# cdc-data build log
- Spec: internal YAML, 5 resources (datasets, categories, tags, views, rows). categories/tags/rows marked syncable: false; datasets id_field resource.id.
- Hand-built novel commands (all live-verified 2026-12-05): overdose, nndss, values, places, fresh, covid, datasets with-column. Shared helpers in internal/cli/cdc_novel_helpers.go.
- All novel commands carry mcp:read-only true and a pp:data-source annotation (live; with-column local).
- Generator issues hit: endpoint-level syncable:false ignored for sub-endpoints whose path extends a sibling's path (/api/catalog/v1/domain_categories became sync resource "datasets"); path param {dataset_id} auto-created a dependent rows sync off the datasets table (renamed to {id}); "profile" novel name collides with framework command (renamed values).
- NNDSS national row spelled "US RESIDENTS" (2022) vs "U.S. Residents" (2026): handled with IN clause.
