# Phase 4.95 local code review: dexscreener-pp-cli

Autofix summary: 13 findings autofixed in place across 2 rounds (round 1: 11, round 2: 2). The diffs in internal/cli/{dex_market,price,fresh,vet,snapshot,screen}.go, internal/store/store.go and internal/cli/helpers.go are the record.

Template-shape retro candidates:
- internal/cli/sync.go and internal/store/store.go: the generator emits two resourceIDFieldOverrides maps. x-resource-id composite IDs for /tokens/v1, /token-pairs/v1 and /latest/dex/pairs did not reach either map. Only store.go is read at runtime, so a fix in sync.go alone is silently dead. Fixed in place here (both maps), but this is a generator gap.
- internal/cli/helpers.go: retainCLIQueryParams was emitted as dead code and dogfood flags it. Deleted here; the template still emits it plus a comment that refers to it.
- internal/cli/promoted_tokens.go: no Example or pp:happy-args for /tokens/v1/{chainId}/{tokenAddresses}, so live dogfood skipped the whole command ("required inputs are not derivable"). Added by hand.
- internal/cli/which.go: dogfood/shipcheck re-syncs it without gofmt.

Out-of-scope retro candidates: none.

Surface-to-user findings: none.

Convergence outcome: findings cleared at round 2 (round-2 reviewer confirmed all round-1 fixes; its 2 new findings were fixed and verified live).

Review path chosen: direct subagent dispatch (Agent tool, general-purpose reviewer, two rounds). /simplify skipped under the overnight time box; agent decision under overnight batch authorization (2026-12-05), lane policy rev 2.
