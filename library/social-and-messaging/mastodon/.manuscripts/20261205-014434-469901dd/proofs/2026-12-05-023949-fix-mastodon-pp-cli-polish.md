# Polish (phase 19) mastodon-pp-cli
Scorecard 95 -> 95 (MCP Desc Quality 7 -> 10); verify 100% -> 100%; gosec (hand-written) 4 -> 0; tools-audit 3 -> 0; live matrix exercised 7/7.
Fixes: Close errors handled (tags_cooccur.go, mastodon_novel.go); instance compare omits rules/public_domain_blocks/translation_source_languages when the endpoint fails instead of reporting 0, and reports declared_languages codes; mcp-descriptions.json overrides for custom-emojis_list, instance_privacy-policy, instance_rules + mcp-sync; PII allowlist for the public Gargron (on mastodon.social) example handle; gofmt.
Retro candidates (generator): 48 gosec findings in generated files; --compact strips instance rules to id; TTY card header/order instability; Remote Transport and Cache Freshness need spec changes.
ship_recommendation: ship
Live dogfood re-minted after polish: see phase5-acceptance.json.
