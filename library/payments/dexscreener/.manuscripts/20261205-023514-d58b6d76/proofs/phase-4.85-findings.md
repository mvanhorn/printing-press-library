# Phase 4.85 agentic output review: dexscreener-pp-cli

status: WARN (2 warnings), both fixed before Phase 5.

1. ranking (warning): `price` claimed deepest-pool pricing but /tokens/v1 returns one main pair per token (JUP priced from a $377K pool while best-pool picked $1.29M). Fixed: lists of up to 10 tokens now read every pool per token via /token-pairs/v1; longer lists use the batch endpoint and the output's `lookup` field says which mode ran. Help text and research.json description updated. Re-verified live: JUP now priced from the $1.29M pool.
2. format (warning): `ageHours` / `buyRatioH24` printed -1 when the API omits pairCreatedAt or there were no trades. Fixed: fields are now omitted when unknown.

snapshot was skipped by the sampler (needs --allow-destructive because it writes local history).
