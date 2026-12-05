### Absorbed (match or beat everything that exists)
| # | Feature | Best Source | Our Implementation | Added Value |
|---|---------|-----------|-------------------|-------------|
| 1 | Get user public profile | berserk users.get_public_data / lichess-mcp get_user_profile | (generated endpoint) users get | --select, agent JSON, keyless |
| 2 | Users realtime status by ids | berserk users.get_realtime_statuses | (generated endpoint) users status | batch ids, online/playing flags |
| 3 | Top-10 leaderboards all perfs | berserk users.get_all_top_10 | (generated endpoint) users top-all | one call |
| 4 | Leaderboard top N per perf | berserk users.get_leaderboard | (generated endpoint) users leaderboard | nb + perfType |
| 5 | Rating history | berserk users.get_rating_history / lichess-mcp get_rating_history | (generated endpoint) users rating-history | JSON |
| 6 | Perf stats per variant | berserk users.get_performance_statistics | (generated endpoint) users perf | |
| 7 | User activity feed | berserk users.get_activity_feed | (generated endpoint) users activity | |
| 8 | Live streamers | berserk users.get_live_streamers | (generated endpoint) users streamers | |
| 9 | Crosstable head-to-head | berserk users.get_crosstable | (generated endpoint) users crosstable | |
| 10 | Username autocomplete | berserk users.autocomplete | (generated endpoint) users autocomplete | |
| 11 | Export one game | berserk games.export / lichess-mcp | (generated endpoint) games export | JSON with moves/clocks/opening |
| 12 | Export user games (NDJSON) | berserk games.export_by_player / lichess-mcp get_user_games | (generated endpoint) games user | NDJSON handled, max/perfType/since filters |
| 13 | User current game | berserk games.get_ongoing | (generated endpoint) games current | |
| 14 | Daily puzzle | berserk puzzles.get_daily / lichess-mcp get_daily_puzzle | (generated endpoint) puzzles daily | |
| 15 | Puzzle by id | berserk puzzles.get | (generated endpoint) puzzles get | |
| 16 | Storm dashboard | berserk puzzles.get_storm_dashboard | (generated endpoint) puzzles storm | |
| 17 | TV channels | berserk tv.get_current_games | (generated endpoint) tv channels | |
| 18 | TV channel best games | berserk tv.get_best_ongoing | (generated endpoint) tv games | NDJSON |
| 19 | Current arena tournaments | berserk tournaments.get | (generated endpoint) tournaments list | |
| 20 | Arena info / results / games / teams | berserk tournaments.get_tournament / stream_results / export_arena_games | (generated endpoint) tournaments get/results/games/teams | NDJSON handled |
| 21 | User tournaments played / created | berserk tournaments.tournaments_by_user | (generated endpoint) tournaments played/created | |
| 22 | Swiss info / results / games / TRF | berserk tournaments.get_swiss / stream_swiss_results | (generated endpoint) swiss get/results/games/trf | |
| 23 | Team swiss / arena tournaments | berserk teams | (generated endpoint) teams swiss/arena | |
| 24 | Broadcasts official + top | berserk broadcasts.get_official / top | (generated endpoint) broadcasts list/top | |
| 25 | Broadcast players / standings | berserk broadcasts | (generated endpoint) broadcasts players/standings | |
| 26 | FIDE player / ratings / search | berserk fide | (generated endpoint) fide get/ratings/search | |
| 27 | Simuls | berserk simuls.get | (generated endpoint) simuls list | |
| 28 | Team get / all / search | berserk teams | (generated endpoint) teams get/all/search | |
| 29 | Cloud eval of a FEN | berserk analysis.get_cloud_evaluation | (generated endpoint) analysis cloud-eval | |
| 30 | Online bots | berserk bots.get_online_bots | (generated endpoint) bots online | |
| 31 | Offline game sync + FTS search | (none) | lichess-pp-cli sync / search | local SQLite |
Dropped (need OAuth, per brief): account, board/bot play, challenges, studies, puzzle activity/dashboard/next, opening explorer, team members/requests, external engine, messaging, all writes.
