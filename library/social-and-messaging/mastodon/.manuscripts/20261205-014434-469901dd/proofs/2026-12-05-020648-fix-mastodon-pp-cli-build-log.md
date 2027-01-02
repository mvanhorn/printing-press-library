# mastodon-pp-cli build log
- Generated from internal YAML spec derived from abraham/mastodon-openapi, filtered to keyless public GETs (32 endpoints, 11 resources).
- Hand-built transcendence (all resolve via --help with `<path> [flags]` Usage): trends compare, thread, instance compare, tags pulse, digest (renamed from profile: collides with framework `profile`), tags cooccur, spread.
- Shared helper internal/cli/mastodon_novel.go: per-instance client (https only), status URL parsing, HTML stripping, acct domain, ranking.
- Edited generated sync.go defaultSyncResources: dropped public `timelines` (422 without login on mastodon.social), added trends-links and trends-tags.
- Boosts: thread and spread follow a reblog to the original status.
- dogfood novel_features_check: planned 7, found 7, missing none.
- Live smoke (2026-12-05): trends compare mastodon.social vs fosstodon.org, tags pulse, thread (6+ replies tree), digest Gargron (on mastodon.social), spread (14 boosters grouped by instance), instance compare, sync trends + tags cooccur.
