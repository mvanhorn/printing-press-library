# Novel features brainstorm (subagent output, condensed audit copy)

## Customer model
- Dana, dispatch developer: assigns 20-80 daily jobs to 3-10 depots by drive time; today hand-reshapes table matrices.
- Priya, GIS analyst: ranks candidate sites by drive time from a reference point with thresholds; today notebook cells with routingpy.
- Sam, hobbyist trip planner: multi-stop errand loops; trip output indices don't map back to stop names; steps are nested maneuver JSON.
- AI agent: answers how far / how long / which is closest; raw responses are token-heavy and unlabeled.

## Candidates (pre-cut)
C1 closest, C2 eta, C3 directions, C4 assign, C5 tour, C6 detour, C7 reach (merged into closest --within), C8 meetup, C9 matrix, C10 trace, C11 snap, C12 alternatives, C13 geojson, C14 history, C15 compare-servers, C16 geocode.

## Survivors
| # | Feature | Command | Score | Buildability |
|---|---------|---------|-------|--------------|
| 1 | Closest-of-N ranking | closest | 8/10 | hand-code |
| 2 | Readable directions | directions | 8/10 | hand-code |
| 3 | Nearest-depot assignment | assign | 8/10 | hand-code |
| 4 | Ordered stop plan | tour | 7/10 | hand-code |
| 5 | Detour cost | detour | 6/10 | hand-code |

## Killed candidates
| Feature | Kill reason | Closest surviving sibling |
|---|---|---|
| eta | thin wrapper over route get --select | directions |
| reach | folded into closest --within | closest |
| meetup | occasional use, same pattern as assign | assign |
| matrix | table get + --csv already covers it | closest |
| trace | monthly use, no fixture traces, demo caps | tour |
| snap | N nearest calls breaks 1 req/s policy | closest |
| alternatives | thin wrapper | directions |
| geojson | route get --geometries geojson already | directions |
| history | no user-owned data | closest |
| compare-servers | two endpoints, monthly | directions |
| geocode | external service (Nominatim) | closest |
