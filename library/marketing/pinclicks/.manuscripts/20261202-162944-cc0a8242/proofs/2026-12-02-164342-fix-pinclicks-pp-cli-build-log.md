Manifest transcendence rows: 7 planned, 7 built. Phase 3 will not pass until all 7 ship.

# pinclicks-pp-cli build log
## Slice plan
- A (foundation): internal/livewire (snapshot decode, tuple unwrap, id-map->array, Filament table rows), client HTML->JSON hook, /login session-expiry detection, response cap, Livewire update helper.
- B (data layer): snapshot tables (top_pins_snapshots, keyword_metrics, resource_snapshots) + capture on live reads.
- C (commands): pins stats (absorbed, hand-code) + 7 transcendence commands.

## Slice A (done)
- internal/livewire + client hook + /login->401 + LivewireCall (Codex; fixed by Claude: raw-HTML bypass, redirect test loop, 1:1 th/td alignment with sr-only select label; fixture updated to real markup).
- Live verified: keywords search (100 rows, id/keyword/volume), rankings (id/keyword/position/volume/updated), pins (20 pins with position/annotations).
- Generator promoted single-endpoint resources: `pins <keyword>`, `rankings`, `searches`, `links <domain>`. Manifest + narrative updated to these paths (same features).
- Live findings: top pins arrive resolve_status=loading with null saves/score until Livewire `refreshPinData`; account performance loads via `wire:init="refreshPerformance()"`.

## Slice B (done)
- Store: top_pins_snapshots, keyword_metrics, resource_snapshots + Save/Latest/List (missing table on read-only older DB => empty, not error).
- pinclicks_capture.go: fetchTopPins (refreshPinData up to 3x), fetchKeywordMetric, fetchRankings, fetchAccount (refreshPerformance), captureBestEffort, loadOrFetchTopPins.
- `pins` resolves by default (--resolve=false for raw), live by default, captures snapshot+metrics from the same page; `rankings` and `accounts show` capture snapshots; `pins stats` added (Livewire update on /stats).
- Claude fixes: Livewire update sent `"updates": null` => server 404; now {} / []. pins default switched from stored snapshot to live; dropped redundant Keyword Explorer request.
- Live verified: pins (20/20 with saves+score), pins stats (saves/repins/score/category/annotations), accounts show (performance populated), --data-source local fallback.
- Finding: pin_grade is null on refreshed Top Pins records; grade-based metrics report unknown.

## Slice C (done)
- 7 novel commands implemented (Codex) with pure functions in internal/cli/pinclicks_analysis.go + behavioral tests.
- Claude fixes after live run: annotations gap read a Pin Stats stub on first lookup of an unseen pin => shared fetchPinStats retries stub records (<=2, 2s apart); --min-share default 0.2 -> 0.05 (real top annotation shares ~0.05-0.10); rankings history bare call now runs (was help); removed misleading "not synced" hints (snapshots are not filled by sync); converter drops per-pin `_debug` (~30KB raw upstream payload).
- P1 review gate fixes: `keywords categories` generated with GetMutating and no response_path => now c.Get + data.topCategories, read-only annotation; Link Explorer rows: pin title trimmed of preview-modal text, `link` = outbound article URL (rows carry no pin URL); nil-safe href parsing.

## Live verification (all against the operator's PinClicks session)
- keywords search/categories/show, pins (resolve), pins stats, accounts search/show, rankings, searches, links, saved keywords/pins: valid JSON with real data.
- annotations top, annotations gap, pins presence (found example-site.com pins at positions 2 and 10 for "dinner ideas"), keywords opportunity, pins brief, rankings history (single-snapshot note, no fabricated change), accounts history.

## Completion gate
- 20/20 approved command paths resolve with `<path> [flags]` Usage lines; dogfood novel_features_check planned 7 found 7.

## Deferred / known limits
- Read-only: track/save/follow/export writes not built (approved scope).
- pin_grade is null on refreshed Top Pins records; grade-based fields report unknown/null.
- Table pagination beyond the first page (Filament records_per_page 25 on rankings; Link Explorer 100) not followed.
- Generator: single-endpoint resources promoted (pins/rankings/searches/links); manifest updated to these paths.
