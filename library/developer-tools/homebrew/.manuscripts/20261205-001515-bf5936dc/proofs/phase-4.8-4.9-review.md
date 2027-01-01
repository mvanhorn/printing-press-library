# Phase 4.8 / 4.9 review (single reviewer agent, read-only)

Errors (fixed):
- SKILL/README did not disclose that audit, deprecated, impact, versions need `sync` first. Fixed in research.json descriptions, recipes and when_to_use, then dogfood sync, plus a SKILL when_to_use line.
- README config path said ~/.config/homebrew-formulae-pp-cli/config.toml (generator took the slug from the spec title). Fixed to homebrew-pp-cli.

Warnings fixed: "every" wording for impact/deprecated (limit defaults), exit code 1 for audit added to README and SKILL, audit recipe now names conflicts and --fail-on-findings, credential wording in README local-data section, AGENTS.md mutate-remote-state and auth wording.
Warnings left (generator boilerplate, explained): SKILL --deliver sink table omits spacefast (generator template); Command Reference omits deps/uses/search/sync (generator-rendered from spec resources; deps/uses are in --help and which index); generic not-found tip; AGENTS.md "Platform Credential References" maintainer section (generic extension guidance, harmless).
Reviewer note: a reported hang on formula get/impact did not reproduce (1.0s and 5.9s locally).
