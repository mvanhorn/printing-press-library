Manifest transcendence rows: 6 planned, 6 built. Phase 3 will not pass until all 6 ship.

# rijksmuseum-pp-cli build log

## Built
- Foundation: internal/cli/rijks_linkedart.go (Linked Art flattening for HumanMadeObject and Person/Group, search pagination via pageToken from next.id, object-number -> PID resolution, bounded concurrent hydration with per-ID fetch_failures, IIIF URL helpers). Unit tests in rijks_linkedart_test.go.
- Absorbed (generated): `collection` (promoted search, all 12 documented filters), `entity <id>` (raw resolver, --profile).
- Absorbed (hand-built): `object get`, `object image` (--width, --out, --open print-by-default with harness refusal), `maker get`.
- Transcendence (6/6): `collection rows`, `maker works`, `collection wallpapers` (IIIF info.json pixel filter, --max-scan cap, scanned_objects), `collection histogram` (count-only bucket fan-out), `object cite` (chicago/mla/bibtex), `object related` (maker/set walk with matched_by).

## Live checks (2026-12-05)
- object get SK-C-5 -> The Night Watch, Rembrandt van Rijn, 1642, IIIF PJEZO, public domain mark.
- maker get 2103429 -> born 1606-07-15, died 1669-10-08, ULAN/VIAF/Wikidata/RKD.
- collection rows --creator Vermeer --type painting --limit 5 -> Milkmaid, Love Letter, Little Street, Woman Reading a Letter.
- collection histogram --creator Rembrandt --by decade 1620-1670 -> 17/348/184/239/17/0.
- collection wallpapers Ruisdael min-width 3000 landscape -> SK-C-211 7021x5952 etc; download to dir verified.
- object related SK-A-2344 --by maker,set -> Vermeer works tagged maker:Johannes Vermeer.
- Negative: collection rows --title nightwatch -> returned 0 with note + stderr hint.

## Deferred
- No local SQLite sync for objects: all commands are live reads (pp:data-source live). Search API has no updated-since cursor; caching rows locally was not in the approved manifest.

## Generator notes
- Spec resource `collection` with one endpoint was promoted to `collection` itself; novel children attach under it. Generator warned "novel feature command collection maps to generated command path; skipping novel stub" (benign).
