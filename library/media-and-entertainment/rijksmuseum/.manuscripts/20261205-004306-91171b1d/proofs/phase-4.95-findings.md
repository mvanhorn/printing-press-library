# Phase 4.95 local code review (rijksmuseum-pp-cli)

Autofix summary: 7 findings autofixed in-place in 1 round (histogram range pre-check before bucket allocation, wildcard object refs rejected, IIIF URL allowlist for --open and downloads plus redirect guard, temp-file-and-rename downloads, rune-safe capitalisation in MLA medium, --public-domain vs --image-available false conflict, wallpapers --out dir via MkdirAll). Regression test added: TestCheckImageURL.

Template-shape retro candidates: none.
Out-of-scope retro candidates: none.
Surface-to-user findings: none.
Convergence: findings cleared at round 1 (go vet clean, go test ./internal/cli pass, live repros now exit 2 with usage errors).
Review path: direct subagent dispatch (correctness + security + reliability persona, one agent) over the 8 hand-written internal/cli files.
