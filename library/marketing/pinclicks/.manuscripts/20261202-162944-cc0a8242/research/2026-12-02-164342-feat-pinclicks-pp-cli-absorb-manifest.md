# PinClicks CLI Absorb Manifest

Sources: PinClicks web app (all sections, browser-sniffed), Pin Inspector (column sort), terryso/mcp-pinterest (image search), Apify Pinterest keyword actors (median saves / domains — folded into novel features). No PinClicks MCP, SDK, CLI or skill exists.
Scope: read-only v1. Excluded: Track Rankings, Save, Follow, Export writes; notifications/flag alerts (not sniffed).

## Absorbed (match or beat everything that exists)
| # | Feature | Best Source | Our Implementation | Added Value |
|---|---------|-------------|--------------------|-------------|
| 1 | Keyword search with Pinterest search volume + related keywords | PinClicks Keyword Explorer | pinclicks-pp-cli keywords search | JSON/CSV, --select, stored snapshot |
| 2 | Keyword detail: related interests, ancestors, volume, followers | PinClicks keyword page | pinclicks-pp-cli keywords show | Interest-id addressable, stored |
| 3 | Top interest categories with volume | PinClicks Keyword Explorer | pinclicks-pp-cli keywords categories | Offline |
| 4 | Top ranking pins with saves, Pin Score, grade, annotations | PinClicks Top Pins | pinclicks-pp-cli pins | Agent JSON, stored history |
| 5 | Resolve/refresh unresolved pins | PinClicks refreshPinData | (behavior in pinclicks-pp-cli pins) --resolve | Full records without UI wait |
| 6 | Bulk pin stats for pin URLs | PinClicks Pin Stats | pinclicks-pp-cli pins stats | stdin/file batch |
| 7 | Sort pins by saves/score | Pin Inspector | (behavior in pinclicks-pp-cli pins) --sort | Scriptable |
| 8 | Pin image URLs per keyword | terryso/mcp-pinterest | (behavior in pinclicks-pp-cli pins) image fields | No Pinterest scraping |
| 9 | Account search / followed accounts | PinClicks Account Explorer | pinclicks-pp-cli accounts search | JSON |
| 10 | Account performance | PinClicks account page | pinclicks-pp-cli accounts show | Stored for trend |
| 11 | Tracked keyword rankings | PinClicks Rank Tracker | pinclicks-pp-cli rankings | Stored snapshots |
| 12 | Search-suggestion tracking | PinClicks Search Tracker | pinclicks-pp-cli searches | Stored snapshots |
| 13 | Pins linking to a domain | PinClicks Link Explorer | pinclicks-pp-cli links | JSON |
| 14 | Saved keywords | PinClicks Saved Keywords | pinclicks-pp-cli saved keywords | JSON |
| 15 | Saved pins | PinClicks Saved Pins | pinclicks-pp-cli saved pins | JSON |
| 16 | Export to CSV | PinClicks export (Pin Plus only) | (behavior in pinclicks-pp-cli keywords search) global --csv on every command | Any plan |
| 17 | Session auth + health check | n/a | pinclicks-pp-cli doctor | Cookie import via auth login --chrome, expiry detection |

## Transcendence (only possible with our approach)
| # | Feature | Command | Buildability | Why Only We Can Do This | Long Description |
|---|---------|---------|--------------|------------------------|------------------|
| 1 | Cross-keyword annotation frequency (9/10) | annotations top | hand-code | Aggregates visual_annotation across stored top-pin snapshots of many keywords | Use this command to find the annotations shared across several keywords' top pins. Do NOT use it to profile one keyword's whole top-pin set; use 'pins brief' instead. Do NOT use it to check one existing pin; use 'annotations gap' instead. |
| 2 | Domain presence in top pins (9/10) | pins presence | hand-code | Domain join over any keyword's top pins, outside the 25-keyword tracking cap | Use this command to check where your domains appear in any keyword's top pins without spending Rank Tracker slots. Do NOT use it for history of keywords already tracked in PinClicks; use 'rankings history' instead. |
| 3 | Rank history and movers (8/10) | rankings history | hand-code | PinClicks shows only current positions; history comes from our snapshots | Use this command for changes over time in Rank Tracker keywords. Do NOT use it for keywords that are not tracked in PinClicks; use 'pins presence' instead. |
| 4 | Annotation gap for an existing pin (8/10) | annotations gap | hand-code | Joins live Pin Stats annotations with stored winner frequencies | Use this command to audit one of your pins against a keyword's winners. Do NOT use it for aggregate annotation rankings; use 'annotations top' instead. |
| 5 | Keyword opportunity (7/10) | keywords opportunity | hand-code | Joins volume (explorer) with competition (top pins) across keywords | none |
| 6 | Account performance history (7/10) | accounts history | hand-code | Diffs stored performance snapshots | none |
| 7 | Single-keyword pin brief (7/10) | pins brief | hand-code | Mechanical aggregate profile of a keyword's top pins | Use this command to profile what wins for one keyword before writing pins. Do NOT use it to compare annotations across several keywords; use 'annotations top' instead. |
