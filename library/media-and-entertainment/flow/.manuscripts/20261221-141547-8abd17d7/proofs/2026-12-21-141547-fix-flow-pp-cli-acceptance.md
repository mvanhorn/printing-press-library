# Acceptance Report: flow

- **Level:** Full Dogfood (runner: `dogfood --live --level full --allow-destructive`, approved by the operator; session injected through FLOW_CONFIG)
- **Tests:** 164/164 passed, 0 failed, 135 skipped (no hollow features; novel features checked: 7/7)
- **Skipped, by reason (top):**
  - 33 no positional argument
  - 28 example omitted: required inputs are not derivable
  - 13 mutating command dry-run only
  - 13 command does not honour --dry-run
  - 11 non-id positional "name" at depth 0; set pp:happy-args
  - 11 mutating command; error_path would call live API without --dry-run
  - 7 non-id positional "query" at depth 0; set pp:happy-args
  - 4 file fixture required: --file shots.json

## Remote writes

- No remote write was sent by the runner: `projects create`, `media trash` and `media restore` were skipped ("required inputs are not derivable").
- The write lifecycle was run once by hand under operator approval; see `2026-12-21-141547-write-lifecycle-proof.md`. Create, get and list read-back all pass.
- Generation is never submitted by the CLI.

## Failures

None.

## Fixes applied during Phase 5 (2)

- **CLI fix:** `queue collect` was hollow (dry-run only). It now carries `pp:live-happy-path`, so live dogfood runs it for real in a throwaway dir: it reads Flow and writes only the local queue file.
- **CLI fix (from shipcheck):** the `models list` Example field list was corrected; recorded as a patch.

## Printing Press issues (1)

- **Endpoint mirrors with underivable ids:** `projects get`, `media list/get` and `sessions` take a project id. The runner skips them as underivable, even though `projects list` could supply the id. The generator could emit a positional (resolvable from a sibling list) or a list-companion hint.

## Data handling

Account data in the live responses (project titles, ids) is not quoted here; the test project title is synthetic.

**Gate: PASS**
