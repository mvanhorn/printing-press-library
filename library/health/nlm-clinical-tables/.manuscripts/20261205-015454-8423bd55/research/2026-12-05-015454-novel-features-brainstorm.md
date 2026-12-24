# Novel features brainstorm (subagent af1a21bf1ea854249, first print)

## Customer model
- Priya, coding/billing analyst: validates and names every ICD-10-CM/HCPCS code in a weekly claims/denial file; frustration is resolving codes one by one and catching bad ones by eye.
- Marcus, EHR/form builder: needs LOINC code + answer list and RxTerms strengths/RXCUIs for forms; frustration is two or three hand-stitched calls and array zipping.
- Dana, research data manager: builds cohort value sets and maps legacy ICD-9/consumer terms to ICD-10; frustration is silent truncation at the 7,500/10,000 caps and manual ICD-9 bridging.
- Agent builder: an LLM agent must turn text or unknown codes into standard codes; frustration is not knowing which of 26 tables/field names applies.

## Candidates (pre-cut)
1 find (keep), 2 resolve (keep), 3 lookup (merge->resolve), 4 identify (keep), 5 tables (keep), 6 loinc expand (keep), 7 rxterms expand (keep), 8 codeset (keep), 9 crosswalk (keep, low-confidence), 10 validate (merge->resolve), 11 units check (merge->resolve), 12 npi verify (merge->resolve), 13 gene dossier (killed in cut), 14 local cache (behavior), 15 HPO-disease linker (cut: no linking field), 16 code-change watch (cut: no change feed), 17 note suggester (cut: LLM).

## Survivors
See the transcendence table in the absorb manifest (8 rows, all hand-code, scores 6-8/10).

## Killed candidates
| Feature | Kill reason | Closest surviving sibling |
|---|---|---|
| lookup | same mechanics as resolve with one arg | resolve |
| validate | duplicate of resolve --fail-on-unknown | resolve |
| units check | duplicate of resolve ucum | resolve |
| npi verify | folded into resolve npi alias | resolve |
| local code cache | internal behavior, API already cacheable | resolve |
| gene dossier | no genomics persona/workflow in brief | find |
| HPO-disease linker | no linking field; external service needed | find |
| code-change watch | no change feed; scope creep | codeset |
| note-to-codes | LLM dependency | find |
