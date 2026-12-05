# Novel features brainstorm (subagent output, condensed audit copy)

## Customer model
- Priya, university epidemiologist: weekly pulls 3-5 indicators for one WHO region, needs latest per country and Low/High intervals; frustration: hand-written group-by on TimeDim and manual region joins in rgho.
- Marcus, health data journalist: weekly answers rank / biggest-improvement / male-female gap questions; frustration: CSV download plus pivot tables for every question.
- Ada, AI agent: many short lookups; frustration: guessing codes and receiving huge mixed-sex, mixed-spatial fact tables.
- Sam, NGO data scientist: refreshes country profiles and region benchmarks; frustration: one endpoint per indicator and unknown Dim values cause silent empty filters.

## Candidates (pre-cut)
rank, latest, compare, trend, profile, benchmark, sex-gap, movers, describe, uncertainty, updated, income-groups, resolve, outliers (14 total). See survivors and kills.

## Survivors and kills
### Survivors
See transcendence table in the absorb manifest (rank 10, compare 9, profile 8, benchmark 7, describe 7, sex-gap 6, movers 6; all hand-code, live data source; shared fetchFacts + latestPerSpatial helper).

### Killed candidates
| Feature | Kill reason | Closest surviving sibling |
|---|---|---|
| latest | rank without sorting | rank |
| trend | compare with one country | compare |
| uncertainty | speculative; Low/High better as columns | profile |
| updated | ~3,100 fetches; no last-updated field on Indicator | describe |
| income-groups | thin rename of a facts filter | benchmark |
| resolve | duplicates framework search and --country resolution | rank |
| outliers | unverifiable statistical interpretation | rank |
