# Novel features brainstorm (subagent a216f8fb54ac0e02f)
## Customer model
Priya (research data librarian auditing DOIs), Marco (computational biologist reproducing analyses, version drift and md5 checks), Lena (meta-scientist/agent builder running topic sweeps with category/license filters), Dev (data engineer building collection manifests for pipelines).
## Candidates (pre-cut)
C1 doi, C2 manifest, C3 diff-versions, C4 verify, C5 cite, C6 reuse-check, C7 find, C8 taxonomy, C9 new, C10 related, C11 overlap, C12 author (local), C13 trends (local), C14 access-check, C15 largest.
## Survivors
manifest 9, doi 9, diff-versions 9, verify 8, find 8, reuse-check 7, cite 7 (all hand-code, live except verify computed+live).
## Killed
taxonomy (folded into find --list-categories), new (wrapper of find --since), related (external DOIs), overlap (no demand), author (needs full detail sync), trends (sync-completeness dependent), access-check (dup of reuse-check), largest (manifest sorted).
