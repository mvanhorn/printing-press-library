# Novel features brainstorm (subagent output, condensed audit trail)

## Customer model
- Priya, nf-core-style pipeline author at a genomics core: turns study/sample/run accessions into FTP manifests/samplesheets weekly; frustrated by semicolon-joined paired-end fastq_ftp cells and no total size.
- Marco, ML dataset builder: sizes datasets by counting matches across facet values weekly; frustrated that the Portal API has no facets and bad field names fail opaquely.
- Aisha, data curator: triages mixed accessions from papers weekly; frustrated that she cannot tell what an accession is and what metadata is missing in one step.

## Candidates (pre-cut)
C1 runs-for (keep), C2 fields check (keep), C3 tally (keep), C4 resolve (keep), C5 audit (keep), C6 fresh (wrapper), C7 tree (cosmetic), C8 lineage (wrapper of relations), C9 size (folded into runs-for), C10 samples-matrix (wrapper), C11 diff (needs bespoke sync), C12 fetch (operator forbids download), C13 mirrors (external service), C14 ask (LLM dependency).

## Survivors and kills
### Survivors
runs-for 9/10, fields check 8/10, tally 8/10, resolve 7/10, audit 6/10. All hand-code, pp:data-source live.
### Killed candidates
| Feature | Kill reason | Closest surviving sibling |
|---|---|---|
| fresh | thin wrapper of search with first_public date | tally |
| tree | flat search already returns hierarchy | resolve |
| lineage | rename of relations taxon (absorbed) | resolve |
| size | duplicates runs-for byte summary | runs-for |
| samples-matrix | equals search --fields --csv | audit |
| diff | needs bespoke sync, monthly use | audit |
| fetch | operator: no bulk download | runs-for |
| mirrors | external service | runs-for |
| ask | LLM dependency | fields check |
