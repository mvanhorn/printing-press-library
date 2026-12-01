# Phase18 — portable examples and honest missing fixtures

Changed only new preserved files `internal/cli/vista_test_fixtures.go` and `internal/cli/vista_test_fixtures_test.go`. No generated handler, auth, transport, API, local-store or shared write-bridge file was edited by this task. No HTTP requests were made and no account records were created, updated or deleted.

The private first-run report was inspected programmatically. Only error classifications were extracted; no raw output samples, resource records, identity fields or credential values were copied into this proof.

| Read operation | First-run diagnosis | Metadata correction | Expected next matrix treatment |
| --- | --- | --- | --- |
| knowledgeList | Supplied example knowledge ID did not resolve | Omit optional knowledge_id and content_type; example lists the accessible collection | Execute the portable read; outcome must come from the runner |
| projectsList | Boolean example parsing hid a fabricated optional profile-group filter | Omit optional profile_group_ids and archived; portable example lists accessible projects | Execute the portable read; no account ID fixture is needed |
| queuesList | Account-specific required profile ID | pp:happy-args `--profile-id=example-value`; help describes profile discovery | BLOCKED_FIXTURE, not fabricated success |
| tagsGet | Example tag ID returned not_found | pp:happy-args `--tag-id=example-value`; help describes tag discovery | BLOCKED_FIXTURE, not fabricated success |
| workflowsList | Required profile-group IDs and configured workflow context absent | pp:happy-args `--profile-group-ids=example-value`; help states configured-workflow prerequisite | BLOCKED_FIXTURE, not fabricated success |
| reportsPostPerformance | Example used timestamps where MCP expects YYYY-MM-DD | Date-only example; account profile IDs remain an explicit opaque fixture through pp:happy-args | BLOCKED_FIXTURE until a real account fixture is resolved/supplied |
| auditLogList | API returned feature_disabled for the current account | pp:requires-tier `audit-log-enabled`; help describes the capability limitation and distinguishes the capability tag from a subscription plan | With auth-tier professional, runner records the capability mismatch as BLOCKED_FIXTURE |

Examples for account-specific reads use named environment placeholders instead of plausible fabricated account IDs. No real IDs are present in these new sources. The list operations whose filters are optional omit them rather than requesting a nonexistent record. Mutation examples and previews are untouched.

The annotations affect matrix discovery/classification only. They do not bypass schema checks, change RunE, suppress errors from an explicit user invocation, force OAuth success or enable an unavailable provider capability. In particular, no runtime exception catches feature_disabled and converts it into an empty list or a successful response.

Verification with GOTOOLCHAIN=go1.26.10:

- PASS `go test ./internal/cli -run '^TestVistaReadFixture' -count=1 -v`.
- PASS `go test -race ./internal/cli -run '^TestVistaReadFixture' -count=1 -v`.
- PASS `go build ./...`.

Tests assert honest fixture annotations, date-only report examples, portable optional-filter list examples, capability help text, unchanged runtime handler pointers and no changes to mutation metadata. Actual live acceptance remains the responsibility of the next binary-owned matrix; this proof does not assert that the affected live calls passed.
