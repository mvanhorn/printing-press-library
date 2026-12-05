# Polish (Phase 5.5)

Scorecard 93 -> 93; verify 100% -> 100%; gosec (hand code) 3 -> 0; go vet 0; tools-audit 0 pending; pii-audit 0.
Fixes: eci_chrome.go temp-file write/close errors handled (G104); narrow #nosec on PBKDF2-SHA1 import (G505, Chrome format) and Chrome-profile glob read (G304).
Skipped: scorecard live-check 403 (no session in scorer env; live dogfood 142/142); generated dead helper retainCLIQueryParams and 94 gosec in generated files (generator retro); empty sync resources (needs spec regen); verify-skill positional warnings (false positive on multi-line add-list example); output review SKIP.
Post-polish: native cookie import re-verified (auth login --chrome OK); live dogfood re-run full 142/142, 3 proof-covered writes, marker re-minted.
ship_recommendation: ship
