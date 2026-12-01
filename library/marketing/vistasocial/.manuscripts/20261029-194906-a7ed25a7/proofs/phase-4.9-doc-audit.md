# Phase 4.9 — README/SKILL/AGENTS correctness audit

PASS — README/SKILL correctness verified. AGENTS.md is also verified. All identified errors were corrected; no warnings or waivers remain.

## Corrected findings

| File | Original location | Severity | Correction |
|---|---|---|---|
| AGENTS.md | 17-31 | error | Replaced executable capability/command placeholders with real discovery, API help, local readiness and an explicitly simulated dry-run payload. The example URL is expressly prohibited from live submission. |
| SKILL.md | 301, 526, 543-553, 685-687 | error | Replaced executable command/resource/path placeholders with concrete safe command examples or quoted variables whose actual resolved-value prerequisites are documented. Integrated teach also supplies its required resource type. |
| SKILL.md | 365-369, 423-455 | error | Made the provenance example valid JSON and explicitly scoped it to agent output; marked the longer recall schema as illustrative text rather than executable JSON. |
| README.md / SKILL.md | README 233,282; SKILL 381-382 | error | Distinguished optional REST credentials.toml migration from OAuth credentials stored privately next to the selected config in config.toml.oauth.json. Removed unsupported cookie/job boilerplate from path descriptions and described scoped mirrors. |
| README.md | 65-135 | error | Explicitly labeled public host-install sections as future-publication material; removed claims of an already-published MCPB bundle; replaced private MCP setup with local compilation and shared OAuth credentials. Registration still requires an explicit request. |
| README.md | 616 | error | Removed nonexistent auth-status and its unsupported agentcookie source-label claim. Documented the actual optional REST marker detection and separate OAuth path. |
| README.md | 636 | error | Added --operation profilesSearch when comparing the preceding profilesSearch snapshots; the default postsSearch comparison was the wrong endpoint. |
| README.md / SKILL.md | Agent Usage / Agent Mode | error | Corrected offline-use claims: search/query/ops read retained data; sync/snapshot capture fetch remotely. Clarified that OAuth's initial authorization uses the browser despite terminal commands being noninteractive. |
| README.md | 624 | error | Replaced the nonexistent generic list invocation with API operation discovery and relevant resource help. |

All changes are documentation-only, covering examples, structure, auth paths and CLI-specific boilerplate. The planned/built capability narrative was not changed, so no research.json or generated source update was required.

## Verification

```text
canonical_unchanged True
README.md executable_placeholders []
SKILL.md executable_placeholders []
AGENTS.md executable_placeholders []
README.md built_set_exact True
SKILL.md built_set_exact True
command_paths_checked 104
command_path_failures []
verify-skill EXIT 0
verify-skill recipes_checked 39
verify-skill findings []
```

verify-skill ran all six checks: flag-names, flag-commands, positional-args, shell-var-quotes, unknown-command and canonical-sections. The mandatory canonical Prerequisites section remained byte-for-byte unchanged, independently confirmed by its pre/post SHA-256.

## Ground truth and limits

Reviewed actual binary root/auth/feature help, 104 documented command paths with --help, generated command/format/exit-code/config source, local OAuth and snapshot source, approved absorb manifest, and run research.json. README Unique Features and SKILL Unique Capabilities both exactly match the five novel_features_built entries. Anti-triggers and plan/network restrictions remain explicit. Brand prose remains Vista Social.

This audit executed only local help and the static verify-skill checker. It performed no network operations, account writes, publishing, replies, uploads, installers, credential changes or host registration. Simulated payload examples were edited as text and were not sent to any service.
