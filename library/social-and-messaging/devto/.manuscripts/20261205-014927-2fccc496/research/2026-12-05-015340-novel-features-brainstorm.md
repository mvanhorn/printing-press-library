# Novel features brainstorm (subagent a6abf91aefe263360)

## Customer model
- Priya, newsletter curator (Go/cloud beat): weekly top posts across 3-4 tags, dedupes cross-posted articles by hand; ~90 min/week.
- Marcus, engineer running agents over web content: pastes dev.to URLs, MCPs want ids and return raw nested comment JSON, 429s kill loops.
- Dana, DevRel at a dev.to org: monthly spreadsheet of org post reactions/comments; hunts zero-comment questions in #help/#discuss.
- Leo, freelance technical writer: wants engagement-per-article by tag, co-occurring tags, reading length of top posts.

## Candidates (pre-cut)
C1 read, C2 thread, C3 digest, C4 tag-pulse, C5 tag-cooccur, C6 authors, C7 org-pulse, C8 author, C9 unanswered, C10 gaps, C11 series, C12 fresh, C13 bundle, C14 quick-reads, C15 compare-tags, C16 trend-watch.

## Survivors and kills
### Survivors
read 9, thread 9, digest 8, tag-pulse 8, org-pulse 7, author 7, unanswered 5 (all hand-code). See absorb manifest for Long descriptions.

### Killed candidates
| Feature | Kill reason | Closest surviving sibling |
|---|---|---|
| tag-cooccur | merged into single-tag mode | tag-pulse go |
| authors | split into tag-pulse and author | tag-pulse go, author |
| gaps | columns of tag-pulse | tag-pulse |
| series | N body fetches, 429 risk, narrow | read |
| fresh | duplicates tail/sync --since | digest --days |
| bundle | scope creep, framework export | read |
| quick-reads | thin filter, kept as flag | digest --max-reading-time |
| compare-tags | tag-pulse lists all side by side | tag-pulse |
| trend-watch | thin rename of trends endpoint | tag-pulse |
