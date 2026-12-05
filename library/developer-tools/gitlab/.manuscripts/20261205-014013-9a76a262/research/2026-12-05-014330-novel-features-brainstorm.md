# Novel features brainstorm (subagent audit trail)

Note: the spawn prompt's ${BRIEF_PATH} and ${ABSORB_MANIFEST_CONTENT} placeholders were sent unsubstituted by mistake; the subagent located the brief in the run dir on its own and inferred the absorbed surface from the inline API spec summary. Output below is the subagent's response.

## Customer model

- Priya, Nix/Homebrew packager tracking GitLab-hosted upstreams. Friday sweep of every upstream she packages across several GitLab hosts; frustration: N browser tabs to find which upstreams moved, then a manual compare between tags to see if build files changed.
- Sam, SRE pinning upstream components. Checks CI health of the ref/tag before pinning; frustration: telling flaky from broken needs dozens of clicks.
- The token-less coding agent. Answers dependency questions mid-task; frustration: fan-out and chain-following (issue -> MR -> merge commit -> tag) with no token.
- Lena, OSS researcher comparing activity across a GitLab group. Periodic snapshot of backlog, staleness, release cadence; frustration: one row per project means opening every project.

## Candidates (pre-cut)

1. projects brief (a/b) 2. releases diff (a/b) 3. upstream check (a) 4. pipelines health (a/b) 5. merge-requests digest (a) 6. issues fixed-in (b/c) 7. groups pulse (a) 8. releases unreleased (b) 9. releases notes (b) 10. pipelines pin-check (a) 11. files across-tags (b) 12. issues stale (c) 13. merge-requests backlog (c) 14. repository bus-factor (b) 15. users activity (b) 16. topics trending (b)

Inline checks: no LLM dependency, no external service; releases 403 on some projects so brief/diff/check/pulse fall back to tags; #12 reframed (notes are 401 keyless); #9, #10, #14, #15, #16 are thin or duplicate.

## Survivors and kills

### Survivors

| # | Feature | Command | Score | Buildability | Persona | Long Description |
|---|---------|---------|-------|--------------|---------|------------------|
| 1 | Release diff | releases diff <project> <from> [<to>] | 9/10 | hand-code | Priya | Use this command to see what changed between two versions of one project. Do NOT use this command to find which of several projects released; use 'upstream check' instead. |
| 2 | Project brief | projects brief <path-or-id> | 9/10 | hand-code | Agent, Priya | Use this command for a quick snapshot of one project. Do NOT use this command for CI pass-rate or flakiness; use 'pipelines health' instead. |
| 3 | CI health | pipelines health <project> [--ref] [--sha] [--last 30] | 9/10 | hand-code | Sam | Use this command for CI reliability on a ref or commit. Do NOT use this command for a general project overview; use 'projects brief' instead. |
| 4 | MR digest | merge-requests digest <project> <iid> | 8/10 | hand-code | Agent, Sam | Use this command for a full one-shot picture of one MR. Do NOT use this command for raw diffs only; use 'merge-requests diffs' instead. |
| 5 | Fixed-in | issues fixed-in <project> <iid> | 8/10 | hand-code | Agent, Priya | none |
| 6 | Upstream check | upstream check [<project>...] [--file] [--since] | 8/10 | hand-code | Priya | Use this command to sweep many projects for new releases. Do NOT use this command for the contents of a release; use 'releases diff' instead. |
| 7 | Group pulse | groups pulse <group> [--include-subgroups] [--limit 50] | 7/10 | hand-code | Lena | none |

### Killed candidates

| Feature | Kill reason | Closest surviving sibling |
|---|---|---|
| releases unreleased | identical to releases diff with to=default branch | releases diff |
| releases notes | in-range notes already in releases diff | releases diff |
| pipelines pin-check | folded into pipelines health --sha | pipelines health |
| files across-tags | low weekly use, niche | releases diff |
| issues stale | needs full sync; "no comments" needs notes (401 keyless) | groups pulse |
| merge-requests backlog | covered by framework analytics and groups pulse | groups pulse |
| repository bus-factor | thin wrapper over contributors | groups pulse |
| users activity | thin wrapper | projects brief |
| topics trending | thin rename of projects list --topic | groups pulse |
