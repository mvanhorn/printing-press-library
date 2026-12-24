### Absorbed (match or beat everything that exists)
| # | Feature | Best Source | Our Implementation | Added Value |
|---|---------|-----------|-------------------|-------------|
| 1 | Player profile by id | asusevski MCP get_player_by_id | (generated endpoint) players get | --select, agent JSON, throttled |
| 2 | Player win/loss with filters | hkaanengin MCP get_player_win_loss | (generated endpoint) players wl | all spec filters as flags |
| 3 | Player recent matches | asusevski MCP get_player_recent_matches | (generated endpoint) players recent-matches | compact table |
| 4 | Player match history with filters | pyopendota get_player_matches | (generated endpoint) players matches | spec filters |
| 5 | Player heroes played | hkaanengin MCP get_heroes_played | (generated endpoint) players heroes | |
| 6 | Player peers | asusevski MCP get_player_peers | (generated endpoint) players peers | |
| 7 | Player pros played with | pyopendota | (generated endpoint) players pros | |
| 8 | Player totals | asusevski MCP get_player_totals | (generated endpoint) players totals | |
| 9 | Player counts | pyopendota | (generated endpoint) players counts | |
| 10 | Player histograms | hkaanengin MCP get_player_histograms | (generated endpoint) players histograms | |
| 11 | Player wardmap | opendota.js | (generated endpoint) players wardmap | |
| 12 | Player wordcloud | asusevski MCP get_player_wordcloud | (generated endpoint) players wordcloud | |
| 13 | Player ratings history | opendota.js | (generated endpoint) players ratings | |
| 14 | Player hero rankings | asusevski MCP get_player_rankings | (generated endpoint) players rankings | |
| 15 | Search players by name | asusevski MCP search_player | (generated endpoint) search | |
| 16 | Match details | asusevski MCP get_match_data | (generated endpoint) matches get | --select for huge payload |
| 17 | Pro players list | asusevski MCP get_pro_players | (generated endpoint) pro-players | synced to local store |
| 18 | Pro matches | asusevski MCP get_pro_matches | (generated endpoint) pro-matches | synced, less_than_match_id paging |
| 19 | Public matches | asusevski MCP get_public_matches | (generated endpoint) public-matches | never cached (live) |
| 20 | Parsed matches | opendota.js | (generated endpoint) parsed-matches | |
| 21 | Top players | opendota.js | (generated endpoint) top-players | |
| 22 | Heroes list | asusevski MCP get_heroes | (generated endpoint) heroes list | synced, offline |
| 23 | Hero stats | asusevski MCP get_hero_stats | (generated endpoint) hero-stats | synced |
| 24 | Hero matchups | hkaanengin MCP get_hero_matchups | (generated endpoint) heroes matchups | |
| 25 | Hero recent matches / durations / players | opendota.js | (generated endpoint) heroes matches/durations/players | |
| 26 | Hero item popularity | hkaanengin MCP get_hero_item_popularity | (generated endpoint) heroes item-popularity | |
| 27 | Leagues list/get/matches/match-ids/teams | opendota.js | (generated endpoint) leagues ... | leagues synced |
| 28 | Teams list/get/matches/players/heroes | asusevski MCP get_team_info | (generated endpoint) teams ... | teams synced |
| 29 | Records by field | opendota.js | (generated endpoint) records | |
| 30 | Live games | opendota.js | (generated endpoint) live | never cached |
| 31 | Scenarios item timings / lane roles / misc | opendota.js | (generated endpoint) scenarios ... | |
| 32 | Metadata, distributions, rankings, benchmarks, health, schema | opendota.js | (generated endpoint) ... | |
| 33 | Constants (reference data) | hkaanengin MCP get_constants | (generated endpoint) constants get | |
| 34 | Find matches by hero composition | opendota.js | (generated endpoint) find-matches | |
| 35 | Hero name to id (typo tolerant) | hkaanengin MCP get_hero_id_by_name | (behavior in opendota-pp-cli search) offline FTS over synced heroes | offline |
| 36 | Rate limiting | pyopendota | (behavior in opendota-pp-cli doctor) client-side 1 req/s throttle + 429 backoff | |
| 37 | Local caching | pyopendota | (behavior in opendota-pp-cli sync) SQLite store | |
Dropped (not stubbed): POST /request/{match_id}, POST /players/{id}/refresh (mutate server queue), GET /request/{jobId}, GET /explorer (raw SQL), api_key auth.
