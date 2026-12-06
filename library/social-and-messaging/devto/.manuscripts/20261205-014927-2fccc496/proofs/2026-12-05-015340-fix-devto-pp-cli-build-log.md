Manifest transcendence rows: 7 planned, 7 built. Phase 3 will not pass until all 7 ship.

# devto-pp-cli build log

## Built
- Spec: keyless-only overlay of the official Forem OpenAPI 3.0.3 (21 GET paths with security: []); added /api/users/by_username (username -> url wire key), articles search q -> --query (x-url-name), clean per-operation summaries, x-learn tag/org seeds, category social-and-messaging.
- Generated: articles (get, get-latest, get-by-id, get-by-path, search), comments (get-by-article-id, get-by-id), users (get, get-by-username), organizations (get, get-username, articles get-org, users get-org), tags (get, get-supported), trends (get, get-idorslug, articles get-trend), podcast-episodes, videos, profile-images; sync/search/analytics/export framework.
- Hand-built novel commands (internal/cli): read, thread (live); digest, tag-pulse, unanswered (local); org-pulse (live); author (auto: live with local fallback, 404 never falls back). Shared helpers in devto_shared.go; table-driven tests in devto_shared_test.go.

## Acceptance (live, 2026-12-05)
- read https://dev.to/ben/meme-monday-4f37 -> id 5152084, tags [discuss,watercooler,jokes], body present; ben/slug path + --with-comments -> 28 rows = comments_count 28.
- thread 5152084: 28 rows, max depth 4; --max-depth 0 -> 19 rows all depth 0.
- read 999999999999 -> exit 3; read nope -> exit 2.
- digest --tags go --rank velocity: only go-tagged rows, ranked; --tags zzznotatag -> [] exit 0.
- unanswered --tags go: all comments == 0, published_at ascending.
- tag-pulse go: co_tags, top_authors (10), top_posts (5); tag-pulse zzz -> articles 0 + note.
- org-pulse devteam --days 60: 36 posts, median 78 reactions, 3 authors, top tags; unknown org -> exit 3.
- author ben: live profile, 100 articles scanned, posts/month, median reactions; unknown user -> exit 3; --data-source local reads synced rows.

## Deferred / dropped
- Dropped (api-key required, lane policy): readinglist, followers, follows/tags, articles/me*, related_articles, users/search, analytics, all writes and admin.
- Dropped as low-value or conflicting: health_checks, instance, pages, subforems, events, organizations/{id} (path collides with organizations/{username}), organizations/*/listings (feature retired, returns []).

## Generator issues found
1. Novel feature Short truncated at the first period: description "Paste a dev.to URL..." rendered as Short "Paste a dev." in the scaffold and in internal/mcp/tools.go novel feature description. Patched by hand.
2. A --max-pages capped sync of a newest-first feed stores rows but leaves sync_state.last_synced_at NULL, so hintIfUnsynced prints "local store has not been synced yet" on a populated store. Worked around with a row-count check in syncHints.
3. generate --force after implementing all novel scaffolds refused with "shared functions changed on both sides and did not merge cleanly" and left fresh TODO scaffolds in the working tree (snapshot preserved; restored manually). README/SKILL narrative edits were then applied by hand.
