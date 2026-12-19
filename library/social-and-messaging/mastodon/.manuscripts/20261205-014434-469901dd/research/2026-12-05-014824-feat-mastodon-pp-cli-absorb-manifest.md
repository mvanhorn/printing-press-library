# Mastodon CLI Absorb Manifest

Accepted under overnight batch authorization (2026-12-05), lane policy rev 2: agent decision, read-only keyless commands only; OAuth-only endpoints dropped (posting, home/list/direct timelines, notifications, bookmarks, favourites, accounts/search, statuses/quotes, announcements, polls, filters, lists, markers, streaming).

### Absorbed (match or beat everything that exists)
| # | Feature | Best Source | Our Implementation | Added Value |
|---|---------|-----------|-------------------|-------------|
| 1 | Instance info | toot instance / madonctl instance | (generated endpoint) instance get | Keyless, any instance via --base-url, JSON/select |
| 2 | Instance rules | Mastodon.py instance_rules | (generated endpoint) instance rules | Agent JSON |
| 3 | Instance peers | Mastodon.py instance_peers | (generated endpoint) instance peers | Count/filter with --select |
| 4 | Instance weekly activity | Mastodon.py instance_activity | (generated endpoint) instance activity | JSON/CSV |
| 5 | Extended description / privacy / ToS | Mastodon.py | (generated endpoint) instance extended-description, privacy-policy, terms-of-service | Plain text output |
| 6 | Translation languages, moderated domain blocks | Mastodon.py | (generated endpoint) instance translation-languages, domain-blocks | Offline audit |
| 7 | Custom emojis | Mastodon.py custom_emojis | (generated endpoint) custom-emojis list | Filter by category |
| 8 | Trending statuses/tags/links | Mastodon.py trending_* | (generated endpoint) trends statuses, tags, links | Paginated, stored locally |
| 9 | Hashtag timeline | toot timeline --tag | (generated endpoint) timelines tag | any/all/none, local/remote, media-only |
| 10 | Public timeline | toot timeline --public | (generated endpoint) timelines public | local/remote/media filters |
| 11 | Account lookup by @user@domain | toot whois | (generated endpoint) accounts lookup | Keyless |
| 12 | Account by id | madonctl account show | (generated endpoint) accounts get | Keyless |
| 13 | Account statuses | toot timeline --account | (generated endpoint) accounts statuses | exclude replies/reblogs, pinned, media, tagged |
| 14 | Followers / following | toot followers/following | (generated endpoint) accounts followers, following | Paginated JSON |
| 15 | Featured tags, endorsements | Mastodon.py | (generated endpoint) accounts featured-tags, endorsements | Keyless |
| 16 | Status show | madonctl status show | (generated endpoint) statuses get | Keyless |
| 17 | Status thread context | toot thread | (generated endpoint) statuses context | ancestors/descendants JSON |
| 18 | Favourited by / reblogged by | Mastodon.py status_favourited_by | (generated endpoint) statuses favourited-by, reblogged-by | Keyless |
| 19 | Status edit history | Mastodon.py status_history | (generated endpoint) statuses history | Keyless |
| 20 | Tag info + usage history | Mastodon.py featured_tag / tag | (generated endpoint) tags get | 7-day history |
| 21 | Profile directory | Mastodon.py directory | (generated endpoint) directory list | local/order filters |
| 22 | Search accounts + hashtags | toot search | (generated endpoint) discover query | Keyless subset |
| 23 | oEmbed for a status URL | Mastodon.py | (generated endpoint) oembed get | Embed HTML |
| 24 | Instance health | - | (generated endpoint) health check | Uptime probe |

### Transcendence (only possible with our approach)
| # | Feature | Command | Buildability | Why Only We Can Do This | Long Description |
|---|---------|---------|--------------|------------------------|------------------|
| 1 | Cross-instance trend compare (9/10) | mastodon-pp-cli trends compare | hand-code | Merges trends from several instances into one ranked table with shared/unique flags; no single call spans instances | Use this command to compare trends across several instances. Do NOT use this command for one instance's raw trends; use 'trends tags', 'trends links' or 'trends statuses' instead. |
| 2 | Thread tree (9/10) | mastodon-pp-cli thread | hand-code | Joins status + context into an indented reply tree with stripped text; accepts any instance's status URL | Use this command to read a whole conversation as a tree. Do NOT use this command for the raw ancestors/descendants arrays; use 'statuses context' instead. |
| 3 | Instance side-by-side (8/10) | mastodon-pp-cli instance compare | hand-code | Joins v2 instance, rules, activity, languages, domain blocks across hosts into one row each | Use this command to compare several instances side by side. Do NOT use this command for one instance's full metadata; use 'instance get' instead. |
| 4 | Multi-tag pulse (8/10) | mastodon-pp-cli tags pulse | hand-code | Computes momentum (slope, today vs mean, peak) across tags x instances from 7-day history | Use this command to compare momentum across several tags or instances. Do NOT use this command for one tag's raw info; use 'tags get' instead. |
| 5 | Account profile digest (7/10) | mastodon-pp-cli digest | hand-code | Pages recent statuses and computes cadence, reply/boost ratio, top tags, domains, languages, CW rate | Use this command for a computed summary of an account's posting behavior. Do NOT use this command to list the posts themselves; use 'accounts statuses' instead. |
| 6 | Tag co-occurrence (7/10) | mastodon-pp-cli tags cooccur | hand-code | Local SQLite over synced statuses: related tags, top posters, top domains | Use this command to find related tags and active posters from synced data. Do NOT use this command for live tag momentum; use 'tags pulse' instead. |
| 7 | Post spread map (6/10) | mastodon-pp-cli spread | hand-code | Groups boosters/favouriters by home instance with top amplifiers | Use this command to see where a post spread across the fediverse. Do NOT use this command for the raw lists; use 'statuses favourited-by' or 'statuses reblogged-by' instead. |

Stubs: none.
