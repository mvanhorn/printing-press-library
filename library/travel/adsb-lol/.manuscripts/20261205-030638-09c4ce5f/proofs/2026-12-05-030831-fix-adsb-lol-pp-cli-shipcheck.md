# adsb-lol-pp-cli shipcheck

Loop 1: verify-skill FAIL (notable Use string advertised positionals), verify mock EXEC 2/3 on flight-legs, near-airport, notable, whois (no happy-args; mock airport without coordinates treated as not found).
Fixes: notable Use -> 'notable'; pp:happy-args on the 4 commands; near-airport not-found only when name and coordinates are empty; whois declares typed exit codes 0,3 and notes undecodable traces.
Loop 2:
```
Shipcheck Summary
=================
  LEG               RESULT  EXIT      ELAPSED
  verify            PASS    0         47.003s
  validate-narrative  PASS    0         2m16.301s
  dogfood           PASS    0         25.388s
  workflow-verify   PASS    0         46ms
  apify-audit       PASS    0         547ms
  verify-skill      PASS    0         1m4.766s
  scorecard         PASS    0         16.889s

Verdict: PASS (7/7 legs passed)
  Total: 86/100 - Grade A
```

Scorecard 86/100 Grade A (before and after). Live sample probe 6/6 novel commands pass.

Verdict: ship
