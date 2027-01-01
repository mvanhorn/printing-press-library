## Customer model

Persona 1: Priya, journalist/researcher tracking fediverse discussion
- Today: Opens lemmy.world in a browser, searches a topic, clicks into posts, expands comment threads by hand, and copies quotes into notes. Has to repeat the work on other instances because content is split across them.
- Weekly ritual: Pulls the top posts and the most-discussed threads in 3-5 communities (technology and worldnews on lemmy.world, privacy on lemmy.ml), reads the full comment trees, and records which links are spreading across communities.
- Frustration: No tool gives back a whole post plus its nested comment tree as one machine-readable object. The API returns comments flat, with only a `path` string to show nesting. She can't easily see that one URL was posted to five communities, or who is driving a discussion.

Persona 2: Marcus, community moderator
- Today: Moderates two communities and checks the instance modlog web page, filtering by community and scrolling through removed posts, bans and locks.
- Weekly ritual: Reviews the last 7 days of mod actions in his communities, checks whether co-mods are active, and compares his community's health (subscribers, active users) with similar communities on other instances.
- Frustration: The modlog is a set of separate arrays by action type with no rollup. He can't answer "how many removals and bans this week, and by which mod" without counting by hand. He also can't see which other communities his co-mods moderate.

Persona 3: Dana, instance admin
- Today: Runs a mid-size Lemmy instance and reads /federated_instances (a ~4 MB payload) by hand or with jq to see who she federates with and who has blocked or been blocked.
- Weekly ritual: Checks federation health (how many linked instances run Lemmy vs Mastodon vs Kbin/Mbin, which versions), checks whether a specific domain is linked, allowed or blocked, and compares her instance's stats with peers.
- Frustration: The federation payload is too large to read raw, and there is no summary by software, version or state. Comparing her instance with another one means opening two /site responses side by side.

Persona 4: An agent reading public discussion
- Today: An LLM agent asked "what does the fediverse think about X" has to chain post/list, post, comment/list and pagination itself, and gets flat comment arrays it has to rebuild.
- Weekly ritual: On-demand thread reads and user lookups in an agent loop.
- Frustration: Too many calls per question, no tree shape, and no compact rollups. It needs one call that returns a thread or a profile digest in `--json --compact` form.

## Candidates (pre-cut)

