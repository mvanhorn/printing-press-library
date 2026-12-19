# Phase 4.95 local code review findings (chembl)

Review path chosen: direct subagent dispatch (one general-purpose reviewer covering correctness, security, reliability) against internal/cli hand-written files; build, vet and go test -race passed.

Autofix summary: 11 findings autofixed in-place across 1 round; see local commit 5460e5c.

Template-shape retro candidates:
- internal/cli root command tree, severity low: generic project-management commands load, orphans and stale (assignee/team/priority) ship in a chemistry CLI. Template: internal/generator/templates (pm-insight commands emitted regardless of domain). Filed instead of fixed because it is generator emit-set behavior.
- internal/cli/assay-class_list.go, release_list.go short descriptions "List and get <resource>" and "List " + lowercased-first-letter description ("List bAO", "List chEMBL"). Lowercase cases were patched in docs and Go strings for this CLI; the template rule should keep acronyms and brand casing. Severity low.

Out-of-scope retro candidates: none.

Surface-to-user findings: none.

Convergence outcome: findings cleared at round 1 (re-checked live: P2RY12 resolves via gene symbol, --top -1 is a usage error, cancer --limit 0 returns 600/708 drugs with mechanisms and no fetch failures, CHEMBL1642 resolves to parent CHEMBL941 with 870 activities, target drugs sorts known approval years first).
