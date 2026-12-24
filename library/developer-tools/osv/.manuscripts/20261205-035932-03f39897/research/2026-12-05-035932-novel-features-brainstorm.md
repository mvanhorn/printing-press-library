# Novel features brainstorm (subagent, first print)
## Customer model
- App developer bumping dependencies: frustrated that each ecosystem has its own audit tool and none answers "minimum version clearing every advisory" or "does this lockfile change add or remove vulns".
- Security engineer triaging advisories: CVE vs GHSA/PYSEC alias mismatch; osv-scanner heavy for "is X in any of these lockfiles".
- CI/platform engineer: all-or-nothing exit codes, ignores without expiry.
- AI agent auditing for a user: community OSV MCPs only do get/query.
## Candidates (pre-cut)
C1 fixes, C2 gate, C3 diff, C4 exposed, C5 bump-check, C6 explain, C7 drift, C8 sarif, C9 identify, C10 cache search, C11 rollup, C12 cvss.
## Survivors and kills
### Survivors
fixes 9/10, gate 8/10, diff 7/10, exposed 7/10, bump-check 6/10 (all hand-code, live).
### Killed candidates
| Feature | Kill reason | Closest surviving sibling |
|---|---|---|
| explain | wrapper over vulns get | exposed |
| drift | needs snapshot persistence; implies completeness; duplicates diff | diff |
| sarif | format flag in disguise; schema too big to verify | gate |
| identify | experimental, niche, hashing hard to verify | generated determineversion |
| cache search | reserved segment, incomplete cache | exposed |
| rollup | subset of gate | gate |
| cvss | tangential; internal helper of gate | gate |
