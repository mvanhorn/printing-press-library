Manifest transcendence rows: 6 planned, 6 built. Phase 3 will not pass until all 6 ship.

# lobsters-pp-cli build log

Built:
- Generated endpoint surface: stories list/hottest/newest/active/get, tags list/stories, categories, domains, users get/stories; sync (stories, tags); search over local store.
- internal/lobsters: pure logic (thread tree, author filter, depth prune, renderers, feed merge, dossier, trends, rising) with table tests.
- internal/cli/lobsters_shared.go: comma-preserving transport hook (Lobsters 500s on %2C in /t/go,rust), feed path helper, local tables lobsters_seen and lobsters_snapshots, story caching into resources('stories').
- Novel commands: thread, unseen, radar, trends, dossier, rising.

Decisions:
- Spec stories.list (/newest.json, syncable: true) added so sync stores stories; paged feeds keep a --page flag.
- Polite User-Agent required header; no auth.

Deferred: none. Skipped body fields: none (read-only GET API).

Generator issues found:
- validate.go cache gate is in-process only; parallel generate runs sharing ~/.cache/printing-press/go-build race on the oversized-cache wipe ("unlinkat ... directory not empty"). Workaround: per-lane GOCACHE.
- Generated path escaping encodes ',' as %2C, which Lobsters rejects with 500 for multi-tag paths. Worked around with a client hook.
- An endpoint with a path-param page (/page/{page}.json) is not picked as syncable; needed a separate syncable list endpoint.
