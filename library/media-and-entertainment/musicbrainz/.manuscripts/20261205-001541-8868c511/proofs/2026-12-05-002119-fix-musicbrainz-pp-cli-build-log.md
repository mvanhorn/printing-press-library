Manifest transcendence rows: 8 planned, 8 built. Phase 3 will not pass until all 8 ship.

# musicbrainz-pp-cli build log

## Built
- Generated: 37 typed GET endpoints across artist, release, release-group, recording, label, work, area, event, place, instrument, series (search/get/list), url (get/lookup), genre (all/get), isrc, iswc, discid (promoted top-level).
- Hand-coded transcendence (8/8): discography, tracklist, credits, match, resolve, members, versions, xref.
- Hand-coded absorbed: cover (Cover Art Archive, own 1 req/s limiter, verify-env guard, release -> release-group fallback).
- Shared helpers: internal/cli/mb_helpers.go (+ mb_helpers_test.go, 6 table-driven tests).
- Rate-limit compliance: default --rate-limit pinned to 1.0 (was auto, which would ramp to the advertised x-ratelimit budget and exceed the documented 1 req/s per IP); MCP server default 1.0 (was 2); 503 responses now call limiter.OnRateLimit() since MusicBrainz signals overrun with 503 not 429. User-Agent "musicbrainz-pp-cli/0.1.0 ( https://github.com/mvanhorn/printing-press-library )" and Accept: application/json via spec required_headers.
- match: server-side dur:[a TO b] window when --duration is set, 100-candidate page, rank by API score, duration delta, official status, release-count bonus (canonical studio take ranks first).
- resolve: www-prefix toggle retry for exact-match URL lookups.
- members: merges per-instrument "member of band" relations per person.

## Deferred / dropped
- Dropped (needs OAuth, read-only scope): tag/rating submission, private collections, user-tags/user-ratings/user-genres includes.
- No skipped request bodies (all GET).

## Generator limitations found
- Generate's go test gate flaked with a shared ~/.cache Go build cache under parallel lanes (linker "cannot open file .../go-build/..." and "package internal/chacha8rand is not in std"); passed with a lane-private GOCACHE.
- Auto rate-limit mode trusts x-ratelimit-* headers; for APIs whose documented per-IP limit is lower than the advertised header budget (MusicBrainz: 1 req/s vs x-ratelimit-limit 400), the spec has no field to declare a hard ceiling, so root.go/tools.go defaults were hand-edited.
