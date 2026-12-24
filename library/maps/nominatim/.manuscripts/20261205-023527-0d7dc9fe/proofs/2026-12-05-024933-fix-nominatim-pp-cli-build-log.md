Manifest transcendence rows: 5 planned, 5 built. Phase 3 will not pass until all 5 ship.

# nominatim-pp-cli build log

## Built
- Generated endpoint commands (promoted to top level): geocode (/search), reverse (/reverse, float --lat/--lon), lookup (/lookup), details (/details), status (/status). All GET, mcp:read-only true.
- Policy plumbing (hand-authored):
  - internal/client/osmf_policy.go: IsPublicNominatim, policyRateLimit (clamps to <=1 req/s on nominatim.openstreetmap.org even with --rate-limit 0 or >1), Client.SetBaseURL re-applies the ceiling.
  - internal/client/client.go: New() routes rateLimit through policyRateLimit; responseCacheTTL raised 5m -> 24h (OSMF asks clients to cache).
  - internal/store/store.go: resourceIDFieldOverrides geocode/reverse/lookup -> place_id (generator left it empty).
  - User-Agent nominatim-pp-cli/0.1.0 from spec required_headers; NOMINATIM_BASE_URL override from generator.
- Transcendence (hand-code, all pp:data-source live, mcp:read-only true): batch, distance, where, freshness, server-diff. Shared helpers in internal/cli/novel_geo.go (coordinate parsing incl. DMS, haversine, bearing, /search and /reverse wrappers).
- Tests: internal/client/osmf_policy_test.go, internal/cli/novel_geo_test.go.

## Verified
- 3 uncached /search requests with --rate-limit 50 took 2.4s (clamp holds).
- distance Eiffel Tower -> Louvre = 3.2 km E; where 45.5152,-122.6784 -> "Downtown, Portland, Oregon, United States"; where --lat=-33.8568 --lon=151.2153 --level city -> "Sydney, New South Wales, Australia"; freshness age ~2m status 0; batch flags Springfield as low confidence; server-diff public vs public agrees.

## Deferred
- None. No skipped body fields (all GET).

## Generator limitations found
- resourceIDFieldOverrides emitted empty although every list item carries place_id (no `id`).
- Novel scaffolds default to mcp:read-only "false" even for read-only features.
