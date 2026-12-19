# Polish (Phase 5.5): alphafold-db-pp-cli

ship_recommendation: ship. Scorecard 87 -> 87, verify 100% -> 100%, gosec (hand-written) 7 -> 0, tools-audit 0 pending, live samples 5/5.

Fixes applied:
- writeFileAtomic cleanup errors explicitly discarded (gosec G104 x4)
- download --out directory created 0750 (G301)
- downloaded public model files keep 0644 with a justified #nosec G302
- batch --file path cleaned with a justified #nosec G304
- pae verdict_note reworded to avoid HTML-escaped ">=" in JSON output
- docpatch.py re-run after dogfood resync; gofmt on regenerated which.go

Skipped (generator-owned files, retro items): dead flag maxAge (root.go), dead func retainCLIQueryParams (helpers.go), 48 gosec findings in generated packages. Cache Freshness 3/10 and Vision 6/10 are structural for a live-only lookup CLI.
publish_validate: skipped (mid-pipeline).
