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
| 22 | Search accounts + hashtags | toot search | (generated endpoint) search query | Keyless subset |
| 23 | oEmbed for a status URL | Mastodon.py | (generated endpoint) oembed get | Embed HTML |
| 24 | Instance health | - | (generated endpoint) health check | Uptime probe |
