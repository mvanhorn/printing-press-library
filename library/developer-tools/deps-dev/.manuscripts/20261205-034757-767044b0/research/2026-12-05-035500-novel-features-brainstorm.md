# Novel features brainstorm (subagent af38ff02097cf9388)
Personas: Priya (AppSec reviewing dependency PRs), Marcus (SRE on CVE triage), Dana (OSS maintainer, scorecard), due-diligence coding agent.
Candidates: audit, vet, compare, upgrade, licenses, scorecard, identify, affected, latest, cadence, provenance, lockfile, dependents, weight, changes.
Survivors (score): audit 10, scorecard 9, vet 8, compare 8, upgrade 8, licenses 7, identify 7, affected 6.
Killed: latest (thin rename, folded into vet), cadence (folded into vet), provenance (becomes audit --provenance), lockfile (scope creep, osv-scanner owns it), dependents (no v3 endpoint), weight (overlaps graph/audit), changes (no cursor, speculative).
