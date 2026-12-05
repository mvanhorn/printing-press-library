Acceptance Report: dexscreener
  Level: Full Dogfood (live, keyless, --allow-destructive; the only local write is snapshot's own SQLite history in the sandbox HOME)
  Tests: 168/168 passed, 95 skipped by the runner (framework-only commands and error paths on mutating local commands)
  Novel features checked: 6/6 (best-pool, price, screen, fresh, vet, snapshot); hollow features: none
  Failures: none
  Fixes applied: 4
    - CLI fix: tokens had no derivable inputs; added pp:happy-args and an Example
    - CLI fix: snapshot was dry-run only; annotated pp:live-happy-path (local SQLite write, free read-only API)
    - CLI fix: quote-side tokens in price/fresh now report the quote token's change and buy ratio
    - CLI fix: fresh keys lookup failures by chain and address
  Printing Press issues: 2
    - Generated GET command with a list path param and no spec example gets no Example or happy-args, so dogfood skips it entirely
    - Generated which.go is written without gofmt by the dogfood/shipcheck sync
  Gate: PASS

Review round 1 (PR #2568, Greptile): 5 findings fixed, each with a regression test
  - search: live search unwraps the `pairs` envelope (TestSearchExtractsPairsEnvelope)
  - bestPairForToken compares liquidity across base and quote sides (TestBestPairForTokenComparesBothSides)
  - best-pool reports the requested token's own USD price on quote-side pools (TestBuildBestPoolQuoteSidePrice)
  - vet swaps buys/sells for quote-side pools (TestBuildVetSwapsQuoteSideTrades)
  - snapshot is refused while DEXSCREENER_NO_LOCAL_DATA=1 (TestSnapshotBlockedWhenLocalDataDisabled)
  Re-dogfood after fixes: full live matrix 168/168 passed, 6/6 novel features, no hollow features. Gate: PASS

Review round 2 (PR #2568, Greptile): 1 finding fixed with a regression test
  - quote-side rows no longer derive a USD price change from the base/quote ratio; changeH1/changeH24 are null with note "price change unavailable for quote-side token" (TestQuoteSideRowsHaveNoDerivedChange)
  Re-dogfood after fix: full live matrix passed (see phase5-acceptance.json). Gate: PASS

Review round 3 (PR #2622, Greptile): 4 findings fixed plus sibling sweep, each with behavior tests
  - tokens, token-pairs, metas get/list-trending, token-boosts, community-takeovers, ads, and orders retain market and identifying fields under --agent/--compact (TestAgentCompactPreservesEndpointMarketFields)
  - novel commands use printJSONFilteredKeep so minority diff, suspect, tokenSide, note, and paidAt fields survive --agent/--compact on mixed batches (TestSnapshotMixedDiffAndSolanaCasePreservedInAgentMode, TestScreenMixedSuspectPreservedInAgentMode, TestBestPoolMixedQuoteSidePreservedInAgentMode, TestPriceAndFreshMixedQuoteSidePreservedInAgentMode, TestVetSellOnlyAndZeroTradesAndCancelledCTO)
  - chain-aware address comparisons preserve exact case on Solana and other case-sensitive chains while folding pure 0x hex EVM addresses (TestSplitAddressesDedupes, TestTokenSideQuoteAndFailedSet, TestMergeFeedItemsDedupes, TestSnapshotMixedDiffAndSolanaCasePreservedInAgentMode)
  - vet flags sell-only tokens (0 buys, positive sells) with sells_exceed_buys_2x, skips zero-trade tokens, and ignores cancelled/rejected communityTakeover orders (TestVetSellOnlyAndZeroTradesAndCancelledCTO)
  - novel commands validate inputs before user --dry-run and sanitize remote strings printed to terminals (TestNovelCommandsValidateInputsBeforeDryRun)
  Re-dogfood after fixes: full live matrix 168/168 passed, 6/6 novel features, no hollow features (see phase5-acceptance.json). Gate: PASS
