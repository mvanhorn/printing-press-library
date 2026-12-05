# Polish (printing-press-polish, mid-pipeline)
scorecard 89 -> 93; verify 100% -> 100%; dogfood WARN -> PASS; gosec (hand-written) 5 -> 0; tools-audit 0 pending.
Fixes: removed 4 dead generated helpers; filepath.Clean + scoped #nosec on the user-named Brewfile read; explicit discards for Close/Sscanf; novel_features audit example now `audit wget jq --agent`; gofmt which.go.
Skipped (generator retro): 49 gosec findings in emitted files; sample live-check store-copy cap (256 MiB) vs ~390 MiB synced store.
ship_recommendation: ship
