# Phase 18 — local search and snapshot-show matrix contracts

Only matrix metadata changed; local command semantics and capture authentication-scope guards remain intact.

Exact files:

- `internal/cli/vista_local.go`: local search declares `pp:no-error-path-probe=true`. Arbitrary nonempty search text can legitimately return no matches with exit 0, so a fabricated nonsense text is not an invalid-input probe. Help/happy/JSON checks remain enabled.
- `internal/cli/vista_snapshot.go`: snapshot show declares `pp:happy-args=id=example-value` rather than assuming retained snapshot 1 exists. No nonexistent --id flag was added and the executable Example remains a normal positive ID. The matrix must classify the absent portable retained-record fixture as blocked, not pass the command by inventing a result.
- `internal/cli/vista_local_fixture_test.go` (new): tests arbitrary/unmatched searches against a populated synthetic local store, real empty-input validation, missing DB and existing empty DB snapshot-show not-found behavior, no creation of a DB by a missing read, and successful retrieval of an actually retained synthetic observation.

The installed runner is Printing Press v4.33.9. Its local source explicitly parses positional `label=value` annotations and treats `example-value` among positionals as `blocked-fixture: required API parameter` before happy-path execution (`internal/pipeline/live_dogfood.go`, happyPathSyntheticParamFixtureSkip and happyArgsContainSyntheticPositionalPlaceholder). The search error-path opt-out is the documented runner annotation. This report does not author or alter a Phase 5 acceptance marker; root reruns the binary-owned full matrix.

Passed with `GOTOOLCHAIN=go1.26.10`:

- `go test -race ./internal/cli -run 'TestVistaSearchUnmatchedQueriesRemainSuccessful|TestVistaSnapshotShowRequiresAnExistingObservation|TestVistaSnapshot|TestVistaSync|TestVistaEmptySearchAndQueryOutputJSON' -timeout 60s` (1.994s)
- `go build ./cmd/...`

No account HTTP, account mutations, confirmation flags, live auth configuration changes, helper/auth source changes, publication or git actions. Tests use synthetic temporary SQLite and credential fixtures only. The first private live report was not located under this agent's RUN/workspace; SESSION is root-owned, and the requested two corrections were verified against the installed runner source and local behavior.
