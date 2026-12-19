# Phase 4.85 agentic output review: lemmy-pp-cli

status: WARN (1 finding, fixed)

- no-obvious-format-bugs (warning): `thread --agent` (compact) stripped `content` from depth-0 comments while nested replies kept it.
  Fix applied: thread now prints through printJSONFilteredKeep with content/replies/depth/author retained; re-verified `thread 1 --agent` keeps text on top-level comments.

Clean checks: users activity totals match API counts (lwCET 10 posts / 4 comments); ordering in thread, federation summary and modlog digest; compare commands return every requested item; no mojibake or broken permalinks.
