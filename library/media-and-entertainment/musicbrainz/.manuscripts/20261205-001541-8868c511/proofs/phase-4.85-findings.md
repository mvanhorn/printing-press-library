# Phase 4.85 agentic output review

status: WARN, 2 warnings, 8/8 samples passed. Both fixed in place.

- result-ordering-ranking: match picked best_release by lexicographic date, so a year-only compilation beat OK Computer. Fixed with betterRelease (official, then plain studio album, then year, then full date). Live: Paranoid Android top hit now shows OK Computer 1997-05-21.
- aggregation-completeness: versions --covers filtered only the first page. Fixed: pages up to --max-pages (default 3) x 100, reports `scanned`, stderr note when the scan stopped early, rows sorted by first release date.
