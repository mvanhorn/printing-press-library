# Acceptance Report: mealie

Level: Full Dogfood against the user's live instance (Mealie v3.33.0).
Final run: 441/441 passed, no hollow features, --allow-destructive at the user's request.

Real writes were limited to the three commands annotated pp:live-happy-path (recipes ingest, made, backup). A rehearsal against a request-logging fake server received exactly four non-GET requests, all from those three. Everything else ran with --dry-run.
Fixtures and results (one recipe, one imported recipe, one tag, one server backup) were deleted; counts and recipe timestamps match the pre-test state.

## Earlier runs
1. Dry-run only, 378/393: cook list cap; endpoints needing a browser, server feature or file token; streaming dry-run output.
2. Dry-run only, 387/387: promote rejected hollow coverage for backup, made, recipes ingest.
3. Live writes, 440/441: the runner reads backup --output as an output-format flag; added --json to the help example.

## Printing Press issues
- Streaming endpoint --dry-run --json prints no action.
- Live runner treats a destination flag named --output as an output format.

## After PR review
Four review findings fixed (array filters, live-read caching, scaling of text-only ingredients, per-server local store). The full run with real writes was repeated: 441/441.
A follow-up finding (unlinked ingredient lines could still lose their name when scaled) was fixed and the run repeated again.

Gate: PASS
