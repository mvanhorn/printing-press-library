# Piloterr novel-features brainstorm (subagent output, 2026-12-05)

Personas: Camille (growth ops, lead enrichment), Mehdi (SEO consultant, weekly rank check), Sofia (e-commerce pricing analyst), Theo (AI engineer, agent/RAG page fetching).

Candidates (17): fetch, enrich, cost, history, spend, serp track, rank, serp pages, price track, price compare, leads, companies, probe, collect, reviews, property compare, hiring.

## Survivors (score, breakdown DomainFit/Pain/Feasibility/Research)
- fetch 10 (3/3/2/2), enrich 10 (3/3/2/2), cost 9 (3/2/2/2), serp track 8 (3/2/2/1), serp pages 8 (3/2/2/1), price track 7 (2/2/2/1), history 7 (2/2/1/2)

## Killed
| Feature | Kill reason | Closest surviving sibling |
|---|---|---|
| spend | Duplicates history --credits plus the absorbed usage endpoint | history |
| rank | Same input surface as serp track --domain | serp track |
| price compare | Fuzzy cross-retailer matching (LLM dependency), 6 credits per query | price track |
| leads | Covered by enrich --from file and absorbed batch credit cap | enrich |
| companies | Field normalization across 6 heterogeneous sources is fragile; enrich --csv covers export | enrich |
| probe | Thin wrapper over antibot, absorbed by fetch --start auto | fetch |
| collect | Reimplements absorbed batch and wait | serp pages |
| reviews | Summaries need an LLM; mechanical version is one endpoint call | enrich |
| property compare | No persona; address cannot be joined across portals without per-portal URLs | price track |
| hiring | Speculative, no evidence in the brief | enrich |

## Live verification budget (about 9 credits)
fetch example.com via crawler (1), enrich --sources company,linkedin on one domain (2), serp track one query twice (2), serp pages --top 1 (2), price track B09DFCB66S (1), cost --balance via /v2/usage (0). history and all diffs verified offline with seeded snapshots.
