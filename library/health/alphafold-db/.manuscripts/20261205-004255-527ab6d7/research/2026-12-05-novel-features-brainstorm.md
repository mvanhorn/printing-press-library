# Novel features brainstorm (subagent a235ed7496a2c613d, general-purpose, 2026-12-05)

## Customer model
- Priya, computational structural biologist (docking/MD prep): opens the AFDB entry, hovers to find low-pLDDT tails, hand-writes PyMOL/ChimeraX trim ranges, eyeballs the PAE PNG. 3-10 targets/week. Frustration: no tool turns the per-residue confidence JSON into contiguous trim ranges; domain placement trust comes from a PNG.
- Dev, bioinformatician on gene-list pipelines: AlphaFoldFetch/Biopython loops over 500-5000 accessions; v4 -> v6 file renames break or stale the pipeline; isoform records inflate counts. Frustration: nothing reports which accessions moved past the pinned version.
- Lena, variant-effect analyst: greps AlphaMissense CSVs per variant, then separately checks local pLDDT. Dozens of variants/week. Frustration: score and structural confidence live in two files.
- Sam, educator/student and agents: website lookups, MCP get_structure dumps 30 KB records. Frustration: no compact disordered-region or inter-domain confidence output.

## Candidates (pre-cut)
C1 regions (keep) | C2 trim (dup of regions --format pymol) | C3 missense (keep) | C4 residue (same join as missense <pos>) | C5 hotspots (keep) | C6 version-check (keep) | C7 drift (same as version-check --against-cache) | C8 pae --between (keep, fixture test) | C9 pae domains (scope creep) | C10 isoforms (thin wrapper) | C11 triage (overlaps batch) | C12 rank (weak pain) | C13 compare (speculative) | C14 card (re-presents confidence+files) | C15 coverage (unverifiable)

## Survivors and kills
### Survivors
regions 10/10, missense 9/10, version-check 9/10, pae 8/10, hotspots 7/10 (all hand-code). See absorb manifest transcendence table for How It Works / Evidence / Long Description.

### Killed candidates
| Feature | Kill reason | Closest surviving sibling |
|---|---|---|
| trim | duplicate of regions --format pymol | regions |
| residue | same join as missense <acc> <pos> | missense |
| drift | same as version-check --against-cache | version-check |
| pae domains | scope creep, poor verifiability | pae |
| isoforms | thin wrapper over prediction get --select | version-check |
| triage | overlaps absorbed batch | version-check |
| rank | weak pain, framework search covers it | regions |
| compare | speculative, score < 5 | pae |
| card | re-presents confidence + files | regions |
| coverage | undocumented fragment behaviour | version-check |

Orchestrator note: missense/hotspots read the per-model aa-substitutions CSV (amAnnotationsUrl) rather than /annotations, because the CSV carries per-substitution scores and classes; --against-cache dropped from version-check (no cache sync cursor), --pin kept.
