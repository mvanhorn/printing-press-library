# nlm-clinical-tables-pp-cli shipcheck

## Loop 1
- Verdict FAIL (2/7 legs): validate-narrative (stale build/stage binary lacked new flags), verify-skill (identify Use string "<code...>" parsed as 1 arg). verify 100% (60/60). Scorecard 91/100 A.
## Fixes
- identify Use -> "identify <code> [more-codes...]".
- Rebuilt build/stage binaries from current source.
- Removed generator-emitted dead helpers (endpointPositionalArgs, retainCLIQueryParams, booleanSpaceFormPositionalErr, endpointArgsUsageErr, retainExplicitQueryParams, booleanNoValueFlags, endpointUsageLine) in cascade until dogfood reports 0.
## Final (loop 3)
- shipcheck exit 0, 7/7 legs PASS.
- verify: 100% (60/60, 0 critical) before and after.
- scorecard: 91 -> 95/100 Grade A. Live sample probe 8/8 novel commands pass.
- Behavioral spot checks (live): icd10cm --terms diab (487 total, named items); resolve icd10cm E11.9 E119 ZZZ99 (2 found incl. undotted, 1 unknown; --fail-on-unknown exits 3); identify 2345-7 HP:0001250 E11.9 rs7412 hello (4 matched, free text flagged unrecognized); find asthma (6 tables grouped); loinc expand 45592-3 (answer list inlined); rxterms expand lipitor (4 strength rows with RXCUIs); codeset icd10cm --prefix E11 (87 codes, not truncated); crosswalk 250.00 (E11.9 suggested, ICD-9 name attached).

Verdict: ship