| # | Name | Command | Description | Persona | Source | Long Description | Inline kill/keep check |
|---|------|---------|-------------|---------|--------|------------------|------------------------|
| C1 | Thread view | `thread <post-id>` | Fetch a post and all of its comments (paged), rebuild the nested tree from each comment's `path`, and render it indented or as nested JSON with `--max-depth` and `--sort` | Priya, Agent | (a) | Use this command to read a post together with its full nested comment tree. Do NOT use it to page through a flat list of comments; use 'comments list' instead. | Keep: GET /post and /comment/list, mechanical tree build, verifiable against comment counts |
| C2 | Federation summary | `federation summary [--domain <d>]` | Roll up /federated_instances into counts by state (linked/allowed/blocked), software and version, plus a recently-updated list; `--domain` reports one domain's state | Dana | (b) | Use this command for counts and rollups of this instance's federation. Do NOT use it to list every federated instance; use 'federation instances' instead. | Keep: one GET, local aggregation of a 4 MB payload, the API has no aggregation endpoint |
| C3 | Federation domain check | `federation check <domain>` | Report whether a domain is linked, allowed or blocked on this instance | Dana | (b) | none | Thin filter over the same payload, sibling of C2 |
| C4 | Modlog digest | `modlog digest [--community <name>] --since 7d` | Page the modlog, bucket actions by type (removed_posts, banned_from_community, locked_posts, ...) and by moderator, and list top targets for the window | Marcus, Dana | (b) | Use this command for counts of moderation actions grouped by type and moderator. Do NOT use it to read individual modlog entries; use 'modlog list' instead. | Keep: GET /modlog paged, mechanical grouping |
| C5 | Community compare | `communities compare <a> <b> [...]` | Side-by-side counts (subscribers, posts, comments, users active day/week/month, mod count, age) for 2+ communities, including name@instance across instances | Marcus, Priya | (a)+(b) | Use this command to compare stats across two or more communities. Do NOT use it for one community's full details; use 'communities get' instead. | Keep: N GET /community calls, works across instances |
| C6 | Community moderators | `communities mods <name>` | List a community's moderators, each with post/comment counts, account age, ban status and the other communities they moderate | Marcus, Priya | (c) | none | Keep: GET /community, then GET /user per mod (N+1, bounded by the mod count) |
| C7 | Crossposts | `posts crossposts <url>` | Find every post linking a URL on the instance (search type_=Url), grouped by community with score and comment totals | Priya | (b) | none | Keep: GET /search type_=Url plus a mechanical group-by |
| C8 | User activity | `users activity <user[@instance]>` | Profile digest: totals, posts and comments by community, top-scored items, first/last activity, and communities moderated | Priya, Agent, Marcus | (a) | Use this command for a digest of where and how much a user posts. Do NOT use it to fetch the raw profile; use 'users get' instead. | Keep: GET /user paged, mechanical aggregation |
| C9 | Instance compare | `instance compare <host> <host> [...]` | Side-by-side /site for several instances: version, users, communities, posts, comments, active users, registration mode, admin count | Dana | (b) | Use this command to compare several instances. Do NOT use it for this instance's own site info; use 'site get' instead. | Keep: one GET /site per host via base-URL override |
| C10 | Federation lag check | `communities lag <name@home> --via <inst,...>` | Fetch the same community from its home instance and from mirrors, then compare post counts and newest post IDs to show how far behind federation is | Dana, Marcus | (b) | none | Verifiability is weak (counts differ for legitimate reasons) and it overlaps C5 |
| C11 | Trending communities | `communities trending` | Rank communities by users_active_week / subscribers to surface fast-growing ones | Priya | (a) | none | Close to a wrapper: /community/list already has sort Active/Hot |
| C12 | Community digest | `communities digest <name> --since 7d` | Top posts and most-commented posts for a window | Marcus, Priya | (a) | none | Wrapper: post/list sort TopWeek/MostComments already does this |
| C13 | Post velocity (local) | `posts velocity --community <name>` | From a synced community, rank posts by comments-per-hour and score-per-hour since posting | Priya | (c) | none | Needs a sync of the community; snapshots go stale; usable only when scoped |
| C14 | Top commenters (local) | `communities regulars <name>` | From a synced community, rank commenters by comment count and total score over a window | Marcus | (c) | none | Needs a scoped sync, mechanical SQL; weekly use is moderate |
| C15 | Comment context | `comments context <comment-id>` | Show a comment with its ancestor chain up to the post (using `path`) | Priya, Agent | (a) | none | Overlaps C1 (thread with `--focus` covers it) |

## Survivors and kills

### Survivors

Pass 3 answers for each survivor:
- thread: Weekly use: yes, for Priya and the Agent on every read. Leverage: rebuilds the tree from `path` across paged /comment/list results, which no endpoint returns. Transcendence: one call replaces 1 + N calls plus manual nesting. Sibling kill: absorbs C15 through a `--focus <comment-id>` flag. Buildability: hand-code. Long description is valid ('comments list' survives as an absorbed command).
- federation summary: Weekly use: yes, for Dana. Leverage: turns 4 MB into a rollup the API doesn't provide. Absorbs C3 through `--domain`. hand-code. Long description is valid ('federation instances' is absorbed).
- modlog digest: Weekly use: yes, Marcus's weekly review. Leverage: pages and groups data spread across many arrays. hand-code. Long description is valid ('modlog list').
- communities compare: Weekly use: moderate to weekly for Marcus. Leverage: compares across instances with name@instance, which no single endpoint does. Absorbs C10's useful part (the same community viewed through several instances). hand-code. Long description is valid ('communities get').
- communities mods: Weekly use: moderate. Leverage: a cross-entity N+1 join (community to moderators to their moderates). hand-code. Long description none.
- users activity: Weekly use: yes for Priya and the Agent. Leverage: aggregates paged posts and comments by community. hand-code. Long description is valid ('users get').
- posts crossposts: Weekly use: moderate for Priya. Leverage: groups Url search results by community; the live search returns them flat and unaggregated. hand-code. Long description none.
- instance compare: Weekly use: moderate for Dana. Leverage: multi-host fan-out the CLI cannot otherwise do in one call. hand-code. Long description is valid ('site get').

