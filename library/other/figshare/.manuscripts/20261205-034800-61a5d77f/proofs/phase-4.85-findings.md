# Phase 4.85 output review: figshare-pp-cli

Status: WARN (3 findings, all fixed in place)

- find returned duplicate article ids from one Figshare search page (count overstated). Fixed: de-duplicate by id before counting.
- manifest article <id> emitted empty article_title. Fixed: single-article path loads the article title.
- verify reported version 0 for "latest". Fixed: resolves and reports the concrete version checked.

Checked and correct: empty license from doi (API returns null), cite author order (Figshare first/last fields), empty manifest for collection 8887841 (embargoed item).
