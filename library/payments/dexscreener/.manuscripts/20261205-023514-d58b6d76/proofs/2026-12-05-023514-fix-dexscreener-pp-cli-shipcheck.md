# dexscreener-pp-cli shipcheck

Verdict: ship. Loop 2 of 2.
Loop 1 failed dogfood: path validity (string-concatenated /tokens/v1/ path) and one dead generated helper (retainCLIQueryParams). Fixed: novel commands now fill documented path templates; dead helper removed.

```
Shipcheck Summary
=================
  LEG               RESULT  EXIT      ELAPSED
  verify            PASS    0         35.818s
  validate-narrative  PASS    0         489ms
  dogfood           PASS    0         9.086s
  workflow-verify   PASS    0         42ms
  apify-audit       PASS    0         121ms
  verify-skill      PASS    0         43.711s
  scorecard         PASS    0         23.473s

Verdict: PASS (7/7 legs passed)
  Total: 95/100 - Grade A
```

Behavioral sample (live, 2026-12-05): best-pool JUP -> 30 pools, best liquidity $1.3M, spread 3.88%; price SOL+JUP -> both priced from deepest pair; screen WETH --min-liquidity 100000 sorted by volume; vet JUP -> 30 pools, 1 cancelled tokenAd, no flags; fresh --chain solana -> 61 surfaced tokens enriched; snapshot --diff twice -> second run diffs against first.
