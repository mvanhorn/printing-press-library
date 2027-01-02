# Phase 14/15 skill and README review (tfl-pp-cli)

Reviewer findings and resolution:
- A1 trigger phrases missing commute/reliability; "near me" phrasing -> fixed in research.json.
- A2 next rationale claimed local sync -> fixed (live stop search + hub expansion).
- A3 reliability depends on scheduled `changed` -> stated in rationale.
- A4 changed recipe -> "first run records a baseline".
- B1 README config path used API-name slug -> fixed to tfl-pp-cli.
- B2 TFL_APP_KEY marked Required: Yes -> No (optional; raises rate limit).
- B3 `auth-status` -> `auth status`.
- B4 next troubleshooting said run sync -> spelling / --modes / naptan id.
- B5 key "unlocks features" -> only raises the anonymous rate limit.
Decision: agent decision under overnight batch authorization (2026-12-05), lane policy rev 2.