| # | Feature | Command | Score | Buildability | How It Works | Evidence | Long Description |
|---|---------|---------|-------|--------------|--------------|----------|------------------|
| 1 | Thread view | `thread <post-id> [--sort Hot\|Top\|New\|Old] [--max-depth N] [--focus <comment-id>]` | 9/10 (3+3+2+1) | hand-code | Uses GET /post?id plus paged GET /comment/list?post_id to rebuild the nested tree from each comment's `path` field and print it indented or as nested JSON, with no external dependencies. | Brief Top Workflow 1 ("drill into a post's comment thread") and Build Priority 2 ("post + nested comment tree in one call"); the API returns comments flat | Use this command to read a post together with its full nested comment tree. Do NOT use it to page through a flat list of comments; use 'comments list' instead. |
| 2 | Federation summary | `federation summary [--domain <d>]` | 8/10 (3+2+2+1) | hand-code | Uses one GET /federated_instances to count linked/allowed/blocked instances by software and version, list recently updated peers, and with `--domain` report one domain's state, with no external dependencies. | Brief Build Priority 4 ("linked/allowed/blocked counts by software"); brief Reachability notes the ~4 MB payload | Use this command for counts and rollups of this instance's federation. Do NOT use it to list every federated instance; use 'federation instances' instead. |
| 3 | Modlog digest | `modlog digest [--community <name>] [--mod <user>] --since 7d` | 8/10 (3+2+2+1) | hand-code | Uses paged GET /modlog (community_id, mod_person_id filters) to bucket the removed_posts, locked_posts, banned_from_community, removed_comments and other arrays by action type and moderator inside the time window, with no external dependencies. | Brief Users ("community moderators watching modlogs") and Top Workflow 5 ("audit moderation: read the modlog") | Use this command for counts of moderation actions grouped by type and moderator. Do NOT use it to read individual modlog entries; use 'modlog list' instead. |
| 4 | Community compare | `communities compare <name[@instance]> <name[@instance]> [...]` | 7/10 (2+2+2+1) | hand-code | Uses one GET /community?name per argument to tabulate subscribers, posts, comments, users_active_day/week/month, moderator count and creation date side by side, with no external dependencies. | Brief Top Workflow 4 ("inspect one community's stats and moderators") and Build Priority 3 (name@instance addressing) | Use this command to compare stats across two or more communities. Do NOT use it for one community's full details; use 'communities get' instead. |
| 5 | Community moderators | `communities mods <name[@instance]>` | 7/10 (2+2+2+1) | hand-code | Uses GET /community?name for the moderator list, then GET /user?person_id per moderator, to show each mod's post/comment counts, account age, ban flag and other moderated communities, with no external dependencies. | Brief Top Workflow 4 (moderators) and the user `moderates` field in the spec summary | none |
| 6 | User activity | `users activity <user[@instance]> [--pages N]` | 7/10 (2+2+2+1) | hand-code | Uses paged GET /user?username to group the user's posts and comments by community with counts and score totals, top items, first/last activity and the moderates list, with no external dependencies. | Brief Top Workflow 3 ("user profile with their recent posts and comments") | Use this command for a digest of where and how much a user posts. Do NOT use it to fetch the raw profile; use 'users get' instead. |
| 7 | Crossposts | `posts crossposts <url>` | 6/10 (2+2+2+0) | hand-code | Uses GET /search?q=<url>&type_=Url (paged) to group every post linking that URL by community, with score, comment totals and earliest poster, with no external dependencies. | Brief Users (researchers/journalists tracking discussions); search type_=Url in the spec summary | none |
| 8 | Instance compare | `instance compare <host> <host> [...]` | 6/10 (2+1+2+1) | hand-code | Uses one GET /site per host through the base-URL override to tabulate version, users, communities, posts, comments, active users, registration mode and admin count, with no external dependencies. | Brief Users ("instance admins comparing federation") and Product Thesis ("instance-agnostic") | Use this command to compare several instances. Do NOT use it for this instance's own site info; use 'site get' instead. |

### Killed candidates

| Feature | Kill reason | Closest surviving sibling |
|---------|-------------|---------------------------|
| Federation domain check (`federation check`) | Thin filter over the same payload; a flag on the summary covers it | `federation summary --domain` |
| Federation lag check (`communities lag`) | Hard to verify (count gaps have legitimate causes); the useful part, the same community seen from several instances, is already covered by compare | `communities compare` |
| Trending communities (`communities trending`) | Thin wrapper: /community/list already has Active/Hot sorts and a ratio adds little | `communities compare` |
| Community digest (`communities digest`) | Thin wrapper: `posts list --sort TopWeek/MostComments --community` already returns this | `thread` |
| Post velocity (`posts velocity`, local) | Needs a scoped sync plus snapshots to be meaningful, which is low weekly use given the live-first constraint; the stored data goes stale fast | `thread` |
| Top commenters (`communities regulars`, local) | Needs a scoped sync for an answer moderators rarely want weekly; speculative demand with no evidence in the brief | `communities mods` |
| Comment context (`comments context`) | Sibling of the thread view; a `--focus` flag on thread covers it | `thread --focus` |
