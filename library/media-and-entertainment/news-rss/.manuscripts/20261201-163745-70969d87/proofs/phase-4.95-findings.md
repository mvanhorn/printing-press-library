# Phase 4.95 Local Code Review Findings: news-rss-pp-cli

- **Review path chosen:** Direct subagent dispatch (`correctness`, `security`, `maintainability` reviewers in parallel across 2 rounds).
- **Autofix summary:** 37 findings autofixed in-place across 2 rounds (Round 1: 10 security, 18 correctness, 18 maintainability merged/deduped to 28 concrete fixes; Round 2: 9 follow-up fixes including ccTLD `domainRootLabel`, `published_at` recency predicate, `writeAPIErrorEnvelope` on 429, `inboxArticle.is_read` preservation, `*url.Error` redaction, control-char stripping on links/domains, `O_NONBLOCK|IsRegular` on export write, and `UpsertFeedReturning`).
- **Template-shape retro candidates:**
  - `internal/cli/helpers.go:686` (`retainCLIQueryParams`): generated helper unused on non-paginated internal YAML specs; flagged by dogfood as 1 dead helper function (WARN). Not patched in place (generator template candidate).
- **Out-of-scope retro candidates:** None.
- **Surface-to-user findings:** None (all findings were mechanical, behavior-preserving security/correctness/maintainability fixes).
- **Convergence outcome:** All Round 1 and Round 2 findings closed and verified with `go vet` and `go test -race` across `internal/source/rss`, `internal/store`, and `internal/cli`.
