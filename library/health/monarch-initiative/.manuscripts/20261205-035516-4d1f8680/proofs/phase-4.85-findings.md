# Phase 4.85 output review findings (status: WARN, all fixed)
1. explain-match default --min-score 5 treated generic ancestor matches as covered, hiding aortic features for Marfan. Fixed: default 9.0; Marfan checklist now leads with aortic aneurysm / aortic root aneurysm.
2. dossier totals counted per-source association rows (FBN1 x3). Fixed: total = distinct entities, association_rows reported separately, sources merged per item.
3. differential ranking depended on --top because upstream ranking depends on limit. Fixed: always request limit 50, cut locally (rank 4 identical for --top 5 and --top 20).

# Phase 4.8/4.9 SKILL/README audit
- Error fixed: README troubleshooting referenced nonexistent `list` command.
- Warnings fixed: raw FastAPI docstring Shorts (<b>Args:</b>, "V3", "Ground", "Mappings", histopheno "Retrieves the entity...") replaced via spec summaries + regenerate; troubleshoot advice for differential; recipe wording on frequency-qualifier CURIEs; doctor --dry-run quickstart comment; credential wording on a keyless CLI.
- Warnings left (generator boilerplate shared by every printed CLI): SKILL/AGENTS generic `<command>` placeholders in agent-usage prose, deliver sink count, AGENTS "Platform Credential References" section.
