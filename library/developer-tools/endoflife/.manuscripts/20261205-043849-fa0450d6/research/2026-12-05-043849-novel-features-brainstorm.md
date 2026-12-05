# Novel features brainstorm (subagent a19663acccc0cbbe0)
Personas: P1 Platform/SRE lead (fleet EOL audit), P2 CI pipeline owner (EOL gate), P3 Security/compliance auditor (SBOM purl/cpe -> support status), P4 Upgrade planner (pick target cycle).
Candidates: stack check, upcoming, upgrade-path, compare, resolve, stack scan, fresh, cadence, on-extended, expired, changes, lts, stack report.
Survivors: stack check 10, upcoming 9, upgrade-path 8, compare 8, resolve 7, fresh 5.
Killed: stack scan (scope creep -> stack check --file), cadence (4/10), on-extended (status tier in stack check), expired (upcoming --past), changes (needs snapshot history), lts (upgrade-path --lts-only), stack report (global output flags).
