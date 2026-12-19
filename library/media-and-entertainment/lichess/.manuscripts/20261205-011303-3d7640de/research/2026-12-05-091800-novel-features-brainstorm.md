# Novel features brainstorm (subagent af44e80fc4eb6af1d, 2026-12-05)

## Customer model
- Priya, club player (rapid 1650): weekly Sunday review of rating movement and which openings lose points; cannot answer "my score with the Caro-Kann as Black over 100 rapid games" or "how many losses were flags" without spreadsheets.
- Marco, coach with 8 students: Monday progress checks per student; pre-league opponent scouting by color and head-to-head; 5+ page visits per player.
- Dana, streamer and arena organizer: "what's on Lichess now" before each stream across TV/streamers/tournaments/broadcasts; weekly arena recap with berserk stats done by hand.
- Agent answering chess questions: 3-6 calls per answer, NDJSON parsing, 0-based month in rating history, one-request-at-a-time limit.

## Candidates (pre-cut)
C1 scout (keep), C2 openings (keep), C3 trend (folds into scout), C4 form (keep), C5 versus (keep), C6 now (keep), C7 arena-recap (keep), C8 fide-gap (verifiability kill), C9 puzzle-today (wrapper kill), C10 rivals, C11 movers (scope kill), C12 prep (same as openings --color), C13 arena-history, C14 watching (wrapper kill), C15 clock (folds into form).

## Survivors and kills
### Survivors
| # | Feature | Command | Score | Buildability | Long Description | Persona |
|---|---------|---------|-------|--------------|------------------|---------|
| 1 | Player scouting report | scout <user> [--perf blitz] [--games 30] | 10/10 | hand-code | none | Marco, Agent |
| 2 | Opening scorecard | openings <user> [--color] [--perf] [--max 200] | 9/10 | hand-code | Use this command to break a player's results down by opening. Do NOT use this command for results by color, time control, termination or opponent-rating band; use 'form' instead. | Priya, Marco |
| 3 | What's on now | now | 9/10 | hand-code | none | Dana, Agent |
| 4 | Results breakdown | form <user> [--perf] [--max 100] | 8/10 | hand-code | Use this command for results by color, termination, time control or opponent-rating band. Do NOT use this command for per-opening results; use 'openings' instead. | Priya, Marco |
| 5 | Head-to-head | versus <a> <b> [--max 20] | 7/10 | hand-code | none | Marco, Agent |
| 6 | Arena recap | arena-recap <id> [--top 10] | 6/10 | hand-code | none | Dana |

### Killed candidates
| Feature | Kill reason | Closest surviving sibling |
|---|---|---|
| trend | same input/call as scout; folds in | scout |
| fide-gap | no keyless Lichess-to-FIDE link; name match is a guess | scout |
| puzzle-today | wrapper over puzzles daily | now |
| rivals | low weekly use; versus answers the specific question | versus |
| movers | needs snapshot history; empty on first run | now |
| prep | identical to openings --color | openings |
| arena-history | weak demand; tournaments played already lists | arena-recap |
| watching | wrapper over users status + games current | scout |
| clock | flag-loss folds into form | form |
