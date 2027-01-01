Manifest transcendence rows: 6 planned, 6 built. Phase 3 will not pass until all 6 ship.

- P0: generator data layer kept as emitted. Client patched: application/x-ndjson responses are decoded into a JSON array (generator wrapped them as a base64 binary envelope).
- P1: all 30 absorbed endpoint rows emitted by the generator (users/user/player/games/game/puzzle/storm/tv/tournament/swiss/team/broadcast/fide/simul/streamer/crosstable/cloud-eval/bot). sync/search framework commands present.
- P2: scout, openings, form, versus, now, arena-recap hand-coded (internal/cli/*.go + lichess_games.go shared helpers), all pp:data-source live, verify-friendly RunE, partial-failure reporting in scout/now/arena-recap, dogfood curtail in arena-recap.
- Tests: lichess_games_test.go (0-based month trend, result/side, W/D/L scoring, rating band). go test ./... and go vet ./... green.
- Live check 2026-12-05: all six commands returned real data; /api/user/{u}/rating-history currently returns [] for every user (Lichess-side), scout reports it under fetch_failures.
