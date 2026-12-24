Manifest transcendence rows: 6 planned, 6 built. Phase 3 will not pass until all 6 ship.

# rubygems-pp-cli build log
- Generated 18 typed read endpoints (gems get/search/autocomplete/reverse-dependencies/owners, versions list/latest/get/contents/timeframe, attestations, downloads total/version, owners gems, profiles, activity latest/just-updated).
- Hand-built: health, compare, blast-radius, portfolio, adoption, lockfile check (shared helpers in internal/cli/rubygems_common.go, unit tests in rubygems_novel_logic_test.go).
- Rate limit: spec default_rate_limit 10 -> --rate-limit default 10 rps; novel fan-outs reuse the generated client sequentially and cap work (--max-scan, --limit; capped to 10 under dogfood).
- Fix during build: v2 contents.json returns an object keyed by path, not an array; compare decodes both shapes.
- Deferred: none. Dropped by policy: push, yank, owner add/remove/update, webhooks, api_key, profile/me, OIDC exchange (all need an API key and/or mutate).
- Generator notes: resourceIDFieldOverrides only received activity/versions from id_field; gems/owners resolve via the `name` fallback.
