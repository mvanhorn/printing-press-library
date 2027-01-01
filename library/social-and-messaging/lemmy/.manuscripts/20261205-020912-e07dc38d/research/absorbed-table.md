### Absorbed (match or beat everything that exists)
| # | Feature | Best Source | Our Implementation | Added Value |
|---|---------|-----------|-------------------|-------------|
| 1 | Get site info (name, version, admins, counts) | pythorhead site.get / lemmy-js-client getSite | (generated endpoint) site get | --select, --instance override |
| 2 | List posts with sort/type/community filters | pythorhead post.list / getPosts | (generated endpoint) posts list | sort/type enums validated, pagination, sync to store |
| 3 | Get a post | pythorhead post.get / getPost | (generated endpoint) posts get | --select for nested post_view |
| 4 | List comments for a post/community | pythorhead comment.list / getComments | (generated endpoint) comments list | max_depth, sort, parent_id |
| 5 | Get a comment | lemmy-js-client getComment | (generated endpoint) comments get | --json |
| 6 | Get a community (by name or id, incl. name@instance) | pythorhead community.get / getCommunity | (generated endpoint) communities get | moderators included |
| 7 | List communities | pythorhead community.list / listCommunities | (generated endpoint) communities list | sort by TopMonth etc., sync |
| 8 | Get user details with posts/comments | pythorhead user.get / getPersonDetails | (generated endpoint) users get | username or id |
| 9 | Search posts/comments/communities/users | pythorhead search / search | (generated endpoint) search query | type_ / listing filters |
| 10 | Read modlog | lemmy-js-client getModlog | (generated endpoint) modlog list | filter by community/mod/type |
| 11 | List federated instances | lemmy-js-client getFederatedInstances | (generated endpoint) federation instances | --select to trim 4 MB payload |
| 12 | Instance selection | pythorhead Lemmy(api_base_url) | (behavior in lemmy-pp-cli doctor) base URL configurable via LEMMY_BASE_URL / config | works with any instance |
