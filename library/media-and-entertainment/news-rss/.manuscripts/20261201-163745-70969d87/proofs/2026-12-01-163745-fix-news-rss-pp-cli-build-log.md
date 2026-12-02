Manifest transcendence rows: 7 planned, 7 built. Phase 3 will not pass until all 7 ship.

## Slice 1 (Priority 0: Foundation) - Complete
- `internal/store/extras.go`: Added idempotent migrations for `feeds`, `articles`, `articles_fts` (FTS5), `clusters`, `watches`, `watch_seen`.
- `internal/store/news.go` & `internal/store/news_test.go`: Drain-first SQLite CRUD, BM25 FTS5 search, conditional-GET sync state updates, unread counts, feed audit aggregation, and watchlist seen-key diffing.
- `internal/source/rss/`: Multi-source RSS 2.0 + Atom 1.0 + OPML 2.0 engine (`types.go`, `packs.go`, `guardrails.go`, `parser.go`, `client.go`, `rss_test.go`) with:
  - 6 live-verified curated OPML packs (34 feeds) + Memeorandum & Mediagazer rivers + 6 Google News topics
  - Adaptive rate limiting (`cliutil.AdaptiveLimiter`) and typed `*cliutil.RateLimitError` propagation
  - 4 MiB streaming XML cap, `<!DOCTYPE`/`<!ENTITY` XXE rejection, public-HTTPS + private-IP SSRF guard, `O_NOFOLLOW` OPML import, compliant SEC EDGAR User-Agent
  - Guardrails: per-publisher domain cap, evergreen blocklist, strict client-side date enforcement, Bing `?url=` canonical unwrapping, syndication demotion, Google trailing ` - Publisher` cleaning, Jaccard title similarity, stdlib HTML-to-text and outbound link extraction.

## Slice 2 (Priority 1: Absorbed Commands) - Complete
- `internal/cli/news_helpers.go`, `news_cmd.go`, `top_cmd.go`, `geo_cmd.go`, `topics_cmd.go`, `feeds_cmd.go`, `sync_cmd.go`, `search_cmd.go`, `inbox_cmd.go`.
- Passed Priority 1 Review Gate (`--help`, `--dry-run --json`, `--json`).

## Slice 3 (Priority 2: All 7 Transcendence Commands) - Complete
1. `corroborate` (`internal/cli/corroborate.go`, `// pp:data-source live`) - built
2. `sweep` (`internal/cli/sweep.go`, `// pp:data-source live`) - built
3. `timeline` (`internal/cli/timeline.go`, `// pp:data-source live`) - built
4. `watch` (`internal/cli/watch.go`, `// pp:data-source auto`, `add|list|remove|run`) - built
5. `read` (`internal/cli/read.go`, `// pp:data-source local`) - built
6. `overlap` (`internal/cli/overlap.go`, `// pp:data-source local`) - built
7. `audit` (`internal/cli/audit.go`, `// pp:data-source local`) - built
- Behavioral tests in `internal/cli/news_commands_test.go` + 7 wiring smoke tests pass under `go test -race`.

## Slice 4 (Phase 3 Completion Gate) - Complete
- Per-row Cobra `--help` resolution verified across all 27 command/subcommand paths.
- `dogfood --research-dir` verified `novel_features_check: planned=7, found=7, missing=[]`.
- Deferred: None (0 stubs, 0 skipped body fields).
- Generator note: `retainCLIQueryParams` in generated `internal/cli/helpers.go` is unused for non-paginated RSS specs (1 generated dead-helper warning).
