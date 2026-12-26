Manifest transcendence rows: 6 planned, 6 built. Phase 3 will not pass until all 6 ship.

# YNAB build log (reprint, press 4.36.3 built from release PR 5542)

## Built
- categories spending (new): sums per-month category activity (split-aware), --by category|group|month|payee, --trend, --max-months guard, partial-failure reporting.
- transactions triage (new): unapproved and uncategorized queues plus a history window; per-payee most frequent category with counts.
- plans use (new): validates a plan id live, saves the id only; novel commands resolve "last-used" through it.
- export balances, accounts reconcile, payees profile: ported from the prior print. Live reads that bypass the response cache, since_date 2000-01-01 default for reconcile, envelope-tolerant parsing (the client now unwraps data itself).

## Prior patches
- Envelope unwrap: now generated (x-pp-response-envelope: data).
- Cache bypass and full-history reconcile: kept in the three ported commands.
- Retry/rollback/typed-exit-code patches: to be re-verified in shipcheck and dogfood; fleet fixes may now be in the generator.

## Deferred / limitations
- No sync, search or local store: the generator cannot sync YNAB's wrapped list responses (x-cache failed with "categories is not syncable"). categories spending and transactions triage read live. The --max-age flag is still emitted. Retro finding.
- Plan default applies to novel commands only; generated endpoint commands take plan_id positionally.
