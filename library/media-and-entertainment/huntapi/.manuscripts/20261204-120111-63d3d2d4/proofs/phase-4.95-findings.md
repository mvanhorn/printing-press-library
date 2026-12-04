# Phase 4.95 local code review: huntapi-pp-cli

Review path: direct subagent dispatch (one general-purpose reviewer covering the correctness, security and maintainability lenses) over internal/cli hand-written files and internal/store/extras.go.

Autofix summary: 18 findings fixed in place in one round (2 high, 6 medium, 10 low). The run's working tree is not under git, so there are no commits; the shipcheck run 4 proof and the tests below record the fix. Main fixes:
- Reuse is now keyed on the download options (kind, download_type, quality, format, max_duration, API defaults filled in). A 30-second clip is no longer reused for a full download. A job that completed without a file is never reused.
- A reused in-flight job that HuntAPI no longer knows (404) is marked NotFound and resubmitted when allowed. `wait` and `reconcile` mark 404 jobs the same way.
- Saved file names: the job id and extension are sanitized, there is a containment check, file URLs must be https (http only on loopback), and signed query strings are hidden in errors.
- The webhook secret is removed from stored and printed job arguments.
- Recorder hook: one store per database path for the whole process, no work for requests marked by novel commands (which write their own rows), the response body is never truncated, and read errors are returned.
- Credits: batch decides reuse and spend in one planning pass, stops on HTTP 402 and reports `still_running` (exit 5 unless --no-wait). `reconcile --retry-failed` counts each attempt before submitting, refunds only clear 4xx refusals and stops on 402.
- Smaller fixes:
  - `parseUsage` errors when the balance is missing.
  - `preflight` no longer caches 403 answers as "unavailable".
  - Usage snapshot timestamps have a fixed width.
  - `spend` counts only jobs submitted here.
  - Worker stderr is serialized.
  - `manifest` CSV escapes values that start with a formula character.
  - `download --save` saves into the requested directory.
  - Dead webhook fields and the unused `Reused` field are removed.

New regression tests in huntapi_novel_test.go: TestReuseRespectsOptions, TestCompletedWithoutFileIsNotReused, TestExpiredInFlightJobIsResubmitted, TestSaveRejectsHostileJobID, TestCSVSafeAndRedaction. All novel tests pass under `-race`. The full suite passes (1336 tests).

Kept as is: `download` and `batch` declare the same nine flags inline. verify-skill only credits flags declared in the command constructor, and a shared helper failed it in shipcheck run 1.

Template-shape retro candidates:
- internal/cli/helpers.go (generated): `retainCLIQueryParams` and `retainExplicitQueryParams` are emitted when no endpoint uses them, and dogfood flags them as dead. They were removed here. The generator should not emit them for specs without paginated or boolean query endpoints.
- internal/cli/helpers.go (generated) 404 hint "Run the 'list' command" is wrong for CLIs with no list command. Patched to point at `history`.
- Spec-derived prose: "Huntapi" title-casing of the slug, and a "Manage <resource>" summary for single-endpoint promoted commands. Patched locally.

Out-of-scope retro candidates: none.

Surface-to-user findings: none.

Convergence: findings cleared at round 1. Shipcheck run 4 shows 7/7 legs passing.
Post-fix /simplify: skipped; hand-written code was reviewed and consolidated in the 4.95 round (planDownload shared by download and batch, recorder rewrite).
